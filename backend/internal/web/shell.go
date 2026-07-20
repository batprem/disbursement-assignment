package web

import (
	"context"
	"html/template"
	"net/http"

	"disbursement/internal/domain"
	"disbursement/internal/i18n"
)

// flashData is a one-shot banner message rendered by the layout.
type flashData struct {
	Kind    string // "success" | "error"
	Message string
}

// shellData holds the fields every page's layout expects.
type shellData struct {
	Locale       string
	Title        string
	User         *domain.User
	PendingCount int
	Flash        *flashData
	CSRFField    template.HTML
}

const (
	sessionLocale    = "locale"
	sessionFlashKind = "flash_kind"
	sessionFlashMsg  = "flash_msg"
)

// currentLocale resolves the active UI locale: the logged-in user's preference,
// else a session override, else the Thai default (FR-022).
func (s *Server) currentLocale(r *http.Request) string {
	if u := userFromCtx(r.Context()); u != nil {
		return i18n.Normalize(u.Locale)
	}
	if loc := s.sessions.GetString(r.Context(), sessionLocale); loc != "" {
		return i18n.Normalize(loc)
	}
	return domain.LocaleTH
}

// setFlash stores a one-shot localized banner for the next rendered page.
func (s *Server) setFlash(ctx context.Context, locale, kind, msgID string) {
	s.sessions.Put(ctx, sessionFlashKind, kind)
	s.sessions.Put(ctx, sessionFlashMsg, s.bundle.T(locale, msgID, nil))
}

// shell builds the common page data, popping any pending flash message.
func (s *Server) shell(r *http.Request, titleID string) shellData {
	loc := s.currentLocale(r)
	var flash *flashData
	if kind := s.sessions.PopString(r.Context(), sessionFlashKind); kind != "" {
		flash = &flashData{Kind: kind, Message: s.sessions.PopString(r.Context(), sessionFlashMsg)}
	}
	data := shellData{
		Locale:    loc,
		Title:     s.bundle.T(loc, titleID, nil),
		User:      userFromCtx(r.Context()),
		Flash:     flash,
		CSRFField: s.csrfField(r.Context()),
	}
	// Badge count for approvers; a read error just leaves it at zero.
	if u := data.User; u != nil && (u.IsApprover() || u.IsAdmin()) {
		if n, err := s.store.CountApprovalsFor(r.Context(), u.ID); err == nil {
			data.PendingCount = n
		}
	}
	return data
}

// redirectBack sends the user to the Referer, falling back to a default path.
func redirectBack(w http.ResponseWriter, r *http.Request, fallback string) {
	dest := r.Referer()
	if dest == "" {
		dest = fallback
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}
