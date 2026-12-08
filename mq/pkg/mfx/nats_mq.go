package mfx

import (
	"context"
	"errors"

	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/gstones/moke-kit/mq/internal/nats"
	"github.com/gstones/moke-kit/mq/miface"
	"github.com/gstones/moke-kit/utility"
)

type NatsResult struct {
	fx.Out
	NatsMQ miface.MessageQueue `name:"NatsMQ"`
}

func (k *NatsResult) init(logger *zap.Logger, s SettingsParams) error {
	mq, err := nats.NewMessageQueue(logger, s.NatsUrl)
	if err != nil {
		logger.Error("Nats message queue connect failure:",
			zap.Error(err),
			zap.String("address", utility.RedactURL(s.NatsUrl)))
		return err
	}
	k.NatsMQ = mq
	return nil
}

// CreateNatsModule creates a new nats message queue module.
func CreateNatsModule(l *zap.Logger, s SettingsParams) (NatsResult, error) {
	out := NatsResult{}
	err := out.init(l, s)
	return out, err
}

// NatsModule is the module for nats message queue
var NatsModule = fx.Provide(
	func(lc fx.Lifecycle, l *zap.Logger, s SettingsParams) (NatsResult, error) {
		out, err := CreateNatsModule(l, s)
		if err != nil {
			return out, err
		}
		closer, ok := out.NatsMQ.(interface {
			CloseContext(context.Context) error
		})
		if !ok {
			return out, errors.New("NATS message queue does not support closing")
		}
		registerNatsQueueShutdown(lc, closer)
		return out, nil
	},
)

func registerNatsQueueShutdown(
	lc fx.Lifecycle,
	queue interface {
		CloseContext(context.Context) error
	},
) {
	lc.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			return queue.CloseContext(ctx)
		},
	})
}
