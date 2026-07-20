package domain

import (
	"errors"
	"testing"
)

func TestTotalSatang(t *testing.T) {
	tests := []struct {
		name  string
		lines []LineItem
		want  int64
	}{
		{"empty", nil, 0},
		{"single", []LineItem{{Quantity: 1, UnitPriceSatang: 5000}}, 5000},
		{"quantity", []LineItem{{Quantity: 3, UnitPriceSatang: 5000}}, 15000},
		{"multiple", []LineItem{
			{Quantity: 2, UnitPriceSatang: 12345},
			{Quantity: 1, UnitPriceSatang: 100},
		}, 24790},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TotalSatang(tc.lines); got != tc.want {
				t.Fatalf("TotalSatang = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestCanSubmit(t *testing.T) {
	tests := []struct {
		name      string
		status    Status
		lineCount int
		want      error
	}{
		{"draft with lines", StatusDraft, 1, nil},
		{"rejected resubmit", StatusRejected, 2, nil},
		{"draft no lines", StatusDraft, 0, ErrNoLineItems},
		{"submitted again", StatusSubmitted, 1, ErrInvalidTransition},
		{"approved", StatusApproved, 1, ErrInvalidTransition},
		{"paid", StatusPaid, 1, ErrInvalidTransition},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanSubmit(tc.status, tc.lineCount); !errors.Is(got, tc.want) {
				t.Fatalf("CanSubmit(%q, %d) = %v, want %v", tc.status, tc.lineCount, got, tc.want)
			}
		})
	}
}

func TestCanWithdraw(t *testing.T) {
	tests := []struct {
		name             string
		status           Status
		approvalRecorded bool
		want             error
	}{
		{"submitted no approval", StatusSubmitted, false, nil},
		{"submitted with approval", StatusSubmitted, true, ErrApprovalRecorded},
		{"draft", StatusDraft, false, ErrInvalidTransition},
		{"approved", StatusApproved, false, ErrInvalidTransition},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanWithdraw(tc.status, tc.approvalRecorded); !errors.Is(got, tc.want) {
				t.Fatalf("CanWithdraw(%q, %v) = %v, want %v", tc.status, tc.approvalRecorded, got, tc.want)
			}
		})
	}
}

func TestCanCancel(t *testing.T) {
	tests := []struct {
		name             string
		status           Status
		approvalRecorded bool
		want             error
	}{
		{"draft", StatusDraft, false, nil},
		{"submitted no approval", StatusSubmitted, false, nil},
		{"submitted with approval", StatusSubmitted, true, ErrApprovalRecorded},
		{"awaiting finance", StatusAwaitingFinance, false, ErrInvalidTransition},
		{"approved", StatusApproved, false, ErrInvalidTransition},
		{"cancelled", StatusCancelled, false, ErrInvalidTransition},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanCancel(tc.status, tc.approvalRecorded); !errors.Is(got, tc.want) {
				t.Fatalf("CanCancel(%q, %v) = %v, want %v", tc.status, tc.approvalRecorded, got, tc.want)
			}
		})
	}
}

func TestNextStatusOnManagerApprove(t *testing.T) {
	const threshold = 1_000_000 // 10,000 THB
	tests := []struct {
		name  string
		total int64
		want  Status
	}{
		{"below threshold", 500_000, StatusApproved},
		{"at threshold", threshold, StatusApproved},
		{"above threshold", threshold + 1, StatusAwaitingFinance},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NextStatusOnManagerApprove(tc.total, threshold); got != tc.want {
				t.Fatalf("NextStatusOnManagerApprove(%d, %d) = %q, want %q", tc.total, threshold, got, tc.want)
			}
		})
	}
}

func TestCanReject(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   error
	}{
		{"submitted", StatusSubmitted, nil},
		{"awaiting finance", StatusAwaitingFinance, nil},
		{"draft", StatusDraft, ErrInvalidTransition},
		{"approved", StatusApproved, ErrInvalidTransition},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanReject(tc.status); !errors.Is(got, tc.want) {
				t.Fatalf("CanReject(%q) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}

func TestCanMarkPaid(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   error
	}{
		{"approved", StatusApproved, nil},
		{"awaiting finance", StatusAwaitingFinance, ErrInvalidTransition},
		{"paid", StatusPaid, ErrInvalidTransition},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanMarkPaid(tc.status); !errors.Is(got, tc.want) {
				t.Fatalf("CanMarkPaid(%q) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}

func TestEnsureNotSelfApproval(t *testing.T) {
	if err := EnsureNotSelfApproval(1, 2); err != nil {
		t.Fatalf("different users should be allowed, got %v", err)
	}
	if err := EnsureNotSelfApproval(5, 5); !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("same user should be ErrSelfApproval, got %v", err)
	}
}

func TestCanApproveSteps(t *testing.T) {
	if err := CanApproveManager(StatusSubmitted); err != nil {
		t.Fatalf("manager approve from submitted should be allowed, got %v", err)
	}
	if err := CanApproveManager(StatusAwaitingFinance); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("manager approve from awaiting_finance should be invalid, got %v", err)
	}
	if err := CanApproveFinance(StatusAwaitingFinance); err != nil {
		t.Fatalf("finance approve from awaiting_finance should be allowed, got %v", err)
	}
	if err := CanApproveFinance(StatusSubmitted); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("finance approve from submitted should be invalid, got %v", err)
	}
}
