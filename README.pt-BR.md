[🇺🇸 English](README.md) · [🇧🇷 Português](README.pt-BR.md)

# Ledger System — API Financeira de Alta Concorrência

[![CI](https://github.com/GabrielPVCau/go-ledger-api/actions/workflows/ci.yml/badge.svg)](https://github.com/GabrielPVCau/go-ledger-api/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.22-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

> 🏆 **Projeto focado em Engenharia de Software, Consistência ACID e Segurança em Concorrência.**

## 📖 Sobre

Este projeto é uma implementação de referência de um **Sistema de Ledger (Contabilidade)** capaz de processar transações financeiras concorrentes com **Zero Race Conditions**.

O objetivo principal não é apenas mover dinheiro, mas garantir que o dinheiro nunca seja criado ou destruído, mesmo quando dezenas de requisições disputam a mesma conta simultaneamente. Os saldos são armazenados em **centavos (`int64`)** para evitar erros de ponto flutuante, e a consistência é garantida no banco de dados com **Pessimistic Locking** e ordenação determinística de locks.

---

## 🏗️ Arquitetura & Tech Stack

O projeto segue os princípios da **Clean Architecture** para garantir desacoplamento e testabilidade entre transporte HTTP, regras de negócio, domínio e persistência:

- **Linguagem:** Go `1.22` (Standard Library `database/sql` + router `chi/v5`)
- **Banco de Dados:** PostgreSQL 15 (`postgres:15-alpine`, driver `lib/pq`)
- **Infraestrutura:** Docker & Docker Compose (build multi-stage em Alpine)
- **Design Patterns:** Clean Architecture, Repository Pattern, Dependency Injection, Pessimistic Locking

### Estrutura do Projeto

```text
├── cmd/
│   ├── api/           # Ponto de entrada do servidor HTTP (POST /transfer)
│   ├── e2e_test/      # Testes ponta a ponta de casos de borda
│   └── stress_test/   # Teste de estresse com 50 workers simultâneos
├── internal/
│   ├── domain/        # Entidades Account e Transfer, erros de domínio
│   ├── handler/http/  # Handler Chi e mapeamento de erros para HTTP
│   ├── repository/postgres/ # Repositório transacional PostgreSQL
│   └── service/       # Validações e orquestração do Ledger
└── migrations/
    └── 001_initial_schema.sql # Schema de accounts e transfers + dados iniciais
```

### Arquitetura & Fluxo Transacional

```mermaid
sequenceDiagram
    autonumber
    participant C as Cliente
    participant H as HTTP Handler<br/>(internal/handler/http)
    participant S as Ledger Service<br/>(internal/service)
    participant R as Account Repository<br/>(internal/repository/postgres)
    participant DB as PostgreSQL 15

    C->>H: POST /transfer {from, to, amount}
    H->>S: Transfer(ctx, fromID, toID, amount)
    Note over S: Valida amount > 0<br/>e fromID != toID
    S->>R: TransferTx(ctx, transfer)
    R->>DB: BEGIN
    Note over R: Ordenação determinística:<br/>bloqueia min(from, to) primeiro
    R->>DB: SELECT id FROM accounts WHERE id = $1 FOR UPDATE (firstID)
    R->>DB: SELECT id FROM accounts WHERE id = $1 FOR UPDATE (secondID)
    R->>DB: SELECT balance FROM accounts WHERE id = fromID
    alt saldo < amount
        R-->>S: domain.ErrInsufficientFunds
        R->>DB: ROLLBACK
        S-->>H: ErrInsufficientFunds
        H-->>C: 422 Unprocessable Entity
    else saldo suficiente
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

## 🛡️ O Diferencial: Estratégia de Concorrência & Segurança

A parte crítica de qualquer sistema financeiro é evitar **Race Conditions** e **Deadlocks**.

### 1. Pessimistic Locking (ACID)
As transferências executam dentro de uma única transação SQL (`BeginTx`) usando `SELECT id FROM accounts WHERE id = $1 FOR UPDATE`. Isso garante que, enquanto uma transação estiver ativa, nenhuma outra possa modificar as linhas bloqueadas até o `COMMIT` ou `ROLLBACK`. As constraints `CHECK (balance >= 0)` e `CHECK (amount > 0)` no PostgreSQL atuam como camada extra de proteção.

### 2. Prevenção de Deadlocks (Ordenação Determinística)
Para evitar que a Transação A trave a conta 1 esperando a 2 e a Transação B trave a conta 2 esperando a 1, os IDs são sempre ordenados deterministicamente, bloqueando **o menor ID primeiro**.

```go
// internal/repository/postgres/account.go

// 1. Prevenção de Deadlocks: Ordenação Determinística
firstID, secondID := transfer.FromAccountID, transfer.ToAccountID
if firstID > secondID {
    firstID, secondID = secondID, firstID
}

// 2. Lock Pessimista (SELECT ... FOR UPDATE)
if err := r.lockAccount(ctx, tx, firstID); err != nil {
    return err
}
if err := r.lockAccount(ctx, tx, secondID); err != nil {
    return err
}
```

---

## 📡 Referência da API

### `POST /transfer`

Realiza uma transferência de valor inteiro (em centavos) entre duas contas.

**Requisição**
```json
{
  "from": 1,
  "to": 2,
  "amount": 100
}
```

**Respostas**
- `200 OK` — `{"status": "transfer successful"}`
- `400 Bad Request` — JSON inválido, valor não positivo (`ErrInvalidAmount`) ou conta de origem igual à de destino (`ErrSameAccount`)
- `404 Not Found` — Conta de origem ou destino inexistente (`ErrAccountNotFound`)
- `422 Unprocessable Entity` — Saldo insuficiente na conta de origem (`ErrInsufficientFunds`)

---

## 🚀 Como Rodar

### Pré-requisitos
- Docker & Docker Compose
- Go `1.22+` (opcional, para rodar os testes de estresse/E2E ou compilar localmente)

### 1. Iniciar Banco de Dados e API
Suba o PostgreSQL 15 (já populado com Alice = `10000` centavos e Bob = `0` centavos) e a API em `http://localhost:8080`:

```bash
make up
# ou
docker-compose up -d --build
```

### 2. Rodar Testes de Estresse (Prova de Fogo)
Executa **50 workers simultâneos** realizando 20 transferências bidirecionais cada (**1.000 transferências** entre a Conta 1 e a Conta 2):

```bash
go run cmd/stress_test/main.go
```

✅ **Resultado Esperado:** O saldo total somado da Conta 1 + Conta 2 permanece inalterado (`10000` centavos), comprovando consistência contábil sem deadlocks.

### 3. Rodar Testes de Ponta a Ponta (Edge Cases)
Valida se a API rejeita valores negativos, saldo insuficiente e contas inexistentes, além de confirmar transferências válidas:

```bash
go run cmd/e2e_test/main.go
```

### 4. Verificação Local (Checks do CI)
```bash
go vet ./...
go build ./...
```

---

## ✅ Resultados Alcançados
- [x] **Robustez:** 50 workers concorrentes testados sem falhas, race conditions ou deadlocks.
- [x] **Segurança ACID:** Transações com `SELECT ... FOR UPDATE`, constraints `CHECK` no PostgreSQL e registro de auditoria em `transfers`.
- [x] **Tratamento HTTP:** Mapeamento explícito de erros `400`, `404`, `422` e `500`.
- [x] **Qualidade:** Código validado automaticamente via GitHub Actions (`go vet ./...` e `go build ./...`).

---

Desenvolvido por **Gabriel Cau** · Licenciado sob a [MIT License](LICENSE).
