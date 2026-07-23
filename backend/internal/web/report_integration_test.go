package web

import (
	"bytes"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"disbursement/internal/domain"
)

// TestReports_RealTemplateRenders renders the production reports.html (owned by
// the frontend track) through the real renderer, layout, partials, and locale
// catalogs over the full authenticated router — the integration seam the
// fixture-based handler tests in report_test.go deliberately decouple from. It
// pins template compilation, locale-id resolution, data-field binding, and the
// side-effect-free CSV download for the report page.
func TestReports_RealTemplateRenders(t *testing.T) {
	srv, st := newTestServerStore(t) // real frontend/ renderer + real locale bundle; alice (id 1)
	seedReportRequest(st, 1, "Conference Trip", domain.StatusSubmitted, 123450)
	seedReportRequest(st, 1, "New Laptop", domain.StatusApproved, 3500000)

	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	loginResp, err := client.Get(ts.URL + "/login")
	if err != nil {
		t.Fatalf("GET /login: %v", err)
	}
	token := extractToken(t, loginResp)
	postForm(t, client, ts.URL+"/login", url.Values{
		"username": {"alice"}, "password": {"secret"}, "csrf_token": {token},
	})

	// The HTML report page renders through the real template without error.
	resp, err := client.Get(ts.URL + "/reports")
	if err != nil {
		t.Fatalf("GET /reports: %v", err)
	}
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /reports = %d, want 200:\n%s", resp.StatusCode, body)
	}
	for _, bad := range []string{"template error", "template render error"} {
		if strings.Contains(body, bad) {
			t.Fatalf("reports.html failed to render (%s):\n%s", bad, body)
		}
	}
	for _, want := range []string{"Reports", "Conference Trip", "New Laptop", "Export CSV", "1,234.50", "35,000.00"} {
		if !strings.Contains(body, want) {
			t.Fatalf("reports page missing %q:\n%s", want, body)
		}
	}

	// The CSV export through the real router: 200, text/csv, BOM + header row.
	csvResp, err := client.Get(ts.URL + "/reports/export.csv")
	if err != nil {
		t.Fatalf("GET export: %v", err)
	}
	defer csvResp.Body.Close()
	if csvResp.StatusCode != http.StatusOK {
		t.Fatalf("export = %d, want 200", csvResp.StatusCode)
	}
	if ct := csvResp.Header.Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("content-type = %q", ct)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(csvResp.Body); err != nil {
		t.Fatalf("read csv: %v", err)
	}
	out := buf.Bytes()
	if len(out) < 3 || !bytes.Equal(out[:3], []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("missing UTF-8 BOM prefix")
	}
	if !strings.Contains(string(out[3:]), "Request ID,Requester,Title,Status,Total (THB),Created Date") {
		t.Fatalf("csv header wrong:\n%s", string(out[3:]))
	}
}
