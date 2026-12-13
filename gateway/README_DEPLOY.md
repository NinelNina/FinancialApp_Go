# Развёртывание учебного стенда на Ubuntu 24.04 LTS

Для запуска нужны 2 vCPU, 2 ГБ RAM и публичный IP. Команды рассчитаны на Bash, вход по SSH с правами root и машину x86-64. Вместо VM_IP подставьте адрес сервера.

## Подключение и установка

```bash
ssh root@VM_IP
apt update
apt install -y docker.io docker-compose-v2 git make curl openssl ufw
systemctl enable --now docker
docker compose version
docker run --name goose-build golang:1.27-alpine env CGO_ENABLED=0 go install github.com/pressly/goose/v3/cmd/goose@latest
docker cp goose-build:/go/bin/goose /usr/local/bin/goose
docker rm goose-build
goose -version
```

## Подготовка проекта

```bash
git clone https://github.com/NinelNina/go_task2.git cashapp
cd cashapp
umask 077
cp .env.example .env
dbpass=$(openssl rand -hex 24)
sed -i "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$dbpass/;s|postgres:postgres@|postgres:$dbpass@|g" .env
unset dbpass
```

Меняйте пароль только при первом запуске на новом томе. Внутренние адреса подключения — `db:5432`, `redis:6379` и `LEDGER_ADDR=ledger:50051`.

## Миграции и запуск

```bash
docker compose up -d --wait db
make migrate-up
make compose-up
docker compose ps
docker compose logs --tail=20 ledger gateway
curl -fsS http://localhost:8080/ping
```

## Доступ снаружи

В правилах сети провайдера разрешите входящий TCP на 8080 только со своего IP. API позволяет менять данные без авторизации. Docker может обходить правила UFW. Если UFW активен, подставьте адрес клиентского компьютера вместо CLIENT_IP и добавьте правило.

```bash
ufw status
ufw allow from CLIENT_IP to any port 8080 proto tcp
```

На клиентском компьютере выполните:

```bash
curl -fsS http://VM_IP:8080/ping
curl -fsS http://VM_IP:8080/api/transactions
```

Ожидаются `pong` и JSON-массив. Для остановки выполните `make compose-down` в каталоге проекта на сервере.
