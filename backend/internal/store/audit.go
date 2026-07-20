package store

import (
	"context"
	"fmt"

	"disbursement/internal/domain"
)

// appendAudit writes one immutable audit row inside the caller's transaction so
// it commits atomically with the state change it records (US6, FR-017/018). A
// blank reason is stored as NULL.
func appendAudit(ctx context.Context, q querier, requestID, actorID int64, action domain.Action, reason string) error {
	const ins = `INSERT INTO audit_entries (request_id, actor_id, action, reason) VALUES ($1, $2, $3, $4)`
	var r *string
	if reason != "" {
		r = &reason
	}
	if _, err := q.Exec(ctx, ins, requestID, actorID, action, r); err != nil {
		return fmt.Errorf("store: append audit: %w", err)
	}
	return nil
}

// ListAuditTrail returns a request's audit records in chronological order, each
// joined to its actor's display name for the detail-page trail (US6, FR-017).
func (s *Store) ListAuditTrail(ctx context.Context, requestID int64) ([]domain.AuditRecord, error) {
	const q = `SELECT a.id, a.request_id, a.actor_id, a.action, a.reason, a.occurred_at, u.display_name
		FROM audit_entries a
		JOIN users u ON u.id = a.actor_id
		WHERE a.request_id = $1
		ORDER BY a.occurred_at ASC, a.id ASC`
	rows, err := s.pool.Query(ctx, q, requestID)
	if err != nil {
		return nil, fmt.Errorf("store: list audit: %w", err)
	}
	defer rows.Close()

	var out []domain.AuditRecord
	for rows.Next() {
		var rec domain.AuditRecord
		var reason *string
		if err := rows.Scan(&rec.ID, &rec.RequestID, &rec.ActorID, &rec.Action,
			&reason, &rec.OccurredAt, &rec.ActorName); err != nil {
			return nil, fmt.Errorf("store: scan audit: %w", err)
		}
		if reason != nil {
			rec.Reason = *reason
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list audit rows: %w", err)
	}
	return out, nil
}
