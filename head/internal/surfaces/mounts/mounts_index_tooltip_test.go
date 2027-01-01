package mounts

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestMountIndexMountTooltipHooks(t *testing.T) {
	setupIconDir(t)
	rec := doBrowse(t, "/mounts", newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script tag count = %d, want 1", got)
	}
	doc := semtest.ParseHTML(t, body)
	rows := doc.Find("tr.mount-row")
	if rows.Length() == 0 {
		t.Fatal("expected mount rows on index")
	}
	rows.Each(func(_ int, row *goquery.Selection) {
		id, _ := row.Attr("data-mount-id")
		link := row.Find("a.m5-name[href^='/mounts/']")
		if link.Length() != 1 {
			t.Errorf("mount %s name link count = %d, want 1", id, link.Length())
			return
		}
		if got, _ := link.Attr("data-notthott"); got != "mount:"+id {
			t.Errorf("mount %s name link data-notthott = %q, want mount:%s", id, got, id)
		}
	})
	// Spell hooks are never replaced by mount: hooks.
	if strings.Contains(body, `data-notthott="spell:mount:`) {
		t.Error("spell: prefix must never carry mount: value")
	}

	detail := doDetail(t, "/mounts/6", newTestStub())
	if detail.Code != http.StatusOK {
		t.Fatalf("GET /mounts/6 status = %d, want 200", detail.Code)
	}
	ddoc := semtest.ParseHTML(t, detail.Body.String())
	if ddoc.Find("a[data-notthott='spell:458']").Length() != 2 {
		t.Error("source spell links on detail must keep exact spell:458 hooks")
	}
	if got := strings.Count(detail.Body.String(), `data-notthott="mount:`); got != 0 {
		t.Errorf("detail page mount: data-notthott count = %d, want 0 (index-only hooks)", got)
	}
}
