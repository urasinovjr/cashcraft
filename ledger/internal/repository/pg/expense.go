package pg

import (
	"context"
	"database/sql"
	"ledger/internal/domain"
)

type ExpenseRepo struct {
	db *sql.DB
}

func NewExpenseRepo(db *sql.DB) *ExpenseRepo {
	return &ExpenseRepo{db: db}
}

func (r *ExpenseRepo) Create(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	err := r.db.QueryRowContext(ctx,
		"INSERT INTO expenses(amount, category, description, date) VALUES($1, $2, $3, $4) RETURNING id",
		tx.Amount, tx.Category, tx.Description, tx.Date,
	).Scan(&tx.ID)
	if err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

func (r *ExpenseRepo) List(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, amount, category, COALESCE(description, ''), date::text FROM expenses ORDER BY date DESC, id DESC",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []domain.Transaction{}
	for rows.Next() {
		var t domain.Transaction
		err = rows.Scan(&t.ID, &t.Amount, &t.Category, &t.Description, &t.Date)
		if err != nil {
			return nil, err
		}
		result = append(result, t)
	}

	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *ExpenseRepo) SumByCategory(ctx context.Context, category string) (float64, error) {
	var spent float64
	err := r.db.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1",
		category,
	).Scan(&spent)
	if err != nil {
		return 0, err
	}
	return spent, nil
}

func (r *ExpenseRepo) ListCategories(ctx context.Context, from, to string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT DISTINCT category FROM expenses WHERE date BETWEEN $1 AND $2 ORDER BY category",
		from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := []string{}
	for rows.Next() {
		var cat string
		err = rows.Scan(&cat)
		if err != nil {
			return nil, err
		}
		categories = append(categories, cat)
	}

	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return categories, nil
}

func (r *ExpenseRepo) SumByCategoryPeriod(ctx context.Context, category, from, to string) (float64, error) {
	var sum float64
	err := r.db.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1 AND date BETWEEN $2 AND $3",
		category, from, to,
	).Scan(&sum)
	if err != nil {
		return 0, err
	}
	return sum, nil
}
