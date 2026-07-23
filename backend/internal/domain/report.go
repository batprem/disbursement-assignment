package domain

import "time"

// ReportRow is a Request enriched with the requester's display name for the
// report list and its CSV export (US8, FR-24/FR-29).
type ReportRow struct {
	Request
	RequesterName string
}

// RequestFilter holds the report filters; zero values mean "no filter".
type RequestFilter struct {
	Status    Status     // "" = any
	Category  Category   // "" = any (matches requests with a line item in this category)
	From      *time.Time // inclusive lower bound on CreatedAt; nil = unbounded
	To        *time.Time // inclusive upper bound on CreatedAt; nil = unbounded
	Requester string     // username; "" = any
}

// Statuses returns every request status in lifecycle order (draft..cancelled),
// for the report status filter dropdown (US8).
func Statuses() []Status {
	return []Status{
		StatusDraft, StatusSubmitted, StatusAwaitingFinance, StatusApproved,
		StatusRejected, StatusPaid, StatusCancelled,
	}
}
