# Phase 0 Research: Online Reimbursement System

All major unknowns were resolved during the stakeholder grilling interviews (recorded in ADR-0001 and ADR-0002); this document consolidates them and settles the remaining implementation-level choices. No NEEDS CLARIFICATION items remain.

## Stakeholder-resolved decisions (from interviews / ADRs)

- **Decision**: Go monolith, server-rendered HTML + HTMX, Docker Compose on internal VM
  **Rationale**: Single static binary, minimal ops surface for IT hand-off; no SPA build chain for an internal pilot
  **Alternatives considered**: SPA + REST API (more moving parts); Python/Django (heavier image, second runtime); Java/Spring (enterprise-fit but heavyweight)
- **Decision**: PostgreSQL with DB-enforced append-only audit table (same-transaction writes)
  **Rationale**: Satisfies "nothing quietly editable" without event-sourcing effort
  **Alternatives considered**: Event sourcing (stronger, disproportionate effort); app-level log (immutability by convention only — rejected)
- **Decision**: Company SMTP relay for email, config via env vars
  **Alternatives considered**: Mailpit capture (kept as local-dev option in Compose), external providers (rejected — internal mail)
- **Decision**: Bilingual TH/EN UI with per-user toggle; emails follow recipient locale (FR-022)

## Implementation-level decisions (this phase)

- **Decision**: Router **chi**; templating **std html/template**
  **Rationale**: chi is stdlib-idiomatic with solid middleware; html/template is sufficient for pages + HTMX partials and has no lock-in
  **Alternatives considered**: stdlib mux only (weak route params pre-1.22 patterns), echo/gin (larger API surface than needed), templ (codegen dependency not justified)
- **Decision**: Money as **BIGINT satang** (int64 in Go); render as THB with 2 decimals
  **Rationale**: Exact integer arithmetic for totals and the 10,000 THB (=1,000,000 satang) threshold comparison; avoids float and NUMERIC scanning friction
  **Alternatives considered**: NUMERIC(12,2) (fine in DB but needs decimal lib in Go); float64 (rejected — rounding)
- **Decision**: Sessions via **alexedwards/scs** with Postgres store; passwords with **bcrypt**; CSRF middleware on all state-changing routes
  **Rationale**: Server-side sessions match server-rendered app; one fewer infra piece than Redis
- **Decision**: Migrations with **golang-migrate**, SQL files owned by `database-admin/migrations/`, run as a Compose init step
  **Rationale**: Plain SQL keeps the audit trigger/grants explicit and reviewable by IT
  **Alternatives considered**: goose (equivalent — either fine), ORM auto-migration (rejected — hides the immutability DDL)
- **Decision**: Audit immutability = dedicated `audit_entries` table + `BEFORE UPDATE OR DELETE` trigger raising exception **and** app DB role without UPDATE/DELETE grants on it
  **Rationale**: Belt-and-braces; survives app bugs and manual psql sessions with the app role
- **Decision**: i18n with **nicksnyder/go-i18n** and TOML catalogs in `frontend/locales/`; locale stored on the user, switchable in the header
- **Decision**: CSV export written with std `encoding/csv`, UTF-8 **with BOM** so Thai text opens correctly in Excel; one row per Request (requester, title, total, approval date)
- **Decision**: Emails composed from templates and sent synchronously on state change with one retry; failures logged and visible in server logs (no queue for pilot scale)
- **Decision**: Approval routing resolved at submission time: requester's assigned manager captured on the Request (plus threshold-at-submission), so later assignment changes don't move in-flight requests except via Admin reassignment — matches spec edge cases

## Deferred / out of scope (confirmed)

Multi-currency, SSO, un-pay/refund, category reports, LINE integration, load/perf work.
