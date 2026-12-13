package pg

import (
	"context"
	"database/sql"
	"ledger/internal/domain"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func setupTestDB(t *testing.T) *sql.DB {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL не задана, тест с базой пропущен")
	}

	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatalf("не получилось открыть базу: %v", err)
	}
	err = db.PingContext(context.Background())
	if err != nil {
		db.Close()
		t.Fatalf("тестовая база не отвечает: %v", err)
	}

	db.ExecContext(context.Background(), "DELETE FROM expenses")
	db.ExecContext(context.Background(), "DELETE FROM budgets")
	t.Cleanup(func() {
		db.ExecContext(context.Background(), "DELETE FROM expenses")
		db.ExecContext(context.Background(), "DELETE FROM budgets")
		db.Close()
	})
	return db
}

func TestBudgetRepo(t *testing.T) {
	db := setupTestDB(t)
	repo := NewBudgetRepo(db)
	ctx := context.Background()

	err := repo.Upsert(ctx, domain.Budget{Category: "еда", Limit: 5000})
	if err != nil {
		t.Fatalf("не получилось сохранить бюджет: %v", err)
	}

	b, found, err := repo.GetByCategory(ctx, "еда")
	if err != nil || !found || b.Limit != 5000 {
		t.Errorf("ожидали бюджет еда=5000, получили: %+v, found=%v, err=%v", b, found, err)
	}

	err = repo.Upsert(ctx, domain.Budget{Category: "еда", Limit: 6000})
	if err != nil {
		t.Fatalf("не получилось обновить бюджет: %v", err)
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 1 || list[0].Limit != 6000 {
		t.Errorf("ожидали один обновленный бюджет 6000, получили: %+v, err=%v", list, err)
	}
}

func TestExpenseRepo(t *testing.T) {
	db := setupTestDB(t)
	repo := NewExpenseRepo(db)
	ctx := context.Background()

	tx1, err := repo.Create(ctx, domain.Transaction{Amount: 400, Category: "еда", Description: "обед", Date: "2026-11-05"})
	if err != nil || tx1.ID == 0 {
		t.Fatalf("не получилось добавить транзакцию: %+v, err=%v", tx1, err)
	}
	_, err = repo.Create(ctx, domain.Transaction{Amount: 300, Category: "еда", Description: "кофе", Date: "2026-11-06"})
	if err != nil {
		t.Fatalf("не получилось добавить вторую транзакцию: %v", err)
	}
	_, err = repo.Create(ctx, domain.Transaction{Amount: 250, Category: "транспорт", Description: "такси", Date: "2026-11-10"})
	if err != nil {
		t.Fatalf("не получилось добавить третью транзакцию: %v", err)
	}

	spent, err := repo.SumByCategory(ctx, "еда")
	if err != nil || spent != 700 {
		t.Errorf("ожидалась сумма 700, получили %.2f, err=%v", spent, err)
	}

	cats, err := repo.ListCategories(ctx, "2026-11-01", "2026-11-30")
	if err != nil || len(cats) != 2 {
		t.Errorf("ожидались 2 категории за период, получили: %v, err=%v", cats, err)
	}

	foodSum, err := repo.SumByCategoryPeriod(ctx, "еда", "2026-11-01", "2026-11-30")
	if err != nil || foodSum != 700 {
		t.Errorf("ожидалась сумма по еде 700, получили %.2f, err=%v", foodSum, err)
	}
}
