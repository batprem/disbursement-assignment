package web

import (
	"context"
	"log"
	"strconv"

	"disbursement/internal/domain"
	"disbursement/internal/i18n"
	"disbursement/internal/notify"
	"disbursement/internal/render"
)

// mailLookup is the slice of the store the mail notifier needs to resolve a
// request's recipient and details. storeIface already satisfies it.
type mailLookup interface {
	GetRequest(ctx context.Context, id int64) (domain.Request, error)
	GetUserByID(ctx context.Context, id int64) (domain.User, error)
}

// MailNotifier implements Notifier by looking up the recipient for each event and
// mailing them through a notify.Sender in their own locale (US4 T030). Delivery
// is synchronous with one retry; failures are logged and never propagate, so a
// mail outage can never fail the HTTP request that triggered the event.
type MailNotifier struct {
	sender  notify.Sender
	store   mailLookup
	baseURL string
}

// NewMailNotifier wires a sender + store lookup + APP_BASE_URL for request links.
func NewMailNotifier(sender notify.Sender, store mailLookup, baseURL string) *MailNotifier {
	return &MailNotifier{sender: sender, store: store, baseURL: baseURL}
}

// Notify resolves the recipient and content for ev and sends the email.
func (m *MailNotifier) Notify(ctx context.Context, ev NotifyEvent) {
	req, err := m.store.GetRequest(ctx, ev.RequestID)
	if err != nil {
		log.Printf("notify: load request %d: %v", ev.RequestID, err)
		return
	}
	requester, err := m.store.GetUserByID(ctx, req.RequesterID)
	if err != nil {
		log.Printf("notify: load requester %d: %v", req.RequesterID, err)
		return
	}

	// Pick the recipient and template kind for this event.
	var recipient domain.User
	var kind notify.Kind
	switch ev.Kind {
	case NotifyNeedsApproval:
		if req.CurrentApproverID == nil {
			return // nobody to notify (already terminal)
		}
		approver, err := m.store.GetUserByID(ctx, *req.CurrentApproverID)
		if err != nil {
			log.Printf("notify: load approver %d: %v", *req.CurrentApproverID, err)
			return
		}
		recipient, kind = approver, notify.KindNeedsApproval
	case NotifyApproved:
		recipient, kind = requester, notify.KindApproved
	case NotifyRejected:
		recipient, kind = requester, notify.KindRejected
	case NotifyPaid:
		recipient, kind = requester, notify.KindPaid
	default:
		return
	}
	if recipient.Email == "" {
		return
	}

	data := notify.Data{
		RecipientName: recipient.DisplayName,
		RequesterName: requester.DisplayName,
		Title:         req.Title,
		TotalTHB:      render.FormatTHB(req.TotalSatang),
		Link:          m.baseURL + "/requests/" + strconv.FormatInt(req.ID, 10),
		Reason:        ev.Reason,
	}
	msg := notify.Build(kind, i18n.Normalize(recipient.Locale), recipient.Email, data)

	// Synchronous send with one retry; log and swallow any failure (FR-016).
	if err := m.sender.Send(ctx, msg.To, msg.Subject, msg.Body); err != nil {
		log.Printf("notify: send %s to %s failed, retrying: %v", ev.Kind, msg.To, err)
		if err := m.sender.Send(ctx, msg.To, msg.Subject, msg.Body); err != nil {
			log.Printf("notify: send %s to %s failed after retry: %v", ev.Kind, msg.To, err)
		}
	}
}
