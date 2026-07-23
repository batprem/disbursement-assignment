package web

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"time"

	"disbursement/internal/domain"
	"disbursement/internal/export"
)

// reportFilters echoes the raw filter form values so the report page can keep
// its inputs sticky between submissions.
type reportFilters struct {
	Status    string
	Category  string
	From      string
	To        string
	Requester string
}

// reportsPage is the filterable request report (US8, FR-24).
type reportsPage struct {
	shellData
	Rows        []domain.ReportRow // already visibility-filtered
	Filters     reportFilters      // current filter values (sticky form)
	Statuses    []domain.Status    // options for the status dropdown
	Categories  []domain.Category  // options for the category dropdown
	Requesters  []domain.User      // options for the requester dropdown
	TotalSatang int64              // sum of TotalSatang across Rows
}

// reportFilterFromQuery parses the shared report query parameters into a store
// filter plus the raw echo values for the form. Invalid or unparseable values
// are ignored (treated as "no filter") so a malformed link still renders.
func reportFilterFromQuery(q url.Values) (domain.RequestFilter, reportFilters) {
	echo := reportFilters{
		Status:    q.Get("status"),
		Category:  q.Get("category"),
		From:      q.Get("from"),
		To:        q.Get("to"),
		Requester: strings.TrimSpace(q.Get("requester")),
	}
	var f domain.RequestFilter
	if status := domain.Status(echo.Status); status.Valid() {
		f.Status = status
	}
	if category := domain.Category(echo.Category); category.Valid() {
		f.Category = category
	}
	// from bounds the start of its day; to bounds the end of its day so the
	// range is inclusive on both ends (parseDateParam is shared with the
	// payment-run export).
	f.From = parseDateParam(echo.From, false)
	f.To = parseDateParam(echo.To, true)
	f.Requester = echo.Requester
	return f, echo
}

// visibleReportRows runs the report search and keeps only the rows the viewer
// may see (canView), summing their totals. Shared by the HTML page and the CSV
// export so both apply identical scoping.
func (s *Server) visibleReportRows(r *http.Request, f domain.RequestFilter) ([]domain.ReportRow, int64, error) {
	rows, err := s.store.SearchRequests(r.Context(), f)
	if err != nil {
		return nil, 0, err
	}
	u := userFromCtx(r.Context())
	kept := make([]domain.ReportRow, 0, len(rows))
	var total int64
	for _, row := range rows {
		if !canView(u, row.Request) {
			continue
		}
		kept = append(kept, row)
		total += row.TotalSatang
	}
	return kept, total, nil
}

// getReports renders the filterable request report page (US8, FR-24). Results
// are scoped to what the viewer may see; drafts stay private to their owner.
func (s *Server) getReports(w http.ResponseWriter, r *http.Request) {
	filter, echo := reportFilterFromQuery(r.URL.Query())
	rows, total, err := s.visibleReportRows(r, filter)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	u := userFromCtx(r.Context())
	page := reportsPage{
		shellData:   s.shell(r, "reports.title"),
		Rows:        rows,
		Filters:     echo,
		Statuses:    domain.Statuses(),
		Categories:  domain.Categories(),
		TotalSatang: total,
	}
	// The requester dropdown only matters for viewers who can see others'
	// requests (admin, finance, manager); a plain requester's list is already
	// scoped to themselves.
	if u.IsAdmin() || u.IsApprover() {
		if users, err := s.store.ListUsers(r.Context()); err == nil {
			page.Requesters = users
		}
	}
	s.renderer.Page(w, http.StatusOK, "reports", page)
}

// getReportsCSV streams the same visibility-scoped report as a CSV download
// (US8, FR-29). It is side-effect free: no state change, no audit entry, no
// flash message.
func (s *Server) getReportsCSV(w http.ResponseWriter, r *http.Request) {
	filter, _ := reportFilterFromQuery(r.URL.Query())
	rows, _, err := s.visibleReportRows(r, filter)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Render into a buffer so a mid-write failure doesn't emit a partial
	// download (same mechanic as the payment-run export).
	var buf bytes.Buffer
	if err := export.WriteReport(&buf, rows); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+export.ReportFilename(time.Now())+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}
