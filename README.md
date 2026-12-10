[🇺🇸 English](README.md) · [🇧🇷 Português](README.pt-BR.md)

# Ledger System — High-Concurrency Financial API

[![CI](https://github.com/GabrielPVCau/go-ledger-api/actions/workflows/ci.yml/badge.svg)](https://github.com/GabrielPVCau/go-ledger-api/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.22-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

> 🏆 **Reference implementation focused on Software Engineering, ACID Consistency, and Concurrency Safety.**

## 📖 Overview

**Go Ledger API** is a reference financial **Ledger System** designed to process concurrent monetary transfers with **zero race conditions**.

The primary goal is not just moving funds between accounts, but guaranteeing that money is never created or destroyed—even when dozens of concurrent workers contend for the same accounts simultaneously. Balances are stored in **cents (`int64`)** to avoid floating-point precision errors, and consistency is enforced at the database layer via transactional pessimistic locking and deterministic lock ordering.

---

## 🏗️ Architecture & Tech Stack

The project follows **Clean Architecture** principles to keep transport, business rules, domain models, and persistence decoupled and testable:

- **Language:** Go `1.22` (Standard Library `database/sql` + `chi/v5` router)
- **Database:** PostgreSQL 15 (`postgres:15-alpine`, `lib/pq` driver)
- **Infrastructure:** Docker & Docker Compose (multi-stage Alpine build)
- **Patterns:** Clean Architecture, Repository Pattern, Dependency Injection, Pessimistic Locking

### Project Structure

```text
├── cmd/
│   ├── api/           # HTTP server entrypoint (POST /transfer)
│   ├── e2e_test/      # End-to-end edge-case test runner
│   └── stress_test/   # 50-worker concurrent stress test runner
├── internal/
│   ├── domain/        # Account & Transfer models, domain errors
│   ├── handler/http/  # Chi HTTP handler & error-to-status mapping
│   ├── repository/postgres/ # Transactional PostgreSQL repository
│   └── service/       # Ledger business validation & orchestration
└── migrations/
    └── 001_initial_schema.sql # Accounts & transfers schema + seed data
```

### Architecture & Transaction Flow

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant H as HTTP Handler<br/>(internal/handler/http)
    participant S as Ledger Service<br/>(internal/service)
    participant R as Account Repository<br/>(internal/repository/postgres)
    participant DB as PostgreSQL 15

    C->>H: POST /transfer {from, to, amount}
    H->>S: Transfer(ctx, fromID, toID, amount)
    Note over S: Validate amount > 0<br/>and fromID != toID
    S->>R: TransferTx(ctx, transfer)
    R->>DB: BEGIN
    Note over R: Deterministic ordering:<br/>lock min(from, to) first
    R->>DB: SELECT id FROM accounts WHERE id = $1 FOR UPDATE (firstID)
    R->>DB: SELECT id FROM accounts WHERE id = $1 FOR UPDATE (secondID)
    R->>DB: SELECT balance FROM accounts WHERE id = fromID
    alt balance < amount
        R-->>S: domain.ErrInsufficientFunds
        R->>DB: ROLLBACK
        S-->>H: ErrInsufficientFunds
        H-->>C: 422 Unprocessable Entity
    else sufficient funds
        R->>DB: UPDATE accounts SET balance = balance - amount (fromID)
        R->>DB: UPDATE accounts SET balance = balance + amount (toID)
        R->>DB: INSERT INTO transfers (from_account_id, to_account_id, amount)
        R->>DB: COMMIT
        R-->>S: nil
        S-->>H: nil
        H-->>C: 200 OK {"status": "transfer successful"}
    end
```

---

## 🛡️ Concurrency & Safety Strategy

The hardest problem in any financial ledger is preventing **Race Conditions** and **Deadlocks** under concurrent load.

### 1. Pessimistic Locking (ACID)
Transfers run inside a single SQL transaction (`BeginTx`) using `SELECT id FROM accounts WHERE id = $1 FOR UPDATE`. Once locked, no concurrent transaction can read-modify-write the locked account rows until the active transaction commits or rolls back. Database-level `CHECK (balance >= 0)` and `CHECK (amount > 0)` constraints act as a final safety net.

### 2. Deterministic Lock Ordering (Deadlock Prevention)
If Transaction A locks Account 1 and waits for Account 2 while Transaction B locks Account 2 and waits for Account 1, PostgreSQL encounters a deadlock. To prevent circular waits, IDs are always sorted deterministically so the **lower account ID is locked first**.

```go
// internal/repository/postgres/account.go

// 1. Sort Account IDs to prevent Deadlocks
firstID, secondID := transfer.FromAccountID, transfer.ToAccountID
if firstID > secondID {
    firstID, secondID = secondID, firstID
}

// 2. Acquire row-level pessimistic locks in deterministic order
if err := r.lockAccount(ctx, tx, firstID); err != nil {
    return err
}
if err := r.lockAccount(ctx, tx, secondID); err != nil {
    return err
}
```

---

## 📡 API Reference

### `POST /transfer`

Transfers an integer amount (in cents) from one account to another.

**Request**
```json
{
  "from": 1,
  "to": 2,
  "amount": 100
}
```

**Responses**
- `200 OK` — `{"status": "transfer successful"}`
- `400 Bad Request` — Invalid JSON body, non-positive amount (`ErrInvalidAmount`), or same source/destination account (`ErrSameAccount`)
- `404 Not Found` — Source or destination account does not exist (`ErrAccountNotFound`)
- `422 Unprocessable Entity` — Sender has insufficient balance (`ErrInsufficientFunds`)

---

## 🚀 Getting Started

### Prerequisites
- Docker & Docker Compose
- Go `1.22+` (optional, for running stress/E2E tests or building locally)

### 1. Start Database & API
Spin up PostgreSQL 15 (auto-seeded with Alice = `10000` cents, Bob = `0` cents) and the Go API on `http://localhost:8080`:

```bash
make up
# or
docker-compose up -d --build
```

### 2. Run the Concurrency Stress Test
Simulates **50 concurrent workers** executing 20 bidirectional transfers each (**1,000 total transfers** between Account 1 and Account 2):

```bash
go run cmd/stress_test/main.go
```

✅ **Expected Result:** Total system balance across Account 1 + Account 2 remains invariant (`10000` cents), confirming zero lost updates and zero deadlocks.

### 3. Run End-to-End Edge-Case Tests
Validates rejection of negative amounts, insufficient funds, non-existent accounts, and execution of valid transfers:

```bash
go run cmd/e2e_test/main.go
```

### 4. Local Verification (CI Checks)
```bash
go vet ./...
go build ./...
```

---

## ✅ Key Highlights
- [x] **Concurrency Safety:** Tested against 50 concurrent workers performing bidirectional transfers with zero race conditions or deadlocks.
- [x] **ACID & Schema Guards:** `SELECT ... FOR UPDATE` transactions backed by PostgreSQL `CHECK` constraints and an immutable `transfers` audit log.
- [x] **Explicit HTTP Error Mapping:** Clean separation of `400`, `404`, `422`, and `500` domain responses.
- [x] **CI Pipeline:** Automated `go vet ./...` and `go build ./...` checks via GitHub Actions.

---

Developed by **Gabriel Cau** · Licensed under the [MIT License](LICENSE).
