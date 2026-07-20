# Disbursement

Internal reimbursement (เบิกจ่าย) system replacing the paper + LINE workflow: employees raise expense requests online, managers (and finance for large amounts) approve them, and finance marks them paid.

## Language

### Core concepts

**Request**:
A single reimbursement claim raised by an employee, consisting of a title, an optional note, and one or more Line Items. The system computes its Total.
_Avoid_: Claim, form, reimbursement (as a noun for the record)

**Line Item**:
One claimed expense within a Request: description, Category, quantity, and unit price (THB).
_Avoid_: Entry, row

**Category**:
A fixed classification required on every Line Item: travel, equipment, entertainment, or misc.

**Total**:
The system-computed sum of quantity × unit price across a Request's Line Items, in THB.

**Finance Threshold**:
The amount (default 10,000 THB, changeable by the Admin) above which a Request also requires Finance Approval after Manager Approval. At or under the threshold, Manager Approval alone fully approves it. Threshold changes apply only to Requests submitted afterwards.
_Avoid_: Cutoff, limit

**Audit Trail**:
The immutable record of who did what and when — every submit, approval, rejection, withdrawal, cancellation, payment, and admin override, with actor and timestamp. Nothing in it can be edited after the fact.
_Avoid_: Log, history

### Lifecycle

**Draft**:
A Request being edited by its Requester; not yet visible to approvers.

**Submitted**:
A Request sent for approval and locked from editing. It waits for Manager Approval.

**Manager Approval**:
The Requester's Manager approving a Submitted Request. Fully approves it if the Total is at or under the Finance Threshold; otherwise the Request moves on to await Finance Approval.

**Finance Approval**:
Finance's sign-off, required only when the Total exceeds the Finance Threshold, and only after Manager Approval.

**Approved**:
A Request that has completed all required approvals and awaits payment.

**Rejected**:
A Request turned down by the Manager or Finance with a mandatory reason. It returns to the Requester, who may edit and resubmit it — restarting approval from the Manager.

**Paid**:
Finance has recorded that the money went out. Terminal state: a Paid Request is never reversed in the system; corrections happen outside it.
_Avoid_: Done, closed

**Cancelled**:
A Request terminated by its Requester before any approval was recorded (i.e. while Draft or Submitted). Terminal state.

**Withdraw**:
The Requester pulling a Submitted Request back to Draft to edit it, allowed only while no approval has been recorded.
_Avoid_: Recall, unsubmit

### People

**Requester**:
Any employee who raises Requests. A Requester can never approve their own Request, whatever their role.

**Manager**:
The approver assigned to a Requester. A Manager's own Requests route to their own Manager, or to Finance if they have none.
_Avoid_: Approver (ambiguous — Finance also approves)

**Finance**:
The role that gives Finance Approval on above-threshold Requests, marks Approved Requests Paid, and exports the Payment Run.

**Admin**:
The super-user who manages accounts, roles, Requester→Manager assignments, and the Finance Threshold, and can force a status transition or reassign an approver on a stuck Request — always with a mandatory reason, recorded in the Audit Trail. Admin cannot edit a Request's Line Items or amounts.
_Avoid_: Super-user, IT

### Reporting

**Payment Run Export**:
Finance's CSV download of all Approved (not yet Paid) Requests — one row per Request with its Total — filterable by date range, used for the month-end payment run.
