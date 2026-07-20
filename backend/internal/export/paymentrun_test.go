package export

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"disbursement/internal/domain"
)

func TestWritePaymentRun_BOMHeaderAndRows(t *testing.T) {
	rows := []domain.PaymentRunRow{
		{RequestID: 7, RequesterName: "สมชาย ใจดี", Title: "Team laptop", TotalSatang: 1_035_000, ApprovedAt: time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)},
	}
	var buf bytes.Buffer
	if err := WritePaymentRun(&buf, rows); err != nil {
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
	if !strings.Contains(lines[0], "Request ID") || !strings.Contains(lines[0], "Total (THB)") {
		t.Fatalf("header missing expected columns: %q", lines[0])
	}
	row := lines[1]
	for _, want := range []string{"7", "สมชาย ใจดี", "Team laptop", "10,350.00", "2026-03-15"} {
		if !strings.Contains(row, want) {
			t.Fatalf("row missing %q: %q", want, row)
		}
	}
}

func TestFilename_Dated(t *testing.T) {
	got := Filename(time.Date(2026, 7, 21, 0, 0, 0, 0, time.UTC))
	if got != "payment-run-2026-07-21.csv" {
		t.Fatalf("filename = %q", got)
	}
}
