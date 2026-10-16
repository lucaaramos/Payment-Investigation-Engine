.PHONY: help build run test test-integration test-coverage lint fmt vet migrate-up migrate-down seed docker-up docker-down docker-logs ci

# Default target
help:
	@echo "Payment Investigation Engine - Available commands:"
	@echo ""
	@echo "  build              Build the application"
	@echo "  run                Run the application locally"
	@echo "  test               Run unit tests"
	@echo "  test-integration   Run integration tests (requires PostgreSQL)"
	@echo "  test-coverage      Run tests with coverage report"
	@echo "  lint               Run golangci-lint"
	@echo "  fmt                Format code with gofmt"
	@echo "  vet                Run go vet"
	@echo "  migrate-up         Run database migrations up"
	@echo "  migrate-down       Run database migrations down"
	@echo "  seed               Seed database with test data"
	@echo "  docker-up          Start Docker Compose services"
	@echo "  docker-down        Stop Docker Compose services"
	@echo "  docker-logs        Show Docker Compose logs"
	@echo "  ci                 Run full CI pipeline locally"
	@echo ""

build:
	CGO_ENABLED=0 go build -o bin/api ./cmd/api

run:
	go run ./cmd/api

test:
	go test -v -race -count=1 ./internal/...

test-integration:
	go test -v -race -count=1 -tags=integration ./tests/...

test-coverage:
	go test -v -race -count=1 -coverprofile=coverage.out ./internal/...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .
	goimports -w .

vet:
	go vet ./...

migrate-up:
	docker compose exec -T postgres psql -U postgres -d payment_investigation -f /docker-entrypoint-initdb.d/000001_initial_schema.sql

migrate-down:
	@echo "Rollback migrations manually if needed"

seed:
	go run ./scripts/seed

docker-up:
	docker compose up -d

docker-down:
	docker compose down -v

docker-logs:
	docker compose logs -f

ci: fmt vet lint test
	@echo "CI pipeline completed successfully"

# Development helpers
dev: docker-up
	@echo "Waiting for services to be ready..."
	@sleep 5
	@make run

dev-down: docker-down

# Generate mocks (if using mockery)
mocks:
	mockery --all --output=internal/mocks --outpkg=mocks

# Download dependencies
deps:
	go mod download
	go mod tidy
	go mod verify

# Check for vulnerabilities
vuln:
	govulncheck ./...

# Run all checks before commit
pre-commit: fmt vet lint test
	@echo "Pre-commit checks passed"