-include .env
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable
PROTOC ?= protoc
PROTO = proto/ledger/v1/ledger.proto

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go build -o out/ ./auth/cmd/auth ./gateway ./ledger/cmd/ledger

test:
	go test -count=1 -coverpkg=./auth/...,./gateway/...,./ledger/... -coverprofile=cover.out ./auth/... ./gateway/... ./ledger/...

migrate-up:
	@goose -dir ledger/migrations postgres "$(DATABASE_URL)" up

migrate-down:
	@goose -dir ledger/migrations postgres "$(DATABASE_URL)" down

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose --profile public down

logs:
	docker compose logs -f gateway ledger auth db

proto:
	$(PROTOC) -I proto --go_out=paths=source_relative:ledger --go-grpc_out=paths=source_relative:ledger --go_out=paths=source_relative:gateway --go-grpc_out=paths=source_relative:gateway $(PROTO)
	$(PROTOC) -I proto --go_out=paths=source_relative:auth --go-grpc_out=paths=source_relative:auth --go_out=paths=source_relative:gateway --go-grpc_out=paths=source_relative:gateway proto/auth/v1/auth.proto
