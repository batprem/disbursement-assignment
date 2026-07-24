"""Application configuration.

Small-footprint by design (NFR-008): a single SQLite file for the pilot,
overridable via environment variables so a later move to PostgreSQL is a
config change, not a code change.
"""
from __future__ import annotations

from pathlib import Path

from pydantic_settings import BaseSettings, SettingsConfigDict

# backend/app/config.py -> backend/app -> backend -> repo root
BACKEND_DIR = Path(__file__).resolve().parent.parent
REPO_ROOT = BACKEND_DIR.parent


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="DISBURSE_", env_file=".env", extra="ignore")

    app_name: str = "Disbursement System"
    # SQLite by default (zero-ops pilot DB). Override for PostgreSQL, e.g.
    # DISBURSE_DATABASE_URL=postgresql+psycopg://user:pass@host/dbname
    database_url: str = f"sqlite:///{BACKEND_DIR / 'disbursement.sqlite3'}"

    # Default approval threshold in THB (FR-010). The authoritative value lives
    # in the SYSTEM_SETTING table (seeded from this); this is only the bootstrap
    # default used when the setting row does not exist yet.
    default_approval_threshold_baht: str = "10000"

    # Pilot is THB-only (ADR-0003). Kept as a constant so money is never stored
    # without its currency (NFR-007).
    currency: str = "THB"


settings = Settings()