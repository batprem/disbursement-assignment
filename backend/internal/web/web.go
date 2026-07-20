// Package web is the HTTP layer: the chi router, session/CSRF/auth middleware,
// and the page handlers. Handlers depend on a small storeIface so they can be
// unit-tested with httptest and a stub store, no Postgres required.
package web

import (
	"context"
	"net/http"
	"path/filepath"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"disbursement/internal/domain"
	"disbursement/internal/i18n"
	"disbursement/internal/render"
)

// storeIface is the persistence surface the web layer needs. Keeping it as an
// interface lets handler tests substitute a stub.
type storeIface interface {
	GetUserByUsername(ctx context.Context, username string) (domain.User, error)
	GetUserByID(ctx context.Context, id int64) (domain.User, error)
	SetUserLocale(ctx context.Context, id int64, locale string) error
	ListRequestsByRequester(ctx context.Context, requesterID int64) ([]domain.Request, error)
}

// Server wires the handlers to their dependencies.
type Server struct {
	store       storeIface
	sessions    *scs.SessionManager
	renderer    *render.Renderer
	bundle      *i18n.Bundle
	frontendDir string
	devMode     bool
}

// NewServer constructs the web server.
func NewServer(st storeIface, sm *scs.SessionManager, rd *render.Renderer, bundle *i18n.Bundle, frontendDir string, devMode bool) *Server {
	return &Server{
		store:       st,
		sessions:    sm,
		renderer:    rd,
		bundle:      bundle,
		frontendDir: frontendDir,
		devMode:     devMode,
	}
}

// Router builds the HTTP handler with all routes and middleware.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Static assets are served straight from disk, outside session/CSRF.
	staticDir := http.Dir(filepath.Join(s.frontendDir, "static"))
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(staticDir)))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Everything else runs inside the session, CSRF, and optional-user loader.
	r.Group(func(r chi.Router) {
		r.Use(s.sessions.LoadAndSave)
		r.Use(s.csrf)
		r.Use(s.loadUser)

		// Auth & shell (anonymous-accessible).
		r.Get("/login", s.getLogin)
		r.Post("/login", s.postLogin)
		r.Post("/logout", s.postLogout)
		r.Post("/locale", s.postLocale)

		// Authenticated pages.
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Get("/", s.getDashboard)
			r.Get("/requests", s.getDashboard)
		})
	})

	return r
}
