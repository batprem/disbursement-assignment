package web

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"golang.org/x/crypto/bcrypt"

	"disbursement/internal/domain"
	"disbursement/internal/i18n"
	"disbursement/internal/render"
	"disbursement/internal/store"
)

// frontendDir is the repo's frontend/ relative to this package's test dir.
const frontendDir = "../../../frontend"

type stubStore struct {
	byName map[string]domain.User
	byID   map[int64]domain.User
}

func (s *stubStore) GetUserByUsername(_ context.Context, username string) (domain.User, error) {
	u, ok := s.byName[username]
	if !ok {
		return domain.User{}, store.ErrNotFound
	}
	return u, nil
}

func (s *stubStore) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	u, ok := s.byID[id]
	if !ok {
		return domain.User{}, store.ErrNotFound
	}
	return u, nil
}

func (s *stubStore) SetUserLocale(_ context.Context, id int64, locale string) error {
	u := s.byID[id]
	u.Locale = locale
	s.byID[id] = u
	s.byName[u.Username] = u
	return nil
}

func (s *stubStore) ListRequestsByRequester(_ context.Context, _ int64) ([]domain.Request, error) {
	return nil, nil
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	bundle, err := i18n.Load(frontendDir + "/locales")
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	alice := domain.User{
		ID: 1, Username: "alice", PasswordHash: string(hash),
		DisplayName: "Alice", Email: "alice@example.com",
		Role: domain.RoleRequester, Locale: domain.LocaleEN, Active: true,
	}
	st := &stubStore{
		byName: map[string]domain.User{alice.Username: alice},
		byID:   map[int64]domain.User{alice.ID: alice},
	}
	sessions := scs.New() // default in-memory store — no Postgres needed
	renderer := render.New(frontendDir, bundle, true)
	return NewServer(st, sessions, renderer, bundle, frontendDir, true)
}

var csrfRe = regexp.MustCompile(`name="csrf_token" value="([0-9a-f]+)"`)

func TestLoginPageRenders(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /login = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `action="/login"`) {
		t.Fatalf("login form not rendered:\n%s", rec.Body.String())
	}
	if !csrfRe.MatchString(rec.Body.String()) {
		t.Fatalf("csrf field not rendered")
	}
}

func TestLoginRejectsMissingCSRF(t *testing.T) {
	srv := newTestServer(t)
	form := url.Values{"username": {"alice"}, "password": {"secret"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST /login without CSRF = %d, want 403", rec.Code)
	}
}

func TestLoginFlow(t *testing.T) {
	srv := newTestServer(t)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1. GET /login to obtain a session cookie and CSRF token.
	resp, err := client.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login: %v", err)
	}
	token := extractToken(t, resp)

	// 2. Wrong password re-renders with 422.
	badResp := postForm(t, client, ts.URL+"/login", url.Values{
		"username": {"alice"}, "password": {"wrong"}, "csrf_token": {token},
	})
	if badResp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("bad login = %d, want 422", badResp.StatusCode)
	}

	// 3. Correct credentials log in and land on the dashboard.
	okResp := postForm(t, client, ts.URL+"/login", url.Values{
		"username": {"alice"}, "password": {"secret"}, "csrf_token": {token},
	})
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("good login final = %d, want 200 (dashboard)", okResp.StatusCode)
	}
	body := readBody(t, okResp)
	if !strings.Contains(body, "My Requests") {
		t.Fatalf("dashboard not shown after login:\n%s", body)
	}
}

func extractToken(t *testing.T, resp *http.Response) string {
	t.Helper()
	m := csrfRe.FindStringSubmatch(readBody(t, resp))
	if len(m) < 2 {
		t.Fatalf("no csrf token in login page")
	}
	return m[1]
}

func postForm(t *testing.T, client *http.Client, u string, form url.Values) *http.Response {
	t.Helper()
	resp, err := client.PostForm(u, form)
	if err != nil {
		t.Fatalf("POST %s: %v", u, err)
	}
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return sb.String()
}
