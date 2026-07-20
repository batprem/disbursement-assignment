package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	"disbursement/internal/domain"
	"disbursement/internal/i18n"
)

// errMsg localizes the message id an error maps to, for inline form errors.
func (s *Server) errMsg(r *http.Request, err error) string {
	_, msgID := errorInfo(err)
	return s.bundle.T(s.currentLocale(r), msgID, nil)
}

// parseManagerID reads the optional manager_id form field: blank means no
// manager (top of chain), otherwise a positive user id.
func parseManagerID(r *http.Request) (*int64, bool) {
	v := strings.TrimSpace(r.PostFormValue("manager_id"))
	if v == "" {
		return nil, true
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return nil, false
	}
	return &id, true
}

// --- user management (T034, FR-019) -----------------------------------------

type adminUserRow struct {
	User        domain.User
	ManagerName string
}

type adminUsersPage struct {
	shellData
	Users []adminUserRow
}

// getAdminUsers lists every account with its assigned manager.
func (s *Server) getAdminUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	names := make(map[int64]string, len(users))
	for _, u := range users {
		names[u.ID] = u.DisplayName
	}
	rows := make([]adminUserRow, 0, len(users))
	for _, u := range users {
		row := adminUserRow{User: u}
		if u.ManagerID != nil {
			row.ManagerName = names[*u.ManagerID]
		}
		rows = append(rows, row)
	}
	page := adminUsersPage{shellData: s.shell(r, "admin.users_title"), Users: rows}
	s.renderer.Page(w, http.StatusOK, "admin_users", page)
}

type adminUserFormPage struct {
	shellData
	Editing         bool
	User            domain.User
	SelectedManager int64 // 0 when no manager, for the <select> pre-selection
	Managers        []domain.User
	Roles           []domain.Role
	Locales         []string
	Error           string
}

// managerCandidates returns the active users that may be picked as a manager,
// excluding the user being edited (a self-manager is always rejected).
func (s *Server) managerCandidates(r *http.Request, excludeID int64) ([]domain.User, error) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		return nil, err
	}
	out := make([]domain.User, 0, len(users))
	for _, u := range users {
		if u.Active && u.ID != excludeID {
			out = append(out, u)
		}
	}
	return out, nil
}

// getAdminUserForm renders the create form (id == "new") or an edit form.
func (s *Server) getAdminUserForm(w http.ResponseWriter, r *http.Request) {
	if chi.URLParam(r, "id") == "new" {
		s.renderUserForm(w, r, http.StatusOK, adminUserFormPage{
			shellData: s.shell(r, "admin.user_new_title"),
			User:      domain.User{Locale: domain.LocaleTH, Active: true, Role: domain.RoleRequester},
		})
		return
	}
	id, ok := parseID(r, "id")
	if !ok {
		s.renderPageError(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		s.renderNotFoundOrError(w, r, err)
		return
	}
	s.renderUserForm(w, r, http.StatusOK, adminUserFormPage{
		shellData: s.shell(r, "admin.user_edit_title"),
		Editing:   true,
		User:      u,
	})
}

// renderUserForm fills the shared candidate/role/locale lists and renders.
func (s *Server) renderUserForm(w http.ResponseWriter, r *http.Request, status int, page adminUserFormPage) {
	managers, err := s.managerCandidates(r, page.User.ID)
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	page.Managers = managers
	page.Roles = domain.Roles()
	page.Locales = []string{domain.LocaleTH, domain.LocaleEN}
	if page.User.ManagerID != nil {
		page.SelectedManager = *page.User.ManagerID
	}
	s.renderer.Page(w, status, "admin_user_form", page)
}

// postAdminCreateUser creates a user with a bcrypt-hashed initial password.
func (s *Server) postAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.PostFormValue("username"))
	displayName := strings.TrimSpace(r.PostFormValue("display_name"))
	email := strings.TrimSpace(r.PostFormValue("email"))
	role := domain.Role(strings.TrimSpace(r.PostFormValue("role")))
	locale := i18n.Normalize(r.PostFormValue("locale"))
	password := r.PostFormValue("password")
	managerID, mOK := parseManagerID(r)

	draft := domain.User{
		Username: username, DisplayName: displayName, Email: email,
		Role: role, ManagerID: managerID, Locale: locale, Active: true,
	}
	rerender := func(status int, msg string) {
		s.renderUserForm(w, r, status, adminUserFormPage{
			shellData: s.shell(r, "admin.user_new_title"), User: draft, Error: msg,
		})
	}

	switch {
	case username == "" || displayName == "" || email == "":
		rerender(http.StatusUnprocessableEntity, s.bundle.T(s.currentLocale(r), "admin.error_required_fields", nil))
		return
	case !role.Valid():
		rerender(http.StatusUnprocessableEntity, s.errMsg(r, domain.ErrInvalidRole))
		return
	case !mOK:
		rerender(http.StatusUnprocessableEntity, s.bundle.T(s.currentLocale(r), "admin.error_required_fields", nil))
		return
	case len(password) < 8:
		rerender(http.StatusUnprocessableEntity, s.bundle.T(s.currentLocale(r), "admin.error_password_short", nil))
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	draft.PasswordHash = string(hash)

	if _, err := s.store.CreateUser(r.Context(), draft); err != nil {
		rerender(http.StatusUnprocessableEntity, s.errMsg(r, err))
		return
	}
	s.setFlash(r.Context(), s.currentLocale(r), "success", "admin.flash_user_created")
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

// postAdminUpdateUser edits role/manager/email/active and optionally resets the
// password.
func (s *Server) postAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		s.renderPageError(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	existing, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		s.renderNotFoundOrError(w, r, err)
		return
	}

	role := domain.Role(strings.TrimSpace(r.PostFormValue("role")))
	email := strings.TrimSpace(r.PostFormValue("email"))
	active := r.PostFormValue("active") != ""
	password := r.PostFormValue("password")
	managerID, mOK := parseManagerID(r)

	// Preserve the submitted values for a re-render on error.
	edited := existing
	edited.Role = role
	edited.Email = email
	edited.Active = active
	edited.ManagerID = managerID
	rerender := func(status int, msg string) {
		s.renderUserForm(w, r, status, adminUserFormPage{
			shellData: s.shell(r, "admin.user_edit_title"), Editing: true, User: edited, Error: msg,
		})
	}

	switch {
	case email == "":
		rerender(http.StatusUnprocessableEntity, s.bundle.T(s.currentLocale(r), "admin.error_required_fields", nil))
		return
	case !role.Valid():
		rerender(http.StatusUnprocessableEntity, s.errMsg(r, domain.ErrInvalidRole))
		return
	case !mOK:
		rerender(http.StatusUnprocessableEntity, s.bundle.T(s.currentLocale(r), "admin.error_required_fields", nil))
		return
	case password != "" && len(password) < 8:
		rerender(http.StatusUnprocessableEntity, s.bundle.T(s.currentLocale(r), "admin.error_password_short", nil))
		return
	}

	var newHash string
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		newHash = string(hash)
	}

	if err := s.store.UpdateUser(r.Context(), id, role, managerID, email, active, newHash); err != nil {
		rerender(http.StatusUnprocessableEntity, s.errMsg(r, err))
		return
	}
	s.setFlash(r.Context(), s.currentLocale(r), "success", "admin.flash_user_saved")
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

// --- Finance Threshold (T035, FR-014) ---------------------------------------

type adminSettingsPage struct {
	shellData
	ThresholdSatang int64
	History         []domain.SettingsHistory
}

// getAdminSettings shows the current threshold and its change history.
func (s *Server) getAdminSettings(w http.ResponseWriter, r *http.Request) {
	th, err := s.store.GetThreshold(r.Context())
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	history, err := s.store.ListSettingsHistory(r.Context())
	if err != nil {
		s.renderPageError(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	page := adminSettingsPage{
		shellData:       s.shell(r, "admin.settings_title"),
		ThresholdSatang: th,
		History:         history,
	}
	s.renderer.Page(w, http.StatusOK, "admin_settings", page)
}

// postAdminThreshold parses a THB amount and updates the threshold, appending a
// history row. The change applies only to future submissions (FR-014).
func (s *Server) postAdminThreshold(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	satang, err := domain.ParseTHBToSatang(r.PostFormValue("threshold"))
	if err != nil || satang <= 0 {
		s.setFlash(r.Context(), s.currentLocale(r), "error", "admin.error_threshold")
		http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
		return
	}
	if err := s.store.UpdateThreshold(r.Context(), satang, u.ID); err != nil {
		s.setFlash(r.Context(), s.currentLocale(r), "error", "admin.error_threshold")
		http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
		return
	}
	s.setFlash(r.Context(), s.currentLocale(r), "success", "admin.flash_threshold_saved")
	http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
}

// --- overrides (T036, FR-020) -----------------------------------------------

// postAdminReassign reassigns a stuck request's pending approver, with a
// mandatory reason, then notifies the new approver via the needs-approval event.
func (s *Server) postAdminReassign(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	newApproverID, err := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("approver_id")), 10, 64)
	if err != nil || newApproverID <= 0 {
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.ineligible_approver")
		return
	}
	reason := strings.TrimSpace(r.PostFormValue("reason"))
	if reason == "" {
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.reason_required")
		return
	}
	if err := s.store.ReassignApprover(r.Context(), id, newApproverID, u.ID, reason); err != nil {
		s.renderActionError(w, r, err)
		return
	}
	s.notifier.Notify(r.Context(), NotifyEvent{Kind: NotifyNeedsApproval, RequestID: id})
	s.redirectToRequest(w, r, id, "success", "admin.flash_reassigned")
}

// postAdminForceStatus forces a request into a target status, with a mandatory
// reason. It never touches line items or amounts (FR-020).
func (s *Server) postAdminForceStatus(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, ok := parseID(r, "id")
	if !ok {
		s.renderAlert(w, r, http.StatusNotFound, "error.not_found")
		return
	}
	target := domain.Status(strings.TrimSpace(r.PostFormValue("status")))
	if !domain.IsForceable(target) {
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.invalid_transition")
		return
	}
	reason := strings.TrimSpace(r.PostFormValue("reason"))
	if reason == "" {
		s.renderAlert(w, r, http.StatusUnprocessableEntity, "error.reason_required")
		return
	}
	if err := s.store.ForceStatus(r.Context(), id, target, u.ID, reason); err != nil {
		s.renderActionError(w, r, err)
		return
	}
	s.redirectToRequest(w, r, id, "success", "admin.flash_forced")
}
