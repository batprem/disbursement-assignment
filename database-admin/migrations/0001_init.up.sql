-- 0001_init.up.sql
-- Initial schema for the Online Reimbursement System (feature 001).
-- Target: PostgreSQL 16. Money is stored as BIGINT satang (1 THB = 100 satang).
-- Authoritative model: specs/001-online-reimbursement/data-model.md

BEGIN;

-- ---------------------------------------------------------------------------
-- Enumerated types
-- ---------------------------------------------------------------------------
CREATE TYPE user_role      AS ENUM ('requester', 'manager', 'finance', 'admin');
CREATE TYPE user_locale    AS ENUM ('th', 'en');
CREATE TYPE request_status AS ENUM (
    'draft', 'submitted', 'awaiting_finance', 'approved', 'rejected', 'paid', 'cancelled'
);
CREATE TYPE line_category  AS ENUM ('travel', 'equipment', 'entertainment', 'misc');
CREATE TYPE audit_action   AS ENUM (
    'submit', 'withdraw', 'approve_manager', 'approve_finance',
    'reject', 'cancel', 'mark_paid', 'admin_override', 'admin_reassign'
);

-- ---------------------------------------------------------------------------
-- Shared trigger: keep updated_at current on any UPDATE
-- ---------------------------------------------------------------------------
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ---------------------------------------------------------------------------
-- users
-- ---------------------------------------------------------------------------
CREATE TABLE users (
    id            bigserial PRIMARY KEY,
    username      text        NOT NULL UNIQUE,
    password_hash text        NOT NULL,               -- bcrypt
    display_name  text        NOT NULL,
    email         text        NOT NULL,
    role          user_role   NOT NULL,               -- exactly one role (FR-019)
    manager_id    bigint      REFERENCES users (id),  -- approving manager; nullable at top of chain
    locale        user_locale NOT NULL DEFAULT 'th',  -- FR-022
    active        boolean     NOT NULL DEFAULT true,   -- deactivate instead of delete
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    -- a user may not be their own manager (deeper cycle checks are app-enforced)
    CONSTRAINT users_not_self_manager CHECK (manager_id IS NULL OR manager_id <> id)
);

CREATE INDEX idx_users_manager_id ON users (manager_id);
CREATE INDEX idx_users_role        ON users (role);

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- requests
-- ---------------------------------------------------------------------------
CREATE TABLE requests (
    id                  bigserial      PRIMARY KEY,
    requester_id        bigint         NOT NULL REFERENCES users (id),
    title               text           NOT NULL,
    note                text,
    status              request_status NOT NULL DEFAULT 'draft',
    total_satang        bigint         NOT NULL DEFAULT 0,   -- recomputed from line items; frozen after submit
    threshold_satang    bigint,                              -- Finance Threshold captured at submission (FR-014)
    current_approver_id bigint         REFERENCES users (id),-- who must act now
    manager_id          bigint         REFERENCES users (id),-- approving manager captured at submission
    submitted_at        timestamptz,
    approved_at         timestamptz,                         -- drives CSV date filter
    paid_at             timestamptz,
    created_at          timestamptz    NOT NULL DEFAULT now(),
    updated_at          timestamptz    NOT NULL DEFAULT now(),
    CONSTRAINT requests_total_nonneg     CHECK (total_satang >= 0),
    CONSTRAINT requests_threshold_nonneg CHECK (threshold_satang IS NULL OR threshold_satang >= 0)
);

CREATE INDEX idx_requests_requester_id        ON requests (requester_id);
CREATE INDEX idx_requests_status              ON requests (status);
CREATE INDEX idx_requests_current_approver_id ON requests (current_approver_id);
CREATE INDEX idx_requests_approved_at         ON requests (approved_at);

CREATE TRIGGER trg_requests_updated_at
    BEFORE UPDATE ON requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- line_items
-- ---------------------------------------------------------------------------
CREATE TABLE line_items (
    id                bigserial     PRIMARY KEY,
    request_id        bigint        NOT NULL REFERENCES requests (id) ON DELETE CASCADE,
    description       text          NOT NULL,
    category          line_category NOT NULL,               -- FR-002
    quantity          integer       NOT NULL,
    unit_price_satang bigint        NOT NULL,
    created_at        timestamptz   NOT NULL DEFAULT now(),
    updated_at        timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT line_items_quantity_min    CHECK (quantity >= 1),
    CONSTRAINT line_items_unit_price_pos  CHECK (unit_price_satang > 0)
);

CREATE INDEX idx_line_items_request_id ON line_items (request_id);

CREATE TRIGGER trg_line_items_updated_at
    BEFORE UPDATE ON line_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- settings (single row, enforced by boolean PK pinned to true)
-- ---------------------------------------------------------------------------
CREATE TABLE settings (
    id                       boolean     PRIMARY KEY DEFAULT true,
    finance_threshold_satang bigint      NOT NULL,          -- seeded 1,000,000 = 10,000 THB
    updated_by               bigint      REFERENCES users (id),
    created_at               timestamptz NOT NULL DEFAULT now(),
    updated_at               timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT settings_single_row  CHECK (id),
    CONSTRAINT settings_threshold_nonneg CHECK (finance_threshold_satang >= 0)
);

CREATE TRIGGER trg_settings_updated_at
    BEFORE UPDATE ON settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- settings_history (one row appended per threshold change, for traceability)
-- ---------------------------------------------------------------------------
CREATE TABLE settings_history (
    id                       bigserial   PRIMARY KEY,
    finance_threshold_satang bigint      NOT NULL,          -- value applied by this change
    changed_by               bigint      REFERENCES users (id),
    changed_at               timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT settings_history_threshold_nonneg CHECK (finance_threshold_satang >= 0)
);

CREATE INDEX idx_settings_history_changed_at ON settings_history (changed_at);

-- ---------------------------------------------------------------------------
-- sessions (managed by alexedwards/scs Postgres store; no domain rules)
-- ---------------------------------------------------------------------------
CREATE TABLE sessions (
    token  text        PRIMARY KEY,
    data   bytea       NOT NULL,
    expiry timestamptz NOT NULL
);

CREATE INDEX idx_sessions_expiry ON sessions (expiry);

COMMIT;
