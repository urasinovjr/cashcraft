-include .env
export

DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable

.PHONY: proto build test cover migrate-up migrate-down compose-up compose-down logs

proto:
	protoc -I ./proto \
		--go_out=./ledger --go_opt=paths=source_relative \
		--go-grpc_out=./ledger --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	protoc -I ./proto \
		--go_out=./gateway --go_opt=paths=source_relative \
		--go-grpc_out=./gateway --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	protoc -I ./proto \
		--go_out=./auth --go_opt=paths=source_relative \
		--go-grpc_out=./auth --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto
	protoc -I ./proto \
		--go_out=./gateway --go_opt=paths=source_relative \
		--go-grpc_out=./gateway --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto

build:
	mkdir -p bin
	cd auth && go build -o ../bin/auth ./cmd
	cd ledger && go build -o ../bin/ledger ./cmd
	cd gateway && go build -o ../bin/gateway .

test:
	cd auth && go test -race -v ./...
	cd ledger && go test -race -v ./...
	cd gateway && go test -race -v ./...

cover:
	cd auth && go test -coverprofile=cover.out ./...
	cd ledger && go test -coverprofile=cover.out ./...
	cd gateway && go test -coverprofile=cover.out ./...

migrate-up:
	goose -dir ./migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir ./migrations postgres "$(DATABASE_URL)" down

compose-up:
	docker compose up -d --build

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway ledger auth db redis
