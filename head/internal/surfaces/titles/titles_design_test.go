package titles

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestS5VariantBDesignContracts(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	rec := doBrowse(t, "/titles", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /titles status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, ".ti-table") || !strings.Contains(body, ".ti-filters") {
		t.Error("S5 titles stylesheet (ti- prefix) missing")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	form := doc.Find("form.bfilters.ti-filters")
	if form.Length() != 1 {
		t.Fatalf("clean unframed filter form count = %d, want 1", form.Length())
	}
	if form.Find("input[name='q']").Length() != 1 {
		t.Error("q filter input missing from clean filter form")
	}
	if form.Find("select").Length() != 0 {
		t.Error("titles must not gain fabricated <select> controls")
	}
	// Two columns stay visible on mobile: the ID column is never display:none.
	if strings.Contains(body, ".ti-idcol { display: none; }") {
		t.Error("titles ID column must stay visible on mobile (2 clean columns)")
	}
	row := doc.Find("tr.title-row").First()
	if row.Find("td").Length() != 2 {
		t.Errorf("first row cell count = %d, want 2", row.Find("td").Length())
	}
	if got := strings.TrimSpace(row.Find("td.ti-idcol .ti-idv").Text()); got != "#144" {
		t.Errorf("first row ID cell = %q, want #144", got)
	}
	// Both rmeta lines present: count line + how-to-earn gap line.
	var rmetas []string
	doc.Find("main p.rmeta").Each(func(_ int, s *goquery.Selection) {
		rmetas = append(rmetas, strings.Join(strings.Fields(s.Text()), " "))
	})
	if len(rmetas) < 2 || !strings.HasPrefix(rmetas[0], "Showing 1–41 of 41 results") {
		t.Errorf("rmeta lines = %v", rmetas)
	}
	if rmetas[1] != "How-to-earn is not recorded in this build — see Notes & provenance below." {
		t.Errorf("second rmeta line = %q", rmetas[1])
	}
}
