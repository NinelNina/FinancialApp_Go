# Gateway

Gateway принимает HTTP на порту 8080. Docker Compose публикует его на порту `GATEWAY_PORT`. Проверка `GET /ping` возвращает `pong` без обращения к базе. Для проверки всей цепочки используйте [сценарий с регистрацией и отчётом](../README.md#авторизация-и-проверка-api).

## Маршруты

| Метод и путь | Обработчик gRPC | Успех |
|---|---|---|
| POST /auth/register | Auth.Register | 201, JWT и срок действия |
| POST /auth/login | Auth.Login | 200, JWT и срок действия |
| POST /api/budgets | Ledger.SetBudget | 201, созданный или обновлённый бюджет |
| GET /api/budgets | Ledger.ListBudgets | 200, массив бюджетов |
| POST /api/transactions | Ledger.AddTransaction | 201, транзакция с ID |
| GET /api/transactions | Ledger.ListTransactions | 200, массив транзакций |
| POST /api/transactions/bulk?workers=4 | Ledger.ImportTransactions | 200, сводка импорта |
| POST /api/transactions/import.csv | Ledger.ImportCSV | 200, сводка импорта |
| GET /api/transactions/export.csv | Ledger.ExportCSV | 200, файл transactions.csv |
| GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD | Ledger.GetReportSummary | 200, сводка за период |

Все маршруты `/api/` требуют заголовок `Authorization: Bearer <JWT>`. Gateway проверяет подпись, срок действия, издателя и аудиторию, затем передаёт JWT в метаданных gRPC. Тело запроса ограничено 2 МиБ, для входа и регистрации — 4 КиБ. POST принимает JSON, кроме импорта CSV с типом `text/csv`.

## Таймауты запросов и ошибки

`REQUEST_TIMEOUT` по умолчанию равен `2s`. Контекст HTTP-запроса передаётся в gRPC. При превышении срока Gateway возвращает 504 и `{"error":"request timed out or canceled"}`. Если клиент сам разорвал соединение, он может не получить ответ.

| Код gRPC | HTTP |
|---|---|
| InvalidArgument | 400 |
| Unauthenticated | 401 |
| AlreadyExists, FailedPrecondition, Aborted | 409 |
| DeadlineExceeded, Canceled | 504 |
| Остальные ошибки, включая Internal и Unavailable | 500 |

## Проверка

Из корня репозитория запустите `go test ./gateway/...`. Для проверки работающего стенда с тестовой базой выполните в Bash

```bash
TEST_GATEWAY_URL=http://localhost:8080 go test -count=1 -v ./gateway/integration
```

Тест создаёт два аккаунта и проверяет изоляцию данных, лимиты, импорт, экспорт и отчёт. При другом порте замените 8080 на значение GATEWAY_PORT.

[Развёртывание на виртуальной машине](README_DEPLOY.md) · [Интеграция с Google Таблицами](../README.md#google-таблицы-и-ngrok)
