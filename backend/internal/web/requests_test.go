package web

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"golang.org/x/crypto/bcrypt"

	"disbursement/internal/domain"
	"disbursement/internal/i18n"
	"disbursement/internal/render"
)

// harness bundles a running httptest server over the fakeStore for acceptance
// tests that log in real users and drive the HTTP handlers.
type harness struct {
	t      *testing.T
	st     *fakeStore
	ts     *httptest.Server
	hash   string
	notify *recordingNotifier
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	bundle, err := i18n.Load(frontendDir + "/locales")
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	st := newFakeStore()
	sessions := scs.New()
	renderer := render.New(frontendDir, bundle, true)
	srv := NewServer(st, sessions, renderer, bundle, frontendDir, true)
	notifier := &recordingNotifier{}
	srv.SetNotifier(notifier)
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return &harness{t: t, st: st, ts: ts, hash: string(hash), notify: notifier}
}

func (h *harness) addUser(id int64, username string, role domain.Role, managerID *int64) domain.User {
	u := domain.User{
		ID: id, Username: username, PasswordHash: h.hash,
		DisplayName: strings.ToUpper(username[:1]) + username[1:],
		Email:       username + "@example.co.th",
		Role:        role, ManagerID: managerID, Locale: domain.LocaleEN, Active: true,
	}
	h.st.addUser(u)
	return u
}

// session is an authenticated HTTP client that does not auto-follow redirects,
// so action POSTs can be asserted on their 303 + Location.
type session struct {
	h      *harness
	client *http.Client
	token  string
}

func (h *harness) login(username, password string) *session {
	h.t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get(h.ts.URL + "/login")
	if err != nil {
		h.t.Fatalf("GET /login: %v", err)
	}
	token := extractToken(h.t, resp)
	form := url.Values{"username": {username}, "password": {password}, "csrf_token": {token}}
	lr, err := client.PostForm(h.ts.URL+"/login", form)
	if err != nil {
		h.t.Fatalf("POST /login: %v", err)
	}
	if lr.StatusCode != http.StatusSeeOther {
		h.t.Fatalf("login %s = %d, want 303", username, lr.StatusCode)
	}
	return &session{h: h, client: client, token: token}
}

func (s *session) post(path string, form url.Values) *http.Response {
	s.h.t.Helper()
	if form == nil {
		form = url.Values{}
	}
	form.Set("csrf_token", s.token)
	resp, err := s.client.PostForm(s.h.ts.URL+path, form)
	if err != nil {
		s.h.t.Fatalf("POST %s: %v", path, err)
	}
	return resp
}

func (s *session) get(path string) *http.Response {
	s.h.t.Helper()
	resp, err := s.client.Get(s.h.ts.URL + path)
	if err != nil {
		s.h.t.Fatalf("GET %s: %v", path, err)
	}
	return resp
}

// createDraft creates a titled draft and returns its id (parsed from the 303).
func (s *session) createDraft(title string) int64 {
	s.h.t.Helper()
	resp := s.post("/requests", url.Values{"title": {title}})
	if resp.StatusCode != http.StatusSeeOther {
		s.h.t.Fatalf("create draft = %d, want 303", resp.StatusCode)
	}
	loc := resp.Header.Get("Location") // /requests/{id}/edit
	parts := strings.Split(strings.Trim(loc, "/"), "/")
	if len(parts) < 2 {
		s.h.t.Fatalf("bad create location %q", loc)
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		s.h.t.Fatalf("parse id from %q: %v", loc, err)
	}
	return id
}

func (s *session) addLine(id int64, desc, category string, qty int, price string) *http.Response {
	return s.post("/requests/"+strconv.FormatInt(id, 10)+"/lines", url.Values{
		"description": {desc}, "category": {category},
		"quantity": {strconv.Itoa(qty)}, "unit_price": {price},
	})
}

// TestUS1_Scenario1_ComputedTotal: the spec's 2×5,000 + 350 = 10,350 example.
func TestUS1_Scenario1_ComputedTotal(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")

	id := alice.createDraft("Team equipment")
	alice.addLine(id, "monitor", "equipment", 2, "5000")
	alice.addLine(id, "taxi", "travel", 1, "350")

	req, _ := h.st.GetRequest(nil, id)
	if req.TotalSatang != 1_035_000 {
		t.Fatalf("total = %d satang, want 1,035,000 (10,350 THB)", req.TotalSatang)
	}
	if req.Status != domain.StatusDraft {
		t.Fatalf("status = %q, want draft", req.Status)
	}
	body := readBody(t, alice.get("/requests/"+strconv.FormatInt(id, 10)))
	if !strings.Contains(body, "10,350.00") {
		t.Fatalf("detail page missing computed total 10,350.00")
	}
}

// TestUS1_Scenario2_RecalcAndDraftInvisible: edits recalc; drafts hidden from approvers.
func TestUS1_Scenario2_RecalcAndDraftInvisible(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")

	id := alice.createDraft("Supplies")
	alice.addLine(id, "monitor", "equipment", 2, "5000")
	alice.addLine(id, "taxi", "travel", 1, "350")
	lines, _ := h.st.ListLineItems(nil, id)
	// Remove the taxi line; total drops from 10,350 to 10,000.
	del := alice.post("/requests/"+strconv.FormatInt(id, 10)+"/lines/"+strconv.FormatInt(lines[1].ID, 10)+"/delete", nil)
	if del.StatusCode != http.StatusOK {
		t.Fatalf("delete line = %d, want 200", del.StatusCode)
	}
	req, _ := h.st.GetRequest(nil, id)
	if req.TotalSatang != 1_000_000 {
		t.Fatalf("after delete total = %d, want 1,000,000", req.TotalSatang)
	}

	// Draft is invisible to the approver: bob gets 403.
	bob := h.login("bob", "secret")
	if got := bob.get("/requests/" + strconv.FormatInt(id, 10)).StatusCode; got != http.StatusForbidden {
		t.Fatalf("approver viewing draft = %d, want 403", got)
	}
}

// TestUS1_Scenario3_Submit: submit locks and routes to the manager queue.
func TestUS1_Scenario3_Submit(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")

	id := alice.createDraft("Trip")
	alice.addLine(id, "hotel", "travel", 1, "3000")
	if got := alice.post("/requests/"+strconv.FormatInt(id, 10)+"/submit", nil).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("submit = %d, want 303", got)
	}
	req, _ := h.st.GetRequest(nil, id)
	if req.Status != domain.StatusSubmitted {
		t.Fatalf("status = %q, want submitted", req.Status)
	}
	if req.CurrentApproverID == nil || *req.CurrentApproverID != 2 {
		t.Fatalf("current approver = %v, want bob(2)", req.CurrentApproverID)
	}
	// Editing a submitted request is refused (locked).
	if got := alice.get("/requests/" + strconv.FormatInt(id, 10) + "/edit").StatusCode; got != http.StatusConflict {
		t.Fatalf("edit after submit = %d, want 409", got)
	}
	// It appears in bob's queue.
	bob := h.login("bob", "secret")
	if !strings.Contains(readBody(t, bob.get("/approvals")), "Trip") {
		t.Fatalf("submitted request not in manager queue")
	}
}

// TestUS1_Scenario4_SubmitNoLines: submitting an empty request is refused.
func TestUS1_Scenario4_SubmitNoLines(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")

	id := alice.createDraft("Empty")
	resp := alice.post("/requests/"+strconv.FormatInt(id, 10)+"/submit", nil)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("submit empty = %d, want 422", resp.StatusCode)
	}
	req, _ := h.st.GetRequest(nil, id)
	if req.Status != domain.StatusDraft {
		t.Fatalf("status = %q, want draft (unchanged)", req.Status)
	}
}

// TestUS1_Scenario5_Withdraw: withdraw a submitted request back to draft.
func TestUS1_Scenario5_Withdraw(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")

	id := alice.createDraft("Maybe")
	alice.addLine(id, "book", "misc", 1, "500")
	alice.post("/requests/"+strconv.FormatInt(id, 10)+"/submit", nil)

	if got := alice.post("/requests/"+strconv.FormatInt(id, 10)+"/withdraw", nil).StatusCode; got != http.StatusSeeOther {
		t.Fatalf("withdraw = %d, want 303", got)
	}
	req, _ := h.st.GetRequest(nil, id)
	if req.Status != domain.StatusDraft {
		t.Fatalf("status = %q, want draft", req.Status)
	}
	// Gone from bob's queue.
	bob := h.login("bob", "secret")
	if strings.Contains(readBody(t, bob.get("/approvals")), "Maybe") {
		t.Fatalf("withdrawn request still in manager queue")
	}
}

// TestUS1_DraftPagesRender exercises the new-draft and edit pages so template
// execution errors surface (T013).
func TestUS1_DraftPagesRender(t *testing.T) {
	h := newHarness(t)
	h.addUser(1, "alice", domain.RoleRequester, ptr(int64(2)))
	h.addUser(2, "bob", domain.RoleManager, nil)
	alice := h.login("alice", "secret")

	if got := alice.get("/requests/new").StatusCode; got != http.StatusOK {
		t.Fatalf("GET /requests/new = %d, want 200", got)
	}
	id := alice.createDraft("Renders")
	alice.addLine(id, "pen", "misc", 3, "12.50")
	editBody := readBody(t, alice.get("/requests/"+strconv.FormatInt(id, 10)+"/edit"))
	if !strings.Contains(editBody, "Renders") {
		t.Fatalf("edit page did not render request title")
	}
	// 3 x 12.50 = 37.50 THB reflected in the lines fragment.
	if !strings.Contains(editBody, "37.50") {
		t.Fatalf("edit page missing computed line/total 37.50")
	}
}

func ptr[T any](v T) *T { return &v }
