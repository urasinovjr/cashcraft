package service

import (
	"context"
	"errors"
	"ledger/internal/domain"
	"sync"
	"testing"
	"time"
)

type memBudgetRepo struct {
	mu        sync.Mutex
	items     map[string]domain.Budget
	listCalls int
}

func newMemBudgetRepo() *memBudgetRepo {
	return &memBudgetRepo{items: map[string]domain.Budget{}}
}

func (r *memBudgetRepo) Upsert(ctx context.Context, b domain.Budget) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items[b.Category] = b
	return nil
}

func (r *memBudgetRepo) GetByCategory(ctx context.Context, category string) (domain.Budget, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.items[category]
	return b, ok, nil
}

func (r *memBudgetRepo) List(ctx context.Context) ([]domain.Budget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.listCalls++
	result := []domain.Budget{}
	for _, b := range r.items {
		result = append(result, b)
	}
	return result, nil
}

type memExpenseRepo struct {
	mu           sync.Mutex
	items        []domain.Transaction
	delay        time.Duration
	listCatCalls int
}

func (r *memExpenseRepo) Create(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if r.delay > 0 {
		select {
		case <-time.After(r.delay):
		case <-ctx.Done():
			return domain.Transaction{}, ctx.Err()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx.ID = len(r.items) + 1
	r.items = append(r.items, tx)
	return tx, nil
}

func (r *memExpenseRepo) List(ctx context.Context) ([]domain.Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]domain.Transaction, len(r.items))
	copy(result, r.items)
	return result, nil
}

func (r *memExpenseRepo) SumByCategory(ctx context.Context, category string) (float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	spent := 0.0
	for _, t := range r.items {
		if t.Category == category {
			spent = spent + t.Amount
		}
	}
	return spent, nil
}

func (r *memExpenseRepo) ListCategories(ctx context.Context, from, to string) ([]string, error) {
	if r.delay > 0 {
		select {
		case <-time.After(r.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.listCatCalls++
	seen := map[string]bool{}
	categories := []string{}
	for _, t := range r.items {
		if t.Date >= from && t.Date <= to && !seen[t.Category] {
			seen[t.Category] = true
			categories = append(categories, t.Category)
		}
	}
	return categories, nil
}

func (r *memExpenseRepo) SumByCategoryPeriod(ctx context.Context, category, from, to string) (float64, error) {
	if r.delay > 0 {
		select {
		case <-time.After(r.delay):
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	sum := 0.0
	for _, t := range r.items {
		if t.Category == category && t.Date >= from && t.Date <= to {
			sum = sum + t.Amount
		}
	}
	return sum, nil
}

func TestAddTransactionBudget(t *testing.T) {
	ctx := context.Background()
	svc := New(newMemBudgetRepo(), &memExpenseRepo{}, nil)

	err := svc.SetBudget(ctx, domain.Budget{Category: "еда", Limit: 5000})
	if err != nil {
		t.Fatalf("не получилось поставить бюджет: %v", err)
	}

	t.Run("within_limit", func(t *testing.T) {
		tx, err := svc.AddTransaction(ctx, domain.Transaction{Amount: 3000, Category: "еда", Date: "2026-11-01"})
		if err != nil {
			t.Errorf("ошибки быть не должно, получили: %v", err)
		}
		if tx.ID == 0 {
			t.Errorf("у добавленной транзакции должен появиться id")
		}
		list, _ := svc.ListTransactions(ctx)
		if len(list) != 1 {
			t.Errorf("должна быть 1 транзакция, а их %d", len(list))
		}
	})

	t.Run("exceeded", func(t *testing.T) {
		_, err := svc.AddTransaction(ctx, domain.Transaction{Amount: 2500, Category: "еда", Date: "2026-11-02"})
		if err != domain.ErrBudgetExceeded {
			t.Errorf("ожидалась ошибка budget exceeded, получили: %v", err)
		}
		list, _ := svc.ListTransactions(ctx)
		if len(list) != 1 {
			t.Errorf("транзакция не должна была добавиться, а их %d", len(list))
		}
	})
}

func TestGetReportSummary(t *testing.T) {
	ctx := context.Background()
	svc := New(newMemBudgetRepo(), &memExpenseRepo{}, nil)

	svc.SetBudget(ctx, domain.Budget{Category: "еда", Limit: 2000})
	svc.AddTransaction(ctx, domain.Transaction{Amount: 400, Category: "еда", Date: "2026-11-05"})
	svc.AddTransaction(ctx, domain.Transaction{Amount: 250, Category: "транспорт", Date: "2026-11-10"})
	svc.AddTransaction(ctx, domain.Transaction{Amount: 1000, Category: "еда", Date: "2026-10-01"})

	report, err := svc.GetReportSummary(ctx, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("не получилось построить отчет: %v", err)
	}
	if report.Total != 650 {
		t.Errorf("ожидалась сумма 650, получили %.2f", report.Total)
	}
	if report.ByCategory["еда"] != 400 || report.ByCategory["транспорт"] != 250 {
		t.Errorf("неправильные суммы по категориям: %v", report.ByCategory)
	}
	if len(report.BudgetUsage) != 1 || report.BudgetUsage[0].Percent != 20 {
		t.Errorf("ожидалось выполнение бюджета 20%%, получили: %+v", report.BudgetUsage)
	}
}

func TestGetReportSummaryTimeout(t *testing.T) {
	repo := &memExpenseRepo{
		delay: 300 * time.Millisecond,
		items: []domain.Transaction{
			{ID: 1, Amount: 400, Category: "еда", Date: "2026-11-05"},
			{ID: 2, Amount: 250, Category: "транспорт", Date: "2026-11-10"},
		},
	}
	svc := New(newMemBudgetRepo(), repo, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := svc.GetReportSummary(ctx, "2026-11-01", "2026-11-30")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ожидалась ошибка context.DeadlineExceeded, получили: %v", err)
	}
}

func TestBulkImport(t *testing.T) {
	ctx := context.Background()
	svc := New(newMemBudgetRepo(), &memExpenseRepo{}, nil)

	err := svc.SetBudget(ctx, domain.Budget{Category: "еда", Limit: 1000})
	if err != nil {
		t.Fatalf("не получилось поставить бюджет: %v", err)
	}

	batch := []domain.Transaction{
		{Amount: 400, Category: "еда", Description: "обед", Date: "2026-11-01"},
		{Amount: 0, Category: "еда", Description: "ноль", Date: "2026-11-01"},
		{Amount: 500, Category: "транспорт", Description: "такси", Date: "2026-11-02"},
		{Amount: 700, Category: "еда", Description: "ужин сверх лимита", Date: "2026-11-03"},
		{Amount: 200, Category: "", Description: "без категории", Date: "2026-11-04"},
	}

	res, err := svc.BulkImport(ctx, batch, 4)
	if err != nil {
		t.Fatalf("ошибки быть не должно, получили: %v", err)
	}
	if res.Accepted != 2 || res.Rejected != 3 {
		t.Errorf("ожидали accepted=2 rejected=3, получили accepted=%d rejected=%d, errors=%+v", res.Accepted, res.Rejected, res.Errors)
	}
	if len(res.Errors) != 3 {
		t.Errorf("ожидалось 3 ошибки, получили %d: %+v", len(res.Errors), res.Errors)
	}

	list, _ := svc.ListTransactions(ctx)
	if len(list) != 2 {
		t.Errorf("в базе должно сохраниться 2 транзакции, а их %d", len(list))
	}
}

func TestBulkImportTimeout(t *testing.T) {
	repo := &memExpenseRepo{delay: 50 * time.Millisecond}
	svc := New(newMemBudgetRepo(), repo, nil)

	batch := []domain.Transaction{
		{Amount: 100, Category: "еда", Date: "2026-11-01"},
		{Amount: 200, Category: "еда", Date: "2026-11-02"},
		{Amount: 300, Category: "еда", Date: "2026-11-03"},
		{Amount: 400, Category: "еда", Date: "2026-11-04"},
		{Amount: 500, Category: "еда", Date: "2026-11-05"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Millisecond)
	defer cancel()

	res, err := svc.BulkImport(ctx, batch, 2)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ожидалась ошибка context.DeadlineExceeded, получили: %v", err)
	}
	if res.Accepted+res.Rejected >= len(batch) {
		t.Errorf("ожидался частичный результат, а обработались все: %+v", res)
	}
}

type memCache struct {
	mu      sync.Mutex
	reports map[string]domain.ReportSummary
	budgets map[string][]domain.Budget
	hits    int
	misses  int
	deletes int
}

func newMemCache() *memCache {
	return &memCache{
		reports: map[string]domain.ReportSummary{},
		budgets: map[string][]domain.Budget{},
	}
}

func (c *memCache) GetReport(ctx context.Context, key string) (domain.ReportSummary, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	report, ok := c.reports[key]
	if !ok {
		c.misses++
		return domain.ReportSummary{}, false
	}
	c.hits++
	return report, true
}

func (c *memCache) SetReport(ctx context.Context, key string, report domain.ReportSummary) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reports[key] = report
}

func (c *memCache) GetBudgets(ctx context.Context, key string) ([]domain.Budget, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	list, ok := c.budgets[key]
	if !ok {
		c.misses++
		return nil, false
	}
	c.hits++
	result := make([]domain.Budget, len(list))
	copy(result, list)
	return result, true
}

func (c *memCache) SetBudgets(ctx context.Context, key string, budgets []domain.Budget) {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := make([]domain.Budget, len(budgets))
	copy(result, budgets)
	c.budgets[key] = result
}

func (c *memCache) Delete(ctx context.Context, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.budgets, key)
	delete(c.reports, key)
	c.deletes++
}

func TestListBudgetsCache(t *testing.T) {
	ctx := context.Background()
	budgetRepo := newMemBudgetRepo()
	cache := newMemCache()
	svc := New(budgetRepo, &memExpenseRepo{}, cache)

	err := svc.SetBudget(ctx, domain.Budget{Category: "еда", Limit: 5000})
	if err != nil {
		t.Fatalf("не получилось поставить бюджет: %v", err)
	}

	first, err := svc.ListBudgets(ctx)
	if err != nil {
		t.Fatalf("не получилось получить бюджеты: %v", err)
	}
	if len(first) != 1 {
		t.Fatalf("ожидался 1 бюджет, получили %d", len(first))
	}
	if cache.misses != 1 || cache.hits != 0 || budgetRepo.listCalls != 1 {
		t.Errorf("первый вызов должен быть cache miss: misses=%d hits=%d db=%d", cache.misses, cache.hits, budgetRepo.listCalls)
	}

	second, err := svc.ListBudgets(ctx)
	if err != nil {
		t.Fatalf("не получилось получить бюджеты из кеша: %v", err)
	}
	if len(second) != 1 {
		t.Fatalf("ожидался 1 бюджет из кеша, получили %d", len(second))
	}
	if cache.hits != 1 || budgetRepo.listCalls != 1 {
		t.Errorf("второй вызов должен быть cache hit без обращения к базе: hits=%d db=%d", cache.hits, budgetRepo.listCalls)
	}

	err = svc.SetBudget(ctx, domain.Budget{Category: "транспорт", Limit: 2000})
	if err != nil {
		t.Fatalf("не получилось добавить второй бюджет: %v", err)
	}

	third, err := svc.ListBudgets(ctx)
	if err != nil {
		t.Fatalf("не получилось получить обновленные бюджеты: %v", err)
	}
	if len(third) != 2 {
		t.Fatalf("после сброса кеша ожидалось 2 бюджета, получили %d", len(third))
	}
	if budgetRepo.listCalls != 2 || cache.misses != 2 {
		t.Errorf("после SetBudget кеш должен был сброситься: misses=%d db=%d", cache.misses, budgetRepo.listCalls)
	}
}

func TestGetReportSummaryCache(t *testing.T) {
	ctx := context.Background()
	budgetRepo := newMemBudgetRepo()
	expenseRepo := &memExpenseRepo{}
	cache := newMemCache()
	svc := New(budgetRepo, expenseRepo, cache)

	svc.SetBudget(ctx, domain.Budget{Category: "еда", Limit: 1000})
	svc.AddTransaction(ctx, domain.Transaction{Amount: 400, Category: "еда", Date: "2026-11-05"})

	first, err := svc.GetReportSummary(ctx, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("не получилось собрать отчет: %v", err)
	}
	if first.Total != 400 {
		t.Errorf("ожидалась сумма 400, получили %.2f", first.Total)
	}
	if cache.misses != 1 || cache.hits != 0 || expenseRepo.listCatCalls != 1 {
		t.Errorf("первый отчет должен быть cache miss: misses=%d hits=%d db=%d", cache.misses, cache.hits, expenseRepo.listCatCalls)
	}

	second, err := svc.GetReportSummary(ctx, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("не получилось получить отчет из кеша: %v", err)
	}
	if second.Total != 400 {
		t.Errorf("ожидалась сумма 400 из кеша, получили %.2f", second.Total)
	}
	if cache.hits != 1 || expenseRepo.listCatCalls != 1 {
		t.Errorf("второй отчет должен быть cache hit без обращения к базе: hits=%d db=%d", cache.hits, expenseRepo.listCatCalls)
	}
}
