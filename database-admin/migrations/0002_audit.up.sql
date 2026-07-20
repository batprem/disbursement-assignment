-- 0002_audit.up.sql
-- Append-only audit trail (ADR-0002). Immutability is enforced two ways:
--   1. a BEFORE UPDATE OR DELETE trigger that always raises an exception, and
--   2. UPDATE/DELETE grants revoked from the app role (see database-admin/roles.sql).
-- Entries are written in the same transaction as the state change (FR-017/018).

BEGIN;

CREATE TABLE audit_entries (
    id          bigserial    PRIMARY KEY,
    request_id  bigint       NOT NULL REFERENCES requests (id),
    actor_id    bigint       NOT NULL REFERENCES users (id),
    action      audit_action NOT NULL,
    reason      text,                                  -- required for reject/admin actions (app-enforced)
    occurred_at timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_entries_request_id ON audit_entries (request_id);
CREATE INDEX idx_audit_entries_actor_id   ON audit_entries (actor_id);
CREATE INDEX idx_audit_entries_occurred_at ON audit_entries (occurred_at);

-- Block any attempt to mutate or remove an audit row, regardless of role.
CREATE FUNCTION audit_entries_block_write() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_entries is append-only: % is not permitted (ADR-0002)', TG_OP
        USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_entries_append_only
    BEFORE UPDATE OR DELETE ON audit_entries
    FOR EACH ROW EXECUTE FUNCTION audit_entries_block_write();

COMMIT;
