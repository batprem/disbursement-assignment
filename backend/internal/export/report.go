package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"time"

	"disbursement/internal/domain"
	"disbursement/internal/render"
)

// reportHeader is the fixed column order of the report CSV (US8, FR-29).
var reportHeader = []string{"Request ID", "Requester", "Title", "Status", "Total (THB)", "Created Date"}

// WriteReport writes the request report CSV (BOM + header + one row per
// request) to w. Totals are formatted as grouped THB and the creation date as
// YYYY-MM-DD. The shared UTF-8 BOM lets spreadsheet apps render Thai names.
func WriteReport(w io.Writer, rows []domain.ReportRow) error {
	if _, err := w.Write(utf8BOM); err != nil {
		return fmt.Errorf("export: write bom: %w", err)
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(reportHeader); err != nil {
		return fmt.Errorf("export: write header: %w", err)
	}
	for _, row := range rows {
		rec := []string{
			fmt.Sprintf("%d", row.ID),
			row.RequesterName,
			row.Title,
			string(row.Status),
			render.FormatTHB(row.TotalSatang),
			row.CreatedAt.Format("2006-01-02"),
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

// ReportFilename returns the dated report attachment filename, e.g.
// report-2026-07-23.csv. Distinct from Filename, which names payment-run
// exports.
func ReportFilename(on time.Time) string {
	return "report-" + on.Format("2006-01-02") + ".csv"
}
