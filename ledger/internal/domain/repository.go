package domain

import "context"

type BudgetRepository interface {
	Upsert(ctx context.Context, b Budget) error
	GetByCategory(ctx context.Context, category string) (Budget, bool, error)
	List(ctx context.Context) ([]Budget, error)
}

type ExpenseRepository interface {
	Create(ctx context.Context, tx Transaction) (Transaction, error)
	List(ctx context.Context) ([]Transaction, error)
	SumByCategory(ctx context.Context, category string) (float64, error)
	ListCategories(ctx context.Context, from, to string) ([]string, error)
	SumByCategoryPeriod(ctx context.Context, category, from, to string) (float64, error)
}

type ReportCache interface {
	Get(ctx context.Context, key string) (ReportSummary, bool)
	Set(ctx context.Context, key string, report ReportSummary)
}
