# Развёртывание учебного стенда на Ubuntu 24.04 LTS

Команды рассчитаны на Bash и SSH-доступ с правами root. Замените VM_IP адресом сервера. Для Google Таблиц используйте HTTPS через ngrok. Входящий порт 8080 для этого открывать не требуется.

## Подготовка сервера

```bash
ssh root@VM_IP
apt update
apt install -y docker.io docker-compose-v2 git make curl openssl jq
systemctl enable --now docker
docker compose version
docker run --name goose-build golang:1.27-alpine env CGO_ENABLED=0 go install github.com/pressly/goose/v3/cmd/goose@latest
docker cp goose-build:/go/bin/goose /usr/local/bin/goose
docker rm goose-build
goose -version
git clone https://github.com/NinelNina/go_task2.git cashapp
cd cashapp
```

## Конфигурация и миграции

На новой машине создайте `.env` по [инструкции первого запуска](../README.md#первый-запуск). Она генерирует пароль PostgreSQL и JWT_SECRET. При обновлении работающего стенда сохраните его секреты и имя проекта Compose. Ограничьте публикацию HTTP локальным интерфейсом сервера. В примере ниже Docker Compose подставляет адрес и порт хоста перед портом контейнера.

```bash
sed -i 's/^GATEWAY_PORT=.*/GATEWAY_PORT=127.0.0.1:8080/' .env
docker compose config -q
docker compose up -d --wait db
make migrate-up
make compose-up
docker compose ps
curl -fsS http://127.0.0.1:8080/ping
curl -i http://127.0.0.1:8080/api/transactions
```

Ожидаются пять сервисов со статусом healthy, ответ pong и HTTP 401 при запросе транзакций без JWT. Для регистрации и проверки защищённого API используйте [примеры cURL](../README.md#авторизация-и-проверка-api).

## Доступ из Google Таблиц

Внесите токен агента в переменную NGROK_AUTHTOKEN в серверном файле `.env`. Если этот же домен уже используется на локальном стенде, сначала остановите локальный туннель. На сервере выполните

```bash
docker compose --profile public up -d tunnel
docker compose logs --tail=30 tunnel
```

Проверьте адрес из логов с клиентского компьютера, заменив имя домена своим.

```bash
curl -fsS https://ВАШ-ДОМЕН.ngrok-free.dev/ping
```

После ответа pong подключите [Google Таблицы](../README.md#google-таблицы-и-ngrok). Для таблицы нужен только адрес HTTPS и учётная запись приложения.

## Диагностика и остановка

```bash
docker compose --profile public ps
docker compose logs --tail=30 gateway auth ledger
docker compose --profile public stop tunnel
make compose-down
```

Остановка туннеля отключает публичный адрес. Последняя команда останавливает весь стенд с сохранением томов PostgreSQL и Redis.
