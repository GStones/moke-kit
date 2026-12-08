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

	lifecycleMu        sync.Mutex
	closing            bool
	nextSubscriptionID uint64
	subscriptions      map[uint64]context.CancelFunc
	handlers           sync.WaitGroup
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
		m.lifecycleMu.Lock()
		m.closing = true
		cancels := make([]context.CancelFunc, 0, len(m.subscriptions))
		for _, cancel := range m.subscriptions {
			cancels = append(cancels, cancel)
		}
		m.lifecycleMu.Unlock()

		for _, cancel := range cancels {
			cancel()
		}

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
	m.handlers.Wait()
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
	m.lifecycleMu.Lock()
	if m.closing {
		m.lifecycleMu.Unlock()
		cancel()
		return nil, errors.New("NATS message queue is closing")
	}
	m.nextSubscriptionID++
	id := m.nextSubscriptionID
	if m.subscriptions == nil {
		m.subscriptions = make(map[uint64]context.CancelFunc)
	}
	m.subscriptions[id] = cancel
	m.handlers.Add(1)
	m.lifecycleMu.Unlock()

	msgChan, err := m.subscribe.Subscribe(subCtx, topic)
	if err != nil {
		cancel()
		m.lifecycleMu.Lock()
		delete(m.subscriptions, id)
		m.lifecycleMu.Unlock()
		m.handlers.Done()
		return nil, err
	}

	sub := subscription.NewCancelSubscription(cancel)
	go func() {
		defer m.handlers.Done()
		defer func() {
			m.lifecycleMu.Lock()
			delete(m.subscriptions, id)
			m.lifecycleMu.Unlock()
		}()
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
