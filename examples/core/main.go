package main

import (
	"context"

	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/gstones/moke-kit/fxmain"
)

func main() {
	fxmain.Core(
		fx.Invoke(func(lifecycle fx.Lifecycle, logger *zap.Logger) {
			lifecycle.Append(fx.Hook{
				OnStart: func(context.Context) error {
					logger.Info("worker started")
					return nil
				},
				OnStop: func(context.Context) error {
					logger.Info("worker stopped")
					return nil
				},
			})
		}),
	)
}
