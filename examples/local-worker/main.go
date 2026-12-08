package main

import (
	"context"

	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/gstones/moke-kit/fxmain"
	"github.com/gstones/moke-kit/mq/common"
	"github.com/gstones/moke-kit/mq/miface"
	mqmfx "github.com/gstones/moke-kit/mq/pkg/mfx"
	mqmodule "github.com/gstones/moke-kit/mq/pkg/module"
)

const topic = "local://example.events"

func main() {
	fxmain.Core(options()...)
}

func options() []fx.Option {
	return []fx.Option{
		mqmodule.Module,
		mqmfx.LocalModule,
		fx.Invoke(func(lifecycle fx.Lifecycle, params mqmfx.MessageQueueParams, logger *zap.Logger) error {
			queue := params.MessageQueue
			var subscription miface.Subscription
			lifecycle.Append(fx.Hook{
				OnStart: func(ctx context.Context) error {
					var err error
					subscription, err = queue.Subscribe(ctx, topic, func(msg miface.Message, _ error) common.ConsumptionCode {
						logger.Info("received event", zap.String("topic", msg.Topic()), zap.ByteString("data", msg.Data()))
						return common.ConsumeAck
					})
					return err
				},
				OnStop: func(context.Context) error {
					if subscription == nil {
						return nil
					}
					return subscription.Unsubscribe()
				},
			})
			return nil
		}),
	}
}
