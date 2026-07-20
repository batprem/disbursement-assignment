package web

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"disbursement/internal/domain"
)

// recorderSender is a fake notify.Sender capturing every send. failFirst makes
// the first N sends fail so retry behavior can be asserted.
type recorderSender struct {
	mu        sync.Mutex
	sent      []sentMail
	failFirst int
	calls     int
}

type sentMail struct {
	To      string
	Subject string
	Body    string
}

func (r *recorderSender) Send(_ context.Context, to, subject, body string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if r.calls <= r.failFirst {
		return errors.New("smtp boom")
	}
	r.sent = append(r.sent, sentMail{To: to, Subject: subject, Body: body})
	return nil
}

func (r *recorderSender) last() sentMail {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.sent) == 0 {
		return sentMail{}
	}
	return r.sent[len(r.sent)-1]
}

// notifyFixture builds a MailNotifier over the fake store with alice(1,en),
// bob-manager(2,th), fin(3), and a submitted 12,000 THB request routed to bob.
func notifyFixture(t *testing.T) (*fakeStore, *recorderSender, *MailNotifier, int64) {
	t.Helper()
	st := newFakeStore()
	st.addUser(domain.User{ID: 1, Username: "alice", DisplayName: "Alice", Email: "alice@example.co.th", Role: domain.RoleRequester, ManagerID: ptr(int64(2)), Locale: domain.LocaleEN, Active: true})
	st.addUser(domain.User{ID: 2, Username: "bob", DisplayName: "Bob", Email: "bob@example.co.th", Role: domain.RoleManager, Locale: domain.LocaleTH, Active: true})
	st.addUser(domain.User{ID: 3, Username: "fin", DisplayName: "Fin", Email: "fin@example.co.th", Role: domain.RoleFinance, Locale: domain.LocaleEN, Active: true})

	id, _ := st.CreateDraft(context.Background(), 1, "Team laptop", "")
	_ = st.AddLineItem(context.Background(), id, 1, domain.LineItem{Description: "laptop", Category: domain.CategoryEquipment, Quantity: 1, UnitPriceSatang: 1_200_000})
	if err := st.SubmitRequest(context.Background(), id, 1); err != nil {
		t.Fatalf("submit: %v", err)
	}
	rec := &recorderSender{}
	n := NewMailNotifier(rec, st, "https://app.example.co.th")
	return st, rec, n, id
}

// TestNotify_NeedsApproval_GoesToApproverInTheirLocale: the needs_approval event
// mails the current approver (bob) with Thai copy and the request link.
func TestNotify_NeedsApproval_GoesToApproverInTheirLocale(t *testing.T) {
	_, rec, n, id := notifyFixture(t)
	n.Notify(context.Background(), NotifyEvent{Kind: NotifyNeedsApproval, RequestID: id})

	m := rec.last()
	if m.To != "bob@example.co.th" {
		t.Fatalf("recipient = %q, want bob", m.To)
	}
	// Bob's locale is Thai → Thai subject.
	if !strings.Contains(m.Subject, "รอการอนุมัติ") {
		t.Fatalf("subject not Thai: %q", m.Subject)
	}
	if !strings.Contains(m.Body, "Alice") {
		t.Fatalf("body missing requester name: %q", m.Body)
	}
	if !strings.Contains(m.Body, "12,000.00") {
		t.Fatalf("body missing THB total: %q", m.Body)
	}
	if !strings.Contains(m.Body, "https://app.example.co.th/requests/") {
		t.Fatalf("body missing request link: %q", m.Body)
	}
}

// TestNotify_Outcomes_GoToRequester: approved/rejected/paid mail the requester in
// their own locale; rejection includes the reason.
func TestNotify_Outcomes_GoToRequester(t *testing.T) {
	_, rec, n, id := notifyFixture(t)

	n.Notify(context.Background(), NotifyEvent{Kind: NotifyApproved, RequestID: id})
	if m := rec.last(); m.To != "alice@example.co.th" || !strings.Contains(m.Subject, "approved") {
		t.Fatalf("approved mail = %+v, want alice + approved subject", m)
	}

	n.Notify(context.Background(), NotifyEvent{Kind: NotifyRejected, RequestID: id, Reason: "missing receipt"})
	m := rec.last()
	if m.To != "alice@example.co.th" || !strings.Contains(m.Subject, "rejected") {
		t.Fatalf("rejected mail = %+v, want alice + rejected subject", m)
	}
	if !strings.Contains(m.Body, "missing receipt") {
		t.Fatalf("rejection body missing reason: %q", m.Body)
	}

	n.Notify(context.Background(), NotifyEvent{Kind: NotifyPaid, RequestID: id})
	if m := rec.last(); m.To != "alice@example.co.th" || !strings.Contains(m.Subject, "paid") {
		t.Fatalf("paid mail = %+v, want alice + paid subject", m)
	}
	// Alice's locale is English → English body greeting.
	if !strings.Contains(rec.last().Body, "Hello Alice") {
		t.Fatalf("english body expected: %q", rec.last().Body)
	}
}

// TestNotify_RetriesOnceThenSucceeds: a first-send failure is retried once and
// the second attempt delivers.
func TestNotify_RetriesOnceThenSucceeds(t *testing.T) {
	_, rec, n, id := notifyFixture(t)
	rec.failFirst = 1
	n.Notify(context.Background(), NotifyEvent{Kind: NotifyApproved, RequestID: id})
	if rec.calls != 2 {
		t.Fatalf("send calls = %d, want 2 (one retry)", rec.calls)
	}
	if len(rec.sent) != 1 {
		t.Fatalf("delivered = %d, want 1 after retry", len(rec.sent))
	}
}

// TestNotify_RetriesOnceThenGivesUp: two failures exhaust the single retry;
// nothing is delivered and Notify does not panic or propagate.
func TestNotify_RetriesOnceThenGivesUp(t *testing.T) {
	_, rec, n, id := notifyFixture(t)
	rec.failFirst = 2
	n.Notify(context.Background(), NotifyEvent{Kind: NotifyPaid, RequestID: id})
	if rec.calls != 2 {
		t.Fatalf("send calls = %d, want 2 (initial + one retry)", rec.calls)
	}
	if len(rec.sent) != 0 {
		t.Fatalf("delivered = %d, want 0", len(rec.sent))
	}
}

// TestPendingBadge_CountsApproverQueue: the layout shows the approver's pending
// count on every page (US4 T031).
func TestPendingBadge_CountsApproverQueue(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	// No pending work yet → no badge.
	if strings.Contains(readBody(t, bob.get("/approvals")), `class="badge"`) {
		t.Fatalf("badge shown with empty queue")
	}
	// Alice submits two requests routed to bob → badge count 2.
	alice.submitOf(h, "One", "500")
	alice.submitOf(h, "Two", "600")
	body := readBody(t, bob.get("/"))
	if !strings.Contains(body, `class="badge"`) || !strings.Contains(body, ">2<") {
		t.Fatalf("pending badge count 2 not rendered:\n%s", body)
	}
}
