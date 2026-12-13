package main

import (
	"context"
	"fmt"
	"ledger"
	"ledger/internal/grpcserver"
	ledgerv1 "ledger/ledger/v1"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
)

func main() {
	initCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	svc, closeFn, err := ledger.New(initCtx)
	if err != nil {
		log.Println("Ошибка! Не удалось запустить сервис:", err)
		os.Exit(1)
	}
	defer closeFn()

	port := os.Getenv("LEDGER_PORT")
	if port == "" {
		port = "50051"
	}

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Println("Ошибка! Не удалось открыть порт:", err)
		os.Exit(1)
	}

	srv := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(srv, grpcserver.New(svc))

	stopCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-stopCtx.Done()
		log.Println("Останавливаем gRPC-сервер Ledger...")
		srv.GracefulStop()
	}()

	fmt.Println("Ledger gRPC-сервер слушает :" + port)
	err = srv.Serve(lis)
	if err != nil {
		log.Println("Ошибка gRPC-сервера:", err)
		os.Exit(1)
	}
}
