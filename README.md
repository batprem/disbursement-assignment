# Online Reimbursement (เบิกจ่าย) System

A small internal web app that replaces a paper + LINE reimbursement process with
a structured request → approval → payment workflow, an immutable audit trail, and
a month-end payment-run export. Built as a server-rendered Go + HTMX monolith on
PostgreSQL 16, deployable with Docker Compose.

Feature spec and design live under `specs/001-online-reimbursement/`; the
canonical glossary is `CONTEXT.md`; architecture decisions are in `docs/adr/`.

## What it does

- **Requests & line items** — a Requester drafts a request with line items
  (description, category, quantity, unit price in THB), the total is computed
  automatically, then submits it, which locks it and routes it for approval.
- **Two-tier approval** — the Requester's Manager approves or rejects; requests
  whose total exceeds the Finance Threshold (default 10,000 THB) then require a
  second, Finance approval. No one can approve their own request.
- **Payment run** — Finance downloads a CSV of approved, not-yet-paid requests
  (filterable by date range) and marks each request paid.
- **Notifications** — approvers get an in-app pending queue plus email when a
  request reaches them; requesters are emailed on approve/reject/paid.
- **Immutable audit trail** — every state change is recorded with actor, action,
  timestamp, and reason; the audit table is append-only (DB-enforced, ADR-0002).
- **Administration** — the Admin manages users and roles, assigns each
  Requester's Manager, sets the Finance Threshold, and — for stuck requests —
  reassigns the approver or forces a status change (always with a mandatory,
  audit-logged reason). The Admin cannot edit a request's line items or amounts.
- **Localization** — full Thai/English UI with a per-user language toggle;
  notification emails follow the recipient's language.

## Roles

| Role | Can do |
|---|---|
| Requester | Create, edit, submit, withdraw, cancel their own requests |
| Manager | Everything a requester can, plus approve/reject requests routed to them |
| Finance | Approve above-threshold requests, mark paid, export the payment run |
| Admin | Manage users, set the threshold, reassign approvers, force statuses |

Each user holds exactly one role. Requesters and Managers have an assigned
approving Manager (unless they are at the top of the chain).

## Quickstart (Docker Compose)

Prerequisites: Docker + Docker Compose.

```bash
cp .env.example .env
# edit .env and set SESSION_SECRET to a long random string
docker compose up --build
```

Compose starts four services:

- **db** — PostgreSQL 16, with `database-admin/seed/` applied on first boot.
- **migrate** — runs `database-admin/migrations/` (golang-migrate) to build the schema.
- **app** — the Go server on http://localhost:8080.
- **mailpit** — local mail capture; open http://localhost:8025 to read sent email.
  Replace `SMTP_HOST`/`SMTP_PORT` with the company relay in production.

Once up, sign in at http://localhost:8080/login with the seeded admin:

- **username:** `admin`
- **password:** `admin1234`  *(pilot seed only — change in production)*

As admin, create the Managers, Finance users, and Requesters you need (assigning
each Requester's Manager), then sign in as those users to exercise the flow. The
Finance Threshold starts at 10,000 THB and is editable under **Admin → Settings**.

## Folder layout

```
backend/            Go module (single module, path "disbursement")
  cmd/server/       main: config, DB pool, sessions, router, graceful shutdown
  internal/
    domain/         entities + pure business rules (no DB/HTTP) — unit-tested
    store/          PostgreSQL persistence (pgx); one tx per state change + audit
    web/            chi router, session/CSRF/auth middleware, page handlers
    render/         html/template renderer (+ THB formatting)
    i18n/           go-i18n bundle loader
    export/         payment-run CSV writer
    notify/         SMTP sender + message templates
frontend/           server-rendered assets (not a separate app)
  templates/        layout + page templates + partials (HTMX fragments)
  locales/          en.toml / th.toml message catalogs
  static/           app.css + vendored htmx.min.js
database-admin/     migrations/ (golang-migrate), roles.sql, seed/
specs/              feature spec, data model, contracts, quickstart, research
docs/adr/           architecture decision records
```

## Running the tests

The backend test suite runs entirely in-memory — no database required. Handler
tests drive the real HTTP handlers and domain rules against an in-memory fake
store (`internal/web/fakestore_test.go`), so `go test` is fast and hermetic.

```bash
cd backend
go build ./...
go vet ./...
go test ./...
```

A small number of store-level integration tests exercising the audit-immutability
trigger require a real PostgreSQL and are skipped automatically when no
`DATABASE_URL` is set.

## Development notes

- Run the server outside Compose with `DEV_MODE=true` to reload templates and
  locale catalogs from `frontend/` on every request. Point `FRONTEND_DIR` at the
  `frontend/` directory (defaults to `../frontend` when run from `backend/`).
- Money is stored as `BIGINT` satang (1 THB = 100 satang) end to end, so totals
  and the threshold comparison are always exact.
- All POST forms carry a CSRF token (synchronizer-token pattern); role and
  ownership are enforced in middleware and re-checked in the store.

## Workflow (this project)

- Work is tracked on the JIRA board (project **SS**), not in `tasks.md`. Move a
  task to **In Progress** before starting and to **In Review** when done — only a
  human moves a task to **Done**.
- Branches use the `grill-me/` prefix; open a PR against `main` for review.
