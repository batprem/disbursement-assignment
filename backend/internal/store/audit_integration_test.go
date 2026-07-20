//go:build integration

// Integration tests for the append-only audit trail (US6 T025, ADR-0002). They
// require a live PostgreSQL 16 with the feature migrations applied. Run with:
//
//	DATABASE_URL=postgres://... go test -tags integration ./internal/store/
//
// When neither DATABASE_URL nor TEST_DATABASE_URL is set the tests skip cleanly.
package store

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"disbursement/internal/domain"
)

func testDSN(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"TEST_DATABASE_URL", "DATABASE_URL"} {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	t.Skip("no TEST_DATABASE_URL/DATABASE_URL set; skipping integration test")
	return ""
}

// seedRequestWithAudit inserts a throwaway user, request, and one audit row,
// returning the audit row id. Everything is created inside the caller's
// responsibility to run against a disposable database.
func seedRequestWithAudit(ctx context.Context, t *testing.T, st *Store) (auditID int64) {
	t.Helper()
	err := st.WithTx(ctx, func(tx pgx.Tx) error {
		var userID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (username, password_hash, display_name, email, role)
			 VALUES ($1,$2,$3,$4,'requester') RETURNING id`,
			"audit_it_user", "x", "Audit IT User", "audit_it@example.co.th",
		).Scan(&userID); err != nil {
			return err
		}
		var reqID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO requests (requester_id, title, status) VALUES ($1,$2,'draft') RETURNING id`,
			userID, "audit integration request",
		).Scan(&reqID); err != nil {
			return err
		}
		if err := appendAudit(ctx, tx, reqID, userID, domain.ActionSubmit, ""); err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`SELECT id FROM audit_entries WHERE request_id = $1 ORDER BY id DESC LIMIT 1`, reqID,
		).Scan(&auditID)
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	return auditID
}

func TestAuditEntriesAreAppendOnly(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	st, err := New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer st.Close()

	auditID := seedRequestWithAudit(ctx, t, st)

	// UPDATE must raise the append-only trigger exception.
	if _, err := st.pool.Exec(ctx, `UPDATE audit_entries SET reason = 'tampered' WHERE id = $1`, auditID); err == nil {
		t.Fatalf("UPDATE on audit_entries succeeded, want trigger exception")
	}

	// DELETE must raise the append-only trigger exception.
	if _, err := st.pool.Exec(ctx, `DELETE FROM audit_entries WHERE id = $1`, auditID); err == nil {
		t.Fatalf("DELETE on audit_entries succeeded, want trigger exception")
	}

	// The row is still present and unchanged.
	var reason *string
	if err := st.pool.QueryRow(ctx, `SELECT reason FROM audit_entries WHERE id = $1`, auditID).Scan(&reason); err != nil {
		t.Fatalf("row missing after blocked writes: %v", err)
	}
	if reason != nil {
		t.Fatalf("reason = %v, want NULL (unchanged)", *reason)
	}
}
