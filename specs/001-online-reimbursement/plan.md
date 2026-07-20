# Implementation Plan: Online Reimbursement (เบิกจ่าย) System

**Branch**: `grill-me/001-online-reimbursement` | **Date**: 2026-07-21 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/001-online-reimbursement/spec.md`

## Summary

Replace the paper + LINE reimbursement process with a small internal web app: requesters draft and submit line-itemed Requests; managers approve; finance additionally approves above a configurable 10,000 THB threshold, marks Approved requests Paid, and exports a month-end CSV payment run; every state change lands in a DB-enforced append-only audit trail. Per ADR-0001/0002: a single Go binary serving server-rendered HTML with HTMX, PostgreSQL storage, deployed with Docker Compose on an internal VM. UI is bilingual TH/EN (FR-022).

## Technical Context

**Language/Version**: Go 1.22+ (single module in `backend/`)
**Primary Dependencies**: chi (router), html/template (server rendering), HTMX (vendored JS asset in `frontend/`), alexedwards/scs (sessions), golang.org/x/crypto/bcrypt (passwords), golang-migrate (migrations from `database-admin/`), nicksnyder/go-i18n (TH/EN), std `net/smtp` via go-mail wrapper (SMTP relay)
**Storage**: PostgreSQL 16 — relational state + append-only `audit_entries` table (UPDATE/DELETE revoked + trigger-blocked per ADR-0002); money stored as `BIGINT` satang
**Testing**: `go test` — unit tests for domain rules (threshold, self-approval, state machine); httptest-based handler/integration tests against a dockerized Postgres
**Target Platform**: Linux containers (Docker Compose: `app`, `db`) on an internal VM
**Project Type**: Web application — Go monolith with server-rendered hybrid frontend
**Performance Goals**: Single-team pilot; tens of users, sub-second page loads — no special targets (spec Assumptions)
**Constraints**: Audit immutability enforced at DB level; no cloud/external services except company SMTP relay; simple username/password auth (no SSO); THB only
**Scale/Scope**: ~7 user stories, ~22 FRs, ~6 entities, ~15 screens/fragments; pilot data volume trivial

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

`.specify/memory/constitution.md` is the unfilled template — no ratified principles, so no constitution gates apply. Binding project rules come from `CLAUDE.md` instead and are honored by this plan:

- **Branch prefix `grill-me/`** — working on `grill-me/001-online-reimbursement` (spec-kit tooling needs `SPECIFY_FEATURE=001-online-reimbursement`).
- **Work split across `backend/`, `frontend/`, `database-admin/`** — reflected in the Project Structure below.
- **Tasks live on the JIRA board (SS, board 39), not markdown** — Phase 2 will create SS work items; no `tasks.md` will be maintained.

**Post-design re-check**: PASS — the Phase 1 design keeps one deployable unit, no speculative layers, and all three mandated folders have concrete roles.

## Project Structure

### Documentation (this feature)

```text
specs/001-online-reimbursement/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/
│   └── routes.md        # HTTP surface (pages, HTMX fragments, CSV export)
└── checklists/
    └── requirements.md  # Spec quality checklist (done)
# NOTE: no tasks.md — per CLAUDE.md override, tasks are JIRA SS work items
```

### Source Code (repository root)

```text
backend/                      # Go module — the single deployable binary
├── cmd/server/main.go        # wiring: config, DB pool, router, session store
├── internal/
│   ├── domain/               # entities + state machine, threshold & self-approval rules (pure, unit-tested)
│   ├── store/                # Postgres repositories; audit write in same tx as every state change
│   ├── web/                  # chi handlers, middleware (auth, role, CSRF), HTMX fragment endpoints
│   ├── notify/               # email composition (TH/EN) + SMTP relay client
│   ├── i18n/                 # message loading, per-user locale resolution
│   └── export/               # payment-run CSV writer (UTF-8 BOM for Thai Excel)
├── go.mod
└── Dockerfile

frontend/                     # server-rendered UI assets, embedded/served by the backend
├── templates/                # html/template layouts, pages, HTMX partials
├── static/                   # htmx.min.js (vendored), CSS, icons
└── locales/                  # en.toml, th.toml message catalogs

database-admin/               # DB schema ownership & operations
├── migrations/               # golang-migrate SQL (schema, audit trigger, revoked grants)
├── roles.sql                 # app role with no UPDATE/DELETE on audit_entries
└── seed/                     # pilot seed: admin user, categories, threshold=10000

docker-compose.yml            # app + postgres (+ mail settings via env)
.env.example                  # SMTP relay, DB DSN, session secret
```

**Structure Decision**: One Go monolith (ADR-0001) split across the three folders mandated by CLAUDE.md: `backend/` holds all Go code; `frontend/` holds templates, static assets, and locale catalogs consumed by the backend at build/run time (embedded via `go:embed` with a dev-mode disk fallback); `database-admin/` owns migrations, the audit-immutability SQL, and seed data, applied by golang-migrate at deploy time. There is still exactly one deployable unit.

## Complexity Tracking

No constitution violations to justify. Notable simplicity choices: no SPA/API layer, no message queue (emails sent synchronously with a retry-once fallback and failures logged), no event sourcing (ADR-0002), sessions in Postgres (no Redis).
