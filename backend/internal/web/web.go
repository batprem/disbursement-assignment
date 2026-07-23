// Package web is the HTTP layer: the chi router, session/CSRF/auth middleware,
// and the page handlers. Handlers depend on a small storeIface so they can be
// unit-tested with httptest and a stub store, no Postgres required.
package web

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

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

	// Requests & line items (US1).
	CreateDraft(ctx context.Context, requesterID int64, title, note string) (int64, error)
	GetRequest(ctx context.Context, id int64) (domain.Request, error)
	ListLineItems(ctx context.Context, requestID int64) ([]domain.LineItem, error)
	UpdateDraftMeta(ctx context.Context, id, ownerID int64, title, note string) error
	AddLineItem(ctx context.Context, requestID, ownerID int64, li domain.LineItem) error
	DeleteLineItem(ctx context.Context, requestID, lineID, ownerID int64) error
	SubmitRequest(ctx context.Context, id, ownerID int64) error
	WithdrawRequest(ctx context.Context, id, ownerID int64) error

	// Approvals (US2).
	ListApprovalsFor(ctx context.Context, approverID int64) ([]domain.Request, error)
	CountApprovalsFor(ctx context.Context, approverID int64) (int, error)
	ApproveRequest(ctx context.Context, id, approverID int64) (domain.Status, error)
	RejectRequest(ctx context.Context, id, approverID int64, reason string) error

	// Finance & cancellation (US3/US5).
	MarkPaid(ctx context.Context, id, financeID int64) error
	CancelRequest(ctx context.Context, id, ownerID int64) error
	ListPaymentRun(ctx context.Context, from, to *time.Time) ([]domain.PaymentRunRow, error)

	// Audit trail (US6).
	ListAuditTrail(ctx context.Context, requestID int64) ([]domain.AuditRecord, error)

	// Reporting (US8).
	SearchRequests(ctx context.Context, f domain.RequestFilter) ([]domain.ReportRow, error)

	// Administration (US7).
	ListUsers(ctx context.Context) ([]domain.User, error)
	CreateUser(ctx context.Context, u domain.User) (int64, error)
	UpdateUser(ctx context.Context, id int64, role domain.Role, managerID *int64, email string, active bool, newPasswordHash string) error
	GetThreshold(ctx context.Context) (int64, error)
	ListSettingsHistory(ctx context.Context) ([]domain.SettingsHistory, error)
	UpdateThreshold(ctx context.Context, satang, adminID int64) error
	ReassignApprover(ctx context.Context, requestID, newApproverID, adminID int64, reason string) error
	ForceStatus(ctx context.Context, requestID int64, target domain.Status, adminID int64, reason string) error
}

// Server wires the handlers to their dependencies.
type Server struct {
	store       storeIface
	sessions    *scs.SessionManager
	renderer    *render.Renderer
	bundle      *i18n.Bundle
	notifier    Notifier
	frontendDir string
	devMode     bool
}

// NewServer constructs the web server with a no-op notifier (US4 wiring lands
// later via SetNotifier).
func NewServer(st storeIface, sm *scs.SessionManager, rd *render.Renderer, bundle *i18n.Bundle, frontendDir string, devMode bool) *Server {
	return &Server{
		store:       st,
		sessions:    sm,
		renderer:    rd,
		bundle:      bundle,
		notifier:    noopNotifier{},
		frontendDir: frontendDir,
		devMode:     devMode,
	}
}

// SetNotifier replaces the outbound notifier (used once US4 email wiring exists).
func (s *Server) SetNotifier(n Notifier) {
	if n != nil {
		s.notifier = n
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

			// Requests — draft authoring & lifecycle (US1).
			r.Get("/requests/new", s.getNewRequest)
			r.Post("/requests", s.postCreateRequest)
			r.Get("/requests/{id}", s.getRequest)
			r.Get("/requests/{id}/edit", s.getEditRequest)
			r.Post("/requests/{id}", s.postUpdateRequest)
			r.Post("/requests/{id}/lines", s.postAddLine)
			r.Post("/requests/{id}/lines/{lineId}/delete", s.postDeleteLine)
			r.Post("/requests/{id}/submit", s.postSubmitRequest)
			r.Post("/requests/{id}/withdraw", s.postWithdrawRequest)
			r.Post("/requests/{id}/cancel", s.postCancel)

			// Approvals — manager & finance (US2).
			r.With(s.requireRole(domain.RoleManager, domain.RoleFinance, domain.RoleAdmin)).
				Get("/approvals", s.getApprovals)
			r.Post("/requests/{id}/approve", s.postApprove)
			r.Post("/requests/{id}/reject", s.postReject)

			// Finance — mark paid & payment-run export (US3).
			r.With(s.requireRole(domain.RoleFinance)).Group(func(r chi.Router) {
				r.Post("/requests/{id}/pay", s.postPay)
				r.Get("/exports/payment-run", s.getPaymentRun)
			})

			// Reporting — filterable list + side-effect-free CSV export (US8).
			r.Get("/reports", s.getReports)
			r.Get("/reports/export.csv", s.getReportsCSV)

			// Administration — users, threshold, overrides (US7).
			r.With(s.requireRole(domain.RoleAdmin)).Group(func(r chi.Router) {
				r.Get("/admin/users", s.getAdminUsers)
				r.Post("/admin/users", s.postAdminCreateUser)
				r.Get("/admin/users/{id}", s.getAdminUserForm)
				r.Post("/admin/users/{id}", s.postAdminUpdateUser)
				r.Get("/admin/settings", s.getAdminSettings)
				r.Post("/admin/settings/threshold", s.postAdminThreshold)
				r.Post("/admin/requests/{id}/reassign", s.postAdminReassign)
				r.Post("/admin/requests/{id}/force-status", s.postAdminForceStatus)
			})
		})
	})

	return r
}
