# FinancialApp · Аналитика личных трат

В Google Таблицах можно установить бюджет, добавить расходы и получить отчёт. HTTP API также поддерживает пакетную загрузку и обмен файлами CSV.

[Открыть демонстрационный отчёт в Google Таблицах](https://docs.google.com/spreadsheets/d/1xSp-bCf-OhUv5G2Ql6GMZ2xUHT7L8SgQl_SO4Qpyymw/edit?gid=57431088#gid=57431088) · [Инструкция для виртуальной машины](gateway/README_DEPLOY.md) · [Профиль покрытия тестами](cover.out)

В демонстрационном примере за 1–13 декабря 2026 года расход на обед составил 100 из 500 по категории «Еда». Доля бюджета — 20%. Для самостоятельной проверки используйте свою таблицу и запущенный стенд по [инструкции подключения](#google-таблицы-и-ngrok).

## Сервисы

- [Gateway](gateway/README.md) принимает HTTP, проверяет JWT и вызывает Auth или Ledger по gRPC.
- [Auth](auth/README.md) регистрирует пользователей, хранит хеши bcrypt в PostgreSQL и выдаёт JWT с идентификатором пользователя.
- [Ledger](ledger/README.md) проверяет токен повторно, применяет лимиты, сохраняет данные в PostgreSQL и кэширует отчёты и списки бюджетов в Redis. При недоступности Redis данные берутся из PostgreSQL. [Метрики и тесты с Docker](ledger/README.md#redis-и-наблюдаемость).

## Первый запуск

Нужны Docker Compose v2 с поддержкой `--wait`, GNU Make, Goose v3, Bash, OpenSSL, curl и jq. Для установки Goose через Go выполните `go install github.com/pressly/goose/v3/cmd/goose@latest` и добавьте `$(go env GOPATH)/bin` в PATH.

Запускайте команды из корня проекта. На **новой базе** создайте локальный файл конфигурации. Не меняйте пароль существующего тома PostgreSQL этой командой.

```bash
umask 077
if [ ! -e .env ]; then
  dbpass=$(openssl rand -hex 24)
  sed -e "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$dbpass/" \
      -e "s|postgres:postgres@|postgres:$dbpass@|g" \
      -e "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/" .env.example > .env
  unset dbpass
fi
```

Если файл уже есть, сравните его с [.env.example](.env.example). Добавьте отсутствующий `JWT_SECRET`, сгенерированный командой `openssl rand -hex 32`. Храните секреты только в локальном окружении. Для старого проекта с контейнером `postgres_cashapp` сначала остановите его, если он использует тот же том. Миграция сохраняет старые записи без владельца и не показывает их новым аккаунтам.

```bash
docker compose up -d --wait db
make migrate-up
make compose-up
docker compose ps
base=http://localhost:8080
curl -fsS "$base/ping"
```

Ожидаются пять сервисов со статусом healthy и ответ `pong`. При другом GATEWAY_PORT поменяйте порт в base. `make compose-up` выполняет `docker compose up -d --build --wait`. Миграции Goose выполняются с хоста перед запуском приложений. Для остановки с сохранением томов используйте `docker compose --profile public down`. При повторном запуске достаточно применить новые миграции и поднять сервисы.

## Авторизация и проверка API

Открыты только `GET /ping`, `POST /auth/register` и `POST /auth/login`. Пароль приложения должен занимать от 8 до 72 байт. Для демонстрации создайте новый тестовый аккаунт. Регистрация возвращает 201, вход — 200. Обе операции возвращают `token` и время истечения `expires_at` в секундах Unix.

```bash
credentials=$(jq -nc --arg email "demo-$(openssl rand -hex 6)@example.org" --arg password "$(openssl rand -hex 16)" '{email:$email,password:$password}')
json='Content-Type: application/json'
curl -fsS "$base/auth/register" -H "$json" -d "$credentials" | jq '{expires_at}'
token=$(curl -fsS "$base/auth/login" -H "$json" -d "$credentials" | jq -er .token)
auth="Authorization: Bearer $token"
api="$base/api"
curl -fsS "$api/budgets" -H "$auth" -H "$json" -d '{"category":"Еда","limit":500}'
curl -fsS "$api/budgets" -H "$auth"
curl -fsS "$api/transactions" -H "$auth" -H "$json" -d '{"category":"Еда","amount":100,"description":"Обед","date":"2026-12-01"}'
curl -fsS "$api/transactions" -H "$auth"
curl -i "$api/transactions" -H "$auth" -H "$json" -d '{"category":"Еда","amount":401,"date":"2026-12-02"}'
```

Запись бюджета и траты возвращает 201. Повторный POST бюджета обновляет лимит для этой категории текущего пользователя. Суммы положительные, до двух знаков после точки. Лимит учитывает все траты категории за всё время. Последний запрос вернёт 409, запись не создастся. Категории без установленного бюджета доступны без лимита.

## Сводка и кэш

```bash
report="$api/reports/summary?from=2026-12-01&to=2026-12-31"
curl -fsS "$report" -H "$auth"
curl -fsS "$report" -H "$auth"
docker compose logs --tail=15 ledger
```

Для примера выше ответ будет таким

```json
{"from":"2026-12-01","to":"2026-12-31","total":100,"by_category":{"Еда":100},"budget_percent":{"Еда":20}}
```

Границы периода включены. Процент равен расходам за выбранный период, делённым на текущий лимит и умноженным на 100. Для категорий без бюджета процента нет. Повторный запрос в течение 30 секунд показывает в логах `cache hit` после `cache miss`. Изменение бюджета или добавление траты обновляет версию кэша пользователя.

## Пакетный импорт и CSV

```bash
curl -fsS "$api/transactions/bulk?workers=4" -H "$auth" -H "$json" \
  -d '[{"category":"Такси","amount":25,"date":"2026-12-02"},{"category":"Еда","amount":-1,"date":"2026-12-03"}]'
printf 'amount,category,description,date\n30.50,Еда,Завтрак,2026-12-03\n' > sample.csv
curl -fsS "$api/transactions/import.csv" -H "$auth" -H 'Content-Type: text/csv' --data-binary @sample.csv
curl -fsS "$api/transactions/export.csv" -H "$auth" -o transactions.csv
```

CSV передаётся в UTF-8 с разделителем-запятой и обязательным заголовком из примера. При неправильном заголовке или синтаксисе CSV возвращается 400. В JSON-импорте workers принимает значения 1–32, по умолчанию 4. Для последовательной обработки задайте 1. Оба вида импорта возвращают 200 при частичном успехе, индексы начинаются с нуля. Пример для массива выше

```json
{"accepted":1,"rejected":1,"errors":[{"index":1,"error":"amount must be greater than zero"}]}
```

После таймаута часть строк может быть сохранена. Проверьте список перед повторной отправкой.

## Google Таблицы и ngrok

1. Убедитесь, что локальный Gateway отвечает. В [кабинете ngrok](https://dashboard.ngrok.com/get-started/your-authtoken) получите Authtoken. Сохраните его только в локальном `.env` как `NGROK_AUTHTOKEN=...`. Отдельная установка агента не нужна. Запустите туннель и найдите в логах строку `started tunnel` с адресом вашего домена.

```bash
docker compose --profile public up -d tunnel
docker compose logs --tail=60 tunnel
```

2. Проверьте `curl -fsS "https://ВАШ-ДОМЕН.ngrok-free.dev/ping"`. Продолжайте только при ответе `pong`. Используйте точный адрес из ngrok. Скрипт поддерживает домены ngrok-free.dev и ngrok-free.app. При ошибке подключения проверьте логи агента. Не передавайте токен ngrok в Google Таблицы.
3. В своей Google Таблице выберите **Расширения → Apps Script**, перенесите [Code.gs](sheets/Code.gs) в привязанный проект, сохраните и перезагрузите таблицу. При переходе на ngrok обновите код и в уже подключённой таблице.
4. В меню **Мои расходы → Подготовить листы** выполните авторизацию Google для работы с таблицей и внешними запросами. API-ключ Google не требуется. Скрипт создаёт недостающие листы и оформляет пустые. Листы с данными сохраняются. Для общей таблицы используйте вымышленные данные.
5. Нажмите **Войти или зарегистрироваться**. Введите адрес туннеля без пути, почту и отдельный пароль приложения. JWT и адрес сохраняются в свойствах пользователя скрипта. После смены адреса или истечения JWT войдите заново. **Выйти** очищает локальную сессию.
6. На листе **Бюджеты** введите в A2 и B2 категорию Еда и число 500. Выберите строку и нажмите **Отправить выбранную строку**. На листе **Траты** введите в A2:D2 дату, Еда, 100 и Обед. Отправьте строку тем же способом. Дождитесь номера записи в E2.
7. На листе **Отчёт** выберите даты начала и конца в A2:B2, включив дату траты. Нажмите **Обновить отчёт**. Для нового аккаунта в C2 появится 100, а в строке Еда — 20% бюджета. Используйте ячейки с датами, а не текстовые строки.

Остановить публичный доступ можно командой `docker compose --profile public stop tunnel`. Локальные сервисы продолжат работу.

## Настройки и таймауты запросов

| Переменные | Назначение |
|---|---|
| POSTGRES_USER, POSTGRES_DB, POSTGRES_PASSWORD | Параметры создания базы |
| DB_HOST_PORT, REDIS_HOST_PORT | Порты на 127.0.0.1, по умолчанию 5432 и 6379 |
| DATABASE_URL | Goose с хоста через localhost и DB_HOST_PORT |
| LEDGER_DATABASE_URL | DSN для Ledger и Auth в сети Compose через db:5432 |
| LEDGER_PORT, LEDGER_ADDR | 50051 и ledger:50051 |
| AUTH_ADDR | Внутренний адрес Auth для Gateway, в Compose auth:50052 |
| REDIS_ADDR, REDIS_DB | redis:6379 и база 0 |
| NGROK_AUTHTOKEN | Токен агента ngrok для профиля public |
| JWT_SECRET, JWT_TTL | Общий ключ HS256 от 32 байт и срок токена, по умолчанию 1h |
| GATEWAY_PORT, REQUEST_TIMEOUT | Порт хоста 8080 и общий таймаут HTTP и gRPC 2s |

Обновляйте оба DSN при смене учётных данных PostgreSQL. После изменения .env пересоздайте затронутые контейнеры через `docker compose up -d`. Ошибки API возвращаются в виде `{"error":"..."}`. Неверные данные дают 400, отсутствие действующего JWT или неверный пароль — 401, конфликт — 409, внутренняя ошибка — 500, отмена или таймаут — 504 с текстом `request timed out or canceled`.

## Сборка и тестирование

Нужен Go 1.27.1 или новее. Go-код по контрактам [Auth](proto/auth/v1/auth.proto) и [Ledger](proto/ledger/v1/ledger.proto) включён в репозиторий. Только при изменении контрактов установите protoc и выполните команды генерации.

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
export PATH="$(go env GOPATH)/bin:$PATH"
make proto
```

Для локальной сборки и проверки из корня проекта выполните

```bash
make build
make test
go tool cover -func=cover.out
go vet ./auth/... ./gateway/... ./ledger/...
go test -race ./auth/... ./gateway/... ./ledger/...
base=http://localhost:8080
TEST_GATEWAY_URL="$base" go test -count=1 -v ./gateway/integration
```

`make build` пишет бинарные файлы в `out/`. Для `-race` нужен компилятор C и включённый CGO. Команда `make test` заново формирует [cover.out](cover.out) для всех трёх модулей, включая сгенерированный Go-код. Для просмотра покрытия по строкам выполните `go tool cover -html=cover.out`.

Последняя команда запускает [интеграционный тест](gateway/integration/api_test.go) на работающем стенде. Используйте тестовую БД и поменяйте порт, если меняли GATEWAY_PORT. Тест создаёт два аккаунта и три траты, которые остаются в БД. Без TEST_GATEWAY_URL тест пропускается.
