# Data Model: Online Reimbursement System

Money columns are `BIGINT` satang. All tables get `created_at timestamptz`; mutable tables get `updated_at`. Schema DDL lives in `database-admin/migrations/`.

## users

| Column | Type | Notes |
|---|---|---|
| id | bigserial PK | |
| username | text unique, not null | login name |
| password_hash | text not null | bcrypt |
| display_name | text not null | |
| email | text not null | notification target |
| role | enum: requester, manager, finance, admin | exactly one role (FR-019) |
| manager_id | FK users, nullable | approving manager; required for requester/manager roles unless top of chain |
| locale | enum: th, en (default th) | FR-022 |
| active | boolean default true | deactivate instead of delete |

Rules: a user may not be their own manager; manager chains must not cycle (checked in app on assignment).

## requests

| Column | Type | Notes |
|---|---|---|
| id | bigserial PK | |
| requester_id | FK users, not null | |
| title | text not null | |
| note | text | optional |
| status | enum: draft, submitted, awaiting_finance, approved, rejected, paid, cancelled | |
| total_satang | bigint not null | recomputed from line items on every draft edit; frozen after submit |
| threshold_satang | bigint, null until submitted | Finance Threshold captured at submission (FR-014) |
| current_approver_id | FK users, nullable | who must act now (manager, then finance user pool or reassigned target) |
| manager_id | FK users, null until submitted | approving manager captured at submission |
| submitted_at / approved_at / paid_at | timestamptz nullable | drive CSV date filter (approved_at) |

### State machine

```
draft ──submit──▶ submitted ──manager approve──▶ approved            (total ≤ threshold)
  ▲                   │      └─manager approve──▶ awaiting_finance   (total > threshold)
  │◀──withdraw────────┘                               │
  │◀──reject(reason)── submitted / awaiting_finance ◀─┘ finance approve ──▶ approved
draft/submitted ──cancel──▶ cancelled (terminal)          approved ──mark paid──▶ paid (terminal)
rejected ──edit+resubmit──▶ submitted (restarts at manager)
```

Guards: submit requires ≥1 line item; withdraw/cancel only while no approval recorded; self-approval always forbidden (FR-013) — approver resolution skips the requester (manager's own request → their manager, else finance; finance requester → another finance user); mark-paid only from approved; paid/cancelled terminal except logged admin override (FR-020).

## line_items

| Column | Type | Notes |
|---|---|---|
| id | bigserial PK | |
| request_id | FK requests, not null, cascade | |
| description | text not null | |
| category | enum: travel, equipment, entertainment, misc | required (FR-002) |
| quantity | integer not null, CHECK ≥ 1 | |
| unit_price_satang | bigint not null, CHECK > 0 | |

Editable only while parent request is draft (enforced in app; submit freezes).

## audit_entries (append-only — ADR-0002)

| Column | Type | Notes |
|---|---|---|
| id | bigserial PK | |
| request_id | FK requests, not null | |
| actor_id | FK users, not null | |
| action | enum: submit, withdraw, approve_manager, approve_finance, reject, cancel, mark_paid, admin_override, admin_reassign | |
| reason | text, null | required for reject / admin actions (app-enforced) |
| occurred_at | timestamptz not null default now() | |

DB enforcement: trigger raising exception on UPDATE/DELETE + app role granted INSERT/SELECT only. Written in the same transaction as the state change (FR-017/018).

## settings

Single-row (or key/value) table holding `finance_threshold_satang` (seeded 1,000,000 = 10,000 THB) plus `updated_by`/`updated_at`; every change also appends a `settings_history` row for traceability (FR-014).

## sessions

scs-managed table (token, data, expiry) — infrastructure, no domain rules.

## Relationships summary

users 1—n requests (requester); users 1—n users (manager); requests 1—n line_items; requests 1—n audit_entries; users 1—n audit_entries (actor).
