package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"disbursement/internal/domain"
)

// querier is the shared query surface of both *pgxpool.Pool and pgx.Tx, so the
// same helpers run inside or outside an explicit transaction.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const lineColumns = `id, request_id, description, category, quantity, unit_price_satang`

func scanLine(row pgx.Row) (domain.LineItem, error) {
	var li domain.LineItem
	err := row.Scan(&li.ID, &li.RequestID, &li.Description, &li.Category, &li.Quantity, &li.UnitPriceSatang)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.LineItem{}, ErrNotFound
	}
	if err != nil {
		return domain.LineItem{}, fmt.Errorf("store: scan line: %w", err)
	}
	return li, nil
}

// loadRequest reads one request, optionally taking a row lock (FOR UPDATE) when
// called inside a transaction that is about to mutate it.
func loadRequest(ctx context.Context, q querier, id int64, forUpdate bool) (domain.Request, error) {
	sql := `SELECT ` + requestColumns + ` FROM requests WHERE id = $1`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	return scanRequest(q.QueryRow(ctx, sql, id))
}

// GetRequest reads a single request by id.
func (s *Store) GetRequest(ctx context.Context, id int64) (domain.Request, error) {
	return loadRequest(ctx, s.pool, id, false)
}

// ListLineItems returns a request's line items in insertion order.
func (s *Store) ListLineItems(ctx context.Context, requestID int64) ([]domain.LineItem, error) {
	const q = `SELECT ` + lineColumns + ` FROM line_items WHERE request_id = $1 ORDER BY id ASC`
	rows, err := s.pool.Query(ctx, q, requestID)
	if err != nil {
		return nil, fmt.Errorf("store: list lines: %w", err)
	}
	defer rows.Close()

	var out []domain.LineItem
	for rows.Next() {
		li, err := scanLine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, li)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list lines rows: %w", err)
	}
	return out, nil
}

// CreateDraft inserts a new draft request owned by requesterID and returns its id.
func (s *Store) CreateDraft(ctx context.Context, requesterID int64, title, note string) (int64, error) {
	const q = `INSERT INTO requests (requester_id, title, note, status) VALUES ($1, $2, $3, 'draft') RETURNING id`
	var n *string
	if note != "" {
		n = &note
	}
	var id int64
	if err := s.pool.QueryRow(ctx, q, requesterID, title, n).Scan(&id); err != nil {
		return 0, fmt.Errorf("store: create draft: %w", err)
	}
	return id, nil
}

// editableRequest loads a request and verifies ownerID owns it and it is in an
// editable status (draft or rejected). Returns ErrNotFound / ErrForbidden /
// domain.ErrInvalidTransition so the web layer maps 404 / 403 / 409.
func editableRequest(ctx context.Context, q querier, id, ownerID int64, forUpdate bool) (domain.Request, error) {
	r, err := loadRequest(ctx, q, id, forUpdate)
	if err != nil {
		return domain.Request{}, err
	}
	if r.RequesterID != ownerID {
		return domain.Request{}, domain.ErrForbidden
	}
	if r.Status != domain.StatusDraft && r.Status != domain.StatusRejected {
		return domain.Request{}, domain.ErrInvalidTransition
	}
	return r, nil
}

// recomputeTotal recalculates a request's total_satang from its line items.
func recomputeTotal(ctx context.Context, q querier, requestID int64) error {
	const upd = `UPDATE requests
		SET total_satang = COALESCE((SELECT SUM(quantity * unit_price_satang) FROM line_items WHERE request_id = $1), 0)
		WHERE id = $1`
	if _, err := q.Exec(ctx, upd, requestID); err != nil {
		return fmt.Errorf("store: recompute total: %w", err)
	}
	return nil
}

// UpdateDraftMeta updates the title/note of a draft or rejected request owned by
// ownerID.
func (s *Store) UpdateDraftMeta(ctx context.Context, id, ownerID int64, title, note string) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := editableRequest(ctx, tx, id, ownerID, true); err != nil {
			return err
		}
		var n *string
		if note != "" {
			n = &note
		}
		const upd = `UPDATE requests SET title = $2, note = $3 WHERE id = $1`
		if _, err := tx.Exec(ctx, upd, id, title, n); err != nil {
			return fmt.Errorf("store: update meta: %w", err)
		}
		return nil
	})
}

// AddLineItem appends a line to a draft/rejected request and recomputes its
// total in the same transaction.
func (s *Store) AddLineItem(ctx context.Context, requestID, ownerID int64, li domain.LineItem) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := editableRequest(ctx, tx, requestID, ownerID, true); err != nil {
			return err
		}
		const ins = `INSERT INTO line_items (request_id, description, category, quantity, unit_price_satang)
			VALUES ($1, $2, $3, $4, $5)`
		if _, err := tx.Exec(ctx, ins, requestID, li.Description, li.Category, li.Quantity, li.UnitPriceSatang); err != nil {
			return fmt.Errorf("store: add line: %w", err)
		}
		return recomputeTotal(ctx, tx, requestID)
	})
}

// DeleteLineItem removes a line from a draft/rejected request and recomputes its
// total in the same transaction.
func (s *Store) DeleteLineItem(ctx context.Context, requestID, lineID, ownerID int64) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := editableRequest(ctx, tx, requestID, ownerID, true); err != nil {
			return err
		}
		const del = `DELETE FROM line_items WHERE id = $1 AND request_id = $2`
		tag, err := tx.Exec(ctx, del, lineID, requestID)
		if err != nil {
			return fmt.Errorf("store: delete line: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return recomputeTotal(ctx, tx, requestID)
	})
}

// financeThreshold reads the single settings row's captured Finance Threshold.
func financeThreshold(ctx context.Context, q querier) (int64, error) {
	const sel = `SELECT finance_threshold_satang FROM settings WHERE id = true`
	var v int64
	if err := q.QueryRow(ctx, sel).Scan(&v); err != nil {
		return 0, fmt.Errorf("store: read threshold: %w", err)
	}
	return v, nil
}

// financePool loads all active finance users, ascending by id.
func financePool(ctx context.Context, q querier) ([]domain.User, error) {
	const sel = `SELECT ` + userColumns + ` FROM users WHERE role = 'finance' AND active = true ORDER BY id ASC`
	rows, err := q.Query(ctx, sel)
	if err != nil {
		return nil, fmt.Errorf("store: finance pool: %w", err)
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
	return out, rows.Err()
}

// SubmitRequest submits a draft/rejected request: it captures the current
// Finance Threshold (FR-014), resolves the first approver (never the requester,
// FR-013), routes the request, and appends the submit audit entry — all in one
// transaction (US1 T015).
func (s *Store) SubmitRequest(ctx context.Context, id, ownerID int64) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		r, err := editableRequest(ctx, tx, id, ownerID, true)
		if err != nil {
			return err
		}

		var lineCount int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM line_items WHERE request_id = $1`, id).Scan(&lineCount); err != nil {
			return fmt.Errorf("store: count lines: %w", err)
		}
		if err := domain.CanSubmit(r.Status, lineCount); err != nil {
			return err
		}

		requester, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, ownerID))
		if err != nil {
			return err
		}
		var manager *domain.User
		if requester.ManagerID != nil {
			m, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, *requester.ManagerID))
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			if err == nil {
				manager = &m
			}
		}
		pool, err := financePool(ctx, tx)
		if err != nil {
			return err
		}
		threshold, err := financeThreshold(ctx, tx)
		if err != nil {
			return err
		}

		approverID, status, err := domain.ResolveInitialApprover(requester, manager, pool)
		if err != nil {
			return err
		}

		// managerID is captured only when the request routes through a manager step.
		var managerID *int64
		if status == domain.StatusSubmitted {
			managerID = &approverID
		}

		const upd = `UPDATE requests
			SET status = $2, threshold_satang = $3, current_approver_id = $4, manager_id = $5,
			    submitted_at = now(), approved_at = NULL
			WHERE id = $1 AND status IN ('draft', 'rejected')`
		tag, err := tx.Exec(ctx, upd, id, status, threshold, approverID, managerID)
		if err != nil {
			return fmt.Errorf("store: submit update: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrInvalidTransition
		}
		return appendAudit(ctx, tx, id, ownerID, domain.ActionSubmit, "")
	})
}

// WithdrawRequest returns a submitted request to draft, clearing the captured
// routing. The status-guarded UPDATE makes this safe against a concurrent
// approval: if an approval lands first, zero rows change and it returns
// domain.ErrInvalidTransition (409) — the withdraw-vs-approve race (US1 T016).
func (s *Store) WithdrawRequest(ctx context.Context, id, ownerID int64) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		r, err := loadRequest(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if r.RequesterID != ownerID {
			return domain.ErrForbidden
		}
		const upd = `UPDATE requests
			SET status = 'draft', current_approver_id = NULL, manager_id = NULL,
			    threshold_satang = NULL, submitted_at = NULL
			WHERE id = $1 AND status = 'submitted'`
		tag, err := tx.Exec(ctx, upd, id)
		if err != nil {
			return fmt.Errorf("store: withdraw update: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrInvalidTransition
		}
		return appendAudit(ctx, tx, id, ownerID, domain.ActionWithdraw, "")
	})
}

// listApprovals returns requests where approverID is the current approver.
func (s *Store) listApprovals(ctx context.Context, approverID int64) ([]domain.Request, error) {
	const q = `SELECT ` + requestColumns + ` FROM requests
		WHERE current_approver_id = $1 AND status IN ('submitted', 'awaiting_finance')
		ORDER BY submitted_at ASC`
	rows, err := s.pool.Query(ctx, q, approverID)
	if err != nil {
		return nil, fmt.Errorf("store: list approvals: %w", err)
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
	return out, rows.Err()
}

// ListApprovalsFor returns the pending-approval queue for a user (FR-015).
func (s *Store) ListApprovalsFor(ctx context.Context, approverID int64) ([]domain.Request, error) {
	return s.listApprovals(ctx, approverID)
}

// CountApprovalsFor counts a user's pending approvals (for the nav badge).
func (s *Store) CountApprovalsFor(ctx context.Context, approverID int64) (int, error) {
	const q = `SELECT COUNT(*) FROM requests
		WHERE current_approver_id = $1 AND status IN ('submitted', 'awaiting_finance')`
	var n int
	if err := s.pool.QueryRow(ctx, q, approverID).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: count approvals: %w", err)
	}
	return n, nil
}

// ApproveRequest records an approval by the current approver. A manager step
// either fully approves (total ≤ captured threshold) or routes to finance
// (total > threshold); a finance step fully approves. Self-approval is always
// refused (FR-013). Returns the resulting status (US2 T020).
func (s *Store) ApproveRequest(ctx context.Context, id, approverID int64) (domain.Status, error) {
	var newStatus domain.Status
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		r, err := loadRequest(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if r.CurrentApproverID == nil || *r.CurrentApproverID != approverID {
			return domain.ErrForbidden
		}
		if err := domain.EnsureNotSelfApproval(approverID, r.RequesterID); err != nil {
			return err
		}

		var threshold int64
		if r.ThresholdSatang != nil {
			threshold = *r.ThresholdSatang
		}

		switch r.Status {
		case domain.StatusSubmitted: // manager step
			newStatus = domain.NextStatusOnManagerApprove(r.TotalSatang, threshold)
			var nextApprover *int64
			if newStatus == domain.StatusAwaitingFinance {
				fid, err := financePool(ctx, tx)
				if err != nil {
					return err
				}
				pick, err := domain.FirstFinanceApprover(fid, r.RequesterID)
				if err != nil {
					return err
				}
				nextApprover = &pick
			}
			const upd = `UPDATE requests
				SET status = $2::request_status, current_approver_id = $3,
				    approved_at = CASE WHEN $2::request_status = 'approved'::request_status THEN now() ELSE approved_at END
				WHERE id = $1 AND status = 'submitted'`
			tag, err := tx.Exec(ctx, upd, id, newStatus, nextApprover)
			if err != nil {
				return fmt.Errorf("store: manager approve: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return domain.ErrInvalidTransition
			}
			return appendAudit(ctx, tx, id, approverID, domain.ActionApproveManager, "")

		case domain.StatusAwaitingFinance: // finance step
			newStatus = domain.StatusApproved
			const upd = `UPDATE requests
				SET status = 'approved', current_approver_id = NULL, approved_at = now()
				WHERE id = $1 AND status = 'awaiting_finance'`
			tag, err := tx.Exec(ctx, upd, id)
			if err != nil {
				return fmt.Errorf("store: finance approve: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return domain.ErrInvalidTransition
			}
			return appendAudit(ctx, tx, id, approverID, domain.ActionApproveFinance, "")

		default:
			return domain.ErrInvalidTransition
		}
	})
	return newStatus, err
}

// RejectRequest rejects a request pending the current approver's action. A
// reason is mandatory (FR-008/010). The request returns to the requester, who
// may edit and resubmit it (US2 T021).
func (s *Store) RejectRequest(ctx context.Context, id, approverID int64, reason string) error {
	if reason == "" {
		return domain.ErrReasonRequired
	}
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		r, err := loadRequest(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if r.CurrentApproverID == nil || *r.CurrentApproverID != approverID {
			return domain.ErrForbidden
		}
		if err := domain.EnsureNotSelfApproval(approverID, r.RequesterID); err != nil {
			return err
		}
		if err := domain.CanReject(r.Status); err != nil {
			return err
		}
		const upd = `UPDATE requests
			SET status = 'rejected', current_approver_id = NULL
			WHERE id = $1 AND status IN ('submitted', 'awaiting_finance')`
		tag, err := tx.Exec(ctx, upd, id)
		if err != nil {
			return fmt.Errorf("store: reject update: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrInvalidTransition
		}
		return appendAudit(ctx, tx, id, approverID, domain.ActionReject, reason)
	})
}
