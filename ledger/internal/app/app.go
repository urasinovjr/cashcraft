package app

import (
	"context"
	"database/sql"
	"fmt"
	"ledger/internal/domain"
	"ledger/internal/repository/pg"
	redisrepo "ledger/internal/repository/redis"
	"ledger/internal/service"
	"log"
	"os"
	"strconv"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func databaseURL() string {
	url := os.Getenv("DATABASE_URL")
	if url != "" {
		return url
	}

	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "postgres")
	pass := getEnv("DB_PASS", "postgres")
	name := getEnv("DB_NAME", "cashapp")
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, name)
}

func New(ctx context.Context) (service.Service, func(), error) {
	db, err := sql.Open("pgx", databaseURL())
	if err != nil {
		return nil, nil, fmt.Errorf("не удалось открыть подключение к базе: %w", err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	err = db.PingContext(ctx)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("база данных не отвечает: %w", err)
	}
	log.Println("Подключились к PostgreSQL")

	var rdb *redis.Client
	var reportCache domain.ReportCache

	dbNumber, err := strconv.Atoi(getEnv("REDIS_DB", "0"))
	if err != nil {
		log.Println("REDIS_DB не число, работаем без кеша:", err)
	} else {
		client := redis.NewClient(&redis.Options{
			Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
			Password: os.Getenv("REDIS_PASSWORD"),
			DB:       dbNumber,
		})
		err = client.Ping(ctx).Err()
		if err != nil {
			log.Println("Redis не отвечает, работаем без кеша:", err)
			client.Close()
		} else {
			log.Println("Подключились к Redis")
			rdb = client
			reportCache = redisrepo.NewReportCache(rdb, 30*time.Second)
		}
	}

	budgetRepo := pg.NewBudgetRepo(db)
	expenseRepo := pg.NewExpenseRepo(db)
	svc := service.New(budgetRepo, expenseRepo, reportCache)

	closeFn := func() {
		db.Close()
		if rdb != nil {
			rdb.Close()
		}
	}
	return svc, closeFn, nil
}
