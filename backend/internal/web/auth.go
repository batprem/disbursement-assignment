package web

import (
	"errors"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"disbursement/internal/i18n"
	"disbursement/internal/store"
)

// loginPage is the data for the login template.
type loginPage struct {
	shellData
	Username string
	Error    bool
}

// getLogin renders the login form. An already-authenticated user goes home.
func (s *Server) getLogin(w http.ResponseWriter, r *http.Request) {
	if userFromCtx(r.Context()) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderer.Page(w, http.StatusOK, "login", loginPage{shellData: s.shell(r, "login.title")})
}

// postLogin authenticates the user with bcrypt and starts a session. Bad
// credentials re-render the form with 422 (contract) and a generic error, so we
// never reveal whether the username exists.
func (s *Server) postLogin(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")

	user, err := s.store.GetUserByUsername(r.Context(), username)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		// Compare against a dummy hash to keep timing roughly constant.
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$invalidinvalidinvalidinvalidinvalidinvalidinvalidinv"), []byte(password))
		s.renderLoginError(w, r, username)
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		s.renderLoginError(w, r, username)
		return
	}

	// Prevent session fixation: new token on privilege change.
	if err := s.sessions.RenewToken(r.Context()); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.sessions.Put(r.Context(), sessionUserID, user.ID)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) renderLoginError(w http.ResponseWriter, r *http.Request, username string) {
	page := loginPage{
		shellData: s.shell(r, "login.title"),
		Username:  username,
		Error:     true,
	}
	s.renderer.Page(w, http.StatusUnprocessableEntity, "login", page)
}

// postLogout destroys the session and returns to the login page.
func (s *Server) postLogout(w http.ResponseWriter, r *http.Request) {
	loc := s.currentLocale(r)
	if err := s.sessions.Destroy(r.Context()); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	// Flash lives in the fresh session created after Destroy.
	s.setFlash(r.Context(), loc, "success", "flash.logged_out")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// postLocale switches the UI language (FR-022). For a logged-in user it persists
// on their row; for anonymous visitors it lives in the session.
func (s *Server) postLocale(w http.ResponseWriter, r *http.Request) {
	loc := i18n.Normalize(r.PostFormValue("locale"))
	if u := userFromCtx(r.Context()); u != nil {
		if err := s.store.SetUserLocale(r.Context(), u.ID, loc); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}
	s.sessions.Put(r.Context(), sessionLocale, loc)
	s.setFlash(r.Context(), loc, "success", "flash.locale_changed")
	redirectBack(w, r, "/")
}
