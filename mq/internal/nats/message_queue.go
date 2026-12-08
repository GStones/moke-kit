package nats

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	nc "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/nats-io/nats.go"
	"go.uber.org/zap"

	"github.com/gstones/moke-kit/mq/common"
	"github.com/gstones/moke-kit/mq/internal/logger"
	message2 "github.com/gstones/moke-kit/mq/internal/message"
	"github.com/gstones/moke-kit/mq/internal/qerrors"
	"github.com/gstones/moke-kit/mq/internal/subscription"
	"github.com/gstones/moke-kit/mq/miface"
)

type MessageQueue struct {
	logger    *zap.Logger
	subscribe message.Subscriber
	publisher message.Publisher
	conn      *nats.Conn
	closeOnce sync.Once
	closeDone chan struct{}
	closeErr  error
}

func NewMessageQueue(logger *zap.Logger, address string) (*MessageQueue, error) {
	if u, err := url.Parse(address); err != nil {
		return nil, err
	} else if conn, err := nats.Connect(
		u.String(),
		nats.RetryOnFailedConnect(true),
		nats.ReconnectWait(1*time.Second),
		nats.Timeout(30*time.Second),
	); err != nil {
		return nil, err
	} else {
		mq := &MessageQueue{logger: logger, conn: conn}
		if err := mq.newSubscribe(conn); err != nil {
			conn.Close()
			return nil, err
		}
		if err := mq.newPublisher(conn); err != nil {
			closeErr := mq.subscribe.Close()
			conn.Close()
			return nil, errors.Join(err, closeErr)
		}
		return mq, nil
	}
}

// Close drains the subscriber before closing the publisher and shared NATS connection.
func (m *MessageQueue) Close() error {
	return m.CloseContext(context.Background())
}

// CloseContext closes the queue, forcing the connection closed if ctx expires first.
func (m *MessageQueue) CloseContext(ctx context.Context) error {
	m.closeOnce.Do(func() {
		m.closeDone = make(chan struct{})
		go func() {
			m.closeErr = m.closeResources()
			close(m.closeDone)
		}()
	})

	select {
	case <-m.closeDone:
		return m.closeErr
	case <-ctx.Done():
		if m.conn != nil {
			m.conn.Close()
		}
		return ctx.Err()
	}
}

func (m *MessageQueue) closeResources() error {
	var errs []error
	if m.subscribe != nil {
		if err := m.subscribe.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if m.publisher != nil {
		if err := m.publisher.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if m.conn != nil {
		m.conn.Close()
	}
	return errors.Join(errs...)
}

func (m *MessageQueue) newSubscribe(conn *nats.Conn) error {
	subscriber, err := nc.NewSubscriberWithNatsConn(
		conn,
		nc.SubscriberSubscriptionConfig{
			CloseTimeout:   30 * time.Second,
			AckWaitTimeout: 30 * time.Second,
			Unmarshaler:    marshaler,
			JetStream:      jsConfig,
		},
		logger.NewZapLoggerAdapter(m.logger),
	)
	if err != nil {
		return err
	}
	m.subscribe = subscriber
	return nil
}

func (m *MessageQueue) newPublisher(conn *nats.Conn) error {
	publisher, err := nc.NewPublisherWithNatsConn(
		conn,
		nc.PublisherPublishConfig{
			Marshaler: marshaler,
			JetStream: jsConfig,
		},
		logger.NewZapLoggerAdapter(m.logger),
	)
	if err != nil {
		return err
	}
	m.publisher = publisher
	return nil
}

func (m *MessageQueue) Subscribe(
	ctx context.Context,
	topic string,
	handler miface.SubResponseHandler,
	_ ...miface.SubOption,
) (miface.Subscription, error) {
	if topic == "" {
		return nil, qerrors.ErrEmptyTopic
	}
	topic = common.NamespaceTopic(topic)

	subCtx, cancel := context.WithCancel(ctx)
	msgChan, err := m.subscribe.Subscribe(subCtx, topic)
	if err != nil {
		cancel()
		return nil, err
	}

	sub := subscription.NewCancelSubscription(cancel)
	go func() {
		defer sub.Unsubscribe()
		for msg := range msgChan {
			ms := message2.Msg2Message(topic, msg)
			if code := handler(ms, nil); code == common.ConsumeNackTransientFailure {
				msg.Nack()
			} else {
				msg.Ack()
			}
		}
	}()
	return sub, nil
}

func (m *MessageQueue) Publish(topic string, pOpts ...miface.PubOption) error {
	if topic == "" {
		return qerrors.ErrEmptyTopic
	}
	topic = common.NamespaceTopic(topic)

	if options, err := miface.NewPubOptions(pOpts...); err != nil {
		return err
	} else if options.Delay != 0 {
		return qerrors.ErrDelayedPublishUnsupported
	} else {
		msg := message.NewMessage(watermill.NewUUID(), options.Data)
		return m.publisher.Publish(topic, msg)
	}
}
