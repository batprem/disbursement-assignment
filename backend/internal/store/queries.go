package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"disbursement/internal/domain"
)

// ErrNotFound is returned when a lookup matches no row.
var ErrNotFound = errors.New("store: not found")

const userColumns = `id, username, password_hash, display_name, email, role, manager_id, locale, active, created_at`

func scanUser(row pgx.Row) (domain.User, error) {
	var u domain.User
	err := row.Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.Email,
		&u.Role, &u.ManagerID, &u.Locale, &u.Active, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("store: scan user: %w", err)
	}
	return u, nil
}

// GetUserByUsername looks up an active user by login name.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (domain.User, error) {
	const q = `SELECT ` + userColumns + ` FROM users WHERE username = $1 AND active = true`
	return scanUser(s.pool.QueryRow(ctx, q, username))
}

// GetUserByID looks up a user by primary key.
func (s *Store) GetUserByID(ctx context.Context, id int64) (domain.User, error) {
	const q = `SELECT ` + userColumns + ` FROM users WHERE id = $1`
	return scanUser(s.pool.QueryRow(ctx, q, id))
}

// SetUserLocale persists a user's preferred UI locale (FR-022).
func (s *Store) SetUserLocale(ctx context.Context, id int64, locale string) error {
	const q = `UPDATE users SET locale = $2 WHERE id = $1`
	if _, err := s.pool.Exec(ctx, q, id, locale); err != nil {
		return fmt.Errorf("store: set locale: %w", err)
	}
	return nil
}

const requestColumns = `id, requester_id, title, note, status, total_satang, threshold_satang,
	current_approver_id, manager_id, submitted_at, approved_at, paid_at, created_at, updated_at`

func scanRequest(row pgx.Row) (domain.Request, error) {
	var r domain.Request
	var note *string
	err := row.Scan(
		&r.ID, &r.RequesterID, &r.Title, &note, &r.Status, &r.TotalSatang, &r.ThresholdSatang,
		&r.CurrentApproverID, &r.ManagerID, &r.SubmittedAt, &r.ApprovedAt, &r.PaidAt,
		&r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Request{}, ErrNotFound
	}
	if err != nil {
		return domain.Request{}, fmt.Errorf("store: scan request: %w", err)
	}
	if note != nil {
		r.Note = *note
	}
	return r, nil
}

// ListRequestsByRequester returns a requester's own requests, newest first.
func (s *Store) ListRequestsByRequester(ctx context.Context, requesterID int64) ([]domain.Request, error) {
	const q = `SELECT ` + requestColumns + ` FROM requests WHERE requester_id = $1 ORDER BY created_at DESC`
	rows, err := s.pool.Query(ctx, q, requesterID)
	if err != nil {
		return nil, fmt.Errorf("store: list requests: %w", err)
	}
	defer rows.Close()

	var out []domain.Request
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list requests rows: %w", err)
	}
	return out, nil
}
