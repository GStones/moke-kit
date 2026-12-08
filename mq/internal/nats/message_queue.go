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
	subConn   *nats.Conn
	closeOnce sync.Once
	closeDone chan struct{}
	closeErr  error

	lifecycleMu        sync.Mutex
	closing            bool
	nextSubscriptionID uint64
	subscriptions      map[uint64]context.CancelFunc
	subscribeSetup     sync.WaitGroup
	handlers           sync.WaitGroup
}

func NewMessageQueue(logger *zap.Logger, address string) (*MessageQueue, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	conn, err := nats.Connect(
		u.String(),
		nats.RetryOnFailedConnect(true),
		nats.ReconnectWait(1*time.Second),
		nats.Timeout(30*time.Second),
	)
	if err != nil {
		return nil, err
	}
	pubConn := conn
	subConn, err := nats.Connect(
		u.String(),
		nats.RetryOnFailedConnect(true),
		nats.ReconnectWait(1*time.Second),
		nats.Timeout(30*time.Second),
	)
	if err != nil {
		pubConn.Close()
		return nil, err
	}

	mq := &MessageQueue{logger: logger, conn: pubConn, subConn: subConn}
	if err := mq.newSubscribe(subConn); err != nil {
		subConn.Close()
		pubConn.Close()
		return nil, err
	}
	if err := mq.newPublisher(pubConn); err != nil {
		closeErr := mq.subscribe.Close()
		subConn.Close()
		pubConn.Close()
		return nil, errors.Join(err, closeErr)
	}
	return mq, nil
}

// Close drains the subscriber before closing the publisher connection.
func (m *MessageQueue) Close() error {
	return m.CloseContext(context.Background())
}

// CloseContext closes the queue, forcing the connections closed if ctx expires first.
func (m *MessageQueue) CloseContext(ctx context.Context) error {
	m.closeOnce.Do(func() {
		m.lifecycleMu.Lock()
		m.closing = true
		m.lifecycleMu.Unlock()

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
		m.cancelSubscriptions()
		if m.subConn != nil {
			m.subConn.Close()
		}
		if m.conn != nil {
			m.conn.Close()
		}
		return ctx.Err()
	}
}

func (m *MessageQueue) closeResources() error {
	var errs []error
	m.subscribeSetup.Wait()
	if m.subConn != nil {
		status := m.subConn.StatusChanged(nats.CLOSED)
		if err := m.subConn.Drain(); err != nil {
			errs = append(errs, err)
		} else {
			for state := range status {
				if state == nats.CLOSED {
					break
				}
			}
			if err := m.subConn.LastError(); errors.Is(err, nats.ErrDrainTimeout) {
				errs = append(errs, err)
			}
		}
		m.subConn.RemoveStatusListener(status)
	} else if m.subscribe != nil {
		if err := m.subscribe.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	m.cancelSubscriptions()
	m.handlers.Wait()
	if m.publisher != nil {
		if err := m.publisher.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if m.subConn != nil {
		m.subConn.Close()
	}
	if m.conn != nil {
		m.conn.Close()
	}
	return errors.Join(errs...)
}

func (m *MessageQueue) cancelSubscriptions() {
	m.lifecycleMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(m.subscriptions))
	for _, cancel := range m.subscriptions {
		cancels = append(cancels, cancel)
	}
	m.lifecycleMu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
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
	m.subscribeSetup.Add(1)
	m.lifecycleMu.Unlock()
	defer m.subscribeSetup.Done()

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

	if m.subConn != nil {
		flushCtx, cancelFlush := context.WithTimeout(subCtx, 10*time.Second)
		err := m.subConn.FlushWithContext(flushCtx)
		cancelFlush()
		if err != nil {
			cancel()
			return nil, err
		}
	}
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
