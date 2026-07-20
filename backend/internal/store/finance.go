package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"disbursement/internal/domain"
)

// MarkPaid moves an approved request to the terminal paid state. The status-guarded
// UPDATE makes it safe against a concurrent action: if the request is not approved
// (or was already paid), zero rows change and it returns domain.ErrInvalidTransition
// (409). It sets paid_at and appends the mark_paid audit entry in the same
// transaction (US3 T026, FR-021).
func (s *Store) MarkPaid(ctx context.Context, id, financeID int64) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := loadRequest(ctx, tx, id, true); err != nil {
			return err
		}
		const upd = `UPDATE requests
			SET status = 'paid', paid_at = now()
			WHERE id = $1 AND status = 'approved'`
		tag, err := tx.Exec(ctx, upd, id)
		if err != nil {
			return fmt.Errorf("store: mark paid: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrInvalidTransition
		}
		return appendAudit(ctx, tx, id, financeID, domain.ActionMarkPaid, "")
	})
}

// CancelRequest cancels a draft or submitted request owned by ownerID. Once a
// manager approval has been recorded the request has left both draft and
// submitted, so the status-guarded UPDATE changes zero rows and returns
// domain.ErrInvalidTransition (409) — cancellation is no longer available (US5
// T033). Cancelled is terminal.
func (s *Store) CancelRequest(ctx context.Context, id, ownerID int64) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		r, err := loadRequest(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if r.RequesterID != ownerID {
			return domain.ErrForbidden
		}
		const upd = `UPDATE requests
			SET status = 'cancelled', current_approver_id = NULL
			WHERE id = $1 AND status IN ('draft', 'submitted')`
		tag, err := tx.Exec(ctx, upd, id)
		if err != nil {
			return fmt.Errorf("store: cancel update: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrInvalidTransition
		}
		return appendAudit(ctx, tx, id, ownerID, domain.ActionCancel, "")
	})
}

// ListPaymentRun returns every approved, not-yet-paid request as a payment-run
// row, joined to the requester's display name. When from and/or to are non-nil
// they bound approved_at inclusively (US3 T027, FR-021). Rows are ordered by
// approval date then id for a stable export.
func (s *Store) ListPaymentRun(ctx context.Context, from, to *time.Time) ([]domain.PaymentRunRow, error) {
	const q = `SELECT r.id, u.display_name, r.title, r.total_satang, r.approved_at
		FROM requests r
		JOIN users u ON u.id = r.requester_id
		WHERE r.status = 'approved'
		  AND ($1::timestamptz IS NULL OR r.approved_at >= $1)
		  AND ($2::timestamptz IS NULL OR r.approved_at <= $2)
		ORDER BY r.approved_at ASC, r.id ASC`
	rows, err := s.pool.Query(ctx, q, from, to)
	if err != nil {
		return nil, fmt.Errorf("store: payment run: %w", err)
	}
	defer rows.Close()

	var out []domain.PaymentRunRow
	for rows.Next() {
		var row domain.PaymentRunRow
		if err := rows.Scan(&row.RequestID, &row.RequesterName, &row.Title, &row.TotalSatang, &row.ApprovedAt); err != nil {
			return nil, fmt.Errorf("store: scan payment run: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: payment run rows: %w", err)
	}
	return out, nil
}
