"""Initial schema — all tables from docs/ER-DIAGRAM.md (KAN-2).

Creates: roles, users, user_role, categories, disbursement_request,
request_line, attachment, approval, audit_log, payment, notification,
system_setting, plus the indexes/uniques called out in the data dictionary.

Revision ID: 0001
Revises:
Create Date: 2026-07-24
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0001"
down_revision = None
branch_labels = None
depends_on = None

# Money DECIMAL(12,2); quantity DECIMAL(10,2) (NFR-007 / data dictionary).
MONEY = sa.Numeric(12, 2)
QTY = sa.Numeric(10, 2)
# bigint PK that still autoincrements on SQLite (INTEGER PRIMARY KEY there).
BIGPK = sa.BigInteger().with_variant(sa.Integer, "sqlite")
TZ_DT = sa.DateTime(timezone=True)


def upgrade() -> None:
    op.create_table(
        "roles",
        sa.Column("role_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column("code", sa.String(length=40), nullable=False, unique=True),
        sa.Column("name_th", sa.String(length=120), nullable=False),
    )

    op.create_table(
        "users",
        sa.Column("user_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column("full_name", sa.String(length=120), nullable=False),
        sa.Column("email", sa.String(length=160), nullable=False, unique=True),
        sa.Column("password_hash", sa.String(length=255), nullable=False),
        sa.Column("manager_id", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=True),
        sa.Column("is_active", sa.Boolean(), nullable=False, server_default=sa.true()),
        sa.Column("created_at", TZ_DT, nullable=False, server_default=sa.func.now()),
    )

    op.create_table(
        "user_role",
        sa.Column("user_id", sa.Integer(), sa.ForeignKey("users.user_id"), primary_key=True),
        sa.Column("role_id", sa.Integer(), sa.ForeignKey("roles.role_id"), primary_key=True),
    )

    op.create_table(
        "categories",
        sa.Column("category_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column("code", sa.String(length=40), nullable=False, unique=True),
        sa.Column("name_th", sa.String(length=120), nullable=False),
    )

    op.create_table(
        "disbursement_request",
        sa.Column("request_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column("requester_id", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=False),
        sa.Column("title", sa.String(length=200), nullable=False),
        sa.Column("note", sa.Text(), nullable=True),
        sa.Column("status", sa.String(length=20), nullable=False, server_default="draft"),
        sa.Column("total_amount", MONEY, nullable=False, server_default="0"),
        sa.Column("currency", sa.String(length=3), nullable=False, server_default="THB"),
        sa.Column("submitted_at", TZ_DT, nullable=True),
        sa.Column("created_at", TZ_DT, nullable=False, server_default=sa.func.now()),
        sa.Column("updated_at", TZ_DT, nullable=False, server_default=sa.func.now()),
    )
    op.create_index("ix_request_requester_status", "disbursement_request", ["requester_id", "status"])
    op.create_index("ix_request_status", "disbursement_request", ["status"])

    op.create_table(
        "request_line",
        sa.Column("line_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column(
            "request_id",
            sa.Integer(),
            sa.ForeignKey("disbursement_request.request_id", ondelete="CASCADE"),
            nullable=False,
        ),
        sa.Column("seq", sa.Integer(), nullable=False),
        sa.Column("description", sa.String(length=300), nullable=False),
        sa.Column("quantity", QTY, nullable=False),
        sa.Column("unit_price", MONEY, nullable=False),
        sa.Column("line_total", MONEY, nullable=False),
        sa.Column("category_id", sa.Integer(), sa.ForeignKey("categories.category_id"), nullable=True),
    )

    op.create_table(
        "attachment",
        sa.Column("attachment_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column("line_id", sa.Integer(), sa.ForeignKey("request_line.line_id"), nullable=False),
        sa.Column("uploaded_by", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=False),
        sa.Column("file_name", sa.String(length=255), nullable=False),
        sa.Column("content_type", sa.String(length=100), nullable=False),
        sa.Column("size_bytes", sa.Integer(), nullable=False),
        sa.Column("created_at", TZ_DT, nullable=False, server_default=sa.func.now()),
    )

    op.create_table(
        "approval",
        sa.Column("approval_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column(
            "request_id",
            sa.Integer(),
            sa.ForeignKey("disbursement_request.request_id"),
            nullable=False,
        ),
        sa.Column("step", sa.String(length=10), nullable=False),
        sa.Column("approver_id", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=False),
        sa.Column("decision", sa.String(length=10), nullable=False),
        sa.Column("reason", sa.Text(), nullable=True),
        sa.Column("decided_at", TZ_DT, nullable=False, server_default=sa.func.now()),
        sa.UniqueConstraint("request_id", "step", name="uq_approval_request_step"),
    )

    op.create_table(
        "audit_log",
        sa.Column("log_id", BIGPK, primary_key=True, autoincrement=True),
        sa.Column("actor_id", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=False),
        sa.Column("action", sa.String(length=40), nullable=False),
        sa.Column(
            "request_id",
            sa.Integer(),
            sa.ForeignKey("disbursement_request.request_id"),
            nullable=True,
        ),
        sa.Column("detail", sa.JSON(), nullable=True),
        sa.Column("created_at", TZ_DT, nullable=False, server_default=sa.func.now()),
    )
    op.create_index("ix_audit_request_created", "audit_log", ["request_id", "created_at"])

    op.create_table(
        "payment",
        sa.Column("payment_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column(
            "request_id",
            sa.Integer(),
            sa.ForeignKey("disbursement_request.request_id"),
            nullable=False,
            unique=True,
        ),
        sa.Column("amount", MONEY, nullable=False),
        sa.Column("marked_by", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=False),
        sa.Column("paid_at", TZ_DT, nullable=False, server_default=sa.func.now()),
    )

    op.create_table(
        "notification",
        sa.Column("notification_id", sa.Integer(), primary_key=True, autoincrement=True),
        sa.Column("recipient_id", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=False),
        sa.Column(
            "request_id",
            sa.Integer(),
            sa.ForeignKey("disbursement_request.request_id"),
            nullable=False,
        ),
        sa.Column("type", sa.String(length=30), nullable=False),
        sa.Column("channel", sa.String(length=10), nullable=False),
        sa.Column("sent_at", TZ_DT, nullable=False, server_default=sa.func.now()),
        sa.Column("read_at", TZ_DT, nullable=True),
    )

    op.create_table(
        "system_setting",
        sa.Column("key", sa.String(length=120), primary_key=True),
        sa.Column("value", sa.String(length=255), nullable=False),
        sa.Column("updated_by", sa.Integer(), sa.ForeignKey("users.user_id"), nullable=True),
        sa.Column("updated_at", TZ_DT, nullable=False, server_default=sa.func.now()),
    )


def downgrade() -> None:
    # Reverse FK-dependency order.
    op.drop_table("system_setting")
    op.drop_table("notification")
    op.drop_table("payment")
    op.drop_index("ix_audit_request_created", table_name="audit_log")
    op.drop_table("audit_log")
    op.drop_table("approval")
    op.drop_table("attachment")
    op.drop_table("request_line")
    op.drop_index("ix_request_status", table_name="disbursement_request")
    op.drop_index("ix_request_requester_status", table_name="disbursement_request")
    op.drop_table("disbursement_request")
    op.drop_table("categories")
    op.drop_table("user_role")
    op.drop_table("users")
    op.drop_table("roles")
