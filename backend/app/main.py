"""FastAPI application entrypoint (KAN-2 smoke-test surface).

This is the foundation surface only: a health check and a small metadata
endpoint prove the backend + DB run end-to-end, and the build-free frontend is
served from the same process. Feature routers (KAN-3+) plug in here.

Run: ``uvicorn app.main:app --reload`` from the ``backend/`` directory.
"""
from __future__ import annotations

from pathlib import Path

from fastapi import FastAPI
from fastapi.responses import JSONResponse
from fastapi.staticfiles import StaticFiles
from sqlalchemy import func, select

from app.config import REPO_ROOT, settings
from app.database import SessionLocal, engine
from app.models import Base, Role
from app.rbac import ROLE_NAME_TH

FRONTEND_DIR = REPO_ROOT / "frontend"

app = FastAPI(
    title=settings.app_name,
    description="ระบบเบิกจ่ายภายในบริษัท (Disbursement System) — pilot foundation (KAN-2)",
    version="0.1.0",
)


@app.get("/api/health", tags=["meta"])
def health() -> dict:
    """Liveness + DB connectivity check used by the smoke test."""
    db_ok = False
    role_count = 0
    try:
        with SessionLocal() as session:
            role_count = int(session.scalar(select(func.count()).select_from(Role)) or 0)
        db_ok = True
    except Exception:  # noqa: BLE001 — report DB down, don't crash the probe
        db_ok = False
    return {"status": "ok" if db_ok else "degraded", "database": "up" if db_ok else "down", "roles_seeded": role_count}


@app.get("/api/meta", tags=["meta"])
def meta() -> JSONResponse:
    """Reference data for the frontend smoke-test page (Thai labels, FR-024)."""
    with SessionLocal() as session:
        roles = [
            {"code": r.code, "name_th": r.name_th}
            for r in session.scalars(select(Role).order_by(Role.role_id)).all()
        ]
    return JSONResponse(
        {
            "app_name": settings.app_name,
            "currency": settings.currency,
            "roles": roles or [{"code": c, "name_th": ROLE_NAME_TH[c]} for c in ROLE_NAME_TH],
        }
    )


# Ensure the schema exists for a zero-config smoke test. Production uses
# Alembic migrations (backend/alembic); create_all here is a convenience for
# `uvicorn app.main:app` on a fresh checkout and is a no-op if tables exist.
@app.on_event("startup")
def _create_tables_for_smoke_test() -> None:
    Base.metadata.create_all(bind=engine)


# Serve the build-free frontend last so /api routes take precedence.
if FRONTEND_DIR.exists():
    app.mount("/", StaticFiles(directory=str(FRONTEND_DIR), html=True), name="frontend")
