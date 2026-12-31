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
	if got := strings.Count(body, `data-notthott="title:`); got != 0 {
		t.Errorf("index data-notthott=\"title:\" count = %d, want 0", got)
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find("tr.title-row[data-title-id='144'] a[href='/titles/144']").Length() != 1 {
		t.Error("title 144 index link must remain after stripping the title: hook")
	}
	if doc.Find("[data-notthott^='title:']").Length() != 0 {
		t.Error("index must contain no title: data-notthott attributes")
	}
}
