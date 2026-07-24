# Software Requirements Specification — Disbursement System (เบิกจ่าย)

| | |
|---|---|
| **Version** | 0.2 — all open questions resolved (recommended defaults adopted via `grill-with-docs` session, 2026-07-24) |
| **Status** | READY FOR REVIEW — no `[NEEDS CLARIFICATION]` flags remain; resolution log in §8 |
| **Source input** | `assignments-materials/meeting-notes/meeting-note-raw.md` (Carol, Finance — kickoff dump) |
| **Spec style** | spec-kit conventions: numbered FR/NFR, key entities, assumptions register |
| **Related docs** | [ER Diagram & Data Dictionary](./ER-DIAGRAM.md) · [ADRs](./ADR.md) · [Glossary (CONTEXT.md)](../CONTEXT.md) |

---

## 1. Problem Statement

Reimbursement / เบิกจ่าย today runs on paper + LINE: an employee fills a form, prints it, walks it to the manager, who signs it, then it goes to finance. It takes days, paper gets lost, approvers only learn about pending items when pinged on LINE, and month-end payment runs are built by copy-paste. This system moves the whole flow online.

Explicit steering constraint from the requester (Carol): **"Don't over-engineer it — we want something the team will actually use."**

## 2. Goals & Success Criteria

| # | Goal | Measurable success criterion |
|---|---|---|
| G1 | Zero paper in the request→paid flow | 100% of pilot requests handled in-system |
| G2 | Approvers know without being pinged | Approver notified (in-app queue + email) on every submit; median time-to-first-decision < 1 business day |
| G3 | Finance month-end run without copy-paste | One CSV export replaces the current spreadsheet assembly |
| G4 | Audit survives year-end scrutiny | Any request's full history (who/what/when) reconstructable, immutable |

## 3. User Roles (simplest version, per kickoff)

| Role | Who | Responsibilities |
|---|---|---|
| **Requester** | most employees (Alice's team are the main ones) | Create, edit (draft), submit, cancel, clone own requests |
| **Manager** | e.g. Bob (Alice's manager) | Approve / reject (with reason) requests from direct reports. *A user can simultaneously be a Requester and a Manager — but never approve their own request.* |
| **Finance** | Carol | Approve requests above threshold; mark paid; run month-end export |
| **Admin** | Dave (IT/audit) | Manage users, roles, manager links, settings; unblock stuck requests; audit |

Manager linkage is per-user (Alice → Bob) and **maintained manually by Admin** in the pilot (no HR sync).

## 4. User Scenarios

- **S1 — small reimbursement:** Alice takes a taxi to a client visit (350 THB, already paid). Creates a request titled "Client visit — taxi", one line (taxi, qty 1, 350), saves as draft, tweaks, submits. Bob approves. Total ≤ 10,000 → no finance approval needed → **Approved**. Carol marks it **Paid** in the month-end run.
- **S2 — purchase above threshold:** Alice requests 2 monitors × 5,000 = 10,000 THB → Bob approves → total is *at* the threshold (≤ 10,000) → manager approval suffices. If the total were 10,001+ → routes to Carol (**PendingFinanceApproval**) before becoming Approved.
- **S3 — approver raises own request:** Bob buys team snacks and raises a request himself. The system **does not offer him the approve action**; the request routes to *Bob's own manager*, or to **Finance** if Bob has no manager configured.
- **S4 — mistake before payment:** Alice submits the wrong amount → cancels while pending (cancellation is allowed from Draft up until Paid) → creates a new one.
- **S5 — rejection:** Bob rejects a request with a reason. Alice sees why, and **clones** the rejected request into a new Draft to fix and resubmit. The original stays Rejected (terminal) — it is never reopened or edited.
- **S6 — year-end audit:** Dave opens any historical request and reads its full timeline — create/edit/submit/approve/reject/cancel/paid entries, each with actor and timestamp — from the append-only audit log.
- **S7 — month-end payment run:** Carol downloads a CSV of everything **Approved** (ready to pay), executes bank payments, then marks each **Paid**.
- **S8 — paid but wrong (correction):** A Paid request turns out to be wrong. There is **no un-pay**: Finance records a correction note on the request (audited) and nets it out in the next payment run outside the system.

## 5. Functional Requirements

### 5.1 Request authoring

| ID | Requirement |
|---|---|
| FR-001 | A Requester **shall** create a `DisbursementRequest` with a title (required), a note (optional), and one or more `RequestLine`s. |
| FR-002 | A `RequestLine` **shall** carry a description, a quantity (> 0), and a unit price (≥ 0). |
| FR-003 | The system **shall** compute `line total = quantity × unit price` and `request total = Σ line totals`; totals are system-computed and **not** user-editable. |
| FR-004 | A request **shall** be saved as a **Draft**; the Requester may add/edit/remove lines and fields while in Draft. |
| FR-005 | The Requester **shall** be able to submit a Draft, moving it to **PendingManagerApproval**; after submission the request is no longer editable. |
| FR-006 | Each `RequestLine` **shall** support an optional **Category** (travel, equipment, entertainment, misc) — *per line, not per request* — for future filtering/reporting. *(Phase 2 UI — "not urgent")* |
| FR-007 | Each `RequestLine` **may** carry optional attachments (e.g., receipt photos). Attachments are optional, per-line, and delivered in phase 2. |

### 5.2 Approval & payment

| ID | Requirement |
|---|---|
| FR-008 | The requester's Manager **shall** be able to approve or reject a **PendingManagerApproval** request. Rejection **requires** a reason. |
| FR-009 | If `request total > 10,000 THB` (strictly greater), a manager-approved request **shall** route to **PendingFinanceApproval**; if `≤ 10,000 THB`, manager approval alone makes it **Approved**. Finance **shall** be able to approve or reject (with reason) at that step. |
| FR-010 | The approval threshold **shall** be a configurable system setting, default `10000` THB, changeable by Admin without a release. |
| FR-011 | The system **shall** prevent self-approval: when a Manager raises a request, it routes to *that manager's own manager*; if none is configured, it routes to **Finance**. The approve action is never offered to the requester. |
| FR-012 | Finance **shall** be able to mark an **Approved** request as **Paid** once money actually goes out. **Paid** is terminal ("paid = done"). |
| FR-013 | Finance **shall** be able to export a **CSV** of all **Approved** (ready-to-pay) requests for the month-end payment run. |

### 5.3 Cancellation & corrections

| ID | Requirement |
|---|---|
| FR-014 | The Requester **shall** be able to cancel their own request from any non-terminal state — **Draft through PendingFinanceApproval, up until Paid**. Cancellation is terminal. |
| FR-015 | **Rejected** is terminal. The Requester **shall** be able to **clone** a rejected (or cancelled) request into a new Draft; the original is never edited or reopened. |
| FR-016 | Nothing **shall** be quietly mutable after submission; every correction is visible (rejection reason, cancellation, audited correction notes). |
| FR-017 | The system **shall not** support un-pay/refund of a **Paid** request in the pilot. Corrections **shall** be recorded as an audited note on the Paid request by Finance/Admin, with monetary settlement handled outside the system in the next payment run. |

### 5.4 Notification

| ID | Requirement |
|---|---|
| FR-018 | The system **shall** notify the relevant approver when a request starts waiting on them (on submit → manager; on manager approval above threshold → finance), via an **in-app pending queue and email**. |
| FR-019 | The system **shall** notify the Requester (in-app + email) when their request is approved, rejected (with the reason), cancelled, or marked paid. |
| FR-020 | Approvers **shall** see a queue of requests pending their action; Requesters **shall** see their own requests with current status. |

### 5.5 Audit, categories, administration

| ID | Requirement |
|---|---|
| FR-021 | The system **shall** record an **immutable** audit entry (actor, action, timestamp, before/after where relevant) for: create, edit, submit, approve, reject, cancel, mark-paid, correction notes, and setting changes. |
| FR-022 | Users **shall** log in with simple internal credentials (username/password). No SSO in the pilot (per Carol's P.S.). |
| FR-023 | Admin **shall** manage users, roles (a user may hold several), manager linkages, the approval threshold, and categories, and **shall** be able to unblock stuck requests. All Admin actions are audited. |
| FR-024 | UI labels **shall** be in Thai; domain identifiers in code/API remain English (per [CONTEXT.md](../CONTEXT.md) glossary). |

## 6. Non-Functional Requirements

| ID | Requirement |
|---|---|
| NFR-001 | **Auditability** — every state-changing action is journaled with actor + timestamp; audit records are append-only/immutable (year-end audit, Dave). |
| NFR-002 | **Usability** — simple, low-friction UI that non-technical staff will actually use; responsive web so it works on phones (current habit is LINE); Thai-language labels (FR-024). |
| NFR-003 | **Security** — role-based access control; users see only what their role permits. Internal-only deployment for the pilot. |
| NFR-004 | **Performance** — pilot scale: tens of concurrent users; list/queue screens render < 2 s. |
| NFR-005 | **Availability** — business-hours tolerance; no high-availability requirement in the pilot. |
| NFR-006 | **Retention** — requests + audit log retained for **5 years** (Thai accounting-document norm; confirm with Finance at pilot review). |
| NFR-007 | **Currency** — THB only; amounts stored to 2 decimal places with an explicit currency column (always `THB`), keeping a future multi-currency migration additive. USD explicitly parked. |
| NFR-008 | **Maintainability** — deliberately small footprint ("don't over-engineer"); stack must be operable by a one-person IT function (Dave). |

## 7. State Machine

```
                     ┌──────────────┐
                     │    Draft     │ ← editable by requester; cancellable
                     └──────┬───────┘
               submit       │
                            ▼
               ┌────────────────────────┐
               │ PendingManagerApproval │ ──reject(reason)──► Rejected ──clone──► new Draft
               └───────────┬────────────┘                    (terminal)
           manager approve │
            ┌──────────────┴───────────────┐
            │ total ≤ threshold            │ total > threshold
            ▼                              ▼
      ┌──────────┐             ┌──────────────────────┐
      │ Approved │             │ PendingFinanceApproval │ ──reject(reason)──► Rejected (terminal)
      └────┬─────┘             └──────────┬───────────┘
           │                 finance approve│
           │                              ▼
           │                       ┌──────────┐
           └───── (ready to pay)──►│ Approved │
                                   └────┬─────┘
                            finance mark paid │
                                             ▼
                                       ┌────────┐
                                       │  Paid  │ (terminal — no un-pay; corrections per FR-017)
                                       └────────┘

   Cancelled (terminal) ← requester cancels from ANY non-terminal state, up until Paid (FR-014)
   Self-approval blocked: a Manager's own request routes to their manager, fallback Finance (FR-011)
```

## 8. Resolution Log (formerly open questions — all resolved 2026-07-24)

| ID | Question | Resolution (adopted recommendation) |
|---|---|---|
| A1 | Self-approval? | **Prohibited.** Routes to the requester's own manager; fallback Finance. → FR-011 |
| A2 | Rejected → edit & resubmit? | **Rejected is terminal; clone into a new Draft.** → FR-015 |
| A3 | Cancellation boundary? | **Cancellable from Draft up until Paid.** → FR-014 |
| A4 | Notification channel? | **In-app pending queue + email.** → FR-018/FR-019 |
| A5 | Category per line or request? | **Per line.** → FR-006 |
| A6 | Manager mapping source? | **Manual Admin config** (no HR sync in pilot). → §3 |
| A7 | Scale / performance? | **Tens of users; screens < 2 s.** → NFR-004 |
| A8 | Retention period? | **5 years** (confirm with Finance at pilot review). → NFR-006 |
| A9 | Approval turnaround target? | **< 1 business day** to first decision. → G2 |
| A10 | UI language? | **Thai labels, English identifiers.** → FR-024 |
| A11 | Receipts/attachments? | **Optional attachments per line, phase 2.** → FR-007 |
| A12 | Post-payment correction? | **No un-pay/refund in pilot; audited correction note + settlement outside system.** → FR-017 |

## 9. Out of Scope (pilot)

SSO/fancy auth · multi-currency (USD) · un-pay/refund workflow (corrections per FR-017) · native mobile apps (responsive web instead) · budgets / cost centers · approval delegation while on leave (Admin unblocks) · LINE bot (email + in-app only) · phase-2 UI for category reporting and line attachments (data model supports both from day one).

## 10. Glossary

Canonical domain terms live in [CONTEXT.md](../CONTEXT.md) (repo root) — the single source of truth for vocabulary (`DisbursementRequest`, `RequestLine`, roles, lifecycle states). This spec never redefines them.
