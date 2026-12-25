package redis

import (
	"context"
	"encoding/json"
	"ledger/internal/domain"
	"log"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type Cache struct {
	client     *goredis.Client
	reportTTL  time.Duration
	budgetsTTL time.Duration
}

func NewCache(client *goredis.Client, reportTTL, budgetsTTL time.Duration) *Cache {
	return &Cache{
		client:     client,
		reportTTL:  reportTTL,
		budgetsTTL: budgetsTTL,
	}
}

func (c *Cache) GetReport(ctx context.Context, key string) (domain.ReportSummary, bool) {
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

func (c *Cache) SetReport(ctx context.Context, key string, report domain.ReportSummary) {
	if c == nil || c.client == nil {
		return
	}
	data, err := json.Marshal(report)
	if err != nil {
		return
	}
	err = c.client.Set(ctx, key, data, c.reportTTL).Err()
	if err != nil {
		log.Println("не удалось сохранить отчет в кеш:", err)
	}
}

func (c *Cache) GetBudgets(ctx context.Context, key string) ([]domain.Budget, bool) {
	if c == nil || c.client == nil {
		return nil, false
	}

	cached, err := c.client.Get(ctx, key).Result()
	if err != nil {
		log.Println("cache miss:", key)
		return nil, false
	}

	var budgets []domain.Budget
	err = json.Unmarshal([]byte(cached), &budgets)
	if err != nil {
		log.Println("cache miss:", key)
		return nil, false
	}

	log.Println("cache hit:", key)
	return budgets, true
}

func (c *Cache) SetBudgets(ctx context.Context, key string, budgets []domain.Budget) {
	if c == nil || c.client == nil {
		return
	}
	data, err := json.Marshal(budgets)
	if err != nil {
		return
	}
	err = c.client.Set(ctx, key, data, c.budgetsTTL).Err()
	if err != nil {
		log.Println("не удалось сохранить бюджеты в кеш:", err)
	}
}

func (c *Cache) Delete(ctx context.Context, key string) {
	if c == nil || c.client == nil {
		return
	}
	err := c.client.Del(ctx, key).Err()
	if err != nil {
		log.Println("не удалось удалить ключ из кеша:", key, err)
		return
	}
	log.Println("cache del:", key)
}
