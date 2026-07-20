-- 0001_init.down.sql
-- Reverse of 0001_init.up.sql. Drops in dependency order.

BEGIN;

DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS settings_history;
DROP TABLE IF EXISTS settings;
DROP TABLE IF EXISTS line_items;
DROP TABLE IF EXISTS requests;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS set_updated_at();

DROP TYPE IF EXISTS audit_action;
DROP TYPE IF EXISTS line_category;
DROP TYPE IF EXISTS request_status;
DROP TYPE IF EXISTS user_locale;
DROP TYPE IF EXISTS user_role;

COMMIT;
