package web

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"disbursement/internal/domain"
)

// linesFragment is the data for partials/lines.html (the line table + total).
type linesFragment struct {
	Locale    string
	CSRFField template.HTML
	Request   domain.Request
	Lines     []domain.LineItem
}

// renderLines re-reads a request and its lines and writes the lines fragment.
func (s *Server) renderLines(w http.ResponseWriter, r *http.Request, id int64, status int) {
	req, err := s.store.GetRequest(r.Context(), id)
	if err != nil {
		s.renderActionError(w, r, err)
		return
	}
	lines, err := s.store.ListLineItems(r.Context(), id)
	if err != nil {
		s.renderActionError(w, r, err)
		return
	}
	data := linesFragment{
		Locale:    s.currentLocale(r),
		CSRFField: s.csrfField(r.Context()),
		Request:   req,
		Lines:     lines,
	}
	s.renderer.Fragment(w, status, "partials/lines", "lines", data)
}

// postAddLine validates and appends a line item, returning the updated lines
// fragment with the recomputed total (US1 T014). Invalid input returns 422.
func (s *Server) postAddLine(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}

	desc := strings.TrimSpace(r.PostFormValue("description"))
	category := domain.Category(strings.TrimSpace(r.PostFormValue("category")))
	qty, qErr := strconv.Atoi(strings.TrimSpace(r.PostFormValue("quantity")))
	price, pErr := domain.ParseTHBToSatang(r.PostFormValue("unit_price"))

	switch {
	case desc == "":
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.description_required")
		return
	case !category.Valid():
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.category_invalid")
		return
	case qErr != nil || qty < 1:
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.quantity_invalid")
		return
	case pErr != nil || price <= 0:
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.invalid_amount")
		return
	}

	li := domain.LineItem{
		Description:     desc,
		Category:        category,
		Quantity:        qty,
		UnitPriceSatang: price,
	}
	if err := s.store.AddLineItem(r.Context(), id, u.ID, li); err != nil {
		s.renderActionError(w, r, err)
		return
	}
	s.renderLines(w, r, id, http.StatusOK)
}

// postDeleteLine removes a line item and returns the updated lines fragment.
func (s *Server) postDeleteLine(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	lineID, ok := parseID(r, "lineId")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	if err := s.store.DeleteLineItem(r.Context(), id, lineID, u.ID); err != nil {
		s.renderActionError(w, r, err)
		return
	}
	s.renderLines(w, r, id, http.StatusOK)
}
