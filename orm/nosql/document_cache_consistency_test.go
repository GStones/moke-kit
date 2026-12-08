package nosql

import (
	"context"
	"testing"
	"time"

	"github.com/gstones/moke-kit/orm/nosql/key"
	"github.com/gstones/moke-kit/orm/nosql/mock"
	"github.com/gstones/moke-kit/orm/nosql/noptions"
	"go.uber.org/zap"
)

type casRetryPayload struct {
	Value int
}

type staleDocumentCache struct{}

func (staleDocumentCache) GetCache(_ context.Context, _ key.Key, value any) bool {
	cache, ok := value.(*VersionCache)
	if !ok {
		return false
	}
	version, ok := cache.Version.(*noptions.Version)
	if !ok {
		return false
	}
	payload, ok := cache.Data.(*casRetryPayload)
	if !ok {
		return false
	}
	*version = 1
	*payload = casRetryPayload{Value: 1}
	return true
}

func (staleDocumentCache) SetCache(context.Context, key.Key, any, time.Duration) {}
func (staleDocumentCache) DeleteCache(context.Context, key.Key)                  {}

func TestUpdateReloadsStoreAfterVersionConflict(t *testing.T) {
	ctx := context.Background()
	provider := mock.NewMockDriverProvider(zap.NewNop())
	store, err := provider.OpenDbDriver("cas-retry")
	if err != nil {
		t.Fatal(err)
	}
	documentKey, err := key.NewKeyFromParts("cas", "retry")
	if err != nil {
		t.Fatal(err)
	}

	version, err := store.Set(ctx, documentKey, noptions.WithSource(&casRetryPayload{Value: 1}))
	if err != nil {
		t.Fatal(err)
	}

	payload := &casRetryPayload{}
	var document DocumentBase
	document.InitWithCache(ctx, payload, func() {
		*payload = casRetryPayload{}
	}, store, documentKey, staleDocumentCache{})
	if err := document.Load(); err != nil {
		t.Fatal(err)
	}

	_, err = store.Set(
		ctx,
		documentKey,
		noptions.WithSource(&casRetryPayload{Value: 2}),
		noptions.WithVersion(version),
	)
	if err != nil {
		t.Fatal(err)
	}

	updateCalls := 0
	if err := document.Update(func() bool {
		updateCalls++
		payload.Value++
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if updateCalls != 2 {
		t.Fatalf("update calls = %d, want 2", updateCalls)
	}

	stored := &casRetryPayload{}
	finalVersion, err := store.Get(ctx, documentKey, noptions.WithDestination(stored))
	if err != nil {
		t.Fatal(err)
	}
	if stored.Value != 3 || finalVersion != version+2 {
		t.Fatalf("stored document = %+v at version %d, want value 3 at version %d", stored, finalVersion, version+2)
	}
}
