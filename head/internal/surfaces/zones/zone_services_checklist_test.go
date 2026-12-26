package zones

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type zoneSvcFakeProvider struct {
	rows  []zoneSvcRow
	err   error
	calls []int64
}

func (f *zoneSvcFakeProvider) QueryZoneServiceRows(_ context.Context, zoneID int64) ([]zoneSvcRow, error) {
	f.calls = append(f.calls, zoneID)
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

func TestZoneSvcSelectRolesPointsDedupeSortCap(t *testing.T) {
	rows := []zoneSvcRow{
		{EntityID: "10", Name: "Zara Inn", Subname: "Innkeeper", RoleLayer: "world:polestar", Map: 40, X: 50, Y: 20},
		{EntityID: "10", Name: "Zara Inn", Subname: "Innkeeper", RoleLayer: "world:polestar", Map: 40, X: 20, Y: 60}, // smaller x wins
		{EntityID: "10", Name: "Zara Inn", Subname: "Innkeeper", RoleLayer: "world:polestar", Map: 40, X: 20, Y: 40}, // equal x -> smaller y
		{EntityID: "20", Name: "Flynn", Subname: "Flight Master", RoleLayer: "world:polestar", Map: 40, X: 30, Y: 30},
		{EntityID: "30", Name: "Mage", Subname: "Mage Trainer", RoleLayer: "world:polestar", Map: 40, X: 40, Y: 40},
		// Multi-role NPC: alphabetically first role ('Innkeeper' < 'Mage Trainer') wins deterministically.
		{EntityID: "40", Name: "Multi", Subname: "Mage Trainer", RoleLayer: "world:polestar", Map: 40, X: 15, Y: 15},
		{EntityID: "40", Name: "Multi", Subname: "Innkeeper", RoleLayer: "world:polestar", Map: 40, X: 15, Y: 15},
		// Non-service roles excluded even with valid points on zone 40.
		{EntityID: "50", Name: "Guard", Subname: "Guard", Map: 40, X: 10, Y: 10},
		{EntityID: "51", Name: "Vendor", Subname: "Vendor", Map: 40, X: 10, Y: 10},
		{EntityID: "52", Name: "Pl Trainer-ish", Subname: "Trainers", Map: 40, X: 10, Y: 10}, // ends in Trainers, not Trainer
		// Invalid points excluded: sentinel, negative, >100.
		{EntityID: "60", Name: "Sentinel", Subname: "Innkeeper", Map: 40, X: -1, Y: -1},
		{EntityID: "61", Name: "TooBig", Subname: "Innkeeper", Map: 40, X: 101, Y: 10},
		{EntityID: "62", Name: "NegY", Subname: "Innkeeper", Map: 40, X: 10, Y: -0.1},
		// Wrong map (39 on zone 40) excluded.
		{EntityID: "70", Name: "OtherZone", Subname: "Innkeeper", Map: 39, X: 25, Y: 25},
	}
	got, total := zoneSvcSelect(40, rows, 60)
	if total != 4 || len(got) != 4 {
		t.Fatalf("total=%d len=%d, want 4/4", total, len(got))
	}
	// Expected order by (Role asc, Name asc, ID asc):
	// 0: Flight Master / Flynn (20)
	// 1: Innkeeper / Multi (40)
	// 2: Innkeeper / Zara Inn (10) at (20,40)
	// 3: Mage Trainer / Mage (30)
	wantIDs := []string{"20", "40", "10", "30"}
	for i, id := range wantIDs {
		if got[i].ID != id {
			t.Errorf("got[%d].ID = %s, want %s (items=%+v)", i, got[i].ID, id, got)
		}
	}
	if got[2].XPct != 20 || got[2].YPct != 40 || got[2].XText != "20.00" || got[2].YText != "40.00" {
		t.Errorf("deduped point for entity 10 = (%s,%s) raw (%v,%v), want (20.00,40.00)", got[2].XText, got[2].YText, got[2].XPct, got[2].YPct)
	}
	if got[2].RoleLayer != "world:polestar" || got[2].Href != "/npcs/10" || got[2].Title != "Service: Zara Inn (Innkeeper)" {
		t.Errorf("item provenance/href/title mismatch: %+v", got[2])
	}

	// Cap logic: 75 distinct service NPCs capped to 60, totalDistinct stays 75.
	var many []zoneSvcRow
	for i := 1; i <= 75; i++ {
		many = append(many, zoneSvcRow{EntityID: strconv.Itoa(i), Name: "T", Subname: "Mage Trainer", RoleLayer: "world:polestar", Map: 40, X: float64(i), Y: 1})
	}
	capped, tot := zoneSvcSelect(40, many, zoneSvcCap)
	if tot != 75 || len(capped) != 60 {
		t.Fatalf("cap test total=%d len=%d, want 75 and 60", tot, len(capped))
	}
	// Numeric ID tie-break when Role and Name match: IDs 1, 10, 11... 2 sorts after 19? Numeric asc: 1, 2, 3...
	if capped[0].ID != "1" || capped[1].ID != "2" {
		t.Errorf("numeric ID sort tie-break = %s, %s, want 1, 2", capped[0].ID, capped[1].ID)
	}
}

type zoneSvcCtxKey struct{}

func zoneSvcRenderTestDetail(t *testing.T, ctx context.Context, target string) (int, string) {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/zones/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func zoneQCheckTestUIMap() *int64 { v := int64(1436); return &v }

func TestZoneQuestChecklistHandlerHTML(t *testing.T) {
	lv := int64(12)
	q := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det: &oracle2.ZoneDetail{
			ID: "40", Name: "Westfall", UIMapID: zoneQCheckTestUIMap(),
			Quests: []oracle2.ZoneQuestRow{
				{ID: "64", Title: "Ambergris", Level: &lv},
				{ID: "214", Title: `<script>alert("xss")</script>`},
				{ID: "abc", Title: "Bad ID"}, // non-numeric skipped defensively
			},
		},
	}
	// Inject an empty service provider so ShowServiceOption is true on stub too (provider capability present),
	// while also verifying default /zones/40 makes 0 service queries when provider not asked for mode.
	prov := &zoneSvcFakeProvider{}
	ctx := WithQuerier(context.Background(), q)
	ctx = WithZoneSpawnProvider(ctx, &zoneSpawnFakeProvider{})
	ctx = WithZoneServiceProvider(ctx, prov)
	code, body := zoneSvcRenderTestDetail(t, ctx, "/zones/40")
	if code != http.StatusOK {
		t.Fatalf("status=%d", code)
	}
	for _, want := range []string{
		"stored on this device only",
		`id="guide-clear"`,
		`data-section="zone-quest-checklist"`,
		"<noscript>",
		`data-quest-check-count`,
		"0 of 2 ticked",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if n := strings.Count(body, "data-quest-check="); n != 2 {
		t.Errorf("data-quest-check= count = %d, want 2", n)
	}
	if strings.Contains(body, `<script>alert("xss")</script>`) {
		t.Error("unescaped XSS quest title rendered")
	}
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`[data-section="zone-quest-checklist"]`)
	if sec.Find("input[data-quest-check]").Length() != 2 {
		t.Errorf("checklist inputs = %d, want 2 (non-numeric skipped)", sec.Find("input[data-quest-check]").Length())
	}
	cb0 := sec.Find(`input[data-quest-check="64"]`)
	if cb0.Length() != 1 || mustAttr(cb0, "id") != "zqc-64" {
		t.Errorf("checkbox zqc-64 id = %q (count %d)", mustAttr(cb0, "id"), cb0.Length())
	}
	link := sec.Find(`a[href="/quests/64"]`)
	if link.Length() != 1 || link.Text() != "Ambergris" {
		t.Errorf("quest 64 link = %d items text=%q, want Ambergris", link.Length(), link.Text())
	}
	xssLink := sec.Find(`a[href="/quests/214"]`)
	if xssLink.Length() != 1 || xssLink.Text() != `<script>alert("xss")</script>` {
		t.Errorf("escaped XSS link text round-trip = %q", xssLink.Text())
	}
	// Options include npc/object/both/none and (with provider capability) services.
	optVals := map[string]bool{}
	doc.Find(`select[name="map_layers"] option`).Each(func(_ int, s *goquery.Selection) {
		optVals[mustAttr(s, "value")] = true
	})
	for _, v := range []string{"npc", "object", "both", "none", "services"} {
		if !optVals[v] {
			t.Errorf("map_layers option value %q missing (have %v)", v, optVals)
		}
	}

	// Pure checklist helper: digits validation and 150 cap.
	var qs []QuestVM
	for i := 1; i <= 160; i++ {
		qs = append(qs, QuestVM{Href: fmt.Sprintf("/quests/%d", i), Title: "Q"})
	}
	qs = append(qs, QuestVM{Href: "/quests/evil\"x", Title: "XSS"}, QuestVM{Href: "/other/9", Title: "Wrong"})
	items, tot := zoneQCheckItems(qs)
	if tot != 160 || len(items) != zoneQCheckMaxItems {
		t.Errorf("checklist cap items=%d total=%d, want 150 and 160", len(items), tot)
	}
	if sec.Find(`[data-section="zone-service-pins"]`).Length() != 0 || doc.Find(`[data-section="zone-service-pins"]`).Length() != 0 {
		t.Error("zone-service-pins section rendered on default npc layer")
	}
}

func TestZoneServicesHandlerRenderWithProvider(t *testing.T) {
	q := setupWestfallArtFixture(t)
	prov := &zoneSvcFakeProvider{
		rows: []zoneSvcRow{
			{EntityID: "1002", Name: "Innkeeper West", Subname: "Innkeeper", RoleLayer: "world:polestar", Map: 40, X: 55.123, Y: 44.567},
			{EntityID: "1001", Name: "Flynn", Subname: "Flight Master", RoleLayer: "world:polestar", Map: 40, X: 30, Y: 40},
			{EntityID: "1003", Name: "BadGuard", Subname: "Guard", RoleLayer: "world:polestar", Map: 40, X: 10, Y: 10},
		},
	}
	baseCtx := WithQuerier(context.Background(), q)
	svcCtx := WithZoneServiceProvider(baseCtx, prov)

	code, body := zoneSvcRenderTestDetail(t, svcCtx, "/zones/40?map_layers=services")
	if code != http.StatusOK {
		t.Fatalf("status=%d body=%.200s", code, body)
	}
	if len(prov.calls) != 1 || prov.calls[0] != 40 {
		t.Errorf("service provider calls = %v, want [40]", prov.calls)
	}
	doc := semtest.ParseHTML(t, body)
	links := doc.Find("a.zone-service-pin")
	if links.Length() != 2 {
		t.Fatalf("a.zone-service-pin count = %d, want 2", links.Length())
	}
	if doc.Find("a.zone-spawn-pin").Length() != 0 {
		t.Error("map_layers=services rendered W5 zone-spawn-pin links")
	}
	if doc.Find("a.zone-pin").Length() != 1 {
		t.Errorf("base a.zone-pin count = %d, want 1 unchanged", doc.Find("a.zone-pin").Length())
	}
	// Group placement inside SVG after zoneSpawnPins component position: check g.zone-service-pins is child of svg.
	g := doc.Find("figure.zone-map svg g.zone-service-pins")
	if g.Length() != 1 || g.Find("a.zone-service-pin").Length() != 2 {
		t.Errorf("g.zone-service-pins inside svg mismatch: %d", g.Length())
	}
	// Selected option is services and option count is 5 when service provider injected.
	if got := mustAttr(doc.Find(`select[name="map_layers"] option[selected]`).First(), "value"); got != "services" {
		t.Errorf("selected option = %q, want services", got)
	}
	if opts := doc.Find(`form.bfilters select[name="map_layers"] option`); opts.Length() != 5 {
		t.Errorf("map_layers options with service provider = %d, want 5", opts.Length())
	}

	sec := doc.Find(`[data-section="zone-service-pins"]`)
	if sec.Length() != 1 {
		t.Fatalf("zone-service-pins section count = %d, want 1", sec.Length())
	}
	txt := sec.Text()
	for _, want := range []string{"world:polestar", "world:questie", "map 40.", "Service NPCs", "Showing 2 of 2 service NPCs with verified positions on this zone (1 point per NPC)"} {
		if !strings.Contains(txt, want) {
			t.Errorf("service section text missing %q; got %q", want, txt)
		}
	}
	rows := sec.Find("tbody tr")
	if rows.Length() != links.Length() {
		t.Fatalf("service tbody rows = %d, want %d", rows.Length(), links.Length())
	}
	wantTitles := []string{"Service: Flynn (Flight Master)", "Service: Innkeeper West (Innkeeper)"}
	for i := 0; i < links.Length(); i++ {
		a := links.Eq(i)
		c := a.Find("circle").First()
		for _, attr := range []string{"data-base-r", "data-base-stroke", "data-x-pct", "data-y-pct", "cx", "cy", "r"} {
			if mustAttr(c, attr) == "" {
				t.Errorf("pin %d circle missing %s", i, attr)
			}
		}
		if mustAttr(c, "fill") != "#9bd65a" {
			t.Errorf("pin circle fill = %q, want #9bd65a", mustAttr(c, "fill"))
		}
		xp, yp := mustAttr(c, "data-x-pct"), mustAttr(c, "data-y-pct")
		cells := rows.Eq(i).Find("td")
		if cells.Length() != 4 {
			t.Fatalf("row %d td count = %d, want 4", i, cells.Length())
		}
		role := mustAttr(a, "data-role")
		if cells.Eq(0).Text() != role {
			t.Errorf("row %d role cell %q != data-role %q", i, cells.Eq(0).Text(), role)
		}
		if cells.Eq(2).Text() != xp || cells.Eq(3).Text() != yp {
			t.Errorf("row %d Map x/y (%q,%q) != circle (%q,%q)", i, cells.Eq(2).Text(), cells.Eq(3).Text(), xp, yp)
		}
		href := mustAttr(a, "href")
		if cells.Eq(1).Find("a").Length() != 1 || mustAttr(cells.Eq(1).Find("a"), "href") != href {
			t.Errorf("row %d NPC link mismatch with pin href %q", i, href)
		}
		if got := a.Find("title").Text(); got != wantTitles[i] {
			t.Errorf("pin %d <title> = %q, want %q", i, got, wantTitles[i])
		}
	}

	// Ordering: Flight Master before Innkeeper by Role asc.
	if r0 := mustAttr(links.Eq(0), "data-role"); r0 != "Flight Master" {
		t.Errorf("first pin role = %q, want Flight Master", r0)
	}
	if mustAttr(links.Eq(1), "data-role") != "Innkeeper" {
		t.Errorf("second pin role = %q, want Innkeeper", mustAttr(links.Eq(1), "data-role"))
	}

	// Empty service provider: honest empty state, 0 circles, no fake table rows.
	emptyProv := &zoneSvcFakeProvider{}
	codeE, bodyE := zoneSvcRenderTestDetail(t, WithZoneServiceProvider(baseCtx, emptyProv), "/zones/40?map_layers=services")
	if codeE != http.StatusOK {
		t.Fatalf("empty status=%d", codeE)
	}
	docE := semtest.ParseHTML(t, bodyE)
	if docE.Find("a.zone-service-pin").Length() != 0 {
		t.Error("empty provider rendered service pins")
	}
	secE := docE.Find(`[data-section="zone-service-pins"]`)
	if !strings.Contains(secE.Text(), "0 service NPCs with world:questie positions on this zone") {
		t.Errorf("empty service text = %q", secE.Text())
	}
	if secE.Find("tbody tr").Length() != 0 {
		t.Error("empty service section rendered non-zero tbody rows")
	}
}
