package fxmain

import (
	"context"
	"testing"
	"time"

	"go.uber.org/fx"
)

func TestAppRunAllowsShutdownHooksToDrain(t *testing.T) {
	const hookDuration = 150 * time.Millisecond

	err := appRun(fx.Options(), fx.Invoke(func(lc fx.Lifecycle, shutdowner fx.Shutdowner) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error {
				return shutdowner.Shutdown()
			},
			OnStop: func(ctx context.Context) error {
				timer := time.NewTimer(hookDuration)
				defer timer.Stop()

				select {
				case <-timer.C:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		})
	}))
	if err != nil {
		t.Fatalf("appRun() error = %v", err)
	}
}
