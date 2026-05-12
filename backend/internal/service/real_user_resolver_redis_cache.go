package service

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

type RealUserResolverRedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRealUserResolverRedisCache(client *redis.Client) *RealUserResolverRedisCache {
	return &RealUserResolverRedisCache{
		client: client,
		ttl:    realUserCacheTTL,
	}
}

func (c *RealUserResolverRedisCache) Get(ctx context.Context, key string) (string, error) {
	return c.client.Get(ctx, key).Result()
}

func (c *RealUserResolverRedisCache) Set(ctx context.Context, key, value string) error {
	return c.client.Set(ctx, key, value, c.ttl).Err()
}
