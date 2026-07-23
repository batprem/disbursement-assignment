package export

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"disbursement/internal/domain"
)

func TestWriteReport_BOMHeaderAndRow(t *testing.T) {
	rows := []domain.ReportRow{
		{
			Request: domain.Request{
				ID: 12, Title: "Team dinner", Status: domain.StatusPaid,
				TotalSatang: 1_035_000, CreatedAt: time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC),
			},
			RequesterName: "สมชาย ใจดี",
		},
	}
	var buf bytes.Buffer
	if err := WriteReport(&buf, rows); err != nil {
		t.Fatalf("write: %v", err)
	}
	out := buf.Bytes()

	// UTF-8 BOM prefix.
	if len(out) < 3 || out[0] != 0xEF || out[1] != 0xBB || out[2] != 0xBF {
		t.Fatalf("missing UTF-8 BOM prefix")
	}
	text := string(out[3:])
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want header + 1 row: %q", len(lines), text)
	}
	// Exact column order.
	wantHeader := "Request ID,Requester,Title,Status,Total (THB),Created Date"
	if lines[0] != wantHeader {
		t.Fatalf("header = %q, want %q", lines[0], wantHeader)
	}
	// THB grouping forces CSV quoting on the total field.
	wantRow := `12,สมชาย ใจดี,Team dinner,paid,"10,350.00",2026-07-01`
	if lines[1] != wantRow {
		t.Fatalf("row = %q, want %q", lines[1], wantRow)
	}
}

func TestWriteReport_Empty(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteReport(&buf, nil); err != nil {
		t.Fatalf("write: %v", err)
	}
	text := string(buf.Bytes()[3:])
	if strings.TrimSpace(text) != "Request ID,Requester,Title,Status,Total (THB),Created Date" {
		t.Fatalf("empty report should be header-only, got %q", text)
	}
}

func TestReportFilename_Dated(t *testing.T) {
	got := ReportFilename(time.Date(2026, 7, 23, 0, 0, 0, 0, time.UTC))
	if got != "report-2026-07-23.csv" {
		t.Fatalf("filename = %q", got)
	}
	// The payment-run naming must stay untouched.
	if Filename(time.Date(2026, 7, 23, 0, 0, 0, 0, time.UTC)) != "payment-run-2026-07-23.csv" {
		t.Fatalf("payment-run Filename changed")
	}
}
