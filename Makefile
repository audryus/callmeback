BIN      := bin/callmeback
WEB      := web

.DEFAULT_GOAL := help
.PHONY: help install dev dev-api dev-web build build-web build-go run test test-go test-web lint clean

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-10s\033[0m %s\n",$$1,$$2}'

install: .env ## Install Go and npm dependencies
	go mod download
	cd $(WEB) && npm install && npx playwright install chromium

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

## ---- quality ---------------------------------------------------------
test: test-go test-web ## Run all tests

test-go: $(WEB)/dist
	go test -race ./...

test-web: ## Run the Playwright e2e tests (desktop + mobile)
	cd $(WEB) && npm test

lint: $(WEB)/dist ## Lint Go and frontend
	go vet ./...
	cd $(WEB) && npm run lint

clean: ## Remove build output
	rm -rf bin $(WEB)/dist

.env:
	cp .env.example .env
	@echo "created .env from .env.example: fill in the Supabase values"
