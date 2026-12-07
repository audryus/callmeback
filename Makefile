# Load .env when it exists, so make migrate-* sees CALLMEBACK_DATABASE_URL.
ifneq (,$(wildcard .env))
    include .env
    export
endif

BIN      := bin/callmeback
WEB      := web
MIGRATIONS_DIR := postgres/migration
# The database is shared with other apps: callmeback keeps its own goose
# table (postgres.MigrationTable).
GOOSE    := goose -table public.callmeback_goose_db_version -dir $(MIGRATIONS_DIR)

.DEFAULT_GOAL := help
.PHONY: help install deps dev dev-api air dev-web build build-web build-go run test test-go test-web test-stack bench escape lint clean check-db migrate migrate-up migrate-down migrate-status migrate-create sqlc

help: ## Show targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-15s\033[0m %s\n",$$1,$$2}'

install: .env ## Install Go and npm dependencies
	go mod download
	cd $(WEB) && npm install && npx playwright install chromium

deps: ## Install the dev tools (goose, sqlc, air)
	go install github.com/pressly/goose/v3/cmd/goose@latest
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	go install github.com/air-verse/air@latest

# go:embed needs web/dist to exist, even before the first frontend build.
$(WEB)/dist:
	mkdir -p $@ && touch $@/.gitkeep

## ---- dev -------------------------------------------------------------
dev: $(WEB)/dist ## Run Go API + Vite dev server (:5173, proxies /api) together
	@trap 'kill 0' INT TERM EXIT; \
	go run ./cmd/server & \
	cd $(WEB) && npm run dev

dev-api: $(WEB)/dist ## Run only the Go API
	go run ./cmd/server

air: build-web ## Build the frontend once, then run the Go API with hot reload (air)
	air

dev-web: ## Run only the Vite dev server
	cd $(WEB) && npm run dev

## ---- build -----------------------------------------------------------
build: build-web build-go ## Build the single binary with the embedded frontend

build-web:
	cd $(WEB) && npm run build

build-go: $(WEB)/dist
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/server

run: build ## Build and run the production binary
	./$(BIN)

## ---- database ------------------------------------------------------
check-db:
	@if [ -z "$(CALLMEBACK_DATABASE_URL)" ]; then echo "error: CALLMEBACK_DATABASE_URL is not set (.env)"; exit 1; fi

migrate: check-db ## Apply pending migrations with the binary's embedded copy (what a deploy runs)
	go run ./cmd/server migrate

migrate-up: check-db ## Apply pending migrations (goose CLI)
	@$(GOOSE) postgres "$(CALLMEBACK_DATABASE_URL)" up

migrate-down: check-db ## Revert the last migration
	@$(GOOSE) postgres "$(CALLMEBACK_DATABASE_URL)" down

migrate-status: check-db ## Show the state of each migration
	@$(GOOSE) postgres "$(CALLMEBACK_DATABASE_URL)" status

migrate-create: ## Create a migration: make migrate-create name=add_x
	@if [ -z "$(name)" ]; then echo "error: give a name: make migrate-create name=add_x"; exit 1; fi
	@$(GOOSE) -s create $(name) sql

sqlc: ## Generate Go from postgres/query/*.sql
	sqlc generate

## ---- quality ---------------------------------------------------------
test: test-go test-web test-stack ## Run all tests

test-go: $(WEB)/dist
	go test -race ./...

test-web: ## Run the Playwright e2e tests (desktop + mobile)
	cd $(WEB) && npm test

test-stack: build-web ## Playwright on the real binary and test database: send to /c/, see it in the inspector
	@if [ -z "$$CALLMEBACK_TEST_DATABASE_URL" ]; then echo "test-stack: CALLMEBACK_TEST_DATABASE_URL is not set, skipped"; exit 0; fi; \
	CALLMEBACK_DATABASE_URL="$$CALLMEBACK_TEST_DATABASE_URL" go run ./cmd/server migrate && \
	cd $(WEB) && npx playwright test -c playwright.stack.config.ts

## ---- performance -----------------------------------------------------
BENCH ?= .
bench: ## Go benchmarks with allocations: make bench [BENCH=Capture] (postgres ones need the test database)
	go test -run='^$$' -bench='$(BENCH)' -benchmem ./...

escape: ## What our code moves to the heap (escape analysis), generated sqlc code left out
	@go build -gcflags='-m' ./... 2>&1 | grep -E 'escapes to heap|moved to heap' | grep -vE '\.sql\.go|/db\.go|/models\.go' | sort -u

lint: $(WEB)/dist ## Lint Go and frontend
	go vet ./...
	cd $(WEB) && npm run lint

clean: ## Remove build output
	rm -rf bin $(WEB)/dist

.env:
	cp .env.example .env
	@echo "created .env from .env.example: fill in the Supabase values"
