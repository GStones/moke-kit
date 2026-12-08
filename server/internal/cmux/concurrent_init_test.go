package cmux

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"go.uber.org/zap"
)

func TestConnectionMuxConcurrentListenerRegistration(t *testing.T) {
	mux, err := NewConnectionMux(zap.NewNop(), 0)
	if err != nil {
		t.Fatal(err)
	}

	const workers = 24
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(index int) {
			defer wg.Done()
			var err error
			var listener net.Listener
			switch index % 3 {
			case 0:
				listener, err = mux.GrpcListener()
			case 1:
				listener, err = mux.WSListener()
			case 2:
				listener, err = mux.HTTPListener()
			}
			if err == nil && listener == nil {
				err = errors.New("listener is nil")
			}
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := mux.StopServing(context.Background()); err != nil {
		t.Fatal(err)
	}
}
