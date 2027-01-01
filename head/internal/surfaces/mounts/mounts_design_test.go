package mounts

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestS5VariantBDesignContracts(t *testing.T) {
	setupIconDir(t)
	rec := doBrowse(t, "/mounts", newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	// Scoped m5- stylesheet only: no unscoped global table/card selectors emitted.
	if !strings.Contains(body, ".m5-table") || !strings.Contains(body, ".m5-filters") {
		t.Error("S5 mounts stylesheet (m5- prefix) missing from browse page")
	}
	for _, unscoped := range []string{"<style>\n\t\ttable {", "<style>\n\t\t.card {"} {
		if strings.Contains(body, unscoped) {
			t.Errorf("unscoped global CSS emitted: %q", unscoped)
		}
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	form := doc.Find("form.bfilters.m5-filters")
	if form.Length() != 1 {
		t.Fatalf("clean unframed filter form count = %d, want 1", form.Length())
	}
	// Label-above-control markup: each label holds a span label + input/select.
	if form.Find("label.m5-fg > span").Length() < 2 {
		t.Error("filter fields must keep 12px label-above-control markup")
	}
	// ID header/cells carry the .m5-col-id class hidden <768px while staying in DOM.
	if got := doc.Find("table.m5-table thead th.m5-col-id").Length(); got != 1 {
		t.Errorf("ID header .m5-col-id count = %d, want 1", got)
	}
	if !strings.Contains(body, ".m5-col-id { display: none; }") {
		t.Error("missing <768px .m5-col-id display:none rule")
	}
	row := doc.Find("tr.mount-row[data-mount-id='6']")
	if got := row.Find("td").Length(); got != 3 {
		t.Errorf("row cell count = %d, want 3", got)
	}
	if got := row.Find("td.m5-col-id").Length(); got != 1 {
		t.Errorf("row ID cell .m5-col-id count = %d, want 1", got)
	}
	if got := strings.TrimSpace(row.Find("td.m5-num .mount-speed").Text()); got != "+60%" {
		t.Errorf("speed cell = %q, want +60%%", got)
	}
	if img := row.Find("span.m5-icwrap img.m5-icimg"); img.Length() != 1 {
		t.Errorf("24px icon image markup count = %d, want 1", img.Length())
	}
	if link := row.Find("a.m5-name"); link.Length() != 1 {
		t.Errorf("mount name link class count = %d, want 1", link.Length())
	} else if dn, _ := link.Attr("data-notthott"); dn != "mount:6" {
		t.Errorf("data-notthott = %q, want mount:6 on mount index link", dn)
	}
	// Speed option labels stay verbatim.
	labels := []string{}
	form.Find("select[name='speed'] option").Each(func(_ int, s *goquery.Selection) {
		labels = append(labels, strings.TrimSpace(s.Text()))
	})
	if strings.Join(labels, "|") != "Any speed|+60% (standard)|+100% (epic)" {
		t.Errorf("speed option labels = %v", labels)
	}
}
