package web

import (
	"errors"
	"net/http"

	"disbursement/internal/domain"
	"disbursement/internal/store"
)

// errorInfo maps a domain/store error to its HTTP status and localized message id.
func errorInfo(err error) (int, string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound, "error.not_found"
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "error.forbidden"
	case errors.Is(err, domain.ErrSelfApproval):
		return http.StatusForbidden, "error.self_approval"
	case errors.Is(err, domain.ErrInvalidTransition):
		return http.StatusConflict, "error.invalid_transition"
	case errors.Is(err, domain.ErrApprovalRecorded):
		return http.StatusConflict, "error.approval_recorded"
	case errors.Is(err, domain.ErrNoApprover):
		return http.StatusConflict, "error.no_approver"
	case errors.Is(err, domain.ErrNoLineItems):
		return http.StatusUnprocessableEntity, "error.no_lines"
	case errors.Is(err, domain.ErrReasonRequired):
		return http.StatusUnprocessableEntity, "error.reason_required"
	case errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusUnprocessableEntity, "error.invalid_amount"
	case errors.Is(err, domain.ErrSelfManager):
		return http.StatusUnprocessableEntity, "error.self_manager"
	case errors.Is(err, domain.ErrManagerCycle):
		return http.StatusUnprocessableEntity, "error.manager_cycle"
	case errors.Is(err, domain.ErrIneligibleApprover):
		return http.StatusUnprocessableEntity, "error.ineligible_approver"
	case errors.Is(err, domain.ErrUsernameTaken):
		return http.StatusUnprocessableEntity, "error.username_taken"
	case errors.Is(err, domain.ErrInvalidRole):
		return http.StatusUnprocessableEntity, "error.invalid_role"
	case errors.Is(err, domain.ErrThresholdInvalid):
		return http.StatusUnprocessableEntity, "error.threshold_invalid"
	default:
		return http.StatusInternalServerError, "error.internal"
	}
}

// renderActionError writes an inline alert partial with the mapped status code.
// Used by the lifecycle POST handlers (submit/withdraw/approve/reject/lines).
func (s *Server) renderActionError(w http.ResponseWriter, r *http.Request, err error) {
	status, msgID := errorInfo(err)
	s.renderAlert(w, r, status, msgID)
}

// renderAlert writes a localized inline alert partial with an explicit status.
func (s *Server) renderAlert(w http.ResponseWriter, r *http.Request, status int, msgID string) {
	loc := s.currentLocale(r)
	s.renderer.Fragment(w, status, "partials/alert", "alert", s.bundle.T(loc, msgID, nil))
}

// errorPage carries the localized message rendered by the shared error page.
type errorPage struct {
	shellData
	Message string
}

// renderPageError renders the full-layout error page with an explicit status and
// a localized message. Used for navigation failures (403/404/409/500) on GET
// page handlers so the user sees a styled, bilingual page instead of bare text.
func (s *Server) renderPageError(w http.ResponseWriter, r *http.Request, status int, msgID string) {
	loc := s.currentLocale(r)
	page := errorPage{
		shellData: s.shell(r, "error.page_title"),
		Message:   s.bundle.T(loc, msgID, nil),
	}
	s.renderer.Page(w, status, "error", page)
}
