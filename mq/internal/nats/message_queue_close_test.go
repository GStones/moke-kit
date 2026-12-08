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

type gatedNatsSubscriber struct {
	watermillmessage.Subscriber
	started chan struct{}
	release chan struct{}
}

func (s *gatedNatsSubscriber) Subscribe(ctx context.Context, topic string) (<-chan *watermillmessage.Message, error) {
	messages, err := s.Subscriber.Subscribe(ctx, topic)
	if err != nil {
		return nil, err
	}
	close(s.started)
	<-s.release
	return messages, nil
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

func TestMessageQueueCloseReportsDrainTimeout(t *testing.T) {
	address, shutdown := startTestNATS(t)
	defer shutdown()

	queue, err := NewMessageQueue(zap.NewNop(), address)
	if err != nil {
		t.Fatal(err)
	}
	queue.subConn.Opts.DrainTimeout = 20 * time.Millisecond

	handlerStarted := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseHandler) }) }
	defer release()
	_, err = queue.Subscribe(context.Background(), "drain-timeout", func(miface.Message, error) common.ConsumptionCode {
		close(handlerStarted)
		<-releaseHandler
		return common.ConsumeAck
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Publish("drain-timeout", miface.WithBytes([]byte("blocked"))); err != nil {
		t.Fatal(err)
	}
	select {
	case <-handlerStarted:
	case <-time.After(time.Second):
		t.Fatal("message handler did not start")
	}

	closed := queue.subConn.StatusChanged(natsclient.CLOSED)
	defer queue.subConn.RemoveStatusListener(closed)
	closeDone := make(chan error, 1)
	go func() {
		closeDone <- queue.CloseContext(context.Background())
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		queue.subConn.Close()
		t.Fatal("subscriber connection did not close after drain timeout")
	}

	release()
	if err := <-closeDone; !errors.Is(err, natsclient.ErrDrainTimeout) {
		t.Fatalf("CloseContext() error = %v, want %v", err, natsclient.ErrDrainTimeout)
	}
}

func TestSubscribeConsumesMessagesWhileFlushingSubscription(t *testing.T) {
	address, shutdown := startTestNATS(t)
	defer shutdown()

	queue, err := NewMessageQueue(zap.NewNop(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := queue.Close(); err != nil {
			t.Errorf("close queue: %v", err)
		}
	}()

	gated := &gatedNatsSubscriber{
		Subscriber: queue.subscribe,
		started:    make(chan struct{}),
		release:    make(chan struct{}),
	}
	queue.subscribe = gated
	received := make(chan string, 1)
	type subscribeResult struct {
		sub miface.Subscription
		err error
	}
	result := make(chan subscribeResult, 1)
	go func() {
		sub, err := queue.Subscribe(context.Background(), "flush-race", func(msg miface.Message, _ error) common.ConsumptionCode {
			received <- string(msg.Data())
			return common.ConsumeAck
		})
		result <- subscribeResult{sub: sub, err: err}
	}()

	select {
	case <-gated.started:
	case <-time.After(time.Second):
		t.Fatal("Watermill subscription did not start")
	}
	if err := queue.subConn.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := queue.Publish("flush-race", miface.WithBytes([]byte("ready"))); err != nil {
		t.Fatal(err)
	}
	if err := queue.conn.Flush(); err != nil {
		t.Fatal(err)
	}
	close(gated.release)

	var sub miface.Subscription
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("Subscribe() error = %v", got.err)
		}
		sub = got.sub
	case <-time.After(2 * time.Second):
		queue.subConn.Close()
		t.Fatal("Subscribe() did not complete its flush")
	}
	select {
	case got := <-received:
		if got != "ready" {
			t.Fatalf("handler received %q, want ready", got)
		}
	case <-time.After(time.Second):
		t.Fatal("message was not consumed while subscription was being flushed")
	}
	if err := sub.Unsubscribe(); err != nil {
		t.Fatal(err)
	}
}

func TestSubscribeFlushHonorsContextCancellation(t *testing.T) {
	address, shutdownServer := startTestNATS(t)
	var serverShutdown sync.Once
	shutdown := func() { serverShutdown.Do(shutdownServer) }
	defer shutdown()

	queue, err := NewMessageQueue(zap.NewNop(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		queue.subConn.Close()
		queue.conn.Close()
	}()

	gated := &gatedNatsSubscriber{
		Subscriber: queue.subscribe,
		started:    make(chan struct{}),
		release:    make(chan struct{}),
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(gated.release) }) }
	defer release()
	queue.subscribe = gated
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := queue.Subscribe(ctx, "flush-cancel", func(miface.Message, error) common.ConsumptionCode {
			return common.ConsumeAck
		})
		result <- err
	}()

	select {
	case <-gated.started:
	case <-time.After(time.Second):
		t.Fatal("Watermill subscription did not start")
	}
	if err := queue.subConn.Flush(); err != nil {
		t.Fatal(err)
	}
	shutdown()
	deadline := time.Now().Add(time.Second)
	for !queue.subConn.IsReconnecting() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !queue.subConn.IsReconnecting() {
		t.Fatal("subscriber connection did not enter reconnecting state")
	}

	cancel()
	release()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Subscribe() error = %v, want context cancellation", err)
		}
	case <-time.After(500 * time.Millisecond):
		queue.subConn.Close()
		t.Fatal("Subscribe() ignored context cancellation during flush")
	}
}
