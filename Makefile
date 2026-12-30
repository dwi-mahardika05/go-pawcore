-include .env
export

.PHONY: run build tidy migrate-up migrate-down

run:
	go run .

build:
	go build -o bin/go-pawcore .

tidy:
	go mod tidy

# goose is run through `go run`, so nothing needs to be installed.
GOOSE = go run github.com/pressly/goose/v3/cmd/goose@latest

# Applies schema and seed data (default admin: admin@example.com / admin).
migrate-up:
	$(GOOSE) -dir db/migrations postgres "$$DATABASE_URL" up

migrate-down:
	$(GOOSE) -dir db/migrations postgres "$$DATABASE_URL" down
