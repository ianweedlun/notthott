package dungeons

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

var tooltipRecordHrefRe = regexp.MustCompile(`^/(items|spells|quests|npcs|objects)/([0-9]+)$`)
var tooltipAttrValRe = regexp.MustCompile(`^(item|spell|quest|npc|object):[0-9]+$`)

func expectedTooltipAttrFromHref(href string) (string, bool) {
	m := tooltipRecordHrefRe.FindStringSubmatch(href)
	if len(m) != 3 {
		return "", false
	}
	kind := strings.TrimSuffix(m[1], "s")
	return kind + ":" + m[2], true
}

func TestDungeonLootLinksTooltipAttrsAndScript(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())

	rec := deadminesStubRec()
	zoneID := int64(40)
	rec.ZoneID = &zoneID
	rec.ZoneName = "Westfall"

	q := &lootStubQuerier{
		stubQuerier: &stubQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
			rec:  rec,
		},
		sourceRows: []oracle2.StatementRow{
			{
				Kind:      "item_source",
				EntityID:  "1179",
				Property:  "designed",
				Layer:     "world:polestar",
				ValueJSON: `[{"chance": 12.5, "source_id": 643, "source_kind": "npc"}]`,
			},
			{
				Kind:      "item_source",
				EntityID:  "5194",
				Property:  "designed",
				Layer:     "world:eglink",
				ValueJSON: `[{"chance": 20, "source_id": 639, "source_kind": "npc"}]`,
			},
		},
		metaRows: []oracle2.StatementRow{
			{Kind: "item", EntityID: "1179", Property: "name", ValueJSON: `"Ice Cold Milk"`},
			{Kind: "item", EntityID: "5194", Property: "name", ValueJSON: `"Taskmaster Axe"`},
		},
	}

	resp := newDetailReq(t, "/dungeons/36", q)
	if resp.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200", resp.Code)
	}
	body := resp.Body.String()

	const wantScript = `<script src="/embed/tooltips.js" defer>`
	if got := strings.Count(body, wantScript); got != 1 {
		t.Errorf("count(%q) = %d, want 1", wantScript, got)
	}

	doc := semtest.ParseHTML(t, body)
	if doc.Find(`script[src="/embed/tooltips.js"]`).Length() != 1 {
		t.Errorf(`script[src="/embed/tooltips.js"] count = %d, want 1`, doc.Find(`script[src="/embed/tooltips.js"]`).Length())
	}

	// Verify every data-notthott anywhere on the page is non-empty and matches its href.
	doc.Find(`a[data-notthott]`).Each(func(_ int, a *goquery.Selection) {
		dn, _ := a.Attr("data-notthott")
		href, _ := a.Attr("href")
		if !tooltipAttrValRe.MatchString(dn) {
			t.Errorf("malformed or empty data-notthott=%q on href=%q", dn, href)
		}
		want, ok := expectedTooltipAttrFromHref(href)
		if !ok || dn != want {
			t.Errorf("data-notthott=%q does not match href=%q (want %q)", dn, href, want)
		}
		if _, hasTitle := a.Attr("title"); hasTitle {
			t.Errorf("tooltip link %s must not carry native title= attribute", href)
		}
	})

	// Verify every supported record link inside <main> outside <details> has matching data-notthott.
	mainClone := doc.Find("main").Clone()
	mainClone.Find("details").Remove()

	seenLoot := map[string]string{}
	mainClone.Find("a").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		want, supported := expectedTooltipAttrFromHref(href)
		dn, hasDN := a.Attr("data-notthott")
		if supported {
			if !hasDN || dn != want {
				t.Errorf("supported link href=%q text=%q has data-notthott=%q (present=%v), want %q",
					href, a.Text(), dn, hasDN, want)
			}
			if strings.HasPrefix(href, "/items/") {
				seenLoot[href] = a.Text()
			}
		} else if hasDN {
			t.Errorf("unsupported link href=%q unexpectedly has data-notthott=%q", href, dn)
		}
	})

	if seenLoot["/items/1179"] != "[Ice Cold Milk]" {
		t.Errorf("loot item /items/1179 text = %q, want [Ice Cold Milk]", seenLoot["/items/1179"])
	}
	if seenLoot["/items/5194"] != "[Taskmaster Axe]" {
		t.Errorf("loot item /items/5194 text = %q, want [Taskmaster Axe]", seenLoot["/items/5194"])
	}

	// Verify loot boss source links also carry npc:<id> and bracketed name.
	lootSec := doc.Find(`section[aria-labelledby="loot-sources-heading"]`)
	if lootSec.Find(`a[href="/npcs/643"][data-notthott="npc:643"]`).Length() != 1 {
		t.Error("missing loot boss link /npcs/643 with data-notthott=\"npc:643\"")
	}
	if lootSec.Find(`a[href="/npcs/639"][data-notthott="npc:639"]`).Length() != 1 {
		t.Error("missing loot boss link /npcs/639 with data-notthott=\"npc:639\"")
	}
	// Verify unrelated zone link does not carry data-notthott.
	if doc.Find(`a[href="/zones/40"][data-notthott]`).Length() != 0 {
		t.Error("zone link /zones/40 must not carry data-notthott")
	}
}

func TestDungeonLootEmptyGuardNoEmptyDataNotthott(t *testing.T) {
	vm := DetailViewModel{
		ID:          "36",
		Name:        "Deadmines",
		TargetBuild: "1.60.1.71619",
		JSONHref:    "/api/v1/dungeons/36",
		LootRows: []LootRowVM{
			{ItemID: "", ItemName: "", BossNPCID: 0, BossName: "", ChanceText: "not recorded", Basis: "designed"},
			{ItemID: "1179", ItemName: "", BossNPCID: 643, BossName: "", ChanceText: "10%", Basis: "designed"},
		},
		LootShown: 2,
		LootTotal: 2,
	}
	var buf bytes.Buffer
	err := DetailPage(render.PageMeta{Title: "Deadmines", Build: "1.60.1.71619"}, vm).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	body := buf.String()
	if strings.Contains(body, `data-notthott=""`) {
		t.Error("rendered HTML must never contain empty data-notthott=\"\"")
	}
	doc := semtest.ParseHTML(t, body)
	doc.Find(`a[data-notthott]`).Each(func(_ int, a *goquery.Selection) {
		dn, _ := a.Attr("data-notthott")
		href, _ := a.Attr("href")
		if !tooltipAttrValRe.MatchString(dn) {
			t.Errorf("invalid data-notthott=%q on href=%q", dn, href)
		}
		want, ok := expectedTooltipAttrFromHref(href)
		if !ok || dn != want {
			t.Errorf("data-notthott=%q does not match href=%q (want %q)", dn, href, want)
		}
	})
	if doc.Find(`a[href="/items/1179"][data-notthott="item:1179"]`).Text() != "[(name not available)]" {
		t.Errorf("empty ItemName fallback text = %q, want [(name not available)]",
			doc.Find(`a[href="/items/1179"][data-notthott="item:1179"]`).Text())
	}
	if doc.Find(`a[href="/npcs/643"][data-notthott="npc:643"]`).Text() != "[(name not available)]" {
		t.Errorf("empty BossName fallback text = %q, want [(name not available)]",
			doc.Find(`a[href="/npcs/643"][data-notthott="npc:643"]`).Text())
	}
}
