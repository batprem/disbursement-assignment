package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"disbursement/internal/domain"
)

// recordingNotifier captures every emitted event so tests can assert that the
// right party was notified (US7 reassignment → new approver).
type recordingNotifier struct {
	mu     sync.Mutex
	events []NotifyEvent
}

func (n *recordingNotifier) Notify(_ context.Context, ev NotifyEvent) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, ev)
}

func (n *recordingNotifier) count(kind NotifyKind, reqID int64) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := 0
	for _, ev := range n.events {
		if ev.Kind == kind && ev.RequestID == reqID {
			c++
		}
	}
	return c
}

// TestUS7_CreateUserRoutesToAssignedManager: an admin creates a requester with a
// manager, and a request that user submits routes to that manager (Scenario 1).
func TestUS7_CreateUserRoutesToAssignedManager(t *testing.T) {
	h := newHarness(t)
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	admin := h.login("admin", "secret")

	resp := admin.post("/admin/users", url.Values{
		"username": {"dave"}, "display_name": {"Dave"}, "email": {"dave@example.co.th"},
		"role": {"requester"}, "manager_id": {"2"}, "locale": {"en"}, "password": {"password123"},
	})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("create user = %d, want 303", resp.StatusCode)
	}

	dave, err := h.st.GetUserByUsername(context.Background(), "dave")
	if err != nil {
		t.Fatalf("created user not found: %v", err)
	}
	if dave.ManagerID == nil || *dave.ManagerID != 2 {
		t.Fatalf("dave manager = %v, want bob(2)", dave.ManagerID)
	}

	// The new user logs in with the assigned password and submits a request.
	daveSess := h.login("dave", "password123")
	id := daveSess.submitOf(h, "First claim", "500")
	r, _ := h.st.GetRequest(context.Background(), id)
	if r.CurrentApproverID == nil || *r.CurrentApproverID != 2 {
		t.Fatalf("submitted request routed to %v, want bob(2)", r.CurrentApproverID)
	}
}

// TestUS7_ReassignAuditsAndNotifies: an admin reassigns a stuck approval; the
// change is audited with the reason and the new approver is notified (Scenario 2).
func TestUS7_ReassignAuditsAndNotifies(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(4, "carol", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	alice := h.login("alice", "secret")
	admin := h.login("admin", "secret")

	id := alice.submitOf(h, "Stuck", "500") // routes to bob(2)
	// Admin detail view renders the override controls (reassign + force-status).
	if body := readBody(t, admin.get(idPath(id, ""))); !strings.Contains(body, "/reassign") || !strings.Contains(body, "/force-status") {
		t.Fatalf("admin detail view missing override controls:\n%s", body)
	}
	before := h.notify.count(NotifyNeedsApproval, id)

	// Blank reason is refused.
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/reassign",
		url.Values{"approver_id": {"4"}, "reason": {"  "}}).StatusCode; got != http.StatusUnprocessableEntity {
		t.Fatalf("reassign blank reason = %d, want 422", got)
	}

	// With a reason it reassigns to carol(4).
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/reassign",
		url.Values{"approver_id": {"4"}, "reason": {"bob is on leave"}}).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("reassign = %d, want 303", got)
	}
	r, _ := h.st.GetRequest(context.Background(), id)
	if r.CurrentApproverID == nil || *r.CurrentApproverID != 4 {
		t.Fatalf("after reassign approver = %v, want carol(4)", r.CurrentApproverID)
	}

	trail, _ := h.st.ListAuditTrail(context.Background(), id)
	var found bool
	for _, a := range trail {
		if a.Action == domain.ActionAdminReassign && a.Reason == "bob is on leave" {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit trail missing admin_reassign with reason")
	}
	if after := h.notify.count(NotifyNeedsApproval, id); after <= before {
		t.Fatalf("new approver not notified: needs_approval count %d -> %d", before, after)
	}
}

// TestUS7_ReassignRejectsIneligible: reassigning to the requester (self-approval)
// or to a plain requester is refused.
func TestUS7_ReassignRejectsIneligible(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	h.addUser(5, "eve", domain.RoleRequester, ptr(int64(2)))
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	alice := h.login("alice", "secret")
	admin := h.login("admin", "secret")

	id := alice.submitOf(h, "Stuck", "500")
	// To the requester themselves → self-approval 403.
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/reassign",
		url.Values{"approver_id": {"1"}, "reason": {"x"}}).StatusCode; got != http.StatusForbidden {
		t.Fatalf("reassign to requester = %d, want 403", got)
	}
	// To a plain requester → ineligible 422.
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/reassign",
		url.Values{"approver_id": {"5"}, "reason": {"x"}}).StatusCode; got != http.StatusUnprocessableEntity {
		t.Fatalf("reassign to requester-role = %d, want 422", got)
	}
}

// TestUS7_ForceStatusAuditsReason: an admin forces a status change with a
// mandatory reason, recorded as admin_override.
func TestUS7_ForceStatusAuditsReason(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	alice := h.login("alice", "secret")
	admin := h.login("admin", "secret")

	id := alice.submitOf(h, "Ghost", "500")

	// Blank reason → 422.
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/force-status",
		url.Values{"status": {"cancelled"}, "reason": {" "}}).StatusCode; got != http.StatusUnprocessableEntity {
		t.Fatalf("force blank reason = %d, want 422", got)
	}
	// Non-forceable target → 422.
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/force-status",
		url.Values{"status": {"draft"}, "reason": {"x"}}).StatusCode; got != http.StatusUnprocessableEntity {
		t.Fatalf("force to draft = %d, want 422", got)
	}
	// Valid force with reason.
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/force-status",
		url.Values{"status": {"cancelled"}, "reason": {"submitted in error"}}).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("force cancelled = %d, want 303", got)
	}
	r, _ := h.st.GetRequest(context.Background(), id)
	if r.Status != domain.StatusCancelled {
		t.Fatalf("status = %q, want cancelled", r.Status)
	}
	trail, _ := h.st.ListAuditTrail(context.Background(), id)
	var found bool
	for _, a := range trail {
		if a.Action == domain.ActionAdminOverride && a.Reason == "submitted in error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit trail missing admin_override with reason")
	}
}

// TestUS7_AdminCannotEditLineItems: there is no admin path to a request's line
// items; the line routes are owner-only and no /admin line route exists
// (Scenario 3, FR-020).
func TestUS7_AdminCannotEditLineItems(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	alice := h.login("alice", "secret")
	admin := h.login("admin", "secret")

	id := alice.submitOf(h, "Locked", "500")
	linesBefore, _ := h.st.ListLineItems(context.Background(), id)

	// The owner's line route rejects a non-owner admin (403) and never mutates.
	if got := admin.post("/requests/"+strconv.FormatInt(id, 10)+"/lines",
		url.Values{"description": {"sneaky"}, "category": {"misc"}, "quantity": {"1"}, "unit_price": {"9999"}}).StatusCode; got != http.StatusForbidden {
		t.Fatalf("admin add-line = %d, want 403", got)
	}
	// No admin-namespaced line route exists at all.
	if got := admin.post("/admin/requests/"+strconv.FormatInt(id, 10)+"/lines",
		url.Values{"description": {"sneaky"}}).StatusCode; got != http.StatusNotFound {
		t.Fatalf("/admin line route = %d, want 404", got)
	}
	linesAfter, _ := h.st.ListLineItems(context.Background(), id)
	if len(linesAfter) != len(linesBefore) {
		t.Fatalf("line count changed from %d to %d", len(linesBefore), len(linesAfter))
	}
}

// TestUS7_ThresholdChangeHistoryAndFutureOnly: changing the threshold via the
// admin handler records history and applies only to later submissions (FR-014).
func TestUS7_ThresholdChangeHistoryAndFutureOnly(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")
	admin := h.login("admin", "secret")

	// Submitted at the default 10,000 threshold; 15,000 > 10,000 → needs finance.
	before := alice.submitOf(h, "Before", "15000")

	if got := admin.post("/admin/settings/threshold", url.Values{"threshold": {"20000"}}).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("change threshold = %d, want 303", got)
	}
	if th, _ := h.st.GetThreshold(context.Background()); th != 2_000_000 {
		t.Fatalf("threshold = %d satang, want 2,000,000", th)
	}
	history, _ := h.st.ListSettingsHistory(context.Background())
	if len(history) == 0 || history[0].ThresholdSatang != 2_000_000 {
		t.Fatalf("history not recorded: %+v", history)
	}

	after := alice.submitOf(h, "After", "15000")

	bob.post(idPath(before, "/approve"), nil)
	if r, _ := h.st.GetRequest(context.Background(), before); r.Status != domain.StatusAwaitingFinance {
		t.Fatalf("before-change status = %q, want awaiting_finance (kept 10,000)", r.Status)
	}
	bob.post(idPath(after, "/approve"), nil)
	if r, _ := h.st.GetRequest(context.Background(), after); r.Status != domain.StatusApproved {
		t.Fatalf("after-change status = %q, want approved (20,000)", r.Status)
	}
}

// TestUS7_RejectsThresholdOfZero: a zero/invalid threshold is refused and the
// current value is unchanged.
func TestUS7_RejectsThresholdOfZero(t *testing.T) {
	h := newHarness(t)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	admin := h.login("admin", "secret")

	admin.post("/admin/settings/threshold", url.Values{"threshold": {"0"}})
	if th, _ := h.st.GetThreshold(context.Background()); th != 1_000_000 {
		t.Fatalf("threshold changed to %d on zero input, want unchanged 1,000,000", th)
	}
}

// TestUS7_ManagerCycleRejected: assigning a manager that would form a cycle is
// refused with 422.
func TestUS7_ManagerCycleRejected(t *testing.T) {
	h := newHarness(t)
	// bob(2) managed by carol(4); carol managed by bob would cycle.
	h.addUser(2, "bob", domain.RoleManager, ptr(int64(4)))
	h.addUser(4, "carol", domain.RoleManager, nil)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	admin := h.login("admin", "secret")

	if got := admin.post("/admin/users/4", url.Values{
		"role": {"manager"}, "manager_id": {"2"}, "email": {"carol@example.co.th"}, "active": {"on"},
	}).StatusCode; got != http.StatusUnprocessableEntity {
		t.Fatalf("cyclic manager assignment = %d, want 422", got)
	}
	// Self-manager is likewise refused.
	if got := admin.post("/admin/users/4", url.Values{
		"role": {"manager"}, "manager_id": {"4"}, "email": {"carol@example.co.th"}, "active": {"on"},
	}).StatusCode; got != http.StatusUnprocessableEntity {
		t.Fatalf("self-manager = %d, want 422", got)
	}
}

// TestUS7_NonAdminForbidden: every /admin route rejects a non-admin with 403.
func TestUS7_NonAdminForbidden(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")

	gets := []string{"/admin/users", "/admin/users/1", "/admin/settings"}
	for _, path := range gets {
		if got := alice.get(path).StatusCode; got != http.StatusForbidden {
			t.Fatalf("GET %s as requester = %d, want 403", path, got)
		}
	}
	posts := []string{
		"/admin/users", "/admin/users/1", "/admin/settings/threshold",
		"/admin/requests/1/reassign", "/admin/requests/1/force-status",
	}
	for _, path := range posts {
		if got := alice.post(path, url.Values{}).StatusCode; got != http.StatusForbidden {
			t.Fatalf("POST %s as requester = %d, want 403", path, got)
		}
	}
}

// TestUS7_AdminUsersPageRenders: the user list and forms render for an admin.
func TestUS7_AdminUsersPageRenders(t *testing.T) {
	h := newHarness(t)
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(9, "admin", domain.RoleAdmin, nil)
	admin := h.login("admin", "secret")

	if body := readBody(t, admin.get("/admin/users")); !strings.Contains(body, "bob") {
		t.Fatalf("user list missing bob:\n%s", body)
	}
	if got := admin.get("/admin/users/new").StatusCode; got != http.StatusOK {
		t.Fatalf("GET new user form = %d, want 200", got)
	}
	if got := admin.get("/admin/users/2").StatusCode; got != http.StatusOK {
		t.Fatalf("GET edit user form = %d, want 200", got)
	}
	if body := readBody(t, admin.get("/admin/settings")); !strings.Contains(body, "10,000.00") {
		t.Fatalf("settings page missing current threshold:\n%s", body)
	}
}
