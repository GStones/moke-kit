package main

import (
	"context"
	"testing"
	"time"

	"go.uber.org/fx"

	"github.com/gstones/moke-kit/fxmain/pkg/module"
	"github.com/gstones/moke-kit/mq/common"
	"github.com/gstones/moke-kit/mq/miface"
	mqmfx "github.com/gstones/moke-kit/mq/pkg/mfx"
)

func TestLocalWorkerComposition(t *testing.T) {
	var queue miface.MessageQueue
	app := fx.New(
		fx.NopLogger,
		module.CoreModule,
		fx.Options(options()...),
		fx.Invoke(func(params mqmfx.MessageQueueParams) {
			queue = params.MessageQueue
		}),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(ctx); err != nil {
			t.Errorf("stop app: %v", err)
		}
	}()

	received := make(chan []byte, 1)
	subscription, err := queue.Subscribe(ctx, "local://integration-smoke", func(msg miface.Message, _ error) common.ConsumptionCode {
		received <- msg.Data()
		return common.ConsumeAck
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := subscription.Unsubscribe(); err != nil {
			t.Errorf("unsubscribe: %v", err)
		}
	}()

	want := []byte("smoke")
	if err := queue.Publish("local://integration-smoke", miface.WithBytes(want)); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-received:
		if string(got) != string(want) {
			t.Fatalf("message = %q, want %q", got, want)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for local queue message")
	}
}
