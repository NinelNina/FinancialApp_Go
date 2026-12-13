# Gateway

[Запуск Docker Compose и генерация gRPC](../README.md)

Gateway подключается к Ledger через `LEDGER_ADDR` (локально `localhost:50051`, в Compose `ledger:50051`). После подключения запускает HTTP-сервер на порту 8080. Для локального запуска после старта Ledger выполните `go run ./gateway` из корня проекта. Все методы API передают контекст HTTP-запроса в gRPC.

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
