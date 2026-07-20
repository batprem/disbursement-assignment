package web

import (
	"context"
	"errors"
	"net/http"

	"disbursement/internal/domain"
	"disbursement/internal/store"
)

type ctxKey int

const userCtxKey ctxKey = iota

const sessionUserID = "user_id"

// userFromCtx returns the authenticated user, or nil if the request is anonymous.
func userFromCtx(ctx context.Context) *domain.User {
	u, _ := ctx.Value(userCtxKey).(*domain.User)
	return u
}

// loadUser looks up the session's user (if any) and attaches it to the request
// context. It never blocks anonymous requests; guarding is requireAuth's job.
func (s *Server) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := s.sessions.Get(r.Context(), sessionUserID).(int64)
		if ok && id != 0 {
			u, err := s.store.GetUserByID(r.Context(), id)
			switch {
			case err == nil && u.Active:
				ctx := context.WithValue(r.Context(), userCtxKey, &u)
				r = r.WithContext(ctx)
			case errors.Is(err, store.ErrNotFound) || (err == nil && !u.Active):
				// Stale or deactivated session: clear it.
				s.sessions.Remove(r.Context(), sessionUserID)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requireAuth redirects anonymous requests to the login page.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFromCtx(r.Context()) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireRole allows the request only if the current user holds one of roles.
func (s *Server) requireRole(roles ...domain.Role) func(http.Handler) http.Handler {
	allowed := make(map[domain.Role]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := userFromCtx(r.Context())
			if u == nil {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			if !allowed[u.Role] {
				s.renderPageError(w, r, http.StatusForbidden, "error.forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
