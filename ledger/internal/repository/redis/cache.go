package redis

import (
	"context"
	"encoding/json"
	"ledger/internal/domain"
	"log"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type ReportCache struct {
	client *goredis.Client
	ttl    time.Duration
}

func NewReportCache(client *goredis.Client, ttl time.Duration) *ReportCache {
	return &ReportCache{client: client, ttl: ttl}
}

func (c *ReportCache) Get(ctx context.Context, key string) (domain.ReportSummary, bool) {
	if c == nil || c.client == nil {
		return domain.ReportSummary{}, false
	}

	cached, err := c.client.Get(ctx, key).Result()
	if err != nil {
		log.Println("cache miss:", key)
		return domain.ReportSummary{}, false
	}

	var report domain.ReportSummary
	err = json.Unmarshal([]byte(cached), &report)
	if err != nil {
		log.Println("cache miss:", key)
		return domain.ReportSummary{}, false
	}

	log.Println("cache hit:", key)
	return report, true
}

func (c *ReportCache) Set(ctx context.Context, key string, report domain.ReportSummary) {
	if c == nil || c.client == nil {
		return
	}
	data, err := json.Marshal(report)
	if err != nil {
		return
	}
	c.client.Set(ctx, key, data, c.ttl)
}
