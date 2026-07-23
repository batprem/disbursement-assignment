package store

import (
	"context"
	"fmt"
	"strings"

	"disbursement/internal/domain"
)

// SearchRequests returns the requests matching f as report rows enriched with
// the requester's display name (joined from users, as ListPaymentRun does),
// newest first (US8, FR-24). The WHERE clause is built dynamically from the
// non-zero filter fields so unused filters impose no conditions. A category
// filter matches requests having at least one line item in that category —
// category is a line-item attribute, not a request attribute. Visibility
// scoping (drafts private to their requester) is enforced by the web layer,
// not here.
func (s *Store) SearchRequests(ctx context.Context, f domain.RequestFilter) ([]domain.ReportRow, error) {
	q := `SELECT r.id, r.requester_id, r.title, r.note, r.status, r.total_satang, r.threshold_satang,
			r.current_approver_id, r.manager_id, r.submitted_at, r.approved_at, r.paid_at, r.created_at, r.updated_at,
			u.display_name
		FROM requests r
		JOIN users u ON u.id = r.requester_id`

	var conds []string
	var args []any
	if f.Status != "" {
		args = append(args, f.Status)
		conds = append(conds, fmt.Sprintf("r.status = $%d", len(args)))
	}
	if f.Category != "" {
		args = append(args, f.Category)
		conds = append(conds, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM line_items li WHERE li.request_id = r.id AND li.category = $%d)", len(args)))
	}
	if f.From != nil {
		args = append(args, *f.From)
		conds = append(conds, fmt.Sprintf("r.created_at >= $%d", len(args)))
	}
	if f.To != nil {
		args = append(args, *f.To)
		conds = append(conds, fmt.Sprintf("r.created_at <= $%d", len(args)))
	}
	if f.Requester != "" {
		args = append(args, f.Requester)
		conds = append(conds, fmt.Sprintf("u.username = $%d", len(args)))
	}
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY r.created_at DESC, r.id DESC"

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: search requests: %w", err)
	}
	defer rows.Close()

	var out []domain.ReportRow
	for rows.Next() {
		var row domain.ReportRow
		var note *string
		if err := rows.Scan(
			&row.ID, &row.RequesterID, &row.Title, &note, &row.Status, &row.TotalSatang, &row.ThresholdSatang,
			&row.CurrentApproverID, &row.ManagerID, &row.SubmittedAt, &row.ApprovedAt, &row.PaidAt,
			&row.CreatedAt, &row.UpdatedAt,
			&row.RequesterName,
		); err != nil {
			return nil, fmt.Errorf("store: scan report row: %w", err)
		}
		if note != nil {
			row.Note = *note
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: search requests rows: %w", err)
	}
	return out, nil
}
