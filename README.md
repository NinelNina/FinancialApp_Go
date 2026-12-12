# FinancialApp — Ledger & Gateway

Учебный проект на Go из двух модулей в одном репозитории:

* **Gateway** — HTTP-сервер (REST API) на `:8080`. Принимает клиентские запросы и вызывает методы сервиса Ledger.
* **Ledger** — доменная логика, сервисный слой, репозитории PostgreSQL/Redis и фабрика сборки. Данные хранятся в **PostgreSQL**, отчёты кэшируются в **Redis**.

## Слои Ledger

| Слой | Пакет | Ответственность |
|------|-------|-----------------|
| Домен | `ledger/domain` | Сущности `Budget` и `Transaction`, их валидация, ошибки и интерфейсы репозиториев/кэша |
| Сервис | `ledger/service` | Интерфейс `Service`, бизнес-правило бюджета, кэширование отчётов |
| Репозитории | `ledger/internal/repository/pg`, `ledger/internal/repository/rediscache` | SQL-запросы к PostgreSQL и работа с Redis |
| Сборка | `ledger/app` | Чтение env, подключение к PostgreSQL/Redis, создание репозиториев и сервиса |
| HTTP | `gateway/internal/api` | DTO, обработчики и маршруты; знает только интерфейс `service.Service` |

Направление зависимостей:

```text
Gateway ──> service.Service <── app (фабрика)
                │                  │
                v                  v
             domain <── repository/pg, repository/rediscache
```

* `domain` не зависит от репозиториев, Redis и HTTP.
* `repository/*` реализует доменные интерфейсы и не знает про Gateway.
* `service` зависит только от доменных интерфейсов, а не от PostgreSQL/Redis.
* `app` — единственное место, где выбираются конкретные реализации.
* Gateway импортирует только `ledger/app` (фабрику) и `ledger/service` (интерфейс и типы), но не `database/sql`, `pgx` или `repository/*`.

## Структура проекта

```text
go_task2/
├── go.work
├── docker-compose.yml
├── gateway/
│   ├── README.md
│   ├── go.mod
│   ├── main.go
│   └── internal/api/
│       ├── dto.go
│       ├── handlers.go
│       ├── handlers_test.go
│       ├── middleware.go
│       └── router.go
├── ledger/
│   ├── README.md
│   ├── go.mod
│   ├── ledger_test.go
│   ├── domain/
│   │   ├── budget.go
│   │   ├── transaction.go
│   │   ├── errors.go
│   │   └── contracts.go
│   ├── service/
│   │   └── service.go
│   ├── internal/repository/
│   │   ├── pg/
│   │   │   ├── budget.go
│   │   │   └── expense.go
│   │   └── rediscache/
│   │       └── report_cache.go
│   ├── app/
│   │   ├── app.go
│   │   └── config.go
│   ├── cmd/ledger/main.go
│   └── migrations/
│       └── 20261113151541_init_tables.sql
├── .gitignore
└── README.md
```

## Инициализация в Gateway

Gateway не создаёт подключения к БД и не знает про репозитории. Он вызывает одну фабрику и получает готовый интерфейс сервиса:

```go
svc, closeFn, err := app.New(context.Background())
if err != nil {
	log.Fatalf("Failed to initialize Ledger: %v", err)
}
defer closeFn()

http.ListenAndServe(":8080", api.NewRouter(svc))
```

`app.New`:

1. читает `DATABASE_URL` (или fallback `DB_*`) и `REDIS_ADDR`/`REDIS_DB`/`REDIS_PASSWORD`;
2. открывает `sql.DB` и делает `PingContext` с переданным `context.Context`;
3. создаёт клиент Redis и проверяет соединение;
4. собирает `pg.BudgetRepository`, `pg.ExpenseRepository` и `rediscache.ReportCache`;
5. возвращает `service.Service`, функцию закрытия ресурсов и ошибку.

Миграции внутри фабрики **не выполняются** — их применяют отдельно через Goose.

## Быстрый старт

### 1. Поднять PostgreSQL и Redis

Из корня репозитория:

```bash
docker compose up -d postgres redis
```

Docker Compose создаёт базу `cashapp` (пользователь `postgres`, пароль `postgres`) и публикует порты `5432` и `6379`.

### 2. Применить миграции

Установите Goose, если его ещё нет:

```bash
go install github.com/pressly/goose/v3/cmd/goose@latest
```

Затем из корня репозитория:

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
goose -dir ledger/migrations postgres "$DATABASE_URL" up
goose -dir ledger/migrations postgres "$DATABASE_URL" status
```

Миграция создаёт таблицы `budgets` и `expenses`. Подробнее — в [ledger/README.md](ledger/README.md).

### 3. Запустить Gateway

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
export REDIS_ADDR="localhost:6379"
export REDIS_DB=0
export REDIS_PASSWORD=""

cd gateway
go run .
```

Ожидаемый вывод:

```text
Successfully connected to PostgreSQL
Successfully connected to Redis
2026/12/07 15:54:29 Gateway listening on :8080
```

> Gateway не читает файл `.env` — переменные должны быть заданы в окружении. Проверка `go run ./cmd/ledger` из каталога `ledger` умеет читать `ledger/.env`.

### 4. Проверить API

```bash
curl http://localhost:8080/api/transactions

curl "http://localhost:8080/api/reports/summary?from=2026-01-01&to=2026-12-31"
```

Полный набор примеров, включая два одинаковых запроса отчёта для демонстрации кэша, — в [gateway/README.md](gateway/README.md).

## Сводка расходов

```bash
curl -i "http://localhost:8080/api/reports/summary?from=2026-01-01&to=2026-01-31"
```

Обе даты обязательны, границы включены. Неверная дата или `from > to` дают HTTP 400. Пример ответа HTTP 200:

```json
{"from":"2026-01-01","to":"2026-01-31","total":32.5,"by_category":{"bus":7,"food":25.5}}
```

Если расходов нет, возвращаются `total: 0` и пустой объект `by_category`. При промахе кэша Ledger параллельно считает суммы по категориям и сохраняет готовую сводку в Redis на 30 секунд.

## Пакетный импорт транзакций

`POST /api/transactions/bulk?workers=4` принимает JSON-массив транзакций в формате одиночного POST. Параметр `workers` задаёт число параллельных обработчиков от 1 до 32. По умолчанию их 4. Для последовательной обработки в порядке массива задайте `workers=1`.

Пример для категории без исчерпанного бюджета:

```bash
curl -i 'http://localhost:8080/api/transactions/bulk?workers=4' \
  -H 'Content-Type: application/json' \
  -d '[
    {"amount":1,"category":"bus","description":"ticket","date":"2026-01-01"},
    {"amount":0,"category":"food","date":"2026-01-01"},
    {"amount":1,"category":"food","date":"invalid"}
  ]'
```

Сервер отвечает `200 OK`, даже если часть записей или весь пакет отклонены. В `accepted` указано число сохранённых записей, в `rejected` — число отклонённых. Ошибки отсортированы по индексу в исходном массиве, начиная с нуля.

```json
{
  "accepted": 1,
  "rejected": 2,
  "errors": [
    {"index": 1, "error": "amount must be greater than zero"},
    {"index": 2, "error": "date must be a valid date (YYYY-MM-DD)"}
  ]
}
```

Пример с настройками по умолчанию:

```bash
curl -i http://localhost:8080/api/transactions/bulk \
  -H 'Content-Type: application/json' \
  -d '[{"amount":25,"category":"books","date":"2026-01-02"}]'
```

При успешной записи ответ будет `{"accepted":1,"rejected":0,"errors":[]}`. Неверный JSON, тело вне формата массива или недопустимое значение `workers` дают `400 Bad Request`.

Таймаут действует на весь пакет. При отмене Ledger возвращает частичную сводку и ошибку, а Gateway отвечает `504` с JSON из следующего раздела. Уже сохранённые записи остаются в БД. Перед повторной отправкой проверьте список транзакций, чтобы избежать дублей.

## Таймауты запросов

Gateway ограничивает обработку каждого запроса двумя секундами (`2s`). Чтобы изменить лимит, задайте положительную длительность в `REQUEST_TIMEOUT` перед запуском Gateway. Например, в PowerShell из каталога `gateway`:

```powershell
$env:REQUEST_TIMEOUT = "50ms"
go run .
```

После проверки остановите сервер, выполните `Remove-Item Env:REQUEST_TIMEOUT` и запустите его снова. При отмене контекста или превышении лимита API возвращает **504 Gateway Timeout** с JSON:

```json
{"error":"request timed out or canceled"}
```

Если клиент уже закрыл соединение, он не получит ответ. Отмена передаётся в Ledger и SQL-запросы. Для проверки используйте период без записи в кэше. Быстрый запрос может успеть даже за 50 мс. При расчёте дольше 400 мс в логе появляется `report: calculating`, а при отмене расчёта — `canceled via ctx.Done` и `heartbeat stopped`.

## Тесты

Для проверки пакетного импорта с детектором гонок из корня проекта выполните `go test -race ./gateway/... ./ledger/...` с включённым CGO и установленным C-компилятором.

Тесты домена, сервиса и HTTP-слоя используют fake-репозитории и fake-сервис, поэтому PostgreSQL и Redis для них не нужны:

```bash
go test gateway/... ledger/...
```

Проверяются валидация сущностей, правило превышения бюджета, коды ответов, `Content-Type` и формат ошибок.

## Документация по сервисам

* [gateway/README.md](gateway/README.md) — запуск, переменные окружения, таблица эндпойнтов, cURL-примеры и проверка кэша.
* [ledger/README.md](ledger/README.md) — создание БД, миграции Goose, слои, настройка PostgreSQL/Redis и TTL кэша.

## Требования

* **Go 1.27.1+** (модули объявлены с этой версией в `go.mod`).
* **Docker** и Docker Compose — для PostgreSQL и Redis (или локально установленные PostgreSQL и Redis).
* **Goose v3** — для миграций.
* **curl** — для проверки эндпойнтов. В Windows PowerShell используйте `curl.exe`, иначе `curl` — это псевдоним `Invoke-WebRequest`.
