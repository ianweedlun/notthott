package dungeons

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestDungeonBossLinksTooltipAttrsAndScript(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		rec: &oracle2.DungeonRecord{
			ID:           36,
			Name:         "Deadmines",
			InstanceType: "dungeon",
			Encounters: []oracle2.DungeonEncounter{
				{ID: 2741, Name: "Rhahk'Zor"},
				{ID: 2742, Name: "Sneed", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 643, Name: "Sneed"}},
				{ID: 2747, Name: "Edwin VanCleef", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 639, Name: "Edwin VanCleef"}},
			},
		},
	}

	rec := newDetailReq(t, "/dungeons/36", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	const wantScript = `<script src="/embed/tooltips.js" defer>`
	if got := strings.Count(body, wantScript); got != 1 {
		t.Errorf("count(%q) = %d, want 1", wantScript, got)
	}

	doc := semtest.ParseHTML(t, body)
	if doc.Find(`script[src="/embed/tooltips.js"]`).Length() != 1 {
		t.Errorf(`script[src="/embed/tooltips.js"] count = %d, want 1`, doc.Find(`script[src="/embed/tooltips.js"]`).Length())
	}

	enc := doc.Find(`section[aria-labelledby="encounters-heading"]`)
	if enc.Length() != 1 {
		t.Fatalf("encounters section count = %d, want 1", enc.Length())
	}
	if enc.Find(`h2#encounters-heading`).Length() != 1 {
		t.Error("missing <h2 id=\"encounters-heading\">")
	}
	if !strings.Contains(enc.Text(), "derived_name_match") {
		t.Error("missing derived_name_match disclaimer text")
	}

	// Exclude <details> drawers when checking rendered links.
	encClone := enc.Clone()
	encClone.Find("details").Remove()

	wantMatched := map[string]string{
		"/npcs/643": "[Sneed]",
		"/npcs/639": "[Edwin VanCleef]",
	}
	wantSpecs := map[string]string{
		"/npcs/643": "npc:643",
		"/npcs/639": "npc:639",
	}

	links := encClone.Find(`a[data-notthott]`)
	if links.Length() != 2 {
		t.Fatalf("a[data-notthott] count = %d, want 2", links.Length())
	}
	seen := make(map[string]bool)
	links.Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		dn, _ := a.Attr("data-notthott")
		if _, hasTitle := a.Attr("title"); hasTitle {
			t.Errorf("link %s must not have native title= attribute alongside data-notthott", href)
		}
		if wantDN, ok := wantSpecs[href]; !ok || dn != wantDN {
			t.Errorf("link href=%q data-notthott=%q, want %q", href, dn, wantDN)
		}
		if wantTxt := wantMatched[href]; a.Text() != wantTxt {
			t.Errorf("link %s text = %q, want %q", href, a.Text(), wantTxt)
		}
		seen[href] = true
	})
	for href := range wantMatched {
		if !seen[href] {
			t.Errorf("missing matched boss link %s", href)
		}
	}

	// Unmatched row (Rhahk'Zor) must have 0 data-notthott and 0 links.
	rows := encClone.Find("tbody tr")
	if rows.Length() != 3 {
		t.Fatalf("encounter rows = %d, want 3", rows.Length())
	}
	unmatchedRow := rows.Eq(0)
	if !strings.Contains(unmatchedRow.Text(), "Rhahk'Zor") {
		t.Fatalf("expected first row to be Rhahk'Zor, got %q", unmatchedRow.Text())
	}
	if unmatchedRow.Find("[data-notthott]").Length() != 0 {
		t.Error("unmatched encounter row must have 0 data-notthott attributes")
	}
	if unmatchedRow.Find("a").Length() != 0 {
		t.Error("unmatched encounter row must have 0 <a> links")
	}
}

func TestDungeonEmptyEncountersStillLoadsTooltipScriptOnce(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		rec: &oracle2.DungeonRecord{
			ID:   999,
			Name: "Empty Test Dungeon",
		},
	}

	rec := newDetailReq(t, "/dungeons/999", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	const wantScript = `<script src="/embed/tooltips.js" defer>`
	if got := strings.Count(body, wantScript); got != 1 {
		t.Errorf("count(%q) = %d, want 1", wantScript, got)
	}
	doc := semtest.ParseHTML(t, body)
	if got := doc.Find(`[data-notthott]`).Length(); got != 0 {
		t.Errorf("empty encounters page [data-notthott] count = %d, want 0", got)
	}
}
