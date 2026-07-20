// Package export renders Finance's payment-run download as CSV. The output is
// UTF-8 with a leading BOM so Excel opens Thai requester names correctly, one
// row per approved-not-paid request (US3, FR-021).
package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"time"

	"disbursement/internal/domain"
	"disbursement/internal/render"
)

// utf8BOM is prepended so spreadsheet apps detect UTF-8 and render Thai text.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// header is the fixed column order of the payment-run CSV.
var header = []string{"Request ID", "Requester", "Title", "Total (THB)", "Approved Date"}

// WritePaymentRun writes the payment-run CSV (BOM + header + one row per request)
// to w. Totals are formatted as grouped THB and the approval date as YYYY-MM-DD.
func WritePaymentRun(w io.Writer, rows []domain.PaymentRunRow) error {
	if _, err := w.Write(utf8BOM); err != nil {
		return fmt.Errorf("export: write bom: %w", err)
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return fmt.Errorf("export: write header: %w", err)
	}
	for _, row := range rows {
		rec := []string{
			fmt.Sprintf("%d", row.RequestID),
			row.RequesterName,
			row.Title,
			render.FormatTHB(row.TotalSatang),
			row.ApprovedAt.Format("2006-01-02"),
		}
		if err := cw.Write(rec); err != nil {
			return fmt.Errorf("export: write row: %w", err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("export: flush: %w", err)
	}
	return nil
}

// Filename returns the dated attachment filename, e.g. payment-run-2026-07-21.csv.
func Filename(on time.Time) string {
	return "payment-run-" + on.Format("2006-01-02") + ".csv"
}
