package nats

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	watermillmessage "github.com/ThreeDotsLabs/watermill/message"
	natsclient "github.com/nats-io/nats.go"
	"go.uber.org/zap"

	"github.com/gstones/moke-kit/mq/common"
	"github.com/gstones/moke-kit/mq/miface"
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
		t.Fatal("publisher NATS connection is still open")
	}
	if !queue.subConn.IsClosed() {
		t.Fatal("subscriber NATS connection is still open")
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

func TestMessageQueueCloseWaitsForHandlersBeforeClosingConnection(t *testing.T) {
	address, shutdown := startTestNATS(t)
	defer shutdown()

	queue, err := NewMessageQueue(zap.NewNop(), address)
	if err != nil {
		t.Fatal(err)
	}

	handlerStarted := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseHandler) }) }
	defer release()
	publishErr := make(chan error, 1)
	_, err = queue.Subscribe(context.Background(), "close-drain", func(miface.Message, error) common.ConsumptionCode {
		close(handlerStarted)
		<-releaseHandler
		publishErr <- queue.Publish("close-drain-result", miface.WithBytes([]byte("done")))
		return common.ConsumeAck
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Publish("close-drain", miface.WithBytes([]byte("start"))); err != nil {
		t.Fatal(err)
	}

	select {
	case <-handlerStarted:
	case <-time.After(time.Second):
		t.Fatal("message handler did not start")
	}

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- queue.CloseContext(context.Background())
	}()
	select {
	case err := <-closeDone:
		t.Fatalf("CloseContext() returned before handler finished: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if queue.conn.IsClosed() {
		t.Fatal("NATS connection closed while a handler was still running")
	}

	release()
	if err := <-publishErr; err != nil {
		t.Fatalf("handler publish during shutdown: %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("CloseContext() error = %v", err)
	}
	if !queue.conn.IsClosed() {
		t.Fatal("NATS connection is still open after shutdown")
	}
}

func TestMessageQueueCloseDrainsPendingMessagesBeforeCancellation(t *testing.T) {
	address, shutdown := startTestNATS(t)
	defer shutdown()

	queue, err := NewMessageQueue(zap.NewNop(), address)
	if err != nil {
		t.Fatal(err)
	}

	handlerStarted := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseHandler) }) }
	defer release()
	handled := make(chan string, 2)
	_, err = queue.Subscribe(context.Background(), "pending-drain", func(msg miface.Message, _ error) common.ConsumptionCode {
		value := string(msg.Data())
		handled <- value
		if value == "first" {
			close(handlerStarted)
			<-releaseHandler
		}
		return common.ConsumeAck
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.subConn.Flush(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"first", "second"} {
		if err := queue.Publish("pending-drain", miface.WithBytes([]byte(value))); err != nil {
			t.Fatal(err)
		}
	}
	if err := queue.conn.Flush(); err != nil {
		t.Fatal(err)
	}

	select {
	case <-handlerStarted:
	case <-time.After(time.Second):
		t.Fatal("first message handler did not start")
	}

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- queue.CloseContext(context.Background())
	}()
	select {
	case err := <-closeDone:
		t.Fatalf("CloseContext() returned before pending messages drained: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	release()
	select {
	case value := <-handled:
		if value != "first" {
			t.Fatalf("first handled message = %q, want first", value)
		}
	case <-time.After(time.Second):
		t.Fatal("first message handler did not finish")
	}
	select {
	case value := <-handled:
		if value != "second" {
			t.Fatalf("second handled message = %q, want second", value)
		}
	case <-time.After(time.Second):
		t.Fatal("buffered second message was not drained")
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("CloseContext() error = %v", err)
	}
}
