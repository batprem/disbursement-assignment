package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"html/template"
	"net/http"
)

const (
	sessionCSRFToken = "csrf_token"
	csrfFormField    = "csrf_token"
	csrfHeader       = "X-CSRF-Token"
)

// csrfToken returns the session's CSRF token, minting one on first use. The
// token lives in the server-side session, so a forged request from another
// origin cannot know it (synchronizer-token pattern).
func (s *Server) csrfToken(ctx context.Context) string {
	tok := s.sessions.GetString(ctx, sessionCSRFToken)
	if tok == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return ""
		}
		tok = hex.EncodeToString(b)
		s.sessions.Put(ctx, sessionCSRFToken, tok)
	}
	return tok
}

// csrfField renders the hidden input the templates drop into every form.
func (s *Server) csrfField(ctx context.Context) template.HTML {
	tok := s.csrfToken(ctx)
	return template.HTML(`<input type="hidden" name="` + csrfFormField + `" value="` + template.HTMLEscapeString(tok) + `">`)
}

// csrf rejects state-changing requests whose token does not match the session.
// Safe methods pass through (and get a token minted lazily on render).
func (s *Server) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			next.ServeHTTP(w, r)
			return
		}
		want := s.sessions.GetString(r.Context(), sessionCSRFToken)
		got := r.PostFormValue(csrfFormField)
		if got == "" {
			got = r.Header.Get(csrfHeader)
		}
		if want == "" || subtle.ConstantTimeCompare([]byte(want), []byte(got)) != 1 {
			http.Error(w, "invalid CSRF token", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
