# Disbursement assignment

This is a simple assignment to practice the "requirement → spec" process. Use your agentic coding skills to create a spec for a disbursement system and implement until it is working for both the frontend and backend.

# Requirements
> Save in `docs/`, create if not exists
• Auto-generate System Analysis: Input meeting note, email or transcript and let Claude Code summarize it into functional/non-functional requirements
• ER Diagram & Data Dictionary (Save as
• Tech Spec / SRS: Draft a system specification document with a clear structure
• Flag assumptions: Let Claude identify missing or ambiguous requirements instead of guessing — reduce scope creep


# Recommended Skills
• Skill — grill-with-doc

# Note:
- Use JIRA to track the work and create tickets for the work. either `acli` or using MCP

---

# Application

ระบบเบิกจ่ายภายในบริษัท (Disbursement System) — see `docs/SRS.md`, `docs/ER-DIAGRAM.md`, `docs/ADR.md`.

## Stack (small footprint — [ADR-0005](docs/ADR.md))

| Layer | Choice | Why |
|---|---|---|
| Backend | Python 3.11+ · FastAPI · SQLAlchemy 2 · Alembic | One language, well-known, easy for a one-person IT function (NFR-008) |
| Database | SQLite (file) for the pilot | Zero-ops; swap to PostgreSQL via `DISBURSE_DATABASE_URL` (no code change) |
| Frontend | Build-free static HTML/CSS/JS served by the backend | No Node toolchain to maintain; responsive + Thai labels (NFR-002, FR-024) |

## Layout

```
backend/
  app/            # FastAPI app: config, database, models, rbac, seed, main
  alembic/        # DB migrations (0001 = full ER-diagram schema)
  requirements.txt
frontend/         # static smoke-test UI (index.html, styles.css, app.js)
docs/             # SRS, ER diagram, ADRs
```

## Run (local)

```bash
cd backend
python -m venv .venv && source .venv/bin/activate     # Windows: .venv\Scripts\activate
pip install -r requirements.txt

# 1. Create the schema
alembic upgrade head            # or let the app auto-create on first run

# 2. Seed roles, categories, approval threshold (10000 THB), bootstrap admin
python -m app.seed

# 3. Start backend + frontend (one process)
uvicorn app.main:app --reload --port 8000
```

Then open:
- App (frontend): http://localhost:8000/
- Health check:  http://localhost:8000/api/health
- API docs:      http://localhost:8000/docs

## Configuration

All settings are env-driven (prefix `DISBURSE_`), e.g.:

```bash
DISBURSE_DATABASE_URL=sqlite:///./disbursement.sqlite3   # default
# DISBURSE_DATABASE_URL=postgresql+psycopg://user:pass@host:5432/disbursement
```

## Deploy (pilot)

Internal-only single host is enough for the pilot (NFR-005): run `uvicorn`
behind a reverse proxy (e.g. Caddy/nginx) as a system service, persist the
SQLite file on a backed-up volume, and run `alembic upgrade head` on each
release. Move to PostgreSQL + a managed service when scale demands it.
