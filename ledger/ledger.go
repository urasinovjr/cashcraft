package ledger

import (
	"context"
	"ledger/internal/app"
	"ledger/internal/domain"
	"ledger/internal/service"
)

type Transaction = domain.Transaction
type Budget = domain.Budget
type ReportSummary = domain.ReportSummary
type BulkError = domain.BulkError
type BulkResult = domain.BulkResult
type Validatable = domain.Validatable
type Service = service.Service

var ErrBudgetExceeded = domain.ErrBudgetExceeded

func CheckValid(v Validatable) error {
	return domain.CheckValid(v)
}

func New(ctx context.Context) (Service, func(), error) {
	return app.New(ctx)
}
