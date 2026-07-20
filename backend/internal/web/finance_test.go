package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"disbursement/internal/domain"
)

// approveToApproved submits an at-threshold request and approves it so it lands
// in the approved state, returning its id. requester alice(1), manager bob(2).
func (s *session) approveManaged(h *harness, mgr *session, title, amount string) int64 {
	id := s.submitOf(h, title, amount)
	if got := mgr.post(idPath(id, "/approve"), nil).StatusCode; got != http.StatusSeeOther {
		h.t.Fatalf("approve %s = %d, want 303", title, got)
	}
	return id
}

// TestUS3_MarkPaid_FinanceOnly: finance marks an approved request paid; a
// non-finance user is refused (403) and a non-approved request is refused (409).
func TestUS3_MarkPaid_Guards(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")
	fin := h.login("fin", "secret")

	id := alice.approveManaged(h, bob, "AtThreshold", "10000") // approved

	// Non-finance (the manager) may not pay → 403 (route guard).
	if got := bob.post(idPath(id, "/pay"), nil).StatusCode; got != http.StatusForbidden {
		t.Fatalf("manager pay = %d, want 403", got)
	}
	// Finance marks it paid → 303 and status paid.
	if got := fin.post(idPath(id, "/pay"), nil).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("finance pay = %d, want 303", got)
	}
	if r, _ := h.st.GetRequest(nil, id); r.Status != domain.StatusPaid {
		t.Fatalf("status = %q, want paid", r.Status)
	}

	// A non-approved (submitted) request cannot be paid → 409.
	sub := alice.submitOf(h, "Pending", "500")
	if got := fin.post(idPath(sub, "/pay"), nil).StatusCode; got != http.StatusConflict {
		t.Fatalf("pay non-approved = %d, want 409", got)
	}
}

// TestUS3_PaymentRun_ContainsApprovedExcludesPaid: the export lists exactly the
// approved-not-paid set, one row each; paid requests are excluded.
func TestUS3_PaymentRun_ContainsApprovedExcludesPaid(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")
	fin := h.login("fin", "secret")

	a := alice.approveManaged(h, bob, "Alpha", "1000")
	b := alice.approveManaged(h, bob, "Bravo", "2000")
	c := alice.approveManaged(h, bob, "Charlie", "3000")
	// Charlie is paid → must be excluded from the export.
	fin.post(idPath(c, "/pay"), nil)

	resp := fin.get("/exports/payment-run")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type = %q, want text/csv", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, "payment-run-") {
		t.Fatalf("content-disposition = %q, want dated attachment", cd)
	}
	body := readBody(t, resp)
	if !strings.HasPrefix(body, "\ufeff") {
		t.Fatalf("export missing UTF-8 BOM prefix")
	}
	if !strings.Contains(body, "Alpha") || !strings.Contains(body, "Bravo") {
		t.Fatalf("export missing approved rows:\n%s", body)
	}
	if strings.Contains(body, "Charlie") {
		t.Fatalf("export should exclude paid request Charlie:\n%s", body)
	}
	// Data rows = 2 approved; +1 header +1 BOM line. Count non-empty CSV lines.
	lines := nonEmptyLines(body)
	if len(lines) != 3 { // header + 2
		t.Fatalf("export has %d lines, want 3 (header + 2 rows):\n%s", len(lines), body)
	}
	// Requester display name present.
	if !strings.Contains(body, "Alice") {
		t.Fatalf("export missing requester name:\n%s", body)
	}
	_ = a
	_ = b
}

// TestUS3_PaymentRun_DateFilter: from/to bound the export by approval date.
func TestUS3_PaymentRun_DateFilter(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	h.addUser(3, "fin", domain.RoleFinance, nil)
	alice := h.login("alice", "secret")
	bob := h.login("bob", "secret")
	fin := h.login("fin", "secret")

	old := alice.approveManaged(h, bob, "OldOne", "1000")
	recent := alice.approveManaged(h, bob, "RecentOne", "2000")

	// Pin deterministic approval dates directly on the fake store.
	setApprovedAt(h, old, time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	setApprovedAt(h, recent, time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC))

	body := readBody(t, fin.get("/exports/payment-run?from=2026-06-01&to=2026-06-30"))
	if !strings.Contains(body, "RecentOne") {
		t.Fatalf("in-range request missing:\n%s", body)
	}
	if strings.Contains(body, "OldOne") {
		t.Fatalf("out-of-range request present:\n%s", body)
	}

	// A wide range includes both.
	both := readBody(t, fin.get("/exports/payment-run?from=2026-01-01&to=2026-12-31"))
	if !strings.Contains(both, "OldOne") || !strings.Contains(both, "RecentOne") {
		t.Fatalf("wide range should include both:\n%s", both)
	}
}

// TestUS3_PaymentRun_FinanceOnly: a requester cannot reach the export (403).
func TestUS3_PaymentRun_FinanceOnly(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	alice := h.login("alice", "secret")
	if got := alice.get("/exports/payment-run").StatusCode; got != http.StatusForbidden {
		t.Fatalf("requester export = %d, want 403", got)
	}
}

// setApprovedAt pins a request's approval timestamp on the fake store.
func setApprovedAt(h *harness, id int64, at time.Time) {
	h.st.mu.Lock()
	defer h.st.mu.Unlock()
	h.st.requests[id].ApprovedAt = &at
}

// nonEmptyLines splits CSV text into non-blank lines (BOM stripped).
func nonEmptyLines(body string) []string {
	body = strings.TrimPrefix(body, "\ufeff")
	var out []string
	for _, ln := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(ln) != "" {
			out = append(out, ln)
		}
	}
	return out
}
