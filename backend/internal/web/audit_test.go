package web

import (
	"strconv"
	"strings"
	"testing"

	"disbursement/internal/domain"
)

// TestUS6_AuditTrailOnDetail: a full lifecycle records submit, manager approval,
// and finance approval in chronological order with the correct actor names, and
// the detail page renders them (US6 T024, FR-017).
func TestUS6_AuditTrailOnDetail(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")
	fin := h.login("fin", "secret")

	id := alice.submitOf(h, "AuditMe", "50000") // above threshold → both steps
	bob.post(idPath(id, "/approve"), nil)
	fin.post(idPath(id, "/approve"), nil)

	// Store-level ordering + actors.
	trail, _ := h.st.ListAuditTrail(nil, id)
	wantActions := []domain.Action{domain.ActionSubmit, domain.ActionApproveManager, domain.ActionApproveFinance}
	if len(trail) != len(wantActions) {
		t.Fatalf("trail has %d entries, want %d", len(trail), len(wantActions))
	}
	wantActors := []string{"Alice", "Bob", "Fin"}
	for i, a := range trail {
		if a.Action != wantActions[i] {
			t.Fatalf("entry %d action = %q, want %q", i, a.Action, wantActions[i])
		}
		if a.ActorName != wantActors[i] {
			t.Fatalf("entry %d actor = %q, want %q", i, a.ActorName, wantActors[i])
		}
		if i > 0 && a.OccurredAt.Before(trail[i-1].OccurredAt) {
			t.Fatalf("entry %d out of chronological order", i)
		}
	}

	// Detail page renders the localized action labels in order.
	body := readBody(t, alice.get("/requests/"+strconv.FormatInt(id, 10)))
	iSubmit := strings.Index(body, "Submitted")
	iMgr := strings.Index(body, "Approved by manager")
	iFin := strings.Index(body, "Approved by finance")
	if iSubmit < 0 || iMgr < 0 || iFin < 0 {
		t.Fatalf("detail page missing audit action labels:\n%s", body)
	}
	if !(iSubmit < iMgr && iMgr < iFin) {
		t.Fatalf("audit labels out of order: submit=%d manager=%d finance=%d", iSubmit, iMgr, iFin)
	}
}

// TestUS6_RejectReasonAudited: a rejection records its mandatory reason (FR-017).
func TestUS6_RejectReasonAudited(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	id := alice.submitOf(h, "WithReason", "500")
	bob.post(idPath(id, "/reject"), map[string][]string{"reason": {"duplicate claim"}})

	trail, _ := h.st.ListAuditTrail(nil, id)
	last := trail[len(trail)-1]
	if last.Action != domain.ActionReject || last.Reason != "duplicate claim" {
		t.Fatalf("reject audit = %q/%q, want reject/'duplicate claim'", last.Action, last.Reason)
	}
}
