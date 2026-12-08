package nats

import (
	"context"
	"errors"
	"testing"
	"time"

	watermillmessage "github.com/ThreeDotsLabs/watermill/message"
	natsclient "github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

type blockingNatsSubscriber struct {
	started chan struct{}
	release chan struct{}
}

func (s *blockingNatsSubscriber) Subscribe(context.Context, string) (<-chan *watermillmessage.Message, error) {
	return nil, nil
}

func (s *blockingNatsSubscriber) Close() error {
	close(s.started)
	<-s.release
	return nil
}

func TestMessageQueueCloseClosesSharedConnectionOnce(t *testing.T) {
	address, shutdown := startTestNATS(t)
	defer shutdown()

	queue, err := NewMessageQueue(zap.NewNop(), address)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Close(); err != nil {
		t.Fatal(err)
	}
	if !queue.conn.IsClosed() {
		t.Fatal("NATS connection is still open")
	}
	if err := queue.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMessageQueueCloseContextForcesConnectionClosedOnDeadline(t *testing.T) {
	address, shutdown := startTestNATS(t)
	defer shutdown()

	conn, err := natsclient.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	subscriber := &blockingNatsSubscriber{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	queue := &MessageQueue{
		conn:      conn,
		subscribe: subscriber,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err = queue.CloseContext(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("CloseContext() error = %v, want deadline exceeded", err)
	}
	<-subscriber.started
	if !conn.IsClosed() {
		t.Fatal("NATS connection is still open after shutdown deadline")
	}

	close(subscriber.release)
	select {
	case <-queue.closeDone:
	case <-time.After(time.Second):
		t.Fatal("background queue cleanup did not finish")
	}
	if err := queue.Close(); err != nil {
		t.Fatal(err)
	}
}
