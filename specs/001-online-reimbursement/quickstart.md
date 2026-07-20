# Quickstart: Online Reimbursement System

## Prerequisites

- Docker + Docker Compose
- Go 1.22+ (only for running tests / local dev outside containers)

## Run the stack

```bash
cp .env.example .env          # set DB password, session secret, SMTP relay (or leave Mailpit defaults)
docker compose up --build
```

Compose starts: `db` (Postgres 16) → migrations from `database-admin/migrations/` + seed (`database-admin/seed/`: admin user, threshold 10,000 THB) → `app` (Go binary serving on http://localhost:8080). For local dev without the company SMTP relay, the compose override runs Mailpit at http://localhost:8025 to view sent mail.

## First login

1. Sign in as the seeded admin (credentials printed by the seed step / in `.env`).
2. Admin → Users: create a finance user, a manager (e.g. Bob), and a requester (e.g. Alice) with Bob as manager.
3. Log in as Alice → New Request → add line items → Submit.
4. Log in as Bob → Approvals queue → approve. Over 10,000 THB it moves to finance; at or under it is Approved.
5. Finance: approve (if awaiting), Exports → Payment Run CSV, then Mark Paid.
6. Any request detail page shows the full audit trail.

## Tests

```bash
cd backend
go test ./...                                   # domain + handler tests
go test -tags integration ./internal/store/...  # needs Postgres: docker compose up db
```

## Layout

- `backend/` — Go module (see plan.md for package map)
- `frontend/` — templates, static assets (htmx), locale catalogs (embedded into the binary; disk-reload in dev mode)
- `database-admin/` — migrations incl. audit-immutability trigger/grants, roles.sql, seed data
