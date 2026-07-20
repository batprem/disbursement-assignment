# HTTP Contract: Routes

Server-rendered pages + HTMX fragments (no JSON API — ADR-0001). All POSTs carry a CSRF token and require an authenticated session unless noted. Role guards in brackets. HTMX endpoints return HTML partials; full pages return layouts. Errors: 403 for role/ownership violations, 409 for invalid state transitions (rendered as an inline alert partial), 422 for validation failures re-rendering the form with messages.

## Auth & shell

| Method & Path | Who | Behavior |
|---|---|---|
| GET /login | anon | login page |
| POST /login | anon | authenticate (bcrypt), create session; 422 on bad credentials |
| POST /logout | any | destroy session |
| POST /locale | any | toggle th/en, persist on user, redirect back (FR-022) |
| GET / | any | dashboard: my requests + (approvers) pending queue badge |

## Requests (requester)

| Method & Path | Who | Behavior |
|---|---|---|
| GET /requests | any | list my requests (approvers also see queue link) |
| GET /requests/new | requester+ | new draft form |
| POST /requests | requester+ | create draft |
| GET /requests/{id} | owner/involved approver/finance/admin | detail: lines, total, status, audit trail |
| GET /requests/{id}/edit | owner, draft/rejected only | edit form |
| POST /requests/{id} | owner, draft/rejected | update title/note |
| POST /requests/{id}/lines | owner, draft/rejected | HTMX: add line (validates category, qty ≥1, price >0); returns lines fragment + new total |
| POST /requests/{id}/lines/{lineId}/delete | owner, draft/rejected | HTMX: remove line; returns fragment |
| POST /requests/{id}/submit | owner | guard ≥1 line; captures threshold + manager; routes + notifies; 409 if empty/invalid state |
| POST /requests/{id}/withdraw | owner | submitted → draft, only if no approval recorded (409 otherwise) |
| POST /requests/{id}/cancel | owner | draft/submitted → cancelled (409 after any approval) |

## Approvals (manager / finance)

| Method & Path | Who | Behavior |
|---|---|---|
| GET /approvals | manager/finance/admin | pending queue for the current user (FR-015) |
| POST /requests/{id}/approve | current approver | manager step → approved or awaiting_finance by threshold; finance step → approved; self-approval always 403 (FR-013); notifies next party |
| POST /requests/{id}/reject | current approver | reason required (422 if blank); → rejected; notifies requester |

## Finance

| Method & Path | Who | Behavior |
|---|---|---|
| POST /requests/{id}/pay | finance | approved → paid; notifies requester |
| GET /exports/payment-run?from=&to= | finance | CSV download (UTF-8 BOM): approved not-paid, one row per request — id, requester, title, total THB, approved date (FR-021) |

## Admin

| Method & Path | Who | Behavior |
|---|---|---|
| GET /admin/users, POST /admin/users, POST /admin/users/{id} | admin | create/edit users: role, manager assignment, active, reset password (FR-019) |
| GET /admin/settings, POST /admin/settings/threshold | admin | view/change Finance Threshold; applies to future submissions only (FR-014) |
| POST /admin/requests/{id}/reassign | admin | reassign current approver, reason required, audited (FR-020) |
| POST /admin/requests/{id}/force-status | admin | force transition, reason required, audited; line items/amounts remain untouchable (FR-020) |

## Email notifications (outbound contract)

| Trigger | Recipient | Content |
|---|---|---|
| submit / manager-approve above threshold / reassign | next approver | request link, requester, title, total (recipient locale) |
| approve (final) / reject / mark paid | requester | outcome; rejection includes reason (FR-016) |
