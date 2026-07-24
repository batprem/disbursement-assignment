# Architecture Decision Records — Disbursement System

| | |
|---|---|
| **Status** | All ADRs below are **accepted** (grilling session 2026-07-24) |
| **Convention** | Project skill convention is `docs/adr/000N-slug.md`; consolidated into this single file per request. Split into numbered files if the count grows. |
| **Related docs** | [SRS](./SRS.md) · [ER Diagram & Data Dictionary](./ER-DIAGRAM.md) · [Glossary (CONTEXT.md)](../CONTEXT.md) |

> Only decisions that are hard to reverse, surprising without context, or the result of a real trade-off are recorded here (per the domain-modeling skill's ADR rule).

---

## ADR-0001 — Immutable audit log as a first-class append-only table

**Status:** accepted (2026-07-24)

Dave (IT/audit) requires "who did what when" for year-end audit and that "nothing should be quietly editable after the fact." We record every state-changing action in an append-only `AUDIT_LOG` (plus immutable `APPROVAL` rows) and derive history from them, rather than relying on mutable `status`/`updated_at` fields — those can say *where* a request is now but can never say *how* it got there.

**Considered Options**
- *Status field + timestamps only* — rejected: lossy by design; fails the audit requirement.
- *Full event sourcing* — rejected: over-engineering for a pilot ("don't over-engineer"); audit table gives the same reconstructability for a fraction of the complexity.

**Consequences:** every mutation path must write the journal row in the same transaction; the application exposes no update/delete on audit tables; history UIs read from the log.

## ADR-0002 — Manager-first approval with a configurable finance threshold (> 10,000 THB)

**Status:** accepted (2026-07-24)

Approval is two-tiered: the requester's manager always decides first; finance approves second **only** when the total exceeds 10,000 THB (strictly greater; at-or-under needs no finance sign-off, per the kickoff). The threshold is a `SYSTEM_SETTING`, not code — Carol explicitly asked to change "the number" later without a release.

**Considered Options**
- *Finance approves everything* — explicitly rejected in the meeting: "otherwise everything lands on my desk and that's the whole problem today."
- *Hard-coded threshold* — rejected: finance wants to tune it operationally.

**Consequences:** the state machine branches on a runtime setting; the `APPROVAL.step = finance` row exists only above threshold; threshold changes are themselves audited (FR-016).

## ADR-0003 — THB-only for the pilot; multi-currency deferred but pre-shaped

**Status:** accepted (2026-07-24)

All pilot flows are baht and the USD question was explicitly parked, so the system handles one currency — but money is stored as `DECIMAL(12,2)` with an explicit `currency` column fixed to `THB`. This makes future multi-currency an additive data migration rather than a redesign, at the cost of one always-`THB` column today.

**Consequences:** USD trips stay manual during the pilot; FX rates and conversion are out of scope entirely; no amount is ever stored as a bare number without its currency.

## ADR-0004 — Simple internal username/password auth; SSO deferred

**Status:** accepted (2026-07-24)

Per Carol's P.S. ("login can be simple for the pilot, we're all internal"), the pilot ships plain credential auth with role-based access and **no** SSO/LDAP integration — deliberately the easiest reversible decision here, kept behind a thin auth seam so an IdP can be swapped in before any external exposure.

**Consequences:** no password-reset self-service beyond Admin; must not be exposed outside the internal network; the swap to SSO is expected, not a surprise.

## ADR-0005 — Single-language small-footprint stack: FastAPI + SQLite + build-free frontend

**Status:** accepted (2026-07-24, KAN-2)

NFR-008 demands a deliberately small footprint operable by a one-person IT function (Dave), and Carol's steering constraint is "don't over-engineer." The foundation therefore uses **one language (Python)** across a FastAPI + SQLAlchemy + Alembic backend, a **file-based SQLite database** for the pilot, and a **build-free static frontend** (HTML/CSS/JS) served by the same process — one language, one process, one DB file, no Node toolchain.

**Considered Options**
- *Separate SPA + Node build pipeline (React/Vue)* — rejected: a second language/runtime and build step to maintain for a pilot with tens of users; the UI needs are met by a responsive static page until real feature screens land.
- *PostgreSQL from day one* — deferred, not rejected: SQLite is zero-ops for the pilot scale (NFR-004/005). The data layer reads `DISBURSE_DATABASE_URL`, and money is stored as `DECIMAL(12,2)` with portable types, so moving to PostgreSQL is a config change + data migration, not a rewrite.
- *Microservices / multiple services* — rejected: a single deployable is the right altitude for one maintainer.

**Consequences:** the whole system runs with `pip install` + `uvicorn`; no container or build step is required to start. The trade-off is that SQLite is single-writer and not suited to high concurrency — acceptable for the pilot, and the seam to PostgreSQL is already in place. Real feature UIs (KAN-5+) may outgrow the static page; introducing a frontend framework *then* would be a proportionate, reversible decision.

## Resolved without an ADR (2026-07-24)

Two candidates were weighed during the grilling session and deliberately **not** promoted to ADRs:

- **A1 — self-approval prohibited** (route to the requester's own manager, fallback Finance): a business rule, easily reversed and self-explanatory in context — recorded in [SRS FR-011](./SRS.md) and enforced by the `APPROVAL` constraint, which is the right home for it.
- **A12 — no un-pay/refund; audited correction notes instead**: a *non*-decision for the pilot ("park it"), recorded in [SRS FR-017](./SRS.md). If a real refund/void workflow is ever built (reshaping `PAYMENT`), *that* will earn an ADR.
