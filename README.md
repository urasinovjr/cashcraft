# CashCraft

Проект выполнил Даниил Урасинов.

Учет личных трат и бюджетов на Go. В `docker-compose.yml` описаны пять контейнеров, это `db`, `redis`, `auth`, `ledger` и `gateway`.

Все запросы приходят на `gateway` на порт 8080. Он проверяет JWT в `auth` и вызывает `ledger` по gRPC, контракты лежат в папке `proto`. В PostgreSQL хранятся таблицы `users`, `budgets` и `expenses`. В Redis кешируются отчеты по периоду на 30 секунд по ключу `report:summary:<from>:<to>` и список бюджетов на 20 секунд по ключу `budgets:all`, при обновлении бюджета ключ `budgets:all` удаляется.

## Запуск

Переменные окружения лежат в `.env.example`. Если порт 5432 на компьютере уже занят, поменяйте `POSTGRES_PORT` в `.env` и тот же порт в `DATABASE_URL`:

```env
POSTGRES_USER=postgres
POSTGRES_PASSWORD=postgres
POSTGRES_DB=cashapp
POSTGRES_PORT=5432
DATABASE_URL=postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable
REDIS_ADDR=redis:6379
REDIS_DB=0
REDIS_PASSWORD=
JWT_SECRET=change-me-in-production-super-secret
JWT_TTL=24h
AUTH_PORT=50052
AUTH_ADDR=auth:50052
LEDGER_PORT=50051
LEDGER_ADDR=ledger:50051
GATEWAY_PORT=8080
REQUEST_TIMEOUT=2s
```

Сначала надо скопировать `.env.example` в `.env`, поднять базу с Redis и дождаться `healthy`, потом применить миграции Goose из `migrations` и запустить сервисы:

```bash
cp .env.example .env
docker compose up -d db redis
docker compose ps
make migrate-up
make compose-up
docker compose ps
```

Остановить все можно через `make compose-down`.

## Проверка через cURL

Описание API лежит в `docs/openapi.yaml`, еще на запущенном шлюзе открывается Swagger UI на `/docs`. Без токена отвечают `/ping` и `/ready`, на остальные ручки без токена придет 401.

```bash
curl http://localhost:8080/ping
curl http://localhost:8080/ready

TOKEN=$(curl -s -X POST http://localhost:8080/api/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"student@example.com","password":"secret123"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
```

Для повторного входа есть `/api/auth/login`. Ставим бюджет, проверяем список бюджетов и добавляем трату. Два `GET /api/budgets` подряд дают `cache miss` и `cache hit` по ключу `budgets:all`, а новый `POST /api/budgets` сбрасывает кеш. Еще 700 на еду в лимит не влезут и вернут 409.

```bash
curl -X POST http://localhost:8080/api/budgets \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"category":"еда","limit":1000}'

curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/budgets

curl -X POST http://localhost:8080/api/transactions \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"amount":450,"category":"еда","description":"ланч","date":"2026-11-01"}'
```

Массовый импорт JSON и CSV, экспорт в CSV и сводка за месяц с процентом выполнения бюджета. Отчет два раза подряд, в логе `ledger` будет `cache miss`, потом `cache hit`.

```bash
curl -X POST "http://localhost:8080/api/transactions/bulk?workers=4" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '[
    {"amount":300,"category":"транспорт","description":"такси","date":"2026-11-02"},
    {"amount":700,"category":"еда","description":"ужин","date":"2026-11-02"}
  ]'

curl -X POST "http://localhost:8080/api/transactions/import.csv?workers=4" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@google-sheets/sample_import.csv"

curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/transactions/export.csv

curl -H "Authorization: Bearer $TOKEN" \
  "http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30"
```

## Google Таблицы, тесты и деплой

Как подключить таблицу, написано в [google-sheets/README.md](google-sheets/README.md), деплой на виртуалку в [gateway/README_DEPLOY.md](gateway/README_DEPLOY.md). В `Makefile` есть `make proto`, `make build`, `make test`, `make cover` и `make logs`. После `make cover` в каждом сервисе появляется свой `cover.out`.
