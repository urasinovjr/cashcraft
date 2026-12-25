package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"ledger/internal/domain"
	"log"
	"math"
	"sort"
	"sync"
	"time"
)

type Service interface {
	SetBudget(ctx context.Context, b domain.Budget) error
	ListBudgets(ctx context.Context) ([]domain.Budget, error)
	LoadBudgets(ctx context.Context, r io.Reader) error
	AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	ListTransactions(ctx context.Context) ([]domain.Transaction, error)
	GetReportSummary(ctx context.Context, from, to string) (domain.ReportSummary, error)
	BulkImport(ctx context.Context, txs []domain.Transaction, workers int) (domain.BulkResult, error)
}

const budgetsCacheKey = "budgets:all"

type LedgerService struct {
	budgets  domain.BudgetRepository
	expenses domain.ExpenseRepository
	cache    domain.Cache
	txMu     sync.Mutex
}

func New(budgets domain.BudgetRepository, expenses domain.ExpenseRepository, cache domain.Cache) *LedgerService {
	return &LedgerService{
		budgets:  budgets,
		expenses: expenses,
		cache:    cache,
	}
}

func (s *LedgerService) SetBudget(ctx context.Context, b domain.Budget) error {
	err := b.Validate()
	if err != nil {
		return err
	}
	err = s.budgets.Upsert(ctx, b)
	if err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.Delete(ctx, budgetsCacheKey)
	}
	return nil
}

func (s *LedgerService) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	if s.cache != nil {
		budgets, ok := s.cache.GetBudgets(ctx, budgetsCacheKey)
		if ok {
			return budgets, nil
		}
	}

	budgets, err := s.budgets.List(ctx)
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		s.cache.SetBudgets(ctx, budgetsCacheKey, budgets)
	}
	return budgets, nil
}

func (s *LedgerService) LoadBudgets(ctx context.Context, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("не удалось прочитать бюджеты: %w", err)
	}

	var list []domain.Budget
	err = json.Unmarshal(data, &list)
	if err != nil {
		return fmt.Errorf("не удалось разобрать JSON с бюджетами: %w", err)
	}

	for _, b := range list {
		err = s.SetBudget(ctx, b)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *LedgerService) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	err := tx.Validate()
	if err != nil {
		return domain.Transaction{}, err
	}

	s.txMu.Lock()
	defer s.txMu.Unlock()

	if ctx.Err() != nil {
		return domain.Transaction{}, ctx.Err()
	}

	budget, found, err := s.budgets.GetByCategory(ctx, tx.Category)
	if err != nil {
		return domain.Transaction{}, err
	}

	if found && budget.Limit > 0 {
		spent, err := s.expenses.SumByCategory(ctx, tx.Category)
		if err != nil {
			return domain.Transaction{}, err
		}
		if spent+tx.Amount > budget.Limit {
			return domain.Transaction{}, domain.ErrBudgetExceeded
		}
	}

	return s.expenses.Create(ctx, tx)
}

func (s *LedgerService) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.expenses.List(ctx)
}

type categoryResult struct {
	category string
	sum      float64
	err      error
}

func (s *LedgerService) GetReportSummary(ctx context.Context, from, to string) (domain.ReportSummary, error) {
	if ctx.Err() != nil {
		return domain.ReportSummary{}, ctx.Err()
	}

	key := "report:summary:" + from + ":" + to
	if s.cache != nil {
		report, ok := s.cache.GetReport(ctx, key)
		if ok {
			return report, nil
		}
	}

	done := make(chan struct{})
	var hbWg sync.WaitGroup
	hbWg.Add(1)
	go func() {
		defer hbWg.Done()
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				log.Println("идет расчет отчета...")
			case <-ctx.Done():
				log.Println("расчет отчета прерван по контексту, тикер остановлен")
				return
			case <-done:
				if ctx.Err() != nil {
					log.Println("расчет отчета прерван по контексту, тикер остановлен")
				} else {
					log.Println("расчет отчета завершен, тикер остановлен")
				}
				return
			}
		}
	}()
	defer func() {
		close(done)
		hbWg.Wait()
	}()

	categories, err := s.expenses.ListCategories(ctx, from, to)
	if err != nil {
		return domain.ReportSummary{}, err
	}

	results := make([]categoryResult, len(categories))
	var wg sync.WaitGroup

	for i, cat := range categories {
		wg.Add(1)
		go func(idx int, category string) {
			defer wg.Done()
			select {
			case <-ctx.Done():
				results[idx] = categoryResult{category: category, err: ctx.Err()}
				return
			default:
			}

			sum, err := s.expenses.SumByCategoryPeriod(ctx, category, from, to)
			results[idx] = categoryResult{
				category: category,
				sum:      sum,
				err:      err,
			}
		}(i, cat)
	}

	wg.Wait()

	if ctx.Err() != nil {
		return domain.ReportSummary{}, ctx.Err()
	}

	byCategory := map[string]float64{}
	total := 0.0
	for _, r := range results {
		if r.err != nil {
			return domain.ReportSummary{}, r.err
		}
		byCategory[r.category] = r.sum
		total = total + r.sum
	}

	budgets, err := s.budgets.List(ctx)
	if err != nil {
		return domain.ReportSummary{}, err
	}

	usage := make([]domain.BudgetUsage, 0, len(budgets))
	for _, b := range budgets {
		spent := byCategory[b.Category]
		percent := 0.0
		if b.Limit > 0 {
			percent = math.Round((spent/b.Limit)*10000) / 100
		}
		usage = append(usage, domain.BudgetUsage{
			Category: b.Category,
			Spent:    spent,
			Limit:    b.Limit,
			Percent:  percent,
		})
	}
	sort.Slice(usage, func(i, j int) bool {
		return usage[i].Category < usage[j].Category
	})

	report := domain.ReportSummary{
		From:        from,
		To:          to,
		ByCategory:  byCategory,
		Total:       total,
		BudgetUsage: usage,
	}

	if s.cache != nil {
		s.cache.SetReport(ctx, key, report)
	}
	return report, nil
}
