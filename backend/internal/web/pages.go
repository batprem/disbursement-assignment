package web

import (
	"net/http"

	"disbursement/internal/domain"
)

// dashboardPage lists the current user's own requests.
type dashboardPage struct {
	shellData
	Requests []domain.Request
}

// getDashboard renders the requester's own requests (empty state is fine).
func (s *Server) getDashboard(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	requests, err := s.store.ListRequestsByRequester(r.Context(), u.ID)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	page := dashboardPage{
		shellData: s.shell(r, "dashboard.title"),
		Requests:  requests,
	}
	s.renderer.Page(w, http.StatusOK, "dashboard", page)
}
