.PHONY: build run test test-unit test-integration cover up down tidy lint

build:
	go build -o bin/api ./cmd/api

run:
	go run ./cmd/api

# Юнит-тесты (без внешних зависимостей).
test-unit:
	go test ./internal/service/... ./internal/cache/... -count=1

# Интеграционные тесты (testcontainers: MySQL). Требуется Docker.
test-integration:
	go test ./internal/repository/... ./test/... -count=1 -tags=integration

test: test-unit test-integration

# Покрытие по критическим методам (сервисы + репозитории).
cover:
	go test ./internal/service/... ./internal/repository/... -coverprofile=coverage.out -count=1
	go tool cover -func=coverage.out | tail -n 1

up:
	docker compose up --build

down:
	docker compose down -v

tidy:
	go mod tidy
