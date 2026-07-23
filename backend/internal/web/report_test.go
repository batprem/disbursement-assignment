package web

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"

	"disbursement/internal/domain"
	"disbursement/internal/i18n"
	"disbursement/internal/render"
)

// reportsTestServer builds a server whose renderer points at this package's
// testdata templates — the production reports.html lives in frontend/ and is
// owned by another track, so handler tests render against a local fixture that
// dumps the page struct deterministically.
func reportsTestServer(t *testing.T) (*Server, *fakeStore) {
	t.Helper()
	bundle, err := i18n.Load(frontendDir + "/locales")
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	st := newFakeStore()
	sessions := scs.New()
	renderer := render.New("testdata/reports", bundle, true)
	return NewServer(st, sessions, renderer, bundle, frontendDir, true), st
}

// withUser attaches u to the request context the way the loadUser middleware
// would for an authenticated session.
func withUser(r *http.Request, u *domain.User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), userCtxKey, u))
}

// callReport runs a report handler through the session middleware (shell needs
// session-backed CSRF state) with u as the authenticated viewer.
func callReport(srv *Server, h http.HandlerFunc, target string, u *domain.User) *httptest.ResponseRecorder {
	req := withUser(httptest.NewRequest(http.MethodGet, target, nil), u)
	rec := httptest.NewRecorder()
	srv.sessions.LoadAndSave(h).ServeHTTP(rec, req)
	return rec
}

// seedReportRequest inserts a request with a fixed status and total straight
// into the fake store, bypassing the draft lifecycle the report tests don't
// exercise.
func seedReportRequest(st *fakeStore, requesterID int64, title string, status domain.Status, total int64) int64 {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.reqSeq++
	id := st.reqSeq
	st.requests[id] = &domain.Request{
		ID: id, RequesterID: requesterID, Title: title,
		Status: status, TotalSatang: total, CreatedAt: st.tick(),
	}
	return id
}

// reportUsers seeds the four viewer archetypes the report scoping tests need.
func reportUsers(st *fakeStore) (alice, bob, admin, fin domain.User) {
	alice = domain.User{ID: 1, Username: "alice", DisplayName: "Alice", Role: domain.RoleRequester, Locale: domain.LocaleEN, Active: true}
	bob = domain.User{ID: 2, Username: "bob", DisplayName: "Bob", Role: domain.RoleRequester, Locale: domain.LocaleEN, Active: true}
	admin = domain.User{ID: 3, Username: "root", DisplayName: "Root", Role: domain.RoleAdmin, Locale: domain.LocaleEN, Active: true}
	fin = domain.User{ID: 4, Username: "fin", DisplayName: "Fin", Role: domain.RoleFinance, Locale: domain.LocaleEN, Active: true}
	st.addUser(alice)
	st.addUser(bob)
	st.addUser(admin)
	st.addUser(fin)
	return
}

// TestReports_VisibilityScoping: a requester sees only their own rows (drafts
// included); finance sees every non-draft but not others' drafts; admin sees
// everything including everyone's drafts (canView). TotalSatang sums the kept
// rows only, and the requester dropdown exists solely for elevated viewers.
func TestReports_VisibilityScoping(t *testing.T) {
	srv, st := reportsTestServer(t)
	alice, bob, admin, fin := reportUsers(st)

	seedReportRequest(st, alice.ID, "AliceDraft", domain.StatusDraft, 1_000)
	seedReportRequest(st, alice.ID, "AliceSubmitted", domain.StatusSubmitted, 2_000)
	seedReportRequest(st, bob.ID, "BobDraft", domain.StatusDraft, 4_000)
	seedReportRequest(st, bob.ID, "BobSubmitted", domain.StatusSubmitted, 8_000)

	// Alice (requester): only her own two rows, total 3,000 satang.
	body := callReport(srv, srv.getReports, "/reports", &alice).Body.String()
	if !strings.Contains(body, "AliceDraft") || !strings.Contains(body, "AliceSubmitted") {
		t.Fatalf("alice missing own rows:\n%s", body)
	}
	if strings.Contains(body, "BobDraft") || strings.Contains(body, "BobSubmitted") {
		t.Fatalf("alice must not see bob's rows:\n%s", body)
	}
	if !strings.Contains(body, "TOTAL:3000") {
		t.Fatalf("alice total want TOTAL:3000:\n%s", body)
	}
	if !strings.Contains(body, "REQUESTERS:\n") {
		t.Fatalf("requester dropdown must be empty for a plain requester:\n%s", body)
	}

	// Finance: every non-draft (own-draft rule is moot), not others' drafts.
	finBody := callReport(srv, srv.getReports, "/reports", &fin).Body.String()
	if strings.Contains(finBody, "AliceDraft") || strings.Contains(finBody, "BobDraft") {
		t.Fatalf("finance must not see others' drafts:\n%s", finBody)
	}
	if !strings.Contains(finBody, "AliceSubmitted") || !strings.Contains(finBody, "BobSubmitted") {
		t.Fatalf("finance missing submitted rows:\n%s", finBody)
	}
	if !strings.Contains(finBody, "TOTAL:10000") {
		t.Fatalf("finance total want TOTAL:10000:\n%s", finBody)
	}

	// Admin: everything, including everyone's drafts; dropdown populated.
	adminBody := callReport(srv, srv.getReports, "/reports", &admin).Body.String()
	for _, want := range []string{"AliceDraft", "AliceSubmitted", "BobDraft", "BobSubmitted", "TOTAL:15000"} {
		if !strings.Contains(adminBody, want) {
			t.Fatalf("admin report missing %q:\n%s", want, adminBody)
		}
	}
	if !strings.Contains(adminBody, "REQUESTERS:alice,bob,root,fin,") {
		t.Fatalf("admin requester dropdown missing:\n%s", adminBody)
	}
	if !strings.Contains(adminBody, "STATUSOPTS:draft,submitted,awaiting_finance,approved,rejected,paid,cancelled,") {
		t.Fatalf("status dropdown options missing:\n%s", adminBody)
	}
	if !strings.Contains(adminBody, "CATOPTS:travel,equipment,entertainment,misc,") {
		t.Fatalf("category dropdown options missing:\n%s", adminBody)
	}
}

// TestReports_FiltersAppliedAndEchoed: valid filters narrow the rows while the
// raw values echo back for sticky inputs; invalid status/category values are
// ignored (no filter) but still echoed.
func TestReports_FiltersAppliedAndEchoed(t *testing.T) {
	srv, st := reportsTestServer(t)
	alice, _, admin, _ := reportUsers(st)

	draftID := seedReportRequest(st, alice.ID, "TripDraft", domain.StatusDraft, 500)
	seedReportRequest(st, alice.ID, "TripSubmitted", domain.StatusSubmitted, 700)
	// Give the draft a travel line so the category filter (line-item EXISTS) matches.
	st.mu.Lock()
	st.lines[draftID] = []domain.LineItem{
		{ID: 1, RequestID: draftID, Category: domain.CategoryTravel, Quantity: 1, UnitPriceSatang: 500},
	}
	st.mu.Unlock()

	// The fake store's clock ticks from the Unix epoch, so the date range is
	// chosen wide enough to bracket 1970 while still exercising both bounds.
	body := callReport(srv, srv.getReports,
		"/reports?status=draft&category=travel&from=1969-01-01&to=2100-01-01&requester=alice", &admin).Body.String()
	if !strings.Contains(body, "FILTERS:draft|travel|1969-01-01|2100-01-01|alice") {
		t.Fatalf("filters not echoed:\n%s", body)
	}
	if !strings.Contains(body, "TripDraft") || strings.Contains(body, "TripSubmitted") {
		t.Fatalf("status/category/requester filters not applied:\n%s", body)
	}
	if !strings.Contains(body, "TOTAL:500") {
		t.Fatalf("filtered total want TOTAL:500:\n%s", body)
	}

	// A lower bound after the epoch-era fake timestamps excludes every row.
	future := callReport(srv, srv.getReports, "/reports?from=2000-01-01", &admin).Body.String()
	if strings.Contains(future, "TripDraft") || strings.Contains(future, "TripSubmitted") {
		t.Fatalf("from-bound should exclude older rows:\n%s", future)
	}

	// Invalid values are ignored (both rows return) but still echoed verbatim.
	bogus := callReport(srv, srv.getReports, "/reports?status=bogus&category=nope", &admin).Body.String()
	if !strings.Contains(bogus, "FILTERS:bogus|nope|||") {
		t.Fatalf("bogus filters not echoed:\n%s", bogus)
	}
	if !strings.Contains(bogus, "TripDraft") || !strings.Contains(bogus, "TripSubmitted") {
		t.Fatalf("invalid filters should be ignored (all rows):\n%s", bogus)
	}
}

// TestReportsCSV_HeadersAndVisibility: the CSV download is scoped by canView,
// carries the attachment headers with a report-* filename, and starts with the
// UTF-8 BOM plus the exact fixed header row. It changes no state.
func TestReportsCSV_HeadersAndVisibility(t *testing.T) {
	srv, st := reportsTestServer(t)
	alice, bob, _, _ := reportUsers(st)

	seedReportRequest(st, alice.ID, "AliceDraft", domain.StatusDraft, 1_550)
	seedReportRequest(st, alice.ID, "AlicePaid", domain.StatusPaid, 2_000)
	seedReportRequest(st, bob.ID, "BobSubmitted", domain.StatusSubmitted, 9_000)

	rec := callReport(srv, srv.getReportsCSV, "/reports/export.csv", &alice)
	if rec.Code != http.StatusOK {
		t.Fatalf("csv = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("content-type = %q", ct)
	}
	cd := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(cd, `attachment; filename="report-`) || !strings.HasSuffix(cd, `.csv"`) {
		t.Fatalf("content-disposition = %q", cd)
	}

	out := rec.Body.Bytes()
	if len(out) < 3 || !bytes.Equal(out[:3], []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("missing UTF-8 BOM prefix")
	}
	text := string(out[3:])
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	if lines[0] != "Request ID,Requester,Title,Status,Total (THB),Created Date" {
		t.Fatalf("header = %q", lines[0])
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "AliceDraft") || !strings.Contains(joined, "AlicePaid") {
		t.Fatalf("own rows missing:\n%s", joined)
	}
	if strings.Contains(joined, "BobSubmitted") {
		t.Fatalf("bob's row must be invisible to alice:\n%s", joined)
	}
	if !strings.Contains(joined, ",Alice,AliceDraft,draft,15.50,") {
		t.Fatalf("row format (requester/title/status/THB) wrong:\n%s", joined)
	}
}
