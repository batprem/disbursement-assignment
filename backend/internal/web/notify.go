package web

import "context"

// NotifyKind identifies which lifecycle event a notification concerns.
type NotifyKind string

const (
	// NotifyNeedsApproval: a request has reached an approver's queue.
	NotifyNeedsApproval NotifyKind = "needs_approval"
	// NotifyApproved: a request was fully approved.
	NotifyApproved NotifyKind = "approved"
	// NotifyRejected: a request was rejected (Reason set).
	NotifyRejected NotifyKind = "rejected"
	// NotifyPaid: a request was marked paid.
	NotifyPaid NotifyKind = "paid"
)

// NotifyEvent is the payload handed to the Notifier at each transition.
type NotifyEvent struct {
	Kind      NotifyKind
	RequestID int64
	Reason    string
}

// Notifier is the outbound-notification hook (US4). This batch ships a no-op
// implementation so the email/queue wiring can land later without touching the
// handlers that already emit events.
type Notifier interface {
	Notify(ctx context.Context, ev NotifyEvent)
}

// noopNotifier discards every event.
type noopNotifier struct{}

func (noopNotifier) Notify(context.Context, NotifyEvent) {}
