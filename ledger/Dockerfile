FROM golang:1.24-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/ledger ./cmd

FROM alpine:latest AS runner

WORKDIR /app
COPY --from=builder /app/ledger /app/ledger

EXPOSE 50051
CMD ["/app/ledger"]
