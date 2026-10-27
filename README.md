# GoLedger

A multi-user, double-entry financial ledger. The Go API and the web UI ship in
a single binary, backed by SQLite.

- **Ledger, not a spreadsheet.** Every posting has at least two entries and
  debits must equal credits, to the cent.
- **Multi-user by construction.** Users only ever see their own books; every
  query and mutation is scoped to the authenticated user.
- **Audit-friendly.** Posted transactions are never edited or deleted.
  Corrections are made with a reversing transaction.
- **Full stack in one process.** The SPA (HTML/CSS/vanilla JS) is embedded with
  `go:embed` and served by the API server; no Node toolchain is required.

## Features

- Chart of accounts across the five ledger categories (Asset, Liability, Equity,
  Revenue, Expense), multi-currency per user.
- Account management: create, rename, change currency/type while unused,
  deactivate, delete when it has no postings.
- Double-entry transaction builder with live debit/credit balance feedback.
- Reversals linked to the original transaction (`reversal_of_id`, one per
  transaction).
- Paginated, date-filtered transaction history with entry detail.
- Trial balance and income statement, grouped by currency.
- Amounts are validated and summed in integer cents; balances follow each
  account's normal direction (debits for assets/expenses, credits for the rest).
- JWT authentication with bcrypt password hashing and configurable expiry.
- Embedded web UI: sign in, dashboard with per-currency summaries and balances,
  account management, transaction entry, history and reports.

## Quick start

Requirements: Go 1.26+ (CGO enabled for the SQLite driver) and a C compiler.

```bash
cp .env.example .env          # then set JWT_SECRET to a long random string
go run ./cmd/server
```

`go run .` from the repository root starts the same application: both
entrypoints call `internal/app`, which holds the only copy of the boot logic.

Open <http://localhost:8080>, create an account, add a couple of ledger accounts
(for example *Cash* as an Asset and *Sales* as Revenue), then post a balanced
transaction.

Build a standalone binary instead:

```bash
go build -o goledger ./cmd/server
JWT_SECRET="$(openssl rand -hex 32)" ./goledger
```

## Configuration

Configuration is environment-only; `.env` is loaded when present.

| Variable | Default | Purpose |
| --- | --- | --- |
| `SERVER_PORT` | `8080` | HTTP port. |
| `DB_PATH` | `goledger.db` | SQLite database file. |
| `JWT_SECRET` | *required* | Signs and verifies tokens. The server refuses to start without it. |
| `JWT_EXPIRY_HOURS` | `24` | Token lifetime; must be a positive integer. |
| `CORS_ORIGIN` | *empty* | Single browser origin allowed to call the API. Empty means same-origin only, which is what the bundled app needs. |
| `GIN_MODE` | `release` | Set to `debug` for verbose Gin logging. |

## Docker

```bash
cp .env.example .env    # set JWT_SECRET, Docker Compose reads this file
docker compose up --build
```

The image runs as an unprivileged user with the SQLite file on the
`goledger-data` volume. The binary is built with CGO because
`mattn/go-sqlite3` is a C driver.

## Tests

```bash
gofmt -l .            # expect no output
go vet ./...
go test ./...         # unit + HTTP integration tests
go test -race ./...   # includes concurrent reversal and posting tests
```

The suite covers ledger arithmetic (cent exactness, float drift, multi-entry
postings), double-entry verification (unbalanced, currency mismatch, atomicity),
reversals (including concurrent attempts and inactive accounts), account
integrity locks, reports, auth, and handler error mapping. `internal/testutil`
builds an isolated, migrated SQLite database per test.

## API

All endpoints are JSON. Protected routes require `Authorization: Bearer <token>`.

| Method | Path | Notes |
| --- | --- | --- |
| `GET` | `/health` | Liveness probe. |
| `POST` | `/api/v1/auth/register` | `{name, email, password}`; duplicate email returns 409. |
| `POST` | `/api/v1/auth/login` | `{email, password}`; returns `{token}`. |
| `POST` | `/api/v1/accounts/` | Create an account. |
| `GET` | `/api/v1/accounts/` | Active accounts; add `?include_inactive=true` for all. |
| `GET` | `/api/v1/accounts/:id` | Account detail. |
| `PUT` | `/api/v1/accounts/:id` | Update name/type/currency/description/active state. |
| `DELETE` | `/api/v1/accounts/:id` | Soft-delete; 409 if the account has entries. |
| `GET` | `/api/v1/accounts/:id/balance` | Balance in the account's normal direction. |
| `POST` | `/api/v1/transactions/` | Post a balanced transaction. |
| `GET` | `/api/v1/transactions/` | `page`, `page_size` (max 100), `start_date`, `end_date`. |
| `GET` | `/api/v1/transactions/:id` | Transaction with its entries. |
| `POST` | `/api/v1/transactions/:id/reverse` | Post the mirror image; 409 if already reversed. |
| `GET` | `/api/v1/reports/trial-balance` | Debit/credit totals per account, per currency. |
| `GET` | `/api/v1/reports/income-statement` | Revenue minus expenses for `start_date`/`end_date`. |

Dates accept `YYYY-MM-DD` (whole day) or RFC3339 timestamps. For listings and
reports, `end_date` is inclusive of the whole day when given as a date.

Example flow:

```bash
BASE=http://localhost:8080
curl -s -X POST $BASE/api/v1/auth/register -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'

TOKEN=$(curl -s -X POST $BASE/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"secret123"}' | sed -E 's/.*"token":"([^"]+)".*/\1/')

CASH=$(curl -s -X POST $BASE/api/v1/accounts/ -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" -d '{"name":"Cash","type":"Asset"}' | sed -E 's/.*"id":"([^"]+)".*/\1/')

SALES=$(curl -s -X POST $BASE/api/v1/accounts/ -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" -d '{"name":"Sales","type":"Revenue"}' | sed -E 's/.*"id":"([^"]+)".*/\1/')

curl -s -X POST $BASE/api/v1/transactions/ -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" -d "{
    \"description\":\"Cash sale\",
    \"entries\":[
      {\"account_id\":\"$CASH\",\"type\":\"Debit\",\"amount\":125.50},
      {\"account_id\":\"$SALES\",\"type\":\"Credit\",\"amount\":125.50}
    ]
  }"

curl -s $BASE/api/v1/reports/trial-balance -H "Authorization: Bearer $TOKEN"
```

## Ledger rules

1. **Balanced postings.** A transaction needs at least two entries, valid
   `Debit`/`Credit` sides, positive amounts and total debits equal to total
   credits. Amounts must be whole cents (maximum 10,000,000,000,000 per entry).
2. **One currency per transaction.** Every referenced account must share the same
   currency; amounts are never converted implicitly.
3. **Entries are immutable.** There is no update or delete endpoint for
   postings. Use a reversal, which posts the mirror image and leaves the
   original intact.
4. **One reversal per transaction.** Enforced inside a single database
   transaction plus a unique index on `reversal_of_id`.
5. **Account history is protected.** Once an account has entries its type and
   currency are locked, and the account cannot be deleted. Deactivate it instead
   so it stops appearing in pickers.
6. **Balances are derived, never stored.** They are computed from entries in
   integer cents and expressed in the account's normal direction.

## Architecture

```
cmd/server            application entrypoint (config validation, migrations, server)
internal/api/routes   Gin router, embedded SPA, middleware wiring
internal/api/handlers HTTP request/response layer and service interfaces
internal/api/middleware auth, CORS, security headers, body-size limit
internal/models       GORM models, UUID primary keys, account/entry types
internal/services     ledger, account, transaction, report and auth logic
pkg/database          SQLite connection and migrations
pkg/utils             money <-> cents helpers
web/                   embedded single-page frontend (go:embed)
```

SQLite is configured with a single connection because it allows one writer at a
time; concurrent posts and reversal attempts serialise instead of surfacing
`database is locked`.

## Operational notes

- **SQLite** keeps deployment to one file. Back up `DB_PATH` (and its `-wal`/
  `-shm` siblings while running).
- **Sessions** are JWTs stored in `localStorage` by the UI. The API is stateless,
  so a stolen token is valid until it expires. Keep `JWT_EXPIRY_HOURS` short and
  serve the app over HTTPS.
- **No refresh tokens, password reset, email verification or teams/roles yet.**
  Users have private books; there is no sharing or organisation model.
- CORS is closed by default; set `CORS_ORIGIN` only when you build a separate
  frontend on another origin.
