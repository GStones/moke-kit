package cache

import (
	"context"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/gstones/moke-kit/orm/nosql/key"
)

func TestRedisCacheUnavailableClientNoPanic(t *testing.T) {
	k, err := key.NewKeyFromParts("a", "b")
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name  string
		cache *RedisCache
	}{
		{name: "nil receiver"},
		{name: "nil client", cache: CreateRedisCache(zap.NewNop(), nil)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var dst map[string]string
			if tt.cache.GetCache(context.Background(), k, &dst) {
				t.Fatal("expected cache miss")
			}
			tt.cache.SetCache(context.Background(), k, map[string]string{"x": "y"}, time.Minute)
			tt.cache.DeleteCache(context.Background(), k)
		})
	}
}
