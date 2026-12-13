# FinancialApp

Gateway принимает HTTP-запросы на порту 8080 и вызывает Ledger по gRPC. Ledger слушает порт 50051, проверяет бюджеты, сохраняет данные в PostgreSQL и кэширует сводки в Redis на 30 секунд. Проверка `/ping` выполняется в Gateway.

## Быстрый старт в Docker Compose

Нужны Docker Compose v2 с поддержкой `--wait`, GNU Make и Goose v3. При необходимости установите Goose через `go install github.com/pressly/goose/v3/cmd/goose@latest` и добавьте каталог бинарных файлов Go в PATH. Команды выполняются из корня проекта в Bash.

При переходе с версии, где сервис БД назывался `postgres`, остановите старый контейнер `docker stop postgres_cashapp`, если он работает. Он использует тот же том, что и `db`.

```bash
cp .env.example .env
docker compose up -d --wait db
make migrate-up
make compose-up
docker compose ps
docker compose logs ledger gateway
curl -fsS http://localhost:8080/ping
curl -fsS http://localhost:8080/api/transactions
```

Первый запрос вернёт `pong`, второй на новой базе — `[]`. Миграции применяются с хоста до запуска приложений. Для поэтапного запуска после миграций используйте `docker compose up -d --build --wait ledger` и затем `docker compose up -d --build --wait gateway`. Redis запускается как зависимость Ledger. Порт gRPC доступен только в сети Compose.

## Настройки

Скопируйте [.env.example](.env.example) в `.env`. Значения переменных окружения имеют приоритет. При смене учётных данных обновите обе строки подключения. Используйте URL-кодирование специальных символов в DSN.

| Переменная | Назначение |
|---|---|
| POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB | При создании нового тома задают пользователя, пароль и базу. По умолчанию postgres, postgres, cashapp |
| DB_HOST_PORT, REDIS_HOST_PORT | Порты хоста 5432 и 6379, доступны на 127.0.0.1 |
| DATABASE_URL | Goose с хоста подключается к localhost:5432. При смене порта обновите URL |
| LEDGER_DATABASE_URL | Compose передаёт этот DSN процессу Ledger как DATABASE_URL с адресом db:5432 |
| REDIS_ADDR, REDIS_DB | В Compose redis:6379 и база 0 |
| LEDGER_PORT, LEDGER_ADDR | Ledger слушает 50051. Gateway использует ledger:50051. При смене порта обновите оба значения |
| GATEWAY_PORT | Порт HTTP на хосте, по умолчанию 8080 |
| REQUEST_TIMEOUT | Общий лимит HTTP-запроса и вызова gRPC, по умолчанию 2s |

## Сборка и генерация gRPC

Контракт [ledger.proto](proto/ledger/v1/ledger.proto) содержит шесть RPC, включая ImportTransactions. Сгенерированные файлы находятся в `gateway/ledger/v1` и `ledger/ledger/v1`. Каждый модуль собирается отдельно. После изменения контракта установите protoc с заголовками стандартных типов и выполните:

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
export PATH="$(go env GOPATH)/bin:$PATH"
make proto
make build
make test
```

`make build` создаёт бинарные файлы в `out/`. Для запуска без контейнеров приложений поднимите `docker compose up -d --wait db redis`, примените миграции и запустите в разных терминалах из корня `go run ./ledger/cmd/ledger` и `go run ./gateway`. Локальные адреса по умолчанию — localhost:5432, localhost:6379 и localhost:50051. Gateway ждёт подключения к Ledger до 15 секунд. Для локального запуска не экспортируйте адреса контейнеров из .env.

`make logs` показывает логи Gateway, Ledger и PostgreSQL. `make compose-down` останавливает стенд с сохранением томов. `make migrate-down` откатывает последнюю миграцию на работающей БД. Откат начальной миграции удаляет таблицы с данными.

## Проверка HTTP

Gateway переводит InvalidArgument в 400, FailedPrecondition и Aborted в 409, DeadlineExceeded и Canceled в 504. Остальные ошибки gRPC возвращают 500 без внутренних подробностей.

```bash
docker compose exec gateway wget -qO- http://127.0.0.1:8080/ping
curl -fsS http://localhost:8080/ping
api=http://localhost:8080/api
curl -fsS "$api/budgets" -H 'Content-Type: application/json' -d '{"category":"food","limit":500}'
curl -fsS "$api/budgets"
curl -fsS "$api/transactions" -H 'Content-Type: application/json' -d '{"category":"food","amount":100,"date":"2026-01-01"}'
curl -fsS "$api/transactions/bulk?workers=2" -H 'Content-Type: application/json' -d '[{"category":"bus","amount":25,"date":"2026-01-02"}]'
curl -fsS "$api/transactions"
curl -fsS "$api/reports/summary?from=2026-01-01&to=2026-01-31"
```

Обе проверки `/ping` возвращают `pong`. На пустой базе при первом запуске примера отчёт покажет `total` 125.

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

Тесты домена, сервиса и HTTP-слоя используют fake-репозитории и подмену gRPC-клиента, поэтому PostgreSQL и Redis для них не нужны:

```bash
make test
```

Проверяются валидация сущностей, правило превышения бюджета, коды ответов, `Content-Type` и формат ошибок.

## Документация по сервисам

* [Развёртывание на виртуальной машине](gateway/README_DEPLOY.md) — команды для Ubuntu 24.04.
* [gateway/README.md](gateway/README.md) — запуск, переменные окружения, таблица эндпойнтов, cURL-примеры и проверка кэша.
* [ledger/README.md](ledger/README.md) — создание БД, миграции Goose, слои, настройка PostgreSQL/Redis и TTL кэша.

## Требования

* **GNU Make** и **protoc** (для перегенерации).
* **Go 1.27.1+** (модули объявлены с этой версией в `go.mod`).
* **Docker** и Docker Compose — для PostgreSQL и Redis (или локально установленные PostgreSQL и Redis).
* **Goose v3** — для миграций.
* **curl** — для проверки эндпойнтов. В Windows PowerShell используйте `curl.exe`, иначе `curl` — это псевдоним `Invoke-WebRequest`.
