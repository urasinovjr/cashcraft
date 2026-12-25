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

type Cache interface {
	GetReport(ctx context.Context, key string) (ReportSummary, bool)
	SetReport(ctx context.Context, key string, report ReportSummary)
	GetBudgets(ctx context.Context, key string) ([]Budget, bool)
	SetBudgets(ctx context.Context, key string, budgets []Budget)
	Delete(ctx context.Context, key string)
}
