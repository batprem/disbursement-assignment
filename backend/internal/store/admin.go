package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"disbursement/internal/domain"
)

// ListUsers returns every user (active and inactive) ordered by id, for the
// admin user-management screen (FR-019).
func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	const q = `SELECT ` + userColumns + ` FROM users ORDER BY id ASC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: list users: %w", err)
	}
	defer rows.Close()

	var out []domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list users rows: %w", err)
	}
	return out, nil
}

// managerOf reads a user's manager_id inside a transaction. The second return is
// false when the user does not exist, so ValidateManagerChain can stop walking.
func managerOf(ctx context.Context, q querier, id int64) (*int64, bool) {
	var mid *int64
	err := q.QueryRow(ctx, `SELECT manager_id FROM users WHERE id = $1`, id).Scan(&mid)
	if err != nil {
		return nil, false
	}
	return mid, true
}

// isUniqueViolation reports whether err is a Postgres unique-constraint failure.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// CreateUser inserts a new account (FR-019). u must carry a bcrypt PasswordHash,
// a valid role, and a validated locale; managerID (when set) is cycle-checked
// against the existing chain in the same transaction. Returns the new id.
func (s *Store) CreateUser(ctx context.Context, u domain.User) (int64, error) {
	if !u.Role.Valid() {
		return 0, domain.ErrInvalidRole
	}
	var id int64
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		// A brand-new user has no id yet, so a self-cycle is impossible; still
		// validate the proposed manager's chain does not already loop.
		if u.ManagerID != nil {
			if err := domain.ValidateManagerChain(0, u.ManagerID, func(cid int64) (*int64, bool) {
				return managerOf(ctx, tx, cid)
			}); err != nil {
				return err
			}
		}
		const ins = `INSERT INTO users (username, password_hash, display_name, email, role, manager_id, locale, active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`
		err := tx.QueryRow(ctx, ins,
			u.Username, u.PasswordHash, u.DisplayName, u.Email, u.Role, u.ManagerID, u.Locale, u.Active,
		).Scan(&id)
		if isUniqueViolation(err) {
			return domain.ErrUsernameTaken
		}
		if err != nil {
			return fmt.Errorf("store: create user: %w", err)
		}
		return nil
	})
	return id, err
}

// UpdateUser edits a user's role, manager, email, and active flag, and — when
// newPasswordHash is non-empty — resets the password (FR-019). The manager
// assignment is validated against the live chain for self-management and cycles.
func (s *Store) UpdateUser(ctx context.Context, id int64, role domain.Role, managerID *int64, email string, active bool, newPasswordHash string) error {
	if !role.Valid() {
		return domain.ErrInvalidRole
	}
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1 FOR UPDATE`, id)); err != nil {
			return err
		}
		if err := domain.ValidateManagerChain(id, managerID, func(cid int64) (*int64, bool) {
			return managerOf(ctx, tx, cid)
		}); err != nil {
			return err
		}
		const upd = `UPDATE users SET role = $2, manager_id = $3, email = $4, active = $5 WHERE id = $1`
		if _, err := tx.Exec(ctx, upd, id, role, managerID, email, active); err != nil {
			return fmt.Errorf("store: update user: %w", err)
		}
		if newPasswordHash != "" {
			if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, id, newPasswordHash); err != nil {
				return fmt.Errorf("store: reset password: %w", err)
			}
		}
		return nil
	})
}

// GetThreshold reads the current Finance Threshold in satang (FR-014).
func (s *Store) GetThreshold(ctx context.Context) (int64, error) {
	return financeThreshold(ctx, s.pool)
}

// ListSettingsHistory returns Finance Threshold changes newest first, joined to
// the admin who made each change (FR-014).
func (s *Store) ListSettingsHistory(ctx context.Context) ([]domain.SettingsHistory, error) {
	const q = `SELECT h.id, h.finance_threshold_satang, h.changed_by, COALESCE(u.display_name, ''), h.changed_at
		FROM settings_history h
		LEFT JOIN users u ON u.id = h.changed_by
		ORDER BY h.changed_at DESC, h.id DESC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: settings history: %w", err)
	}
	defer rows.Close()

	var out []domain.SettingsHistory
	for rows.Next() {
		var h domain.SettingsHistory
		if err := rows.Scan(&h.ID, &h.ThresholdSatang, &h.ChangedBy, &h.ChangedByName, &h.ChangedAt); err != nil {
			return nil, fmt.Errorf("store: scan settings history: %w", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: settings history rows: %w", err)
	}
	return out, nil
}

// UpdateThreshold sets a new Finance Threshold and appends a settings_history row
// in the same transaction (FR-014). The change applies only to requests
// submitted afterwards — existing requests keep the threshold captured at their
// submission, so no in-flight request is touched here.
func (s *Store) UpdateThreshold(ctx context.Context, satang, adminID int64) error {
	if satang <= 0 {
		return domain.ErrThresholdInvalid
	}
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE settings SET finance_threshold_satang = $1, updated_by = $2 WHERE id = true`, satang, adminID); err != nil {
			return fmt.Errorf("store: update threshold: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO settings_history (finance_threshold_satang, changed_by) VALUES ($1, $2)`, satang, adminID); err != nil {
			return fmt.Errorf("store: append settings history: %w", err)
		}
		return nil
	})
}

// ReassignApprover moves a stuck request's pending approval to newApproverID with
// a mandatory reason, audited as admin_reassign (FR-020). The target must be an
// active manager/finance/admin who is not the requester (FR-013). Only requests
// awaiting an approval decision can be reassigned. Line items and amounts are
// never touched.
func (s *Store) ReassignApprover(ctx context.Context, requestID, newApproverID, adminID int64, reason string) error {
	if reason == "" {
		return domain.ErrReasonRequired
	}
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		r, err := loadRequest(ctx, tx, requestID, true)
		if err != nil {
			return err
		}
		if r.Status != domain.StatusSubmitted && r.Status != domain.StatusAwaitingFinance {
			return domain.ErrInvalidTransition
		}
		target, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, newApproverID))
		if err != nil {
			return err
		}
		if err := domain.EnsureEligibleApprover(target, r.RequesterID); err != nil {
			return err
		}
		const upd = `UPDATE requests SET current_approver_id = $2
			WHERE id = $1 AND status IN ('submitted', 'awaiting_finance')`
		tag, err := tx.Exec(ctx, upd, requestID, newApproverID)
		if err != nil {
			return fmt.Errorf("store: reassign: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrInvalidTransition
		}
		return appendAudit(ctx, tx, requestID, adminID, domain.ActionAdminReassign, reason)
	})
}

// ForceStatus forces a stuck request into target with a mandatory reason, audited
// as admin_override (FR-020). The update sets only the status column (and the
// derived approver / timestamp bookkeeping) — it never reads or writes line
// items or amounts, so an admin has no path to alter what is being claimed. A
// no-op force (target equals the current status) is refused as an invalid
// transition.
func (s *Store) ForceStatus(ctx context.Context, requestID int64, target domain.Status, adminID int64, reason string) error {
	if reason == "" {
		return domain.ErrReasonRequired
	}
	if !domain.IsForceable(target) {
		return domain.ErrInvalidTransition
	}
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := loadRequest(ctx, tx, requestID, true); err != nil {
			return err
		}
		// Clear the pending approver for statuses where nobody is expected to act;
		// stamp approved_at / paid_at so downstream reporting stays consistent.
		const upd = `UPDATE requests SET
				status = $2::request_status,
				current_approver_id = CASE WHEN $2::request_status IN ('submitted', 'awaiting_finance') THEN current_approver_id ELSE NULL END,
				approved_at = CASE WHEN $2::request_status = 'approved'::request_status AND approved_at IS NULL THEN now() ELSE approved_at END,
				paid_at = CASE WHEN $2::request_status = 'paid'::request_status AND paid_at IS NULL THEN now() ELSE paid_at END
			WHERE id = $1 AND status <> $2::request_status`
		tag, err := tx.Exec(ctx, upd, requestID, target)
		if err != nil {
			return fmt.Errorf("store: force status: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrInvalidTransition
		}
		return appendAudit(ctx, tx, requestID, adminID, domain.ActionAdminOverride, reason)
	})
}
