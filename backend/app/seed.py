"""Idempotent seed data for the pilot.

Seeds the fixed reference data the rest of the system depends on:
- 4 roles (requester, manager, finance, admin) with Thai labels (FR-024)
- 4 line categories (travel, equipment, entertainment, misc) — FR-006
- the approval threshold system setting, default 10000 THB (FR-010 / ADR-0002)
- a bootstrap Admin user (Dave) so an operator can log in once KAN-3 lands

Run: ``python -m app.seed`` (safe to re-run — it only inserts what is missing).
"""
from __future__ import annotations

from sqlalchemy import select
from sqlalchemy.orm import Session

from app.config import settings
from app.database import SessionLocal
from app.models import Category, Role, SystemSetting, User
from app.rbac import ROLE_NAME_TH, RoleCode

SETTING_THRESHOLD_KEY = "approval_threshold_baht"

CATEGORIES: list[tuple[str, str]] = [
    ("travel", "เดินทาง"),
    ("equipment", "อุปกรณ์"),
    ("entertainment", "เลี้ยงรับรอง"),
    ("misc", "เบ็ดเตล็ด"),
]

# Bootstrap admin. password_hash is a non-functional placeholder until KAN-3
# (Auth & Login) introduces real credential hashing — login cannot succeed on
# this row in the meantime, which is the safe default.
BOOTSTRAP_ADMIN = {
    "full_name": "Dave (IT/Admin)",
    "email": "dave@example.local",
    "password_hash": "!pending-auth-kan-3",
}


def seed(session: Session) -> None:
    # Roles
    existing_roles = {r.code for r in session.scalars(select(Role)).all()}
    for code in RoleCode.ALL:
        if code not in existing_roles:
            session.add(Role(code=code, name_th=ROLE_NAME_TH[code]))

    # Categories
    existing_cats = {c.code for c in session.scalars(select(Category)).all()}
    for code, name_th in CATEGORIES:
        if code not in existing_cats:
            session.add(Category(code=code, name_th=name_th))

    # Approval threshold setting (FR-010)
    if session.get(SystemSetting, SETTING_THRESHOLD_KEY) is None:
        session.add(
            SystemSetting(key=SETTING_THRESHOLD_KEY, value=settings.default_approval_threshold_baht)
        )

    # Bootstrap admin user + admin role.
    # Flush first: SessionLocal runs with autoflush=False, so the roles added
    # above are not visible to this SELECT until they are written to the DB.
    session.flush()
    admin_role = session.scalar(select(Role).where(Role.code == RoleCode.ADMIN))
    admin = session.scalar(select(User).where(User.email == BOOTSTRAP_ADMIN["email"]))
    if admin is None:
        admin = User(**BOOTSTRAP_ADMIN)
        session.add(admin)
        session.flush()  # populate user_id before linking the role
    if admin_role is not None and admin_role not in admin.roles:
        admin.roles.append(admin_role)

    session.commit()


def main() -> None:
    with SessionLocal() as session:
        seed(session)
    print("Seed complete: roles, categories, approval threshold, bootstrap admin.")


if __name__ == "__main__":
    main()
