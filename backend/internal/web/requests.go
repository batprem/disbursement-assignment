package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"disbursement/internal/domain"
	"disbursement/internal/store"
)

// parseID reads a positive int64 {id}-style path parameter.
func parseID(r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, key), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// canView reports whether u may view request req. Drafts are visible only to
// their owner (and admin) so they stay invisible to approvers (FR-004).
func canView(u *domain.User, req domain.Request) bool {
	if u.ID == req.RequesterID {
		return true
	}
	if req.Status == domain.StatusDraft {
		return u.Role == domain.RoleAdmin
	}
	switch u.Role {
	case domain.RoleAdmin, domain.RoleFinance:
		return true
	case domain.RoleManager:
		if req.CurrentApproverID != nil && *req.CurrentApproverID == u.ID {
			return true
		}
		if req.ManagerID != nil && *req.ManagerID == u.ID {
			return true
		}
	}
	return false
}

// newRequestPage is the blank/invalid new-draft form.
type newRequestPage struct {
	shellData
	Title string
	Note  string
	Error bool
}

// getNewRequest renders the new-draft form.
func (s *Server) getNewRequest(w http.ResponseWriter, r *http.Request) {
	s.renderer.Page(w, http.StatusOK, "request_new", newRequestPage{shellData: s.shell(r, "request.new_title")})
}

// postCreateRequest creates a draft and redirects to its edit page. A blank
// title re-renders the form with 422 (FR-001).
func (s *Server) postCreateRequest(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	title := strings.TrimSpace(r.PostFormValue("title"))
	note := strings.TrimSpace(r.PostFormValue("note"))
	if title == "" {
		page := newRequestPage{shellData: s.shell(r, "request.new_title"), Note: note, Error: true}
		s.renderer.Page(w, http.StatusUnprocessableEntity, "request_new", page)
		return
	}
	id, err := s.store.CreateDraft(r.Context(), u.ID, title, note)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	http.Redirect(w, r, "/requests/"+strconv.FormatInt(id, 10)+"/edit", http.StatusSeeOther)
}

// requestDetailPage is the read view of a request.
type requestDetailPage struct {
	shellData
	Request       domain.Request
	Lines         []domain.LineItem
	Audit         []domain.AuditRecord
	IsOwner       bool
	CanEdit       bool
	CanSubmit     bool
	CanWithdraw   bool
	CanCancel     bool // owner may cancel (draft/submitted, no approval yet)
	CanPay        bool // finance may mark an approved request paid
	CanAct        bool // current user is the current approver
	IsAdmin       bool // admin sees override controls (reassign / force-status)
	Approvers     []domain.User
	ForceStatuses []domain.Status
}

// getRequest renders a request's detail page with its lines, total, status, and
// audit trail (US6 T024).
func (s *Server) getRequest(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderPageError(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	req, err := s.store.GetRequest(r.Context(), id)
	if err != nil {
		s.renderNotFoundOrError(w, r, err)
		return
	}
	if !canView(u, req) {
		s.renderPageError(w, r, http.StatusForbidden, "error.forbidden")
		return
	}
	lines, err := s.store.ListLineItems(r.Context(), id)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	audit, err := s.store.ListAuditTrail(r.Context(), id)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}

	owner := u.ID == req.RequesterID
	editable := owner && (req.Status == domain.StatusDraft || req.Status == domain.StatusRejected)
	page := requestDetailPage{
		shellData:   s.shell(r, "request.detail_title"),
		Request:     req,
		Lines:       lines,
		Audit:       audit,
		IsOwner:     owner,
		CanEdit:     editable,
		CanSubmit:   editable && len(lines) > 0,
		CanWithdraw: owner && req.Status == domain.StatusSubmitted,
		CanCancel:   owner && (req.Status == domain.StatusDraft || req.Status == domain.StatusSubmitted),
		CanPay:      u.Role == domain.RoleFinance && req.Status == domain.StatusApproved,
		CanAct:      req.CurrentApproverID != nil && *req.CurrentApproverID == u.ID,
		IsAdmin:     u.Role == domain.RoleAdmin,
	}
	// Admins get the override controls; load the approver candidates for the
	// reassign picker and the forceable status set.
	if page.IsAdmin {
		if users, err := s.store.ListUsers(r.Context()); err == nil {
			eligible := make([]domain.User, 0, len(users))
			for _, cand := range users {
				if cand.Active && cand.ID != req.RequesterID &&
					(cand.Role == domain.RoleManager || cand.Role == domain.RoleFinance || cand.Role == domain.RoleAdmin) {
					eligible = append(eligible, cand)
				}
			}
			page.Approvers = eligible
		}
		page.ForceStatuses = domain.ForceableStatuses()
	}
	s.renderer.Page(w, http.StatusOK, "request_detail", page)
}

// requestEditPage is the draft edit form (title/note + line management).
type requestEditPage struct {
	shellData
	Request    domain.Request
	Lines      []domain.LineItem
	Categories []domain.Category
}

// getEditRequest renders the edit form for a draft/rejected request owned by the
// user.
func (s *Server) getEditRequest(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderPageError(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	req, err := s.store.GetRequest(r.Context(), id)
	if err != nil {
		s.renderNotFoundOrError(w, r, err)
		return
	}
	if req.RequesterID != u.ID {
		s.renderPageError(w, r, http.StatusForbidden, "error.forbidden")
		return
	}
	if req.Status != domain.StatusDraft && req.Status != domain.StatusRejected {
		s.renderPageError(w, r, http.StatusConflict, "error.invalid_transition")
		return
	}
	lines, err := s.store.ListLineItems(r.Context(), id)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	page := requestEditPage{
		shellData:  s.shell(r, "request.edit_title"),
		Request:    req,
		Lines:      lines,
		Categories: domain.Categories(),
	}
	s.renderer.Page(w, http.StatusOK, "request_edit", page)
}

// postUpdateRequest saves title/note edits to a draft/rejected request.
func (s *Server) postUpdateRequest(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	title := strings.TrimSpace(r.PostFormValue("title"))
	note := strings.TrimSpace(r.PostFormValue("note"))
	if title == "" {
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.title_required")
		return
	}
	if err := s.store.UpdateDraftMeta(r.Context(), id, u.ID, title, note); err != nil {
		s.renderActionErrorOrRedirect(w, r, err, id)
		return
	}
	s.redirectToRequest(w, r, id, "success", "flash.saved")
}

// postSubmitRequest submits a draft/rejected request (US1 T015).
func (s *Server) postSubmitRequest(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	if err := s.store.SubmitRequest(r.Context(), id, u.ID); err != nil {
		s.renderActionErrorOrRedirect(w, r, err, id)
		return
	}
	s.notifier.Notify(r.Context(), NotifyEvent{Kind: NotifyNeedsApproval, RequestID: id})
	s.redirectToRequest(w, r, id, "success", "flash.submitted")
}

// postWithdrawRequest returns a submitted request to draft (US1 T016).
func (s *Server) postWithdrawRequest(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	if err := s.store.WithdrawRequest(r.Context(), id, u.ID); err != nil {
		s.renderActionErrorOrRedirect(w, r, err, id)
		return
	}
	s.redirectToRequest(w, r, id, "success", "flash.withdrawn")
}

// postCancel cancels an owner's draft/submitted request (US5 T033). The store's
// status guard returns 409 once a manager approval has been recorded.
func (s *Server) postCancel(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	if err := s.store.CancelRequest(r.Context(), id, u.ID); err != nil {
		s.renderActionErrorOrRedirect(w, r, err, id)
		return
	}
	s.redirectToRequest(w, r, id, "success", "flash.cancelled")
}

// redirectToRequest flashes a message and redirects to a request's detail page.
func (s *Server) redirectToRequest(w http.ResponseWriter, r *http.Request, id int64, kind, msgID string) {
	s.setFlash(r.Context(), s.currentLocale(r), kind, msgID)
	http.Redirect(w, r, "/requests/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// renderActionErrorOrRedirect writes an inline alert for HTMX requests, else a
// plain-status response, for a failed lifecycle action.
func (s *Server) renderActionErrorOrRedirect(w http.ResponseWriter, r *http.Request, err error, _ int64) {
	s.renderActionError(w, r, err)
}

// renderNotFoundOrError maps a store read error to a localized 404 or 500 page.
func (s *Server) renderNotFoundOrError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		s.renderPageError(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
}
