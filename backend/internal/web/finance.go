package web

import (
	"bytes"
	"net/http"
	"time"

	"disbursement/internal/export"
)

// postPay marks an approved request paid (US3 T026, finance only). The status
// guard in the store yields 409 for a non-approved request; the route guard
// yields 403 for non-finance. On success it emits a paid notification.
func (s *Server) postPay(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	if err := s.store.MarkPaid(r.Context(), id, u.ID); err != nil {
		s.renderActionError(w, r, err)
		return
	}
	s.notifier.Notify(r.Context(), NotifyEvent{Kind: NotifyPaid, RequestID: id})
	s.redirectToRequest(w, r, id, "success", "flash.paid")
}

// parseDateParam parses a YYYY-MM-DD query value. endOfDay pushes the time to the
// last instant of that day so a `to` bound includes the whole day inclusively.
func parseDateParam(v string, endOfDay bool) *time.Time {
	if v == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return nil
	}
	if endOfDay {
		t = t.Add(24*time.Hour - time.Nanosecond)
	}
	return &t
}

// getPaymentRun streams the payment-run CSV of approved not-yet-paid requests,
// optionally bounded by an approved_at date range (US3 T027, FR-021).
func (s *Server) getPaymentRun(w http.ResponseWriter, r *http.Request) {
	from := parseDateParam(r.URL.Query().Get("from"), false)
	to := parseDateParam(r.URL.Query().Get("to"), true)

	rows, err := s.store.ListPaymentRun(r.Context(), from, to)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Render into a buffer so a mid-write failure doesn't emit a partial download.
	var buf bytes.Buffer
	if err := export.WritePaymentRun(&buf, rows); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+export.Filename(time.Now())+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}
