package titles

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestTitlesIndexHasNoTitleDataNotthott(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	rec := doBrowse(t, "/titles", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /titles status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if got := strings.Count(body, `data-notthott="title:`); got == 0 {
		t.Errorf("index data-notthott=\"title:\" count = %d, want title: hooks on index", got)
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find("tr.title-row[data-title-id='144'] a[href='/titles/144']").Length() != 1 {
		t.Error("title 144 index link must remain")
	}
	if got := doc.Find("[data-notthott^='title:']").Length(); got != len(q.titles) {
		t.Errorf("index title: data-notthott attributes = %d, want %d", got, len(q.titles))
	}
	if v, _ := doc.Find("tr.title-row[data-title-id='144'] a[href='/titles/144']").Attr("data-notthott"); v != "title:144" {
		t.Errorf("title 144 link data-notthott = %q, want title:144", v)
	}
}
