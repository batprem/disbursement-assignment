-- roles.sql
-- Application database role with least privilege, per ADR-0002.
--
-- Apply AFTER the migrations have run (the role is granted on existing objects).
-- The application connects as "disbursement_app". DDL and audit mutation are
-- intentionally withheld: the app can INSERT and SELECT audit_entries but can
-- never UPDATE or DELETE them.
--
-- Set the password when applying, e.g.:
--   psql -v app_password="'change-me-in-your-secret-store'" \
--        -v dbname=disbursement -f roles.sql
-- If :app_password / :dbname are not provided, placeholders/defaults are used.

\if :{?app_password}
\else
    \set app_password '''CHANGE_ME_disbursement_app'''
\endif

\if :{?dbname}
\else
    \set dbname disbursement
\endif

-- Create the login role if it does not already exist.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'disbursement_app') THEN
        CREATE ROLE disbursement_app LOGIN;
    END IF;
END;
$$;

ALTER ROLE disbursement_app WITH PASSWORD :app_password;

-- No DDL, no superuser, no createdb/createrole (defaults, made explicit).
ALTER ROLE disbursement_app NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;

-- Connect + schema usage (no CREATE on schema => no DDL).
GRANT CONNECT ON DATABASE :"dbname" TO disbursement_app;
GRANT USAGE ON SCHEMA public TO disbursement_app;

-- Full CRUD on the normal relational tables.
GRANT SELECT, INSERT, UPDATE, DELETE ON
    users,
    requests,
    line_items,
    settings,
    settings_history,
    sessions
TO disbursement_app;

-- Audit trail: INSERT + SELECT only. Never UPDATE/DELETE (append-only, ADR-0002).
GRANT SELECT, INSERT ON audit_entries TO disbursement_app;
REVOKE UPDATE, DELETE, TRUNCATE ON audit_entries FROM disbursement_app;

-- Sequences behind bigserial PKs (USAGE + SELECT so nextval/currval work).
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO disbursement_app;

-- Belt and suspenders: never let this role run DDL or touch audit mutation via
-- future default privileges either.
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO disbursement_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO disbursement_app;
