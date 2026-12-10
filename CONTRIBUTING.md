# Contributing to Go Ledger API

Thank you for your interest in contributing to **Go Ledger API**!

## Local Setup

### Prerequisites
- **Go 1.22+**
- **Docker & Docker Compose** (optional, for running PostgreSQL 15 and E2E/stress suites)

### Run & Verify Locally

1. Clone the repository:
   ```bash
   git clone https://github.com/GabrielPVCau/go-ledger-api.git
   cd go-ledger-api
   ```
2. Run the CI verification commands locally (matching [`.github/workflows/ci.yml`](./.github/workflows/ci.yml)):
   ```bash
   go vet ./...
   go test -race -v ./...
   go build ./...
   ```
3. (Optional) Start PostgreSQL and the API via Docker Compose and run concurrency/E2E runners:
   ```bash
   docker-compose up -d --build
   go run cmd/e2e_test/main.go
   go run cmd/stress_test/main.go
   ```

## Engineering Guidelines

- Preserve **Clean Architecture** boundaries across `internal/domain`, `internal/service`, `internal/repository/postgres`, and `internal/handler/http`.
- Never weaken transactional pessimistic locking (`SELECT ... FOR UPDATE`), deterministic lock ordering (`min(from, to)` first), or `int64` cent-precision invariants.
- Add or update unit tests (`*_test.go`) when modifying domain validation, handlers, service logic, or SQL repository behavior.

## Pull Request Process

1. Create a focused branch from `master` (e.g., `feat/...`, `fix/...`, `docs/...`).
2. Use clear commit prefixes (`feat:`, `fix:`, `docs:`, `ci:`, `test:`).
3. Ensure `go vet ./...`, `go test -race -v ./...`, and `go build ./...` pass before opening a PR.
4. Keep PRs concise and document **what** changed, **why**, and **how** it was verified.
