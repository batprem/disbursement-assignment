# ER Diagram & Data Dictionary — Disbursement System

| | |
|---|---|
| **Status** | v0.2 — aligned with [SRS v0.2](./SRS.md); all open questions resolved (see [SRS §8](./SRS.md)) |
| **Related docs** | [SRS](./SRS.md) · [ADRs](./ADR.md) · [Glossary (CONTEXT.md)](../CONTEXT.md) |

---

## 1. Entity-Relationship Diagram

```mermaid
erDiagram
    USER ||--o{ USER_ROLE : "holds"
    ROLE ||--o{ USER_ROLE : "granted via"
    USER ||--o{ USER : "manages (manager_id)"
    USER ||--o{ DISBURSEMENT_REQUEST : "raises"
    DISBURSEMENT_REQUEST ||--|{ REQUEST_LINE : "contains 1..*"
    REQUEST_LINE }o--o| CATEGORY : "classified as (per line)"
    REQUEST_LINE ||--o{ ATTACHMENT : "receipts (phase 2)"
    USER ||--o{ ATTACHMENT : "uploads"
    DISBURSEMENT_REQUEST ||--o{ APPROVAL : "decided by 0..*"
    USER ||--o{ APPROVAL : "decides"
    DISBURSEMENT_REQUEST ||--o{ AUDIT_LOG : "journaled in"
    USER ||--o{ AUDIT_LOG : "performs"
    DISBURSEMENT_REQUEST ||--o| PAYMENT : "settled by 0..1"
    USER ||--o{ PAYMENT : "marks"
    DISBURSEMENT_REQUEST ||--o{ NOTIFICATION : "triggers"
    USER ||--o{ NOTIFICATION : "receives"

    USER {
        int user_id PK
        string full_name
        string email "unique"
        string password_hash "simple internal auth — ADR-0004"
        int manager_id FK "nullable; self-ref USER.user_id; Admin-maintained"
        boolean is_active
        timestamp created_at
    }
    ROLE {
        int role_id PK
        string code "requester | manager | finance | admin"
        string name_th
    }
    USER_ROLE {
        int user_id FK "composite PK"
        int role_id FK "composite PK — Bob holds requester+manager"
    }
    DISBURSEMENT_REQUEST {
        int request_id PK
        int requester_id FK "USER.user_id"
        string title "required"
        string note "optional"
        string status "draft|pending_manager|pending_finance|approved|rejected|cancelled|paid"
        decimal total_amount "12,2 — system-computed (FR-003)"
        string currency "always THB in pilot — ADR-0003"
        timestamp submitted_at "nullable"
        timestamp created_at
        timestamp updated_at
    }
    REQUEST_LINE {
        int line_id PK
        int request_id FK
        int seq "display order"
        string description
        decimal quantity "10,2 — > 0"
        decimal unit_price "12,2 — >= 0"
        decimal line_total "12,2 — qty x unit_price (FR-003)"
        int category_id FK "nullable — per line"
    }
    CATEGORY {
        int category_id PK
        string code "travel|equipment|entertainment|misc"
        string name_th
    }
    ATTACHMENT {
        int attachment_id PK
        int line_id FK "REQUEST_LINE.line_id"
        int uploaded_by FK "USER.user_id"
        string file_name
        string content_type
        int size_bytes
        timestamp created_at
    }
    APPROVAL {
        int approval_id PK
        int request_id FK
        string step "manager | finance"
        int approver_id FK "USER.user_id — never the requester (FR-011)"
        string decision "approved | rejected"
        string reason "required when rejected (FR-008)"
        timestamp decided_at
        constraint unique_request_step "UNIQUE(request_id, step)"
    }
    AUDIT_LOG {
        bigint log_id PK
        int actor_id FK "USER.user_id"
        string action "create|edit|submit|approve|reject|cancel|mark_paid|correction_note|settings_change"
        int request_id FK "nullable — null for non-request actions"
        jsonb detail "before/after snapshot"
        timestamp created_at "append-only — no updated_at (ADR-0001)"
    }
    PAYMENT {
        int payment_id PK
        int request_id FK "UNIQUE — one settlement per request"
        decimal amount "12,2"
        int marked_by FK "USER.user_id (Finance)"
        timestamp paid_at
    }
    NOTIFICATION {
        int notification_id PK
        int recipient_id FK "USER.user_id"
        int request_id FK
        string type "approval_requested | decision_made | paid"
        string channel "in_app | email"
        timestamp sent_at
        timestamp read_at "nullable"
    }
    SYSTEM_SETTING {
        string key PK "e.g. approval_threshold_baht"
        string value
        int updated_by FK
        timestamp updated_at
    }
```

## 2. Data Dictionary

### USER
Employees and system users. A user may hold several roles (Bob is both Requester and Manager) and has at most one direct manager for approval routing. When a user *is* a manager and raises a request, routing skips them and goes to their own manager, falling back to Finance (FR-011).

| Field | Type | Constraints | Notes |
|---|---|---|---|
| user_id | int | PK | |
| full_name | varchar(120) | NOT NULL | |
| email | varchar(160) | NOT NULL, UNIQUE | login identifier + notification address |
| password_hash | varchar(255) | NOT NULL | simple internal auth, no SSO in pilot (ADR-0004) |
| manager_id | int | FK → USER.user_id, NULL | approver routing; maintained manually by Admin |
| is_active | boolean | NOT NULL, default true | soft deactivation |
| created_at | timestamp | NOT NULL | |

### ROLE / USER_ROLE
Fixed role catalogue (`requester`, `manager`, `finance`, `admin`) with a join table so users can hold multiple roles.

### DISBURSEMENT_REQUEST
The central aggregate (glossary: `DisbursementRequest` — covers both reimbursement of money already spent and payment for purchases not yet made).

| Field | Type | Constraints | Notes |
|---|---|---|---|
| request_id | int | PK | |
| requester_id | int | FK → USER, NOT NULL | |
| title | varchar(200) | NOT NULL | FR-001 |
| note | text | NULL | FR-001 |
| status | enum | NOT NULL, default `draft` | see state machine in SRS §7 |
| total_amount | decimal(12,2) | NOT NULL, default 0 | recomputed on every line change; never client-supplied (FR-003) |
| currency | char(3) | NOT NULL, default `THB` | future multi-currency is additive (ADR-0003) |
| submitted_at | timestamp | NULL | set on first submit |
| created_at / updated_at | timestamp | NOT NULL | |

**Indexes:** `(requester_id, status)`, `(status)` for approver queues & CSV export (FR-013, FR-020).

### REQUEST_LINE
One claimed item within a request ("monitor ×2 @ 5,000"). Editable only while the parent is `draft`; afterwards immutable (corrections via clone or audited note, never in place).

| Field | Type | Constraints | Notes |
|---|---|---|---|
| line_id | int | PK | |
| request_id | int | FK → DISBURSEMENT_REQUEST, NOT NULL | cascade delete only while parent is `draft` |
| seq | int | NOT NULL | ordering |
| description | varchar(300) | NOT NULL | |
| quantity | decimal(10,2) | NOT NULL, > 0 | |
| unit_price | decimal(12,2) | NOT NULL, ≥ 0 | |
| line_total | decimal(12,2) | NOT NULL | stored value of `quantity × unit_price` (FR-003) |
| category_id | int | FK → CATEGORY, NULL | per-line classification (resolved A5) |

### CATEGORY
Lookup: `travel`, `equipment`, `entertainment`, `misc` — seed data, Admin-editable. For filtering/reporting (SRS FR-006; phase-2 UI, data model ready now).

### ATTACHMENT *(phase 2)*
Optional receipt evidence per line (resolved A11). Table exists in the model from day one; upload UI ships in phase 2.

| Field | Type | Constraints | Notes |
|---|---|---|---|
| attachment_id | int | PK | |
| line_id | int | FK → REQUEST_LINE, NOT NULL | per-line, not per-request |
| uploaded_by | int | FK → USER, NOT NULL | |
| file_name | varchar(255) | NOT NULL | |
| content_type | varchar(100) | NOT NULL | images/pdf expected |
| size_bytes | int | NOT NULL | cap to be set in phase 2 |
| created_at | timestamp | NOT NULL | immutable like other evidence |

### APPROVAL
One decision by one approver at one step. Rows are only ever inserted, never updated — the sequence of rows *is* the decision history. Rejected is terminal; a fixed request gets cloned into a new request rather than re-decided (FR-015).

| Field | Type | Constraints | Notes |
|---|---|---|---|
| approval_id | int | PK | |
| request_id | int | FK, NOT NULL | |
| step | enum(`manager`,`finance`) | NOT NULL | finance row exists only when total > threshold (FR-009) |
| approver_id | int | FK → USER, NOT NULL | must differ from `requester_id`; self-approval blocked (FR-011) |
| decision | enum(`approved`,`rejected`) | NOT NULL | |
| reason | text | NOT NULL when `rejected` | FR-008 |
| decided_at | timestamp | NOT NULL | |

**Constraint:** `UNIQUE(request_id, step)` — one decision per step.

### AUDIT_LOG
Append-only journal answering "who did what when" (Dave / year-end audit). **No update/delete path in application code** (ADR-0001). Includes `correction_note` for post-payment fixes (FR-017).

| Field | Type | Constraints | Notes |
|---|---|---|---|
| log_id | bigint | PK | |
| actor_id | int | FK → USER, NOT NULL | Admin actions included |
| action | varchar(40) | NOT NULL | create, edit, submit, approve, reject, cancel, mark_paid, correction_note, settings_change |
| request_id | int | FK, NULL | null for settings/user-management events |
| detail | jsonb | NULL | before/after values for edits; correction text for notes |
| created_at | timestamp | NOT NULL | the only timestamp — immutable row |

**Index:** `(request_id, created_at)`.

### PAYMENT
Records finance marking money as sent. Separate from the request row so the settlement event is itself immutable history. **One-way in the pilot** — there is no void/refund record; post-payment corrections are audited notes plus out-of-system settlement (FR-017).

| Field | Type | Constraints | Notes |
|---|---|---|---|
| payment_id | int | PK | |
| request_id | int | FK, UNIQUE, NOT NULL | one settlement per request |
| amount | decimal(12,2) | NOT NULL | normally equals `total_amount` |
| marked_by | int | FK → USER, NOT NULL | Finance |
| paid_at | timestamp | NOT NULL | |

### NOTIFICATION
Outbox of "told the approver / told the requester" events (FR-018/FR-019). Channels: `in_app` and `email`.

### SYSTEM_SETTING
Key/value config owned by Admin. First entry: `approval_threshold_baht = 10000` (FR-010). Changes themselves are journaled to AUDIT_LOG.

## 3. Design notes

- **Totals are stored but recomputed server-side** (FR-003) — stored for cheap reporting/CSV, never trusted from the client.
- **Status lives on the request; history lives in APPROVAL + AUDIT_LOG.** Status answers "where is it now?"; the two log tables answer "how did it get there?" (ADR-0001).
- **Currency column exists from day one** even though only THB is used, so adding USD later is a data migration, not a schema redesign (ADR-0003).
- **Category and attachments are modeled now, UI in phase 2** — adding the tables later would mean backfilling; adding a screen later costs nothing.
