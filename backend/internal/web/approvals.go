package web

import (
	"net/http"
	"strings"

	"disbursement/internal/domain"
)

// approvalsPage is the current user's pending-approval queue (FR-015).
type approvalsPage struct {
	shellData
	Requests []domain.Request
}

// getApprovals renders the pending-approval queue for the current approver.
func (s *Server) getApprovals(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	requests, err := s.store.ListApprovalsFor(r.Context(), u.ID)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	page := approvalsPage{
		shellData: s.shell(r, "approvals.title"),
		Requests:  requests,
	}
	s.renderer.Page(w, http.StatusOK, "approvals", page)
}

// postApprove records the current approver's approval, routing to finance when
// the total exceeds the captured threshold (US2 T020).
func (s *Server) postApprove(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	newStatus, err := s.store.ApproveRequest(r.Context(), id, u.ID)
	if err != nil {
		s.renderActionError(w, r, err)
		return
	}
	if newStatus == domain.StatusAwaitingFinance {
		s.notifier.Notify(r.Context(), NotifyEvent{Kind: NotifyNeedsApproval, RequestID: id})
	} else {
		s.notifier.Notify(r.Context(), NotifyEvent{Kind: NotifyApproved, RequestID: id})
	}
	s.redirectAfterDecision(w, r, "flash.approved")
}

// postReject rejects the request with a mandatory reason (US2 T021, FR-008/010).
func (s *Server) postReject(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	reason := strings.TrimSpace(r.PostFormValue("reason"))
	if reason == "" {
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.reason_required")
		return
	}
	if err := s.store.RejectRequest(r.Context(), id, u.ID, reason); err != nil {
		s.renderActionError(w, r, err)
		return
	}
	s.notifier.Notify(r.Context(), NotifyEvent{Kind: NotifyRejected, RequestID: id, Reason: reason})
	s.redirectAfterDecision(w, r, "flash.rejected")
}

// redirectAfterDecision flashes an outcome and returns the approver to their queue.
func (s *Server) redirectAfterDecision(w http.ResponseWriter, r *http.Request, msgID string) {
	s.setFlash(r.Context(), s.currentLocale(r), "success", msgID)
	http.Redirect(w, r, "/approvals", http.StatusSeeOther)
}
