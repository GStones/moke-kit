package nats

import (
	"testing"

	"go.uber.org/zap"
)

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
