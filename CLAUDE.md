# Override speckit
- Task interaction and storage is PRIMARY on the JIRA board (data-karate.atlassian.net, project SS, board 39) via acli — not markdown files.
- Do not maintain tasks in specs/**/tasks.md; when speckit generates tasks, create them as SS work items instead and manage status/assignment/comments on the board.

# JIRA rules
- Always transition a task to "In Progress" BEFORE starting work on it.
- NEVER transition a task to "Done". When work is finished, move it to "In Review".
- Only the "qa" sub-agent (or a human) may transition tasks from "In Review" to "Done", after verifying them; qa is likewise the only agent allowed to merge code on GitHub.

# Work rules
- Backend must work in backend/ folder as well as frontend/ database-admin/

# Git branch rules
Work only with branch prefix grill-me/

# Git flow rules
- After finishing coding for a batch of tasks and moving them to "In Review": push the working branch to GitHub under the SAME branch name, and open a PR with `gh pr create` targeting the source branch it was cut from (in this project: grill-me/main, e.g. grill-me/001-online-reimbursement → grill-me/main).
- One PR per working branch; subsequent In Review batches on the same branch just push (the open PR updates). Only the "qa" sub-agent merges PRs.

## Active Technologies
- Go 1.22+ (single module in `backend/`) + chi (router), html/template (server rendering), HTMX (vendored JS asset in `frontend/`), alexedwards/scs (sessions), golang.org/x/crypto/bcrypt (passwords), golang-migrate (migrations from `database-admin/`), nicksnyder/go-i18n (TH/EN), std `net/smtp` via go-mail wrapper (SMTP relay) (001-online-reimbursement)
- PostgreSQL 16 — relational state + append-only `audit_entries` table (UPDATE/DELETE revoked + trigger-blocked per ADR-0002); money stored as `BIGINT` satang (001-online-reimbursement)

## Recent Changes
- 001-online-reimbursement: Added Go 1.22+ (single module in `backend/`) + chi (router), html/template (server rendering), HTMX (vendored JS asset in `frontend/`), alexedwards/scs (sessions), golang.org/x/crypto/bcrypt (passwords), golang-migrate (migrations from `database-admin/`), nicksnyder/go-i18n (TH/EN), std `net/smtp` via go-mail wrapper (SMTP relay)
