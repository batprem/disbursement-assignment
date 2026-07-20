// Package domain holds the reimbursement entities and the pure business
// rules that govern their lifecycle. It has no infrastructure dependencies
// (no database, no HTTP) so every rule here is unit-testable in isolation.
//
// Money is represented as int64 satang (1 THB = 100 satang) everywhere; this
// keeps totals and the finance-threshold comparison exact.
package domain

import "time"

// Role is the single role a user holds (FR-019).
type Role string

const (
	RoleRequester Role = "requester"
	RoleManager   Role = "manager"
	RoleFinance   Role = "finance"
	RoleAdmin     Role = "admin"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool {
	switch r {
	case RoleRequester, RoleManager, RoleFinance, RoleAdmin:
		return true
	}
	return false
}

// Status is a request's position in the approval state machine.
type Status string

const (
	StatusDraft           Status = "draft"
	StatusSubmitted       Status = "submitted"
	StatusAwaitingFinance Status = "awaiting_finance"
	StatusApproved        Status = "approved"
	StatusRejected        Status = "rejected"
	StatusPaid            Status = "paid"
	StatusCancelled       Status = "cancelled"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusSubmitted, StatusAwaitingFinance,
		StatusApproved, StatusRejected, StatusPaid, StatusCancelled:
		return true
	}
	return false
}

// Category is a line item's expense category (FR-002).
type Category string

const (
	CategoryTravel        Category = "travel"
	CategoryEquipment     Category = "equipment"
	CategoryEntertainment Category = "entertainment"
	CategoryMisc          Category = "misc"
)

// Categories returns the categories in display order.
func Categories() []Category {
	return []Category{CategoryTravel, CategoryEquipment, CategoryEntertainment, CategoryMisc}
}

// Valid reports whether c is a known category.
func (c Category) Valid() bool {
	switch c {
	case CategoryTravel, CategoryEquipment, CategoryEntertainment, CategoryMisc:
		return true
	}
	return false
}

// Action is an audited state-change event (audit_entries.action).
type Action string

const (
	ActionSubmit         Action = "submit"
	ActionWithdraw       Action = "withdraw"
	ActionApproveManager Action = "approve_manager"
	ActionApproveFinance Action = "approve_finance"
	ActionReject         Action = "reject"
	ActionCancel         Action = "cancel"
	ActionMarkPaid       Action = "mark_paid"
	ActionAdminOverride  Action = "admin_override"
	ActionAdminReassign  Action = "admin_reassign"
)

// Locale identifiers persisted on the user row (FR-022).
const (
	LocaleTH = "th"
	LocaleEN = "en"
)

// User is a system account. Exactly one Role applies.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	DisplayName  string
	Email        string
	Role         Role
	ManagerID    *int64
	Locale       string
	Active       bool
	CreatedAt    time.Time
}

// IsApprover reports whether the user participates in an approval queue.
func (u User) IsApprover() bool { return u.Role == RoleManager || u.Role == RoleFinance }

// IsFinance reports whether the user has finance capabilities.
func (u User) IsFinance() bool { return u.Role == RoleFinance }

// IsAdmin reports whether the user has admin capabilities.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// Request is a reimbursement request. Money fields are satang.
type Request struct {
	ID                int64
	RequesterID       int64
	Title             string
	Note              string
	Status            Status
	TotalSatang       int64
	ThresholdSatang   *int64 // null until submitted
	CurrentApproverID *int64
	ManagerID         *int64 // null until submitted
	SubmittedAt       *time.Time
	ApprovedAt        *time.Time
	PaidAt            *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// AuditEntry is one immutable record of a state-changing action (US6, FR-017).
type AuditEntry struct {
	ID         int64
	RequestID  int64
	ActorID    int64
	Action     Action
	Reason     string
	OccurredAt time.Time
}

// AuditRecord is an AuditEntry enriched with the actor's display name for the
// audit trail view on the request detail page.
type AuditRecord struct {
	AuditEntry
	ActorName string
}

// PaymentRunRow is one line of the Finance payment-run export: an approved,
// not-yet-paid request enriched with its requester's display name (US3, FR-021).
type PaymentRunRow struct {
	RequestID     int64
	RequesterName string
	Title         string
	TotalSatang   int64
	ApprovedAt    time.Time
}

// LineItem is one billed line on a request.
type LineItem struct {
	ID              int64
	RequestID       int64
	Description     string
	Category        Category
	Quantity        int
	UnitPriceSatang int64
}

// LineTotalSatang is quantity × unit price.
func (li LineItem) LineTotalSatang() int64 {
	return int64(li.Quantity) * li.UnitPriceSatang
}
