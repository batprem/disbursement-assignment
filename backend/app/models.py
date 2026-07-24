"""ORM models — one class per table in docs/ER-DIAGRAM.md.

Design anchors:
- Totals are stored but always recomputed server-side (FR-003) — never trusted
  from the client.
- Money is DECIMAL(12,2) with an explicit ``currency`` column fixed to THB
  (NFR-007 / ADR-0003); a future multi-currency move is additive.
- AUDIT_LOG is append-only: it has only ``created_at`` and no update/delete
  path is exposed by the application (ADR-0001).
- ``status`` answers "where is it now?"; APPROVAL + AUDIT_LOG answer "how did
  it get there?".
"""
from __future__ import annotations

import enum
from datetime import datetime
from typing import Optional

from sqlalchemy import (
    JSON,
    BigInteger,
    Boolean,
    DateTime,
    ForeignKey,
    Index,
    Integer,
    Numeric,
    String,
    Text,
    UniqueConstraint,
    func,
)
from sqlalchemy.orm import Mapped, mapped_column, relationship

from app.database import Base


# --- Enumerations (string-valued, portable across SQLite & PostgreSQL) -------

class RequestStatus(str, enum.Enum):
    """Lifecycle states of a DisbursementRequest (see SRS §7 state machine)."""
    DRAFT = "draft"
    PENDING_MANAGER = "pending_manager"
    PENDING_FINANCE = "pending_finance"
    APPROVED = "approved"
    REJECTED = "rejected"
    CANCELLED = "cancelled"
    PAID = "paid"


class ApprovalStep(str, enum.Enum):
    MANAGER = "manager"
    FINANCE = "finance"


class ApprovalDecision(str, enum.Enum):
    APPROVED = "approved"
    REJECTED = "rejected"


class NotificationType(str, enum.Enum):
    APPROVAL_REQUESTED = "approval_requested"
    DECISION_MADE = "decision_made"
    PAID = "paid"


class NotificationChannel(str, enum.Enum):
    IN_APP = "in_app"
    EMAIL = "email"


# Numeric column types matching the data dictionary --------------------------
# Amount/money: DECIMAL(12,2); quantity: DECIMAL(10,2).
MONEY = Numeric(12, 2)
QTY = Numeric(10, 2)
# bigint PK that still autoincrements on SQLite (INTEGER PRIMARY KEY there).
BIGPK = BigInteger().with_variant(Integer, "sqlite")


# --- Tables ------------------------------------------------------------------

class User(Base):
    __tablename__ = "users"

    user_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    full_name: Mapped[str] = mapped_column(String(120), nullable=False)
    email: Mapped[str] = mapped_column(String(160), nullable=False, unique=True)
    password_hash: Mapped[str] = mapped_column(String(255), nullable=False)
    # Approver routing; self-referential, maintained manually by Admin (FR-011).
    manager_id: Mapped[Optional[int]] = mapped_column(ForeignKey("users.user_id"), nullable=True)
    is_active: Mapped[bool] = mapped_column(Boolean, nullable=False, default=True)
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())

    roles: Mapped[list["Role"]] = relationship(secondary="user_role", back_populates="users")
    manager: Mapped[Optional["User"]] = relationship("User", remote_side=[user_id])


class Role(Base):
    __tablename__ = "roles"

    role_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    code: Mapped[str] = mapped_column(String(40), nullable=False, unique=True)  # requester|manager|finance|admin
    name_th: Mapped[str] = mapped_column(String(120), nullable=False)

    users: Mapped[list["User"]] = relationship(secondary="user_role", back_populates="roles")


class UserRole(Base):
    """Join table so a user can hold several roles (Bob = requester + manager)."""
    __tablename__ = "user_role"

    user_id: Mapped[int] = mapped_column(ForeignKey("users.user_id"), primary_key=True)
    role_id: Mapped[int] = mapped_column(ForeignKey("roles.role_id"), primary_key=True)


class Category(Base):
    __tablename__ = "categories"

    category_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    code: Mapped[str] = mapped_column(String(40), nullable=False, unique=True)  # travel|equipment|entertainment|misc
    name_th: Mapped[str] = mapped_column(String(120), nullable=False)


class DisbursementRequest(Base):
    """The central aggregate (glossary: DisbursementRequest)."""
    __tablename__ = "disbursement_request"
    __table_args__ = (
        Index("ix_request_requester_status", "requester_id", "status"),
        Index("ix_request_status", "status"),
    )

    request_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    requester_id: Mapped[int] = mapped_column(ForeignKey("users.user_id"), nullable=False)
    title: Mapped[str] = mapped_column(String(200), nullable=False)
    note: Mapped[Optional[str]] = mapped_column(Text, nullable=True)
    status: Mapped[RequestStatus] = mapped_column(
        String(20), nullable=False, default=RequestStatus.DRAFT
    )
    # System-computed (FR-003); stored for cheap reporting, never client-supplied.
    total_amount: Mapped[float] = mapped_column(MONEY, nullable=False, default=0)
    currency: Mapped[str] = mapped_column(String(3), nullable=False, default="THB")
    submitted_at: Mapped[Optional[datetime]] = mapped_column(DateTime(timezone=True), nullable=True)
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now()
    )

    requester: Mapped["User"] = relationship(foreign_keys=[requester_id])
    lines: Mapped[list["RequestLine"]] = relationship(
        back_populates="request", cascade="all, delete-orphan", order_by="RequestLine.seq"
    )


class RequestLine(Base):
    __tablename__ = "request_line"

    line_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    request_id: Mapped[int] = mapped_column(
        ForeignKey("disbursement_request.request_id", ondelete="CASCADE"), nullable=False
    )
    seq: Mapped[int] = mapped_column(Integer, nullable=False)
    description: Mapped[str] = mapped_column(String(300), nullable=False)
    quantity: Mapped[float] = mapped_column(QTY, nullable=False)          # > 0 (enforced in service layer)
    unit_price: Mapped[float] = mapped_column(MONEY, nullable=False)      # >= 0
    line_total: Mapped[float] = mapped_column(MONEY, nullable=False)      # quantity x unit_price (FR-003)
    category_id: Mapped[Optional[int]] = mapped_column(ForeignKey("categories.category_id"), nullable=True)

    request: Mapped["DisbursementRequest"] = relationship(back_populates="lines")
    category: Mapped[Optional["Category"]] = relationship()


class Attachment(Base):
    """Receipt evidence per line. Table from day one; upload UI ships in phase 2 (FR-007)."""
    __tablename__ = "attachment"

    attachment_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    line_id: Mapped[int] = mapped_column(ForeignKey("request_line.line_id"), nullable=False)
    uploaded_by: Mapped[int] = mapped_column(ForeignKey("users.user_id"), nullable=False)
    file_name: Mapped[str] = mapped_column(String(255), nullable=False)
    content_type: Mapped[str] = mapped_column(String(100), nullable=False)
    size_bytes: Mapped[int] = mapped_column(Integer, nullable=False)
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())


class Approval(Base):
    """One decision by one approver at one step. Insert-only — the row sequence
    IS the decision history. Never updated (FR-016)."""
    __tablename__ = "approval"
    __table_args__ = (
        # One decision per step (manager / finance) per request.
        UniqueConstraint("request_id", "step", name="uq_approval_request_step"),
    )

    approval_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    request_id: Mapped[int] = mapped_column(ForeignKey("disbursement_request.request_id"), nullable=False)
    step: Mapped[ApprovalStep] = mapped_column(String(10), nullable=False)
    # Must differ from the requester; self-approval blocked (FR-011, service-enforced).
    approver_id: Mapped[int] = mapped_column(ForeignKey("users.user_id"), nullable=False)
    decision: Mapped[ApprovalDecision] = mapped_column(String(10), nullable=False)
    reason: Mapped[Optional[str]] = mapped_column(Text, nullable=True)  # required when rejected (FR-008)
    decided_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())


class AuditLog(Base):
    """Append-only journal (ADR-0001). No updated_at; no update/delete in app code."""
    __tablename__ = "audit_log"
    __table_args__ = (Index("ix_audit_request_created", "request_id", "created_at"),)

    log_id: Mapped[int] = mapped_column(BIGPK, primary_key=True, autoincrement=True)
    actor_id: Mapped[int] = mapped_column(ForeignKey("users.user_id"), nullable=False)
    # create|edit|submit|approve|reject|cancel|mark_paid|correction_note|settings_change
    action: Mapped[str] = mapped_column(String(40), nullable=False)
    request_id: Mapped[Optional[int]] = mapped_column(
        ForeignKey("disbursement_request.request_id"), nullable=True
    )
    detail: Mapped[Optional[dict]] = mapped_column(JSON, nullable=True)  # JSONB on PostgreSQL
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())


class Payment(Base):
    """Finance marking money as sent. One-way in the pilot (no un-pay; FR-017)."""
    __tablename__ = "payment"

    payment_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    request_id: Mapped[int] = mapped_column(
        ForeignKey("disbursement_request.request_id"), nullable=False, unique=True  # one settlement per request
    )
    amount: Mapped[float] = mapped_column(MONEY, nullable=False)
    marked_by: Mapped[int] = mapped_column(ForeignKey("users.user_id"), nullable=False)  # Finance
    paid_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())


class Notification(Base):
    """Outbox of "told the approver / told the requester" events (FR-018/FR-019)."""
    __tablename__ = "notification"

    notification_id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    recipient_id: Mapped[int] = mapped_column(ForeignKey("users.user_id"), nullable=False)
    request_id: Mapped[int] = mapped_column(ForeignKey("disbursement_request.request_id"), nullable=False)
    type: Mapped[NotificationType] = mapped_column(String(30), nullable=False)
    channel: Mapped[NotificationChannel] = mapped_column(String(10), nullable=False)
    sent_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())
    read_at: Mapped[Optional[datetime]] = mapped_column(DateTime(timezone=True), nullable=True)


class SystemSetting(Base):
    """Key/value config owned by Admin. Changes are journaled to AUDIT_LOG (FR-016)."""
    __tablename__ = "system_setting"

    key: Mapped[str] = mapped_column(String(120), primary_key=True)  # e.g. approval_threshold_baht
    value: Mapped[str] = mapped_column(String(255), nullable=False)
    updated_by: Mapped[Optional[int]] = mapped_column(ForeignKey("users.user_id"), nullable=True)
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now()
    )
