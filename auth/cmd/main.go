package main

import (
	authv1 "auth/auth/v1"
	"auth/internal/grpcserver"
	"auth/internal/repository/pg"
	"auth/internal/service"
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
)

func getEnv(key, defaultValue string) string {
	val := os.Getenv(key)
	if val == "" {
		return defaultValue
	}
	return val
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Println("Ошибка! Не задана переменная окружения JWT_SECRET")
		os.Exit(1)
	}

	ttl, err := time.ParseDuration(getEnv("JWT_TTL", "24h"))
	if err != nil || ttl <= 0 {
		ttl = 24 * time.Hour
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Println("Ошибка! Не удалось открыть базу:", err)
		os.Exit(1)
	}
	defer db.Close()

	err = db.PingContext(ctx)
	if err != nil {
		log.Println("Ошибка! База данных не отвечает:", err)
		os.Exit(1)
	}
	log.Println("Auth подключился к PostgreSQL")

	userRepo := pg.NewUserRepo(db)
	svc := service.New(userRepo, jwtSecret, ttl)

	port := getEnv("AUTH_PORT", "50052")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Println("Ошибка! Не удалось открыть порт:", err)
		os.Exit(1)
	}

	srv := grpc.NewServer()
	authv1.RegisterAuthServiceServer(srv, grpcserver.New(svc))

	stopCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-stopCtx.Done()
		log.Println("Останавливаем gRPC-сервер Auth...")
		srv.GracefulStop()
	}()

	fmt.Println("Auth gRPC-сервер слушает :" + port)
	err = srv.Serve(lis)
	if err != nil {
		log.Println("Ошибка gRPC-сервера Auth:", err)
		os.Exit(1)
	}
}
