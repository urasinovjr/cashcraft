FROM golang:1.24-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/gateway .

FROM alpine:latest AS runner

WORKDIR /app
COPY --from=builder /app/gateway /app/gateway

EXPOSE 8080
CMD ["/app/gateway"]
