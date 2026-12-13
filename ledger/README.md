# Ledger

[Запуск в Docker Compose и переход со старого сервиса postgres](../README.md#быстрый-старт-в-docker-compose)

`ledger` — Go-модуль с бизнес-логикой приложения: транзакции, бюджеты по категориям, валидация и сводные отчёты.

Модуль не является самостоятельным HTTP-сервером: **Gateway** получает экземпляр `service.Service` через фабрику `ledger/app` и вызывает методы сервиса. Отдельная команда `cmd/ledger` нужна для проверки подключений к PostgreSQL и Redis.

## Слои

```text
ledger/
├── domain/
│   ├── budget.go
│   ├── transaction.go
│   ├── errors.go
│   └── contracts.go
├── service/
│   └── service.go
├── internal/repository/pg/
│   ├── budget.go
│   └── expense.go
├── internal/repository/rediscache/
│   └── report_cache.go
├── app/
│   ├── app.go
│   └── config.go
├── cmd/ledger/main.go
└── migrations/
```

* `domain` не импортирует `service`, репозитории, `database/sql`, Redis или HTTP.
* `internal/repository/pg` реализует `domain.BudgetRepository` и `domain.ExpenseRepository`.
* `internal/repository/rediscache` реализует `domain.ReportCache`.
* `service` зависит только от доменных интерфейсов и не знает, PostgreSQL или Redis используется внутри.
* `app` — единственное место, где создаются конкретные реализации и собирается сервис.

Пакет `app` сделан публичным (не `internal`), потому что Gateway — отдельный Go-модуль и не может импортировать `internal`-пакеты Ledger. Сами репозитории остаются в `ledger/internal/...` и недоступны Gateway.

## Что теперь хранится где

| Данные | Хранилище | Подробности |
|--------|-----------|-------------|
| Транзакции | PostgreSQL, таблица `expenses` | `amount`, `category`, `description`, `date` |
| Бюджеты | PostgreSQL, таблица `budgets` | уникальная `category`, лимит `limit_amount` |
| Сводный отчёт | Redis, ключ `report:summary:<from>:<to>` | JSON, TTL **30 секунд** |

Раньше транзакции и бюджеты хранились в памяти процесса (срез и `map`). Теперь источник истины — PostgreSQL, поэтому данные сохраняются между перезапусками. Отчёт не хранится в БД как отдельная сущность: сервис параллельно вычисляет суммы по категориям и кладётся в Redis, чтобы повторные одинаковые запросы не нагружали базу.

## Пакетный импорт

`ImportTransactions` отправляет индексы входных записей в канал `jobs`. Воркеры вызывают `AddTransaction` с контекстом запроса. В пределах одного экземпляра сервиса проверка лимита и запись расхода одной категории выполняются последовательно. При параллельном импорте порядок записи не гарантирован.

После закрытия `jobs` сервис ждёт воркеров через `sync.WaitGroup` и закрывает `results`. Коллектор атомарно обновляет счётчики и собирает ошибки по индексам. При отмене сервис возвращает результаты завершённых операций вместе с ошибкой контекста.

## Требования

* **Go 1.27.1+**.
* **PostgreSQL 16** (подойдёт и более новый).
* **Redis** (образ `redis:latest` из `docker-compose.yml`).
* **Goose v3** — миграции.
* `psql`/`createdb` — только если создаёте БД без Docker.

## 1. Создать базу данных

### Вариант A: Docker Compose (рекомендуется)

Из корня репозитория:

```bash
docker compose up -d --wait db redis
```

Compose сам создаёт базу `cashapp` с параметрами:

```text
POSTGRES_DB=cashapp
POSTGRES_USER=postgres
POSTGRES_PASSWORD=postgres
```

Проверить, что контейнеры поднялись:

```bash
docker compose ps
docker compose exec db pg_isready -U postgres -d cashapp
docker compose exec redis redis-cli ping
```

### Вариант B: локальный PostgreSQL

Если PostgreSQL установлен на машине:

```bash
createdb -U postgres -h localhost cashapp
psql -U postgres -h localhost -c "CREATE DATABASE cashapp;"
```

Если база уже есть, повторно создавать её не нужно. При других логине/пароле/порте измените `DATABASE_URL` в примерах ниже.

## 2. Применить миграции Goose

Установка Goose (один раз):

```bash
go install github.com/pressly/goose/v3/cmd/goose@latest
```

Убедитесь, что `$(go env GOPATH)/bin` есть в `PATH`.

Из корня репозитория:

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"

goose -dir ledger/migrations postgres "$DATABASE_URL" up

goose -dir ledger/migrations postgres "$DATABASE_URL" status
```

Ожидаемый статус:

```text
Applied At                  Migration
=======================================
Fri Nov 27 10:51:43 2026 -- 20261113151541_init_tables.sql
```

Полезные команды:

```bash
goose -dir ledger/migrations postgres "$DATABASE_URL" down

goose -dir ledger/migrations postgres "$DATABASE_URL" reset

goose -dir ledger/migrations postgres "$DATABASE_URL" up
```

Альтернативно можно задать параметры Goose переменными окружения:

```bash
export GOOSE_DRIVER=postgres
export GOOSE_DBSTRING="$DATABASE_URL"
export GOOSE_MIGRATION_DIR=ledger/migrations

goose up
goose status
```

Миграция `20261113151541_init_tables.sql` создаёт:

```sql
budgets(id, category UNIQUE, limit_amount NUMERIC(14,2) CHECK > 0)
expenses(id, amount NUMERIC(14,2) CHECK <> 0, category, description, date)
```

## 3. Настроить окружение

Ledger читает настройки из переменных окружения. `DATABASE_URL` имеет приоритет: если она задана, переменные `DB_*` не используются.

| Переменная | По умолчанию | Назначение |
|------------|--------------|------------|
| `DATABASE_URL` | — | полная строка подключения к PostgreSQL |
| `DB_HOST` | `localhost` | хост PostgreSQL, если `DATABASE_URL` не задана |
| `DB_PORT` | `5432` | порт PostgreSQL |
| `DB_USER` | `postgres` | пользователь PostgreSQL |
| `DB_PASS` | `postgres` | пароль PostgreSQL |
| `DB_NAME` | `cashapp` | имя базы |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis (`host:port`) |
| `REDIS_DB` | `0` | номер логической БД Redis (целое число) |
| `REDIS_PASSWORD` | пустая строка | пароль Redis, если он включён |

Пример для bash:

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
export REDIS_ADDR="localhost:6379"
export REDIS_DB=0
export REDIS_PASSWORD=""
```

Пример для Windows PowerShell:

```powershell
$env:DATABASE_URL = "postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
$env:REDIS_ADDR   = "localhost:6379"
$env:REDIS_DB     = "0"
$env:REDIS_PASSWORD = ""
```

Файл `ledger/.env` (он в `.gitignore`) можно использовать при запуске `go run ./cmd/ledger` — команда загружает его через `godotenv`:

```dotenv
DATABASE_URL=postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable
REDIS_ADDR=localhost:6379
REDIS_DB=0
REDIS_PASSWORD=
```

## 4. Запустить Ledger

Из каталога `ledger`:

```bash
cd ledger
go run ./cmd/ledger
```

Команда подключается к PostgreSQL, затем к Redis, печатает результат и завершается:

```text
Successfully connected to PostgreSQL
Successfully connected to Redis
```

Если вывод содержит ошибку:

* `PostgreSQL does not respond` — PostgreSQL не запущен, неверны `DATABASE_URL`/`DB_*` или не создана база;
* `Redis does not respond` — не запущен Redis или неверен `REDIS_ADDR`;
* `invalid REDIS_DB value` — `REDIS_DB` не является целым числом.

Команда использует ту же фабрику `app.New(ctx)`, что и Gateway: читает конфигурацию, открывает подключения, собирает репозитории и сервис, а затем закрывает ресурсы. Миграции фабрика не выполняет.

Для работы HTTP API запускайте Gateway — он получает готовый `service.Service` из `app.New(ctx)` (см. [../gateway/README.md](../gateway/README.md)).

## 5. Кэш отчётов в Redis

`GetReportSummary(ctx, from, to)`:

1. Формирует ключ `report:summary:<from>:<to>`, например `report:summary:2026-01-01:2026-12-31`.
2. Пытается прочитать JSON из Redis. При попадании возвращает его без запроса к PostgreSQL.
3. При промахе запускает heartbeat и получает категории через `SELECT DISTINCT category FROM expenses WHERE date BETWEEN $1 AND $2`.
4. Для каждой категории запускает горутину с запросом `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1 AND date BETWEEN $2 AND $3`. Все запросы используют контекст, производный от контекста HTTP-запроса.
5. Каждая горутина записывает сумму в свою ячейку среза. После `WaitGroup.Wait()` сервис собирает `by_category` и `total`. При ошибке отменяет остальные запросы и пропускает запись в кэш.
6. Каждые 400 мс тикер пишет `report: calculating`. При завершении или отмене сервис останавливает тикер и дожидается выхода фоновой горутины. Готовый отчёт сохраняется в Redis на 30 секунд.

Важно:

* TTL **не продлевается** при чтении из кэша: `SET` выполняется только при промахе. Поэтому второй одинаковый запрос видит, что TTL уменьшился, а не сбросился на 30.
* Запись новых транзакций и бюджетов **не инвалидирует** кэш. Свежие данные появятся в отчёте после истечения TTL (не более 30 секунд) либо после ручного удаления ключа:

  ```bash
  docker compose exec redis redis-cli DEL "report:summary:2026-01-01:2026-12-31"
  ```

* Redis обязателен для отчётов: при недоступном Redis `GetReportSummary` вернёт ошибку, и Gateway ответит `500`.

Посмотреть ключи и TTL:

```bash
docker compose exec redis redis-cli --scan --pattern 'report:summary:*'
docker compose exec redis redis-cli TTL "report:summary:2026-01-01:2026-12-31"
```

## Бизнес-логика

* `domain.Transaction`: `ID`, `Amount`, `Category`, `Description`, `Date`. Валидация: `Amount > 0`, `Category` не пустая.
* `domain.Budget`: `Category`, `Limit`. Валидация: `Limit > 0`, `Category` не пустая.
* `service.AddTransaction`:
  1. валидирует транзакцию;
  2. через `BudgetRepository.GetByCategory` проверяет, задан ли бюджет; `domain.ErrNotFound` означает, что лимита нет;
  3. через `ExpenseRepository.SumByCategory` суммирует все траты категории (за всё время) и добавляет новую сумму;
  4. при превышении лимита возвращает `domain.ErrBudgetExceeded`, транзакция не сохраняется (Gateway отдаёт `409 Conflict`);
  5. иначе вызывает `ExpenseRepository.Add`; PostgreSQL возвращает `id` через `RETURNING id`, и сервис возвращает созданную транзакцию.
* `service.SetBudget` валидирует бюджет и вызывает `BudgetRepository.Upsert` — `INSERT ... ON CONFLICT(category) DO UPDATE`, поэтому повторный запрос обновляет лимит.
* `service.ListTransactions` вызывает `ExpenseRepository.List` — сортировка `date DESC, id DESC`.
* `service.ListBudgets` вызывает `BudgetRepository.List` — сортировка по `category`.
* `service.GetReportSummary` читает/пишет `ReportCache`, а при промахе вызывает `CategoriesBetween` и `SumByCategoryBetween`.

## Тесты

```bash
go test gateway/... ledger/...
```

Тесты домена и сервиса используют fake-репозитории, поэтому PostgreSQL и Redis для них не нужны. Проверяются валидация и правило превышения бюджета.
