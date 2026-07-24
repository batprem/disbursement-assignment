"""Role-based access control — base structure (NFR-003).

KAN-2 lays down the role catalogue and a dependency seam; KAN-3 (Auth & Login)
fills in credential verification and the ``current_user`` resolver that the
``require_role`` dependency below plugs into.
"""
from __future__ import annotations

from collections.abc import Iterable

from fastapi import Depends, HTTPException, status


class RoleCode:
    """Canonical role identifiers (seeded into the ROLE table).

    A user may hold several roles simultaneously (Bob is requester + manager).
    """
    REQUESTER = "requester"
    MANAGER = "manager"
    FINANCE = "finance"
    ADMIN = "admin"

    ALL: tuple[str, ...] = (REQUESTER, MANAGER, FINANCE, ADMIN)


# Thai display labels (FR-024: UI labels in Thai, identifiers stay English).
ROLE_NAME_TH: dict[str, str] = {
    RoleCode.REQUESTER: "ผู้ยื่นคำขอ",
    RoleCode.MANAGER: "ผู้จัดการ",
    RoleCode.FINANCE: "การเงิน",
    RoleCode.ADMIN: "ผู้ดูแลระบบ",
}


def require_role(*allowed: str):
    """Dependency factory: restrict a route to users holding one of ``allowed``.

    Placeholder until KAN-3 provides ``get_current_user``. The shape is fixed
    now so feature stories (KAN-5+) can declare their access rules against it.
    """

    def _checker(current_user=Depends(_placeholder_current_user)) -> object:
        user_roles: Iterable[str] = getattr(current_user, "role_codes", [])
        if not any(r in allowed for r in user_roles):
            raise HTTPException(
                status_code=status.HTTP_403_FORBIDDEN,
                detail="บทบาทของคุณไม่ได้รับอนุญาตให้ทำการนี้",  # "your role is not permitted"
            )
        return current_user

    return _checker


def _placeholder_current_user():
    """Stub replaced by the real auth resolver in KAN-3."""
    raise HTTPException(
        status_code=status.HTTP_401_UNAUTHORIZED,
        detail="ยังไม่ได้ติดตั้งระบบยืนยันตัวตน (ดู KAN-3)",  # "auth not wired yet (see KAN-3)"
    )
