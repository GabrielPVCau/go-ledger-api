# Security Policy

## Supported Versions

Security fixes are applied to the active `master` branch.

## Reporting a Vulnerability

Please **do not** open a public GitHub issue with exploit details for a suspected security vulnerability.

Instead, report vulnerabilities privately via:
- **GitHub Security Advisories:** use *Report a vulnerability* under the repository's **Security** tab (when enabled), or
- **Direct contact:** reach out to the maintainer via [GitHub (@GabrielPVCau)](https://github.com/GabrielPVCau) or [LinkedIn](https://www.linkedin.com/in/gabrielcau/).

Please include:
- A clear description of the vulnerability and affected package (e.g., `internal/handler/http`, `internal/service`, `internal/repository/postgres`, `migrations/`)
- Minimal reproduction steps or request payload
- Potential impact on ledger consistency, concurrency safety, or input validation

You can expect an initial acknowledgment within 72 hours.

## Financial & Concurrency Security Posture

- **ACID & Pessimistic Locking:** Monetary transfers execute inside database transactions with `SELECT ... FOR UPDATE` and deterministic lock ordering to prevent race conditions and deadlocks.
- **Schema & Domain Guards:** Integer cent (`int64`) balances, non-positive/same-account validation (`internal/service`), and PostgreSQL `CHECK (balance >= 0)` / `CHECK (amount > 0)` constraints prevent negative balances and precision drift.
- **No Real Secrets or Credentials:** Local development and `docker-compose.yml` use synthetic seed data and local demo credentials only; never commit production database credentials or `.env` files.
