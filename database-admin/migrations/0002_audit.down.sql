-- 0002_audit.down.sql
-- Reverse of 0002_audit.up.sql.

BEGIN;

DROP TRIGGER IF EXISTS trg_audit_entries_append_only ON audit_entries;
DROP FUNCTION IF EXISTS audit_entries_block_write();
DROP TABLE IF EXISTS audit_entries;

COMMIT;
