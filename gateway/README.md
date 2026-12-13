# Gateway

[Запуск в Docker Compose и переход со старого сервиса postgres](../README.md#быстрый-старт-в-docker-compose)

`gateway` — HTTP-слой приложения на `:8080`. Он принимает REST-запросы, валидирует DTO и вызывает методы `service.Service` из модуля `ledger`.

## Что изменилось

Прежние HTTP-эндпойнты сохранены:

* `POST /api/transactions`, `GET /api/transactions`;
* `POST /api/budgets`, `GET /api/budgets`.

Дополнительно есть `GET /api/reports/summary`.

Gateway по-прежнему не хранит данные сам, но теперь не вызывает пакетные функции Ledger напрямую. На старте он получает готовый `service.Service` из фабрики `app.New(ctx)` и передаёт его в `api.NewRouter`. Обработчики зависят только от интерфейса сервиса и не импортируют `database/sql`, `pgx` или пакеты репозиториев. Данные хранятся в **PostgreSQL**, а сводный отчёт `GET /api/reports/summary` кэшируется в **Redis** на 30 секунд.

## Инициализация

```go
svc, closeFn, err := app.New(context.Background())
if err != nil {
	log.Fatalf("Failed to initialize Ledger: %v", err)
}
defer closeFn()

http.ListenAndServe(":8080", api.NewRouter(svc))
```

`app.New` читает переменные окружения, открывает PostgreSQL, проверяет соединение через `PingContext(ctx)`, создаёт клиент Redis, собирает репозитории и сервис. Миграции фабрика не выполняет — их нужно применить заранее через Goose.

## Подготовка инфраструктуры

Нужны PostgreSQL и Redis. Из корня репозитория:

```bash
docker compose up -d --wait db redis
```

Docker Compose создаёт базу `cashapp` автоматически. Если вы используете локальный PostgreSQL, создайте базу по инструкции из [../ledger/README.md](../ledger/README.md).

Примените миграции Goose (подробнее — в [../ledger/README.md](../ledger/README.md)):

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
goose -dir ledger/migrations postgres "$DATABASE_URL" up
```

Gateway не читает `.env`, поэтому переменные окружения нужно экспортировать в оболочке, из которой запускается сервер:

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
export REDIS_ADDR="localhost:6379"
export REDIS_DB=0
export REDIS_PASSWORD=""
```

| Переменная | Пример | Назначение |
|------------|--------|------------|
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable` | подключение к PostgreSQL |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis |
| `REDIS_DB` | `0` | номер логической БД Redis |
| `REDIS_PASSWORD` | `` (пусто) | пароль Redis, если включён |

Если `DATABASE_URL` не задана, Ledger использует fallback-переменные `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME` (по умолчанию `localhost:5432`, `postgres/postgres`, база `cashapp`).

## Запуск

```bash
cd gateway
go run .
```

Ожидаемый вывод:

```text
Successfully connected to PostgreSQL
Successfully connected to Redis
2026/12/07 15:54:29 Gateway listening on :8080
```

Сервер слушает `http://localhost:8080`. Если порт занят, освободите его или измените адрес в `main.go`.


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

## API

Все ответы API — JSON с заголовком `Content-Type: application/json; charset=utf-8`, кроме `GET /ping`, который возвращает простой текст `pong`.

| Метод | Путь | Описание | Успешный ответ |
|-------|------|----------|----------------|
| `GET` | `/ping` | Проверка живости | `200 OK`, текст `pong` |
| `POST` | `/api/transactions` | Создать транзакцию | `201 Created` |
| `POST` | `/api/transactions/bulk?workers=4` | [Импорт массива транзакций](../README.md#пакетный-импорт-транзакций) | `200 OK` со сводкой |
| `GET` | `/api/transactions` | Список транзакций | `200 OK` |
| `POST` | `/api/budgets` | Создать или обновить бюджет | `201 Created` |
| `GET` | `/api/budgets` | Список бюджетов | `200 OK` |
| `GET` | `/api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` | Сводка трат за период | `200 OK` |

`from` и `to` обязательны, даты включительно, from ≤ to, формат `YYYY-MM-DD`.

### Формат ошибок

```json
{"error": "описание ошибки"}
```

| Статус | Когда возникает |
|--------|-----------------|
| `400 Bad Request` | некорректный JSON, неверный формат даты, не пройдена валидация, отсутствует `from`/`to` |
| `409 Conflict` | транзакция превышает бюджет категории (`{"error":"budget exceeded"}`) |
| `504 Gateway Timeout` | отмена запроса или превышение таймаута |
| `500 Internal Server Error` | ошибка PostgreSQL/Redis или другая внутренняя ошибка |

## Примеры cURL

Примеры ниже предполагают, что Gateway запущен на `localhost:8080`, а база пустая. Даты можно заменить на свои; главное, чтобы дата транзакции попадала в диапазон отчёта.

### 1. Создать бюджет

```bash
curl -sS -X POST http://localhost:8080/api/budgets \
  -H "Content-Type: application/json" \
  -d '{"category":"food","limit":5000}'
```

```json
{"category":"food","limit":5000}
```

Повторный запрос с той же категорией обновляет лимит (используется `INSERT ... ON CONFLICT ... DO UPDATE`).

### 2. Создать транзакцию

```bash
curl -sS -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":450,"category":"food","description":"lunch","date":"2026-12-07"}'
```

```json
{"id":1,"amount":450,"category":"food","description":"lunch","date":"2026-12-07"}
```

### 3. Получить список транзакций

```bash
curl -sS http://localhost:8080/api/transactions
```

```json
[{"id":1,"amount":450,"category":"food","description":"lunch","date":"2026-12-07"}]
```

Данные приходят из PostgreSQL, поэтому список не пропадёт после перезапуска Gateway.

### 4. Получить список бюджетов

```bash
curl -sS http://localhost:8080/api/budgets
```

```json
[{"category":"food","limit":5000}]
```

### 5. Проверить превышение бюджета

При лимите `5000` и уже потраченных `450` транзакция на `6000` превышает лимит:

```bash
curl -sS -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":6000,"category":"food","description":"too much","date":"2026-12-07"}'
```

```json
{"error":"budget exceeded"}
```

HTTP-статус — `409 Conflict`, транзакция в базу не записывается.

### 6. Сводный отчёт: два одинаковых запроса подряд

Первый запрос считает сумму в PostgreSQL и кладёт результат в Redis:

```bash
curl -sS "http://localhost:8080/api/reports/summary?from=2026-01-01&to=2026-12-31"
```

```json
{"from":"2026-01-01","to":"2026-12-31","total":450,"by_category":{"food":450}}
```

Сразу же повторите **точно такой же** запрос:

```bash
curl -sS "http://localhost:8080/api/reports/summary?from=2026-01-01&to=2026-12-31"
```

```json
{"from":"2026-01-01","to":"2026-12-31","total":450,"by_category":{"food":450}}
```

Ответ тот же, но второй запрос уже не обращается к PostgreSQL: он читает ключ `report:summary:2026-01-01:2026-12-31` из Redis.

Как убедиться, что это кэш:

```bash
docker compose exec redis redis-cli --scan --pattern 'report:summary:*'

docker compose exec redis redis-cli TTL "report:summary:2026-01-01:2026-12-31"

sleep 2

curl -sS "http://localhost:8080/api/reports/summary?from=2026-01-01&to=2026-12-31"

docker compose exec redis redis-cli TTL "report:summary:2026-01-01:2026-12-31"
```

Второй запрос TTL **не продлевает**: запись в Redis происходит только при промахе. Если запустить `redis-cli MONITOR` в отдельном терминале, первый запрос покажет `GET` (промах) и `SET` (запись), а второй — только `GET`:

```bash
docker compose exec redis redis-cli MONITOR
```

TTL отчёта — 30 секунд. После создания новой транзакции кэш не сбрасывается автоматически: отчёт может отставать до 30 секунд. Чтобы форсировать пересчёт, удалите ключ:

```bash
docker compose exec redis redis-cli DEL "report:summary:2026-01-01:2026-12-31"
```

### 7. Ошибки формата даты

```bash
curl -sS -i "http://localhost:8080/api/reports/summary?from=2026-01-01"
```

Вернётся `400 Bad Request` с описанием ошибки параметра в поле `error`, потому что параметр `to` отсутствует.
