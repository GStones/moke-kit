package mfx

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/fx"
)

type testNatsLifecycle struct {
	hook fx.Hook
}

func (l *testNatsLifecycle) Append(hook fx.Hook) {
	l.hook = hook
}

type testNatsQueueCloser struct {
	called bool
	err    error
}

func (c *testNatsQueueCloser) CloseContext(context.Context) error {
	c.called = true
	return c.err
}

func TestRegisterNatsQueueShutdown(t *testing.T) {
	lifecycle := &testNatsLifecycle{}
	closeErr := errors.New("close failed")
	queue := &testNatsQueueCloser{err: closeErr}

	registerNatsQueueShutdown(lifecycle, queue)
	if lifecycle.hook.OnStop == nil {
		t.Fatal("OnStop hook was not registered")
	}
	if err := lifecycle.hook.OnStop(context.Background()); !errors.Is(err, closeErr) {
		t.Fatalf("OnStop() error = %v, want %v", err, closeErr)
	}
	if !queue.called {
		t.Fatal("queue Close was not called")
	}
}
