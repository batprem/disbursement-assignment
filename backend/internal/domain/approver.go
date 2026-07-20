package domain

import "errors"

// ErrNoApprover means no eligible approver could be resolved for a request
// (e.g. a finance user's own request when no other finance user exists). The
// admin must reassign such a request manually (FR-020).
var ErrNoApprover = errors.New("no eligible approver available")

// FirstFinanceApprover returns the lowest-id finance user that is not excludeID.
// Selection is deterministic (lowest id wins) so routing is predictable and the
// self-approval block (FR-013) is honoured by excluding the requester.
func FirstFinanceApprover(financePool []User, excludeID int64) (int64, error) {
	var pick int64
	for _, u := range financePool {
		if u.Role != RoleFinance || !u.Active || u.ID == excludeID {
			continue
		}
		if pick == 0 || u.ID < pick {
			pick = u.ID
		}
	}
	if pick == 0 {
		return 0, ErrNoApprover
	}
	return pick, nil
}

// ResolveInitialApprover picks the first approver and the initial in-flight
// status for a freshly submitted request. It never routes a request back to its
// own requester (FR-013):
//
//   - A requester with an assigned manager who is not themselves goes to the
//     manager step (status submitted).
//   - Otherwise — a top-of-chain manager, or a finance user raising their own
//     request — the single remaining approval is finance's, so it routes to a
//     different finance user (status awaiting_finance).
//
// manager is the requester's assigned manager (nil if none). financePool is the
// set of finance users to choose from when a finance approval is required.
func ResolveInitialApprover(requester User, manager *User, financePool []User) (approverID int64, status Status, err error) {
	if requester.Role != RoleFinance && manager != nil && manager.ID != requester.ID && manager.Active {
		return manager.ID, StatusSubmitted, nil
	}
	fid, err := FirstFinanceApprover(financePool, requester.ID)
	if err != nil {
		return 0, "", err
	}
	return fid, StatusAwaitingFinance, nil
}
