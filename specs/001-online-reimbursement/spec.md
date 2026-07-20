# Feature Specification: Online Reimbursement (เบิกจ่าย) System

**Feature Branch**: `grill-me/001-online-reimbursement`
**Created**: 2026-07-21
**Status**: Draft
**Input**: User description: "Online reimbursement (เบิกจ่าย) request and approval system replacing the paper + LINE process: draft/submit requests with line items, manager approval, finance approval above a configurable 10,000 THB threshold, mark paid, immutable audit trail, notifications, and month-end CSV payment run export" — refined from `assignments-materials/meeting-notes/meeting-note-raw.md` and a clarification interview. Canonical terminology: `CONTEXT.md`.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Raise and submit a reimbursement request (Priority: P1)

An employee (Requester) creates a Request with a title, an optional note, and one or more Line Items — each with a description, a category (travel, equipment, entertainment, or misc), a quantity, and a unit price in THB. The system totals it automatically. The Requester saves it as a Draft, adjusts the lines as needed, and Submits it when ready, at which point it is locked and routed to their Manager.

**Why this priority**: Without request capture there is nothing to approve or pay — this is the core replacement for the paper form.

**Independent Test**: Can be fully tested by creating, editing, and submitting a Request and verifying the computed total and the locked, pending-manager state — even with approval handled manually.

**Acceptance Scenarios**:

1. **Given** a logged-in Requester, **When** they create a Request titled "Team equipment" with lines "monitor, equipment, qty 2, 5,000 each" and "taxi, travel, qty 1, 350", **Then** the Request is saved as Draft with a computed total of 10,350 THB.
2. **Given** a Draft Request, **When** the Requester edits, adds, or removes Line Items, **Then** the total recalculates and the Draft remains invisible to approvers.
3. **Given** a Draft Request with at least one Line Item, **When** the Requester submits it, **Then** its status becomes Submitted, it can no longer be edited, and it appears in the assigned Manager's pending-approvals queue.
4. **Given** a Draft Request with no Line Items, **When** the Requester tries to submit it, **Then** the system rejects the submission with a clear message.
5. **Given** a Submitted Request with no approval recorded, **When** the Requester withdraws it, **Then** it returns to Draft and disappears from the Manager's queue.

---

### User Story 2 - Manager approval, with finance approval above the threshold (Priority: P1)

The Requester's Manager reviews a Submitted Request and approves or rejects it (rejection requires a reason). If the total is at or under the Finance Threshold (default 10,000 THB), manager approval fully approves the Request. If the total exceeds the threshold, the Request then goes to Finance for a second approval. A rejected Request returns to the Requester, who can edit and resubmit it, restarting approval from the Manager.

**Why this priority**: The two-tier approval rule is the central business control — it is the specific bottleneck ("everything lands on finance's desk") the system exists to fix.

**Independent Test**: Submit one Request at 10,000 THB and one at 10,001 THB and verify the first is fully Approved on manager approval while the second waits for Finance.

**Acceptance Scenarios**:

1. **Given** a Submitted Request totalling 10,000 THB, **When** the Manager approves it, **Then** its status becomes Approved with no finance step.
2. **Given** a Submitted Request totalling 10,001 THB, **When** the Manager approves it, **Then** it moves to awaiting Finance approval and appears in Finance's pending queue.
3. **Given** a Request awaiting Finance approval, **When** Finance approves it, **Then** its status becomes Approved.
4. **Given** a Submitted Request, **When** the Manager (or Finance) rejects it without entering a reason, **Then** the rejection is not accepted until a reason is provided.
5. **Given** a Rejected Request, **When** the Requester edits and resubmits it, **Then** it re-enters the queue at the Manager step regardless of who rejected it.
6. **Given** a Request raised by a Manager, **When** it is submitted, **Then** it routes to that Manager's own manager (or to Finance if they have none) — the system never allows anyone to approve their own Request.
7. **Given** the Admin changes the Finance Threshold to 20,000 THB, **When** a 15,000 THB Request submitted *before* the change is manager-approved, **Then** it still requires Finance approval; a 15,000 THB Request submitted *after* the change does not.

---

### User Story 3 - Mark paid and export the payment run (Priority: P2)

At month end, Finance downloads a CSV of all Approved, not-yet-Paid Requests (one row per Request with totals, filterable by date range) for the payment run. When the money actually goes out, Finance marks each Request Paid — the terminal state.

**Why this priority**: Closes the loop financially and removes Carol's manual copy-paste, but the approval flow (P1) already delivers value without it.

**Independent Test**: Approve several Requests, export the CSV, verify its contents match the Approved set, mark one Paid, and verify it leaves the next export.

**Acceptance Scenarios**:

1. **Given** three Approved and one Paid Request, **When** Finance downloads the Payment Run Export, **Then** the CSV contains exactly the three Approved Requests, one row each, with requester, title, total, and approval date.
2. **Given** an Approved Request, **When** Finance marks it Paid, **Then** its status becomes Paid and no further status change is possible for anyone except via a logged Admin override.
3. **Given** a date-range filter, **When** Finance exports, **Then** only Approved Requests within that range are included.
4. **Given** a Request that is not fully Approved, **When** Finance attempts to mark it Paid, **Then** the system refuses.

---

### User Story 4 - Notifications and pending queues (Priority: P2)

Approvers see an in-app pending-approvals queue and receive an email when a Request needs their action. Requesters are notified by email when their Request is approved, rejected, or paid.

**Why this priority**: Directly addresses Bob's complaint — requests sitting for a week because nobody knew they were waiting — but the system functions without it.

**Independent Test**: Submit a Request and verify the Manager's queue badge and email; approve it and verify the Requester's email.

**Acceptance Scenarios**:

1. **Given** a Requester submits a Request, **When** submission completes, **Then** the assigned Manager receives an email and the Request appears in their in-app pending queue.
2. **Given** a Manager approves an above-threshold Request, **When** it moves to Finance, **Then** Finance is notified and the Manager's queue no longer shows it.
3. **Given** a Request is approved, rejected, or marked Paid, **When** the state change occurs, **Then** the Requester receives an email including (for rejection) the reason.

---

### User Story 5 - Cancellation (Priority: P3)

A Requester can cancel a Request they raised by mistake, as long as no approval has been recorded (status Draft or Submitted). Cancelled is terminal. Once the Manager has approved — even if Finance approval is still pending — cancellation is no longer available.

**Why this priority**: A safety valve, used occasionally; the core flow works without it.

**Independent Test**: Cancel a Submitted Request and verify it leaves the approval queue; attempt to cancel a manager-approved one and verify refusal.

**Acceptance Scenarios**:

1. **Given** a Draft or Submitted Request, **When** the Requester cancels it, **Then** its status becomes Cancelled and it disappears from all approval queues.
2. **Given** an above-threshold Request already approved by the Manager and awaiting Finance, **When** the Requester attempts to cancel, **Then** the system refuses.

---

### User Story 6 - Audit trail (Priority: P1)

Every action — submit, withdraw, approve, reject, cancel, mark-paid, admin override — is recorded with actor, action, timestamp, and reason where applicable. The trail is immutable: no user, including Admin, can edit or delete entries. IT/audit can review it for the year-end audit.

**Why this priority**: A hard requirement from IT/audit ("nothing quietly editable after the fact"); shipping without it is not acceptable to the stakeholders.

**Independent Test**: Perform each lifecycle action on a Request and verify a complete, correctly ordered, unmodifiable trail.

**Acceptance Scenarios**:

1. **Given** a Request that has been submitted, manager-approved, finance-approved, and paid, **When** its audit trail is viewed, **Then** it lists all four actions with the correct actor and timestamp for each.
2. **Given** any audit entry, **When** any user (including Admin) attempts to edit or delete it, **Then** no mechanism exists to do so.
3. **Given** an Admin override (forced transition or approver reassignment), **When** it is performed, **Then** the trail records the Admin, the action, the mandatory reason, and the timestamp.

---

### User Story 7 - Administration (Priority: P2)

The Admin creates user accounts (username + password), assigns each user exactly one role (Requester, Manager, Finance, Admin), assigns each Requester's approving Manager, and sets the Finance Threshold. For stuck Requests, the Admin can force a status transition or reassign the approver — always with a mandatory reason, always audit-logged. The Admin cannot edit a Request's Line Items or amounts.

**Why this priority**: Needed to operate the pilot, but exercised rarely compared to the daily request flow.

**Independent Test**: Create a user, assign role and manager, submit a Request as that user, and verify routing; reassign a stuck approval and verify the log.

**Acceptance Scenarios**:

1. **Given** the Admin creates a user with the Requester role and assigns Bob as their Manager, **When** that user submits a Request, **Then** it routes to Bob.
2. **Given** a Request stuck awaiting an unavailable approver, **When** the Admin reassigns the approval to another eligible approver with a reason, **Then** the new approver is notified and the reassignment is audit-logged.
3. **Given** any Request, **When** the Admin attempts to change its Line Items or amounts, **Then** the system provides no way to do so.

---

### Edge Cases

- A Manager with no Manager of their own raises an above-threshold Request → it routes directly to Finance for the (single remaining) approval; the self-approval block still applies.
- A user holding the Finance role raises their own above-threshold Request → another Finance user (or Admin reassignment) must give finance approval; they cannot approve it themselves.
- The Finance Threshold changes while Requests are in flight → each Request keeps the threshold in force at its submission time (boundary rule: strictly greater than the threshold requires finance approval; equal does not).
- A Requester's assigned Manager changes while their Request sits in the old Manager's queue → newly submitted Requests route to the new Manager; in-flight ones are moved via Admin reassignment.
- Withdraw races an approval: withdrawal is only valid while no approval is recorded — if the Manager's approval lands first, the withdrawal is refused.
- A Request is rejected twice (by Manager, then after resubmission by Finance) → each rejection and resubmission cycle is fully recorded in the audit trail.
- A Paid Request turns out to be wrong → no in-system reversal; correction is handled outside the system (documented limitation).
- Quantity or unit price of zero or negative → rejected on entry; each Line Item needs a quantity of at least 1 and a unit price greater than 0.

## Requirements *(mandatory)*

### Functional Requirements

**Requests and line items**

- **FR-001**: The system MUST let a Requester create a Request with a title (required), a note (optional), and one or more Line Items.
- **FR-002**: Each Line Item MUST have a description, a category from the fixed list (travel, equipment, entertainment, misc), a quantity ≥ 1, and a unit price > 0 in THB.
- **FR-003**: The system MUST compute each Request's total as the sum of quantity × unit price across its Line Items; all amounts are THB only.
- **FR-004**: A Draft Request MUST be editable by its Requester and invisible to approvers.

**Lifecycle**

- **FR-005**: A Requester MUST be able to submit a Draft Request containing at least one Line Item; submission locks the Request from editing and routes it to the Requester's assigned Manager.
- **FR-006**: A Requester MUST be able to withdraw a Submitted Request back to Draft, only while no approval has been recorded on it.
- **FR-007**: A Requester MUST be able to cancel their own Request while it is Draft or Submitted (no approval recorded); Cancelled is a terminal state.
- **FR-008**: A Manager MUST be able to approve or reject a Submitted Request assigned to them; rejection requires a reason.
- **FR-009**: Manager approval MUST fully approve a Request whose total is at or under the Finance Threshold; if the total exceeds the threshold, the Request MUST then require Finance approval before becoming Approved.
- **FR-010**: Finance MUST be able to approve or reject a Request awaiting finance approval; rejection requires a reason.
- **FR-011**: A Rejected Request MUST return to its Requester, who can edit and resubmit it; resubmission restarts approval from the Manager step.
- **FR-012**: Finance MUST be able to mark a fully Approved Request as Paid; Paid is terminal, with no in-system reversal.
- **FR-013**: The system MUST prevent any user from approving a Request they raised, in any role. A Manager's own Request routes to their own Manager, or to Finance if they have none.

**Threshold**

- **FR-014**: The Finance Threshold MUST default to 10,000 THB and be changeable by the Admin; a change applies only to Requests submitted after it, and each Request retains the threshold in force at its submission.

**Notifications**

- **FR-015**: The system MUST provide each approver an in-app queue of Requests pending their action.
- **FR-016**: The system MUST email the approver whose action is needed when a Request reaches them, and email the Requester when their Request is approved, rejected (including the reason), or marked Paid.

**Audit**

- **FR-017**: The system MUST record every state-changing action (submit, withdraw, approve, reject, cancel, mark-paid, admin override) with actor, action, timestamp, and reason where applicable.
- **FR-018**: Audit entries MUST be immutable — no user, including Admin, can edit or delete them.

**Administration**

- **FR-019**: The Admin MUST be able to create user accounts with username/password login, assign exactly one role per user (Requester, Manager, Finance, Admin), and assign each Requester's approving Manager.
- **FR-020**: The Admin MUST be able to force a status transition or reassign the pending approver on a stuck Request, with a mandatory reason, fully audit-logged; the Admin MUST NOT be able to edit a Request's Line Items or amounts.

**Reporting**

- **FR-021**: Finance MUST be able to download a CSV of all Approved, not-yet-Paid Requests — one row per Request including requester, title, total, and approval date — filterable by date range.

**Localization**

- **FR-022**: The user interface MUST be available in both Thai and English, with a per-user language toggle; notification emails follow the recipient's selected language.

### Key Entities

- **User**: An internal employee account with a username, one role (Requester / Manager / Finance / Admin), and — for Requesters and Managers — an assigned approving Manager.
- **Request**: A reimbursement claim: title, optional note, Requester, status (Draft, Submitted, Awaiting Finance Approval, Approved, Rejected, Paid, Cancelled), computed total, the Finance Threshold captured at submission, and its Line Items.
- **Line Item**: One expense within a Request: description, category, quantity, unit price (THB).
- **Category**: Fixed classification for Line Items: travel, equipment, entertainment, misc.
- **Audit Entry**: Immutable record of one action: Request, actor, action, timestamp, optional reason.
- **System Setting**: The Finance Threshold (amount in THB) and its change history.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A Requester can create and submit a typical multi-line Request in under 5 minutes, with no paper form or LINE message involved.
- **SC-002**: Median time from submission to final approval decision drops from days to under 2 business days during the pilot.
- **SC-003**: 100% of Requests over the Finance Threshold receive finance approval before payment; 0% of Requests at or under it require finance involvement.
- **SC-004**: Approvers act on 90% of pending Requests without being manually chased (no LINE pings needed).
- **SC-005**: Finance produces the month-end payment run in under 10 minutes with zero manual copy-paste.
- **SC-006**: Every state-changing action in the pilot period is reconstructible from the audit trail at year-end audit, with zero gaps.
- **SC-007**: No Request in the pilot is approved by its own Requester.

## Assumptions

- Pilot is internal-only; simple username/password login is acceptable and SSO is out of scope.
- All amounts are THB; multi-currency (e.g. USD for overseas trips) is out of scope for v1 and recorded as a future consideration.
- Paid is final: corrections to wrongly paid Requests happen outside the system (manual clawback); no un-pay/refund feature in v1.
- Each Requester has exactly one assigned approving Manager, maintained by the Admin.
- Category-based reporting/filtering is deferred; categories are captured per Line Item now so historical data supports it later.
- IT provides access to the company SMTP relay for notification emails; LINE integration is out of scope.
- The pilot runs on internal infrastructure operated by IT; no external/cloud hosting is assumed.
- Technical decisions made so far are recorded as ADRs in `docs/adr/` (Go + HTMX monolith on Docker Compose; PostgreSQL with a DB-enforced append-only audit table) and are inputs to the plan phase, not part of this functional spec.
- Concurrent-use scale is small (single-team pilot); no unusual performance or volume requirements.
