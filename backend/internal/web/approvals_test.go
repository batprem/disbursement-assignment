package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"disbursement/internal/domain"
)

// submitOf creates, fills, and submits a request as the given session, returning
// its id. amount is the single line's unit price (qty 1) in THB.
func (s *session) submitOf(h *harness, title, amount string) int64 {
	id := s.createDraft(title)
	s.addLine(id, "item", "misc", 1, amount)
	if got := s.post("/requests/"+strconv.FormatInt(id, 10)+"/submit", nil).StatusCode; got != http.StatusSeeOther {
		h.t.Fatalf("submit %s = %d, want 303", title, got)
	}
	return id
}

func idPath(id int64, suffix string) string {
	return "/requests/" + strconv.FormatInt(id, 10) + suffix
}

// TestUS2_ThresholdBranch: 10,000 fully approves on manager; 10,001 waits for finance.
func TestUS2_ThresholdBranch(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	atThreshold := alice.submitOf(h, "AtThreshold", "10000")
	if got := bob.post(idPath(atThreshold, "/approve"), nil).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("approve at-threshold = %d, want 303", got)
	}
	if r, _ := h.st.GetRequest(nil, atThreshold); r.Status != domain.StatusApproved {
		t.Fatalf("at-threshold status = %q, want approved", r.Status)
	}

	over := alice.submitOf(h, "OverThreshold", "10001")
	bob.post(idPath(over, "/approve"), nil)
	r, _ := h.st.GetRequest(nil, over)
	if r.Status != domain.StatusAwaitingFinance {
		t.Fatalf("over-threshold status = %q, want awaiting_finance", r.Status)
	}
	if r.CurrentApproverID == nil || *r.CurrentApproverID != 3 {
		t.Fatalf("over-threshold approver = %v, want fin(3)", r.CurrentApproverID)
	}
	// It is now in finance's queue; finance approves to fully approve it.
	fin := h.login("fin", "secret")
	if !strings.Contains(readBody(t, fin.get("/approvals")), "OverThreshold") {
		t.Fatalf("over-threshold request not in finance queue")
	}
	fin.post(idPath(over, "/approve"), nil)
	if r, _ := h.st.GetRequest(nil, over); r.Status != domain.StatusApproved {
		t.Fatalf("after finance approve status = %q, want approved", r.Status)
	}
}

// TestUS2_ThresholdChangeAffectsLaterOnly: a threshold change applies only to
// requests submitted after it (FR-014); the captured threshold is frozen.
func TestUS2_ThresholdChangeAffectsLaterOnly(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	// Submitted at the default 10,000 threshold; 15,000 > 10,000 → needs finance.
	before := alice.submitOf(h, "Before", "15000")
	// Admin raises the threshold to 20,000 after the first submission.
	h.st.setThreshold(2_000_000)
	after := alice.submitOf(h, "After", "15000")

	bob.post(idPath(before, "/approve"), nil)
	if r, _ := h.st.GetRequest(nil, before); r.Status != domain.StatusAwaitingFinance {
		t.Fatalf("before-change status = %q, want awaiting_finance (kept 10,000 threshold)", r.Status)
	}
	bob.post(idPath(after, "/approve"), nil)
	if r, _ := h.st.GetRequest(nil, after); r.Status != domain.StatusApproved {
		t.Fatalf("after-change status = %q, want approved (20,000 threshold)", r.Status)
	}
}

// TestUS2_RejectRequiresReason: blank reason is refused; with a reason the
// request is rejected and can be resubmitted, restarting at the manager step.
func TestUS2_RejectRequiresReason(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	id := alice.submitOf(h, "NeedsWork", "500")
	// Blank reason → 422, unchanged.
	if got := bob.post(idPath(id, "/reject"), url.Values{"reason": {"  "}}).StatusCode; got != http.StatusUnprocessableEntity {
		t.Fatalf("reject blank reason = %d, want 422", got)
	}
	if r, _ := h.st.GetRequest(nil, id); r.Status != domain.StatusSubmitted {
		t.Fatalf("status after blank reject = %q, want submitted", r.Status)
	}
	// With a reason → rejected.
	bob.post(idPath(id, "/reject"), url.Values{"reason": {"missing receipt"}})
	if r, _ := h.st.GetRequest(nil, id); r.Status != domain.StatusRejected {
		t.Fatalf("status = %q, want rejected", r.Status)
	}
	// Owner edits and resubmits → restarts at the manager step.
	alice.post(idPath(id, "/submit"), nil)
	r, _ := h.st.GetRequest(nil, id)
	if r.Status != domain.StatusSubmitted || r.CurrentApproverID == nil || *r.CurrentApproverID != 2 {
		t.Fatalf("resubmit routed to %v @ %q, want bob(2) @ submitted", r.CurrentApproverID, r.Status)
	}
}

// TestUS2_NoSelfApproval: a manager's own request never routes back to them.
func TestUS2_NoSelfApproval(t *testing.T) {
	h := newHarness(t)
	// bob is a manager whose own manager is carol.
	h.addUser(2, "bob", domain.RoleManager, ptr(int64(4)))
	h.addUser(4, "carol", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	bob := h.login("bob", "secret")

	id := bob.submitOf(h, "BobOwn", "500")
	r, _ := h.st.GetRequest(nil, id)
	if r.CurrentApproverID == nil || *r.CurrentApproverID != 4 {
		t.Fatalf("manager own request routed to %v, want carol(4)", r.CurrentApproverID)
	}
	// bob cannot approve his own request even if he tries.
	if got := bob.post(idPath(id, "/approve"), nil).StatusCode; got != http.StatusForbidden {
		t.Fatalf("self-approve = %d, want 403", got)
	}
}

// TestUS2_ManagerWithoutManagerGoesToFinance: a top-of-chain manager's request
// routes straight to finance for the single remaining approval.
func TestUS2_ManagerWithoutManagerGoesToFinance(t *testing.T) {
	h := newHarness(t)
	h.addUser(2, "bob", domain.RoleManager, nil) // no manager of their own
	h.addUser(3, "fin", domain.RoleFinance, nil)
	bob := h.login("bob", "secret")

	id := bob.submitOf(h, "TopChain", "50000") // above threshold
	r, _ := h.st.GetRequest(nil, id)
	if r.Status != domain.StatusAwaitingFinance {
		t.Fatalf("status = %q, want awaiting_finance", r.Status)
	}
	if r.CurrentApproverID == nil || *r.CurrentApproverID != 3 {
		t.Fatalf("approver = %v, want fin(3)", r.CurrentApproverID)
	}
}

// TestUS2_FinanceSelfRequestGoesToAnotherFinance: a finance user's own request
// must be approved by a different finance user (FR-013 edge case).
func TestUS2_FinanceSelfRequestGoesToAnotherFinance(t *testing.T) {
	h := newHarness(t)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	h.addUser(5, "fin2", domain.RoleFinance, nil)
	fin := h.login("fin", "secret")

	id := fin.submitOf(h, "FinanceOwn", "50000")
	r, _ := h.st.GetRequest(nil, id)
	if r.CurrentApproverID == nil || *r.CurrentApproverID != 5 {
		t.Fatalf("finance own request routed to %v, want fin2(5)", r.CurrentApproverID)
	}
	if got := fin.post(idPath(id, "/approve"), nil).StatusCode; got != http.StatusForbidden {
		t.Fatalf("finance self-approve = %d, want 403", got)
	}
}

// TestUS2_DoubleRejectionCycle: reject → resubmit → reject again is fully audited.
func TestUS2_DoubleRejectionCycle(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")

	id := alice.submitOf(h, "Cycle", "50000") // above threshold → manager then finance
	bob.post(idPath(id, "/approve"), nil)      // manager approves → awaiting finance
	fin := h.login("fin", "secret")
	fin.post(idPath(id, "/reject"), url.Values{"reason": {"first reject"}})
	alice.post(idPath(id, "/submit"), nil) // resubmit → back to manager
	bob.post(idPath(id, "/approve"), nil)  // manager approves again → finance
	fin.post(idPath(id, "/reject"), url.Values{"reason": {"second reject"}})

	trail, _ := h.st.ListAuditTrail(nil, id)
	var rejects int
	for _, a := range trail {
		if a.Action == domain.ActionReject {
			rejects++
		}
	}
	if rejects != 2 {
		t.Fatalf("audit has %d reject entries, want 2", rejects)
	}
	if r, _ := h.st.GetRequest(nil, id); r.Status != domain.StatusRejected {
		t.Fatalf("final status = %q, want rejected", r.Status)
	}
}
