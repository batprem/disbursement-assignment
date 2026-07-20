package domain

import (
	"errors"
	"time"
)

// Admin-facing guard errors (US7, FR-019/FR-020). Callers compare with
// errors.Is and the web layer maps them to HTTP status codes.
var (
	// ErrSelfManager means a user was assigned as their own manager.
	ErrSelfManager = errors.New("a user cannot be their own manager")
	// ErrManagerCycle means the proposed manager assignment would create a cycle
	// in the management chain.
	ErrManagerCycle = errors.New("manager assignment would create a cycle")
	// ErrIneligibleApprover means a reassignment target cannot act as an approver
	// (inactive, or not a manager/finance/admin).
	ErrIneligibleApprover = errors.New("selected user cannot approve requests")
	// ErrUsernameTaken means a create/edit tried to use an existing username.
	ErrUsernameTaken = errors.New("username already exists")
	// ErrInvalidRole means an unknown role was supplied.
	ErrInvalidRole = errors.New("invalid role")
	// ErrThresholdInvalid means a threshold change was not a positive amount.
	ErrThresholdInvalid = errors.New("threshold must be greater than zero")
)

// Roles returns the assignable roles in display order (FR-019).
func Roles() []Role {
	return []Role{RoleRequester, RoleManager, RoleFinance, RoleAdmin}
}

// SettingsHistory is one recorded Finance Threshold change (FR-014).
type SettingsHistory struct {
	ID              int64
	ThresholdSatang int64
	ChangedBy       *int64
	ChangedByName   string
	ChangedAt       time.Time
}

// ValidateManagerChain reports whether assigning managerID to userID is legal:
// a user may not manage themselves, and the chain reached by following each
// manager's own manager must not cycle back into itself. managerOf returns the
// manager_id of the given user (nil, true) when the user has no manager, and
// (_, false) when the user is unknown. It is supplied by the caller so both the
// Postgres store and the in-memory test store share this one rule.
func ValidateManagerChain(userID int64, managerID *int64, managerOf func(int64) (*int64, bool)) error {
	if managerID == nil {
		return nil
	}
	if *managerID == userID {
		return ErrSelfManager
	}
	seen := map[int64]bool{}
	cur := managerID
	for cur != nil {
		if *cur == userID {
			return ErrManagerCycle
		}
		if seen[*cur] {
			return ErrManagerCycle
		}
		seen[*cur] = true
		next, ok := managerOf(*cur)
		if !ok {
			return nil
		}
		cur = next
	}
	return nil
}

// EnsureEligibleApprover reports whether u may be assigned as the pending
// approver on a request raised by requesterID. The self-approval block (FR-013)
// always applies; only an active manager, finance, or admin user can approve.
func EnsureEligibleApprover(u User, requesterID int64) error {
	if u.ID == requesterID {
		return ErrSelfApproval
	}
	if !u.Active {
		return ErrIneligibleApprover
	}
	switch u.Role {
	case RoleManager, RoleFinance, RoleAdmin:
		return nil
	}
	return ErrIneligibleApprover
}

// ForceableStatuses lists the statuses an admin may force a stuck request into
// (FR-020). Draft is excluded — returning a request to the requester is done by
// rejecting it, which preserves the audit narrative.
func ForceableStatuses() []Status {
	return []Status{
		StatusSubmitted, StatusAwaitingFinance, StatusApproved,
		StatusRejected, StatusPaid, StatusCancelled,
	}
}

// IsForceable reports whether s is a legal admin force-status target.
func IsForceable(s Status) bool {
	for _, v := range ForceableStatuses() {
		if v == s {
			return true
		}
	}
	return false
}
