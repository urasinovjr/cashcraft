package main

import (
	"context"
	"errors"
	"fmt"
	authv1 "gateway/auth/v1"
	"gateway/internal/api"
	ledgerv1 "gateway/ledger/v1"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func getEnv(key, defaultValue string) string {
	val := os.Getenv(key)
	if val == "" {
		return defaultValue
	}
	return val
}

func requestTimeout() time.Duration {
	raw := os.Getenv("REQUEST_TIMEOUT")
	if raw == "" {
		return api.DefaultRequestTimeout
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		log.Println("Неправильный REQUEST_TIMEOUT, берем значение по умолчанию:", api.DefaultRequestTimeout)
		return api.DefaultRequestTimeout
	}
	return d
}

func main() {
	ledgerAddr := getEnv("LEDGER_ADDR", "localhost:50051")
	ledgerConn, err := grpc.NewClient(ledgerAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Println("Ошибка! Не удалось создать gRPC-клиент Ledger:", err)
		os.Exit(1)
	}
	defer ledgerConn.Close()
	log.Println("Подключились к Ledger по адресу:", ledgerAddr)

	authAddr := getEnv("AUTH_ADDR", "localhost:50052")
	authConn, err := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Println("Ошибка! Не удалось создать gRPC-клиент Auth:", err)
		os.Exit(1)
	}
	defer authConn.Close()
	log.Println("Подключились к Auth по адресу:", authAddr)

	port := getEnv("GATEWAY_PORT", "8080")
	timeout := requestTimeout()

	ledgerClient := ledgerv1.NewLedgerServiceClient(ledgerConn)
	authClient := authv1.NewAuthServiceClient(authConn)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: api.Logging(api.NewRouter(ledgerClient, authClient, timeout)),
	}

	stopCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-stopCtx.Done()
		log.Println("Останавливаем Gateway...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	fmt.Println("Gateway запущен на порту " + port + ", таймаут запросов:", timeout)
	err = srv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Println("Ошибка! Не удалось запустить сервер:", err)
		os.Exit(1)
	}
}
