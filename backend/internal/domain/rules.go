package domain

import "errors"

// Guard errors. Callers compare with errors.Is and map them to HTTP status
// codes in the web layer (409 for invalid transitions, 403 for self-approval,
// 422 for validation).
var (
	// ErrInvalidTransition means the action is not allowed from the current status.
	ErrInvalidTransition = errors.New("invalid state transition")
	// ErrNoLineItems means a submit was attempted with zero line items.
	ErrNoLineItems = errors.New("request has no line items")
	// ErrApprovalRecorded means withdraw/cancel was attempted after an approval.
	ErrApprovalRecorded = errors.New("an approval has already been recorded")
	// ErrSelfApproval means an approver tried to act on their own request (FR-013).
	ErrSelfApproval = errors.New("self-approval is forbidden")
	// ErrForbidden means the user is not allowed to act on this request
	// (ownership or current-approver mismatch). Mapped to HTTP 403.
	ErrForbidden = errors.New("forbidden")
	// ErrReasonRequired means a reject/admin action was attempted without the
	// mandatory reason. Mapped to HTTP 422.
	ErrReasonRequired = errors.New("a reason is required")
)

// TotalSatang sums every line's quantity × unit price.
func TotalSatang(lines []LineItem) int64 {
	var total int64
	for _, li := range lines {
		total += li.LineTotalSatang()
	}
	return total
}

// CanSubmit reports whether a request in the given status with lineCount lines
// may be submitted (or resubmitted after rejection). Submit requires at least
// one line item.
func CanSubmit(status Status, lineCount int) error {
	switch status {
	case StatusDraft, StatusRejected:
		// allowed
	default:
		return ErrInvalidTransition
	}
	if lineCount < 1 {
		return ErrNoLineItems
	}
	return nil
}

// CanWithdraw reports whether a submitted request may be pulled back to draft.
// Only valid while submitted and no approval has been recorded.
func CanWithdraw(status Status, approvalRecorded bool) error {
	if status != StatusSubmitted {
		return ErrInvalidTransition
	}
	if approvalRecorded {
		return ErrApprovalRecorded
	}
	return nil
}

// CanCancel reports whether a request may be cancelled. Only draft or submitted
// requests with no recorded approval can be cancelled (terminal thereafter).
func CanCancel(status Status, approvalRecorded bool) error {
	switch status {
	case StatusDraft, StatusSubmitted:
		// allowed
	default:
		return ErrInvalidTransition
	}
	if approvalRecorded {
		return ErrApprovalRecorded
	}
	return nil
}

// NextStatusOnManagerApprove resolves where a request goes after the manager
// approves: straight to approved when total ≤ threshold, otherwise it needs a
// finance approval (FR-014).
func NextStatusOnManagerApprove(totalSatang, thresholdSatang int64) Status {
	if totalSatang <= thresholdSatang {
		return StatusApproved
	}
	return StatusAwaitingFinance
}

// CanApproveManager reports whether the manager approval step is valid now.
func CanApproveManager(status Status) error {
	if status != StatusSubmitted {
		return ErrInvalidTransition
	}
	return nil
}

// CanApproveFinance reports whether the finance approval step is valid now.
func CanApproveFinance(status Status) error {
	if status != StatusAwaitingFinance {
		return ErrInvalidTransition
	}
	return nil
}

// CanReject reports whether the current request may be rejected. Valid while an
// approval is pending (submitted or awaiting_finance).
func CanReject(status Status) error {
	switch status {
	case StatusSubmitted, StatusAwaitingFinance:
		return nil
	}
	return ErrInvalidTransition
}

// CanMarkPaid reports whether an approved request may be marked paid.
func CanMarkPaid(status Status) error {
	if status != StatusApproved {
		return ErrInvalidTransition
	}
	return nil
}

// EnsureNotSelfApproval rejects an approver acting on their own request (FR-013).
func EnsureNotSelfApproval(approverID, requesterID int64) error {
	if approverID == requesterID {
		return ErrSelfApproval
	}
	return nil
}
