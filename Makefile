-include .env
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable
PROTOC ?= protoc
PROTO = proto/ledger/v1/ledger.proto

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go build -o out/ ./gateway ./ledger/cmd/ledger

test:
	go test ./gateway/... ./ledger/...

migrate-up:
	@goose -dir ledger/migrations postgres "$(DATABASE_URL)" up

migrate-down:
	@goose -dir ledger/migrations postgres "$(DATABASE_URL)" down

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway ledger db

proto:
	$(PROTOC) -I proto --go_out=paths=source_relative:ledger --go-grpc_out=paths=source_relative:ledger --go_out=paths=source_relative:gateway --go-grpc_out=paths=source_relative:gateway $(PROTO)
