package titles

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestTitlesIndexTitleTooltipHooks(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	rec := doBrowse(t, "/titles", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /titles status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script tag count = %d, want 1", got)
	}
	doc := semtest.ParseHTML(t, body)
	rows := doc.Find("tr.title-row")
	if rows.Length() == 0 {
		t.Fatal("expected title rows on index")
	}
	rows.Each(func(_ int, row *goquery.Selection) {
		id, _ := row.Attr("data-title-id")
		link := row.Find("a.ti-name[href^='/titles/']")
		if link.Length() != 1 {
			t.Errorf("title %s link count = %d, want 1", id, link.Length())
			return
		}
		if got, _ := link.Attr("data-notthott"); got != "title:"+id {
			t.Errorf("title %s link data-notthott = %q, want title:%s", id, got, id)
		}
	})
	if strings.Contains(body, `data-notthott="quest:`) || strings.Contains(body, "/quests/") {
		t.Error("titles page must still not fabricate quest links or quest: hooks")
	}
}
