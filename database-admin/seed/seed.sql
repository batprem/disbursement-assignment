-- seed.sql
-- Idempotent seed data for the Online Reimbursement System.
-- Safe to run repeatedly (ON CONFLICT DO NOTHING).
-- Apply after migrations 0001 and 0002.

BEGIN;

-- Initial admin user.
--   username     : admin
--   password     : admin1234   (plaintext, for the pilot only -- change in production)
--   password_hash: bcrypt cost 10 of the above (verified with htpasswd -vbB)
INSERT INTO users (username, password_hash, display_name, email, role, locale, active)
VALUES (
    'admin',
    '$2a$10$55b4SIa/AX/ygROjOTtqm.LzX8/42TxNw.yiIJRVtJuFHx1Piarpa',
    'Dave (Admin)',
    'admin@example.co.th',
    'admin',
    'en',
    true
)
ON CONFLICT (username) DO NOTHING;

-- Settings singleton: Finance Threshold = 1,000,000 satang (10,000 THB).
INSERT INTO settings (id, finance_threshold_satang)
VALUES (true, 1000000)
ON CONFLICT (id) DO NOTHING;

COMMIT;
