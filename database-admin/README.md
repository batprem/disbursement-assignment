# database-admin

PostgreSQL 16 schema, audit immutability, roles, and seed data for the Online
Reimbursement System (feature `001-online-reimbursement`).

Authoritative model: [`specs/001-online-reimbursement/data-model.md`](../specs/001-online-reimbursement/data-model.md).
Audit design: [`docs/adr/0002-postgres-append-only-audit.md`](../docs/adr/0002-postgres-append-only-audit.md).

## Layout

```
database-admin/
├── migrations/        golang-migrate files (NNNN_name.up.sql / .down.sql)
│   ├── 0001_init.up.sql / 0001_init.down.sql     enums, core tables, sessions
│   └── 0002_audit.up.sql / 0002_audit.down.sql   audit_entries + append-only trigger
├── roles.sql          least-privilege application role (disbursement_app)
├── seed/seed.sql      idempotent seed: admin user + finance threshold
└── README.md
```

Money is stored as `BIGINT` satang (1 THB = 100 satang). Timestamps are
`timestamptz`. Statuses, roles, locales, categories, and audit actions are
PostgreSQL `ENUM` types.

## Applying everything (fresh database)

The migrations are owned by an admin/migration role (able to run DDL). The
application then connects as the least-privilege `disbursement_app` role, which
has no DDL rights and can only INSERT/SELECT on `audit_entries`.

```bash
# 1. Run migrations with golang-migrate (as the admin/owner role).
migrate -path database-admin/migrations \
        -database "postgres://admin:PASS@localhost:5432/disbursement?sslmode=disable" \
        up

# 2. Create the application role and grant least privilege (as the owner role).
#    Provide the app password and the target database name.
psql "postgres://admin:PASS@localhost:5432/disbursement" \
     -v app_password="'a-strong-secret'" \
     -v dbname=disbursement \
     -f database-admin/roles.sql

# 3. Seed initial data (idempotent; owner or a role with INSERT on the tables).
psql "postgres://admin:PASS@localhost:5432/disbursement" \
     -f database-admin/seed/seed.sql
```

Rolling a migration back:

```bash
migrate -path database-admin/migrations \
        -database "postgres://admin:PASS@localhost:5432/disbursement?sslmode=disable" \
        down 1
```

## The application connects as `disbursement_app`

The Go application must use the `disbursement_app` role, **not** the owner role.
That role can:

- SELECT / INSERT / UPDATE / DELETE on `users`, `requests`, `line_items`,
  `settings`, `settings_history`, `sessions`;
- **only** SELECT / INSERT on `audit_entries` (UPDATE/DELETE/TRUNCATE revoked);
- USAGE + SELECT on sequences (so `bigserial` inserts work);
- no DDL, no superuser.

## Audit immutability (ADR-0002)

`audit_entries` is append-only, enforced two independent ways:

1. A `BEFORE UPDATE OR DELETE` trigger (`audit_entries_block_write`) that always
   `RAISE EXCEPTION` — this blocks *any* role, including the owner.
2. UPDATE/DELETE privileges revoked from `disbursement_app`.

Never grant the app role UPDATE/DELETE on `audit_entries`, and never drop the
trigger outside a reviewed migration.

## Seeded credentials

| Field    | Value                 |
|----------|-----------------------|
| username | `admin`               |
| password | `admin1234`           |
| role     | `admin`               |
| email    | `admin@example.co.th` |

Change the admin password before any non-pilot use.
