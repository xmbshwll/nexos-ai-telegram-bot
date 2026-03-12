.PHONY: build run test clean fmt lint docker-build docker-run docker-stop help migrate-up migrate-down

BINARY_NAME=bot
DOCKER_IMAGE=telegram-bot
DOCKER_CONTAINER=telegram-bot
DB_DRIVER?=sqlite
DB_PATH?=bot.db
DB_HOST?=localhost
DB_PORT?=5432
DB_NAME?=bot
DB_USER?=botuser
DB_PASSWORD?=secret

# Database URL for migrations
ifeq ($(DB_DRIVER),sqlite)
	MIGRATE_DB_URL=sqlite://$(DB_PATH)
else ifeq ($(DB_DRIVER),postgres)
	MIGRATE_DB_URL=postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable
else ifeq ($(DB_DRIVER),mysql)
	MIGRATE_DB_URL=mysql://$(DB_USER):$(DB_PASSWORD)@tcp($(DB_HOST):$(DB_PORT))/$(DB_NAME)
endif

help:
	@echo "Available targets:"
	@echo "  build        - Build the Go binary"
	@echo "  run          - Run the bot locally (requires TELEGRAM_BOT_TOKEN)"
	@echo "  test         - Run tests"
	@echo "  clean        - Remove built binary"
	@echo "  fmt          - Format Go code"
	@echo "  lint         - Run linter (golangci-lint)"
	@echo "  deps         - Download dependencies"
	@echo "  docker-build - Build Docker image"
	@echo "  docker-run   - Run Docker container"
	@echo "  docker-stop  - Stop Docker container"
	@echo "  migrate-up   - Run database migrations up (requires migrate CLI)"
	@echo "  migrate-down - Rollback database migrations (requires migrate CLI)"
	@echo "  help         - Show this help"

build:
	go build -o $(BINARY_NAME) .

run:
	@if [ -z "$(TELEGRAM_BOT_TOKEN)" ]; then \
		echo "Error: TELEGRAM_BOT_TOKEN is not set"; \
		echo "Usage: TELEGRAM_BOT_TOKEN=your_token make run"; \
		exit 1; \
	fi
	go run .

test:
	go test -v ./...

clean:
	rm -f $(BINARY_NAME)

fmt:
	go fmt ./...

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run --config .golangci.yml; \
	else \
		echo "golangci-lint not installed. Install from https://golangci-lint.run/usage/install/"; \
	fi

deps:
	go mod download
	go mod tidy

docker-build:
	docker build -t $(DOCKER_IMAGE) .

docker-run:
	@if [ -z "$(TELEGRAM_BOT_TOKEN)" ]; then \
		echo "Error: TELEGRAM_BOT_TOKEN is not set"; \
		echo "Usage: TELEGRAM_BOT_TOKEN=your_token make docker-run"; \
		exit 1; \
	fi
	docker run -d --name $(DOCKER_CONTAINER) -e TELEGRAM_BOT_TOKEN=$(TELEGRAM_BOT_TOKEN) $(DOCKER_IMAGE)

docker-stop:
	docker stop $(DOCKER_CONTAINER) || true
	docker rm $(DOCKER_CONTAINER) || true

migrate-up:
	@if command -v migrate >/dev/null 2>&1; then \
		migrate -path db/migrations -database "$(MIGRATE_DB_URL)" up; \
	else \
		echo "migrate not installed. Install from https://github.com/golang-migrate/migrate/tree/master/cmd/migrate"; \
		echo "brew install golang-migrate"; \
	fi

migrate-down:
	@if command -v migrate >/dev/null 2>&1; then \
		migrate -path db/migrations -database "$(MIGRATE_DB_URL)" down; \
	else \
		echo "migrate not installed. Install from https://github.com/golang-migrate/migrate/tree/master/cmd/migrate"; \
		echo "brew install golang-migrate"; \
	fi
