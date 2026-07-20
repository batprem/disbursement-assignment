package web

import (
	"net/http"
	"strings"
	"testing"

	"disbursement/internal/domain"
)

// TestUS5_Scenario1_CancelDraftAndSubmitted: an owner cancels a draft and a
// submitted request; both become cancelled and leave the approval queue.
func TestUS5_Scenario1_CancelDraftAndSubmitted(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	// A draft can be cancelled.
	draft := alice.createDraft("Mistake draft")
	if got := alice.post(idPath(draft, "/cancel"), nil).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("cancel draft = %d, want 303", got)
	}
	if r, _ := h.st.GetRequest(nil, draft); r.Status != domain.StatusCancelled {
		t.Fatalf("draft status = %q, want cancelled", r.Status)
	}

	// A submitted request can be cancelled and disappears from bob's queue.
	sub := alice.submitOf(h, "Mistake submitted", "500")
	if !strings.Contains(readBody(t, bob.get("/approvals")), "Mistake submitted") {
		t.Fatalf("submitted request not in queue before cancel")
	}
	if got := alice.post(idPath(sub, "/cancel"), nil).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("cancel submitted = %d, want 303", got)
	}
	if r, _ := h.st.GetRequest(nil, sub); r.Status != domain.StatusCancelled {
		t.Fatalf("submitted status = %q, want cancelled", r.Status)
	}
	if strings.Contains(readBody(t, bob.get("/approvals")), "Mistake submitted") {
		t.Fatalf("cancelled request still in approval queue")
	}
}

// TestUS5_Scenario2_CancelRefusedAfterManagerApproval: once the manager has
// approved (above threshold, awaiting finance), cancellation is refused (409).
func TestUS5_Scenario2_CancelRefusedAfterManagerApproval(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	id := alice.submitOf(h, "BigSpend", "50000") // above threshold
	bob.post(idPath(id, "/approve"), nil)        // manager approves → awaiting finance
	if r, _ := h.st.GetRequest(nil, id); r.Status != domain.StatusAwaitingFinance {
		t.Fatalf("precondition status = %q, want awaiting_finance", r.Status)
	}
	if got := alice.post(idPath(id, "/cancel"), nil).StatusCode; got != http.StatusConflict {
		t.Fatalf("cancel after manager approval = %d, want 409", got)
	}
	if r, _ := h.st.GetRequest(nil, id); r.Status != domain.StatusAwaitingFinance {
		t.Fatalf("status changed to %q after refused cancel", r.Status)
	}
}

// TestUS5_CancelOwnerOnly: a non-owner cannot cancel someone else's request.
func TestUS5_CancelOwnerOnly(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(4, "mallory", domain.RoleRequester, ptr(int64(2)))
	alice := h.login("alice", "secret")
	mallory := h.login("mallory", "secret")

	id := alice.submitOf(h, "AlicesRequest", "500")
	if got := mallory.post(idPath(id, "/cancel"), nil).StatusCode; got != http.StatusForbidden {
		t.Fatalf("non-owner cancel = %d, want 403", got)
	}
	if r, _ := h.st.GetRequest(nil, id); r.Status != domain.StatusSubmitted {
		t.Fatalf("status = %q, want submitted (unchanged)", r.Status)
	}
}
