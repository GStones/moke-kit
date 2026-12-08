package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/gstones/moke-kit/orm/nosql/key"
)

var (
	// ExpireRangeMin is the minimum expire time
	ExpireRangeMin = 40 * time.Minute
	// ExpireRangeMax is the maximum expire time
	ExpireRangeMax = 60 * time.Minute
)

// RedisCache is a redis cache
type RedisCache struct {
	logger *zap.Logger
	*redis.Client
}

// CreateRedisCache creates a redis cache
func CreateRedisCache(logger *zap.Logger, client *redis.Client) *RedisCache {
	return &RedisCache{logger, client}
}

func (c *RedisCache) hasClient() bool {
	return c != nil && c.Client != nil
}

// GetCache gets cache
func (c *RedisCache) GetCache(ctx context.Context, key key.Key, doc any) bool {
	if !c.hasClient() {
		return false
	}
	data, err := c.Get(ctx, key.String()).Bytes()
	if err != nil {
		return false
	}
	if err := json.Unmarshal(data, doc); err != nil {
		return false
	}
	return true
}

// SetCache sets cache
func (c *RedisCache) SetCache(ctx context.Context, key key.Key, doc any, expire time.Duration) {
	if !c.hasClient() {
		return
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return
	}
	if err := c.Set(ctx, key.String(), data, expire).Err(); err != nil {
		return
	}
}

// DeleteCache deletes cache
func (c *RedisCache) DeleteCache(ctx context.Context, key key.Key) {
	if !c.hasClient() {
		return
	}
	if err := c.Del(ctx, key.String()).Err(); err != nil {
		return
	}
}
