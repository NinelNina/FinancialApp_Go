package rediscache

import (
	"context"
	"encoding/json"
	"errors"
	"ledger/domain"
	"time"

	"github.com/redis/go-redis/v9"
)

type ReportCache struct {
	client *redis.Client
}

var _ domain.ReportCache = (*ReportCache)(nil)

func NewReportCache(client *redis.Client) *ReportCache {
	return &ReportCache{client: client}
}

func (c *ReportCache) Get(ctx context.Context, key string) (domain.ReportSummary, bool, error) {
	value, err := c.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return domain.ReportSummary{}, false, nil
	}
	if err != nil {
		return domain.ReportSummary{}, false, err
	}

	var summary domain.ReportSummary
	if err := json.Unmarshal(value, &summary); err != nil {
		return domain.ReportSummary{}, false, nil
	}
	return summary, true, nil
}

func (c *ReportCache) Set(ctx context.Context, key string, summary domain.ReportSummary, ttl time.Duration) error {
	data, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, key, data, ttl).Err()
}

func (c *ReportCache) Revision(ctx context.Context, user string) (string, error) {
	revision, err := c.client.Get(ctx, "report:revision:"+user).Result()
	if errors.Is(err, redis.Nil) {
		return "0", nil
	}
	return revision, err
}

func (c *ReportCache) Invalidate(ctx context.Context, user string) error {
	return c.client.Incr(ctx, "report:revision:"+user).Err()
}
