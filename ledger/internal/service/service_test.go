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
	mu    sync.Mutex
	items map[string]domain.Budget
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
	result := []domain.Budget{}
	for _, b := range r.items {
		result = append(result, b)
	}
	return result, nil
}

type memExpenseRepo struct {
	mu    sync.Mutex
	items []domain.Transaction
	delay time.Duration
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
