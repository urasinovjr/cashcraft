package pg

import (
	"context"
	"database/sql"
	"ledger/internal/domain"
)

type BudgetRepo struct {
	db *sql.DB
}

func NewBudgetRepo(db *sql.DB) *BudgetRepo {
	return &BudgetRepo{db: db}
}

func (r *BudgetRepo) Upsert(ctx context.Context, b domain.Budget) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO budgets(category, limit_amount) VALUES($1, $2) ON CONFLICT(category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount",
		b.Category, b.Limit,
	)
	return err
}

func (r *BudgetRepo) GetByCategory(ctx context.Context, category string) (domain.Budget, bool, error) {
	var b domain.Budget
	err := r.db.QueryRowContext(ctx,
		"SELECT category, limit_amount FROM budgets WHERE category = $1",
		category,
	).Scan(&b.Category, &b.Limit)
	if err == sql.ErrNoRows {
		return domain.Budget{}, false, nil
	}
	if err != nil {
		return domain.Budget{}, false, err
	}
	return b, true, nil
}

func (r *BudgetRepo) List(ctx context.Context) ([]domain.Budget, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT category, limit_amount FROM budgets ORDER BY category")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []domain.Budget{}
	for rows.Next() {
		var b domain.Budget
		err = rows.Scan(&b.Category, &b.Limit)
		if err != nil {
			return nil, err
		}
		result = append(result, b)
	}

	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return result, nil
}
