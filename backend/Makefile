SQLC          := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0
GOOSE         := go run github.com/pressly/goose/v3/cmd/goose@v3.30.2
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
AIR           := go run github.com/air-verse/air@v1.69.0
GOVULNCHECK   := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
DEADCODE      := go run golang.org/x/tools/cmd/deadcode@v0.54.0

IMAGE    ?= zeke-api
LOAD_ENV := set -a; if [ -f .env ]; then . ./.env; fi; set +a;

.PHONY: help dev build test test-short lint fmt deadcode check vuln generate db-up db-down \
	migrate-up migrate-down migrate-status migrate-new artist-create docker-build

help: ## List targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

dev: ## Run the API with live reload
	@$(LOAD_ENV) $(AIR)

build: ## Build binaries into bin/
	go build -trimpath -o bin/ ./cmd/...

test: ## Run all tests (integration tests need Docker)
	go test -race ./...

test-short: ## Run unit tests only
	go test -short ./...

lint: ## Run golangci-lint
	$(GOLANGCI_LINT) run

fmt: ## Format code
	$(GOLANGCI_LINT) fmt

deadcode: ## Fail on functions no command can reach
	@out="$$($(DEADCODE) ./...)" || exit 1; \
	out="$$(printf '%s' "$$out" | grep -v '^internal/database/dbtest/' || true)"; \
	if [ -n "$$out" ]; then echo "$$out"; exit 1; fi

check: lint test-short deadcode ## Fast checks to run before finishing a change

vuln: ## Check for known vulnerabilities
	$(GOVULNCHECK) ./...

generate: ## Regenerate sqlc code
	$(SQLC) generate

db-up: ## Start local Postgres and the mail catcher
	docker compose up -d --wait

db-down: ## Stop local services (data is kept)
	docker compose down

migrate-up: ## Apply pending migrations
	@$(LOAD_ENV) go run ./cmd/migrate up

migrate-down: ## Roll back one migration
	@$(LOAD_ENV) go run ./cmd/migrate down

migrate-status: ## Show migration status
	@$(LOAD_ENV) go run ./cmd/migrate status

migrate-new: ## Create a migration: make migrate-new name=add_slots
	@test -n "$(name)" || { echo "usage: make migrate-new name=<name>"; exit 1; }
	$(GOOSE) -s -dir internal/database/migrations create "$(name)" sql

artist-create: ## Invite an artist: make artist-create name="Ann Lee" email=ann@example.com
	@test -n "$$name" -a -n "$$email" || { echo 'usage: make artist-create name="<name>" email=<email>'; exit 1; }
	@$(LOAD_ENV) go run ./cmd/artist create "$$name" "$$email"

docker-build: ## Build the production image
	docker build -t $(IMAGE) .
