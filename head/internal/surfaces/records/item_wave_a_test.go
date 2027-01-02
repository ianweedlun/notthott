package records

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestBuildItemStatRowsWaveA(t *testing.T) {
	vm := buildItemStatRows([]ItemStatRaw{
		{StatTypeID: 3, ValueInt: 12, SourceField: "ItemSparse.StatPercentEditor_1"},
		{StatTypeID: 4, ValueInt: 8, SourceField: "ItemSparse.StatPercentEditor_2"},
		{StatTypeID: 7, ValueInt: 20, SourceField: "ItemSparse.StatPercentEditor_0"},
		{StatTypeID: 7, ValueInt: 6, SourceField: "ItemSparse.StatPercentEditor_0"},
		{StatTypeID: 131, ValueInt: 9, SourceField: "ItemSparse.StatPercentEditor_3"},
		{StatTypeID: 87, ValueInt: 4, SourceField: "ItemSparse.StatPercentEditor_4"},
		{StatTypeID: 32, ValueInt: 0, SourceField: "ItemSparse.StatPercentEditor_5"},
	})
	if vm == nil {
		t.Fatal("buildItemStatRows returned nil")
	}
	want := []string{"+26 Stamina", "+8 Strength", "+12 Agility"}
	if len(vm.Rows) != len(want) {
		t.Fatalf("rows = %+v, want texts %v", vm.Rows, want)
	}
	for i, w := range want {
		if vm.Rows[i].Text != w {
			t.Errorf("row %d text = %q, want %q", i, vm.Rows[i].Text, w)
		}
	}
	// Provenance aggregates every type incl. unmapped, sorted by id.
	if len(vm.Provenance) != 6 {
		t.Fatalf("provenance len = %d, want 6 (%+v)", len(vm.Provenance), vm.Provenance)
	}
	found131 := false
	for _, p := range vm.Provenance {
		if p.StatTypeID == 131 && p.ValueInt == 9 {
			found131 = true
		}
		if p.StatTypeID == 7 && p.ValueInt != 26 {
			t.Errorf("provenance stamina sum = %d, want 26", p.ValueInt)
		}
	}
	if !found131 {
		t.Errorf("provenance missing unmapped 131: %+v", vm.Provenance)
	}
	if got := buildItemStatRows([]ItemStatRaw{{StatTypeID: 131, ValueInt: 3}}); got != nil {
		t.Errorf("unmapped-only stats = %+v, want nil (no visible section)", got)
	}
	if got := buildItemStatRows(nil); got != nil {
		t.Errorf("empty stats = %+v, want nil", got)
	}
}

func TestBuildItemSetBlocksWaveA(t *testing.T) {
	sets := []ItemSetRaw{
		{ID: "9", Name: "Other Set", MembersJSON: `[{"id": 1, "name": "Not Me"}]`},
		{ID: "1", Name: "", MembersJSON: `[{"id": 11729, "name": "Savage Gladiator Helm"}, {"id": 11726, "name": null}]`},
	}
	names := map[oracle2.EntityRef]string{
		{Kind: "item_set", ID: "1"}: "The Gladiator",
		{Kind: "item", ID: "11726"}: "Savage Gladiator Chain",
		{Kind: "item", ID: "11729"}: "Renamed Helm",
	}
	got := buildItemSetBlocks("11729", sets, names)
	if len(got) != 1 {
		t.Fatalf("blocks = %+v, want only set 1", got)
	}
	b := got[0]
	if b.Href != "/item-sets/1" || b.Name != "The Gladiator" {
		t.Errorf("set header = %+v", b)
	}
	if len(b.Members) != 2 || !b.Members[0].Current || b.Members[0].Name != "Renamed Helm" || b.Members[0].Href != "/items/11729" {
		t.Errorf("members = %+v", b.Members)
	}
	if b.Members[1].Current || b.Members[1].Name != "Savage Gladiator Chain" {
		t.Errorf("member 1 = %+v", b.Members[1])
	}
	if got := buildItemSetBlocks("999", sets, names); len(got) != 0 {
		t.Errorf("non-member blocks = %+v, want none", got)
	}
}

func waveAOutsideDetails(t *testing.T, html string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, html)
	// Remove details subtrees, then take remaining text.
	doc.Find("details").Remove()
	return strings.TrimSpace(doc.Text())
}

func TestItemWaveASectionsRender(t *testing.T) {
	stats := buildItemStatRows([]ItemStatRaw{
		{StatTypeID: 3, ValueInt: 12, SourceField: "ItemSparse.StatPercentEditor_1"},
		{StatTypeID: 7, ValueInt: 26, SourceField: "ItemSparse.StatPercentEditor_0"},
		{StatTypeID: 131, ValueInt: 3, SourceField: "ItemSparse.StatPercentEditor_9"},
	})
	sets := buildItemSetBlocks("11729", []ItemSetRaw{
		{ID: "1", Name: "The <Gladiator>", MembersJSON: `[{"id": 11729, "name": "Savage Gladiator Helm"}, {"id": 11726, "name": "Chain & Co"}]`},
	}, nil)

	var buf bytes.Buffer
	if err := ItemStatsSection(*stats).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if err := ItemSetSection(sets).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	outside := waveAOutsideDetails(t, html)
	for _, banned := range []string{"stat_type_id", "ItemSparse.StatPercentEditor"} {
		if strings.Contains(outside, banned) {
			t.Errorf("visible stats contain %q: %q", banned, outside)
		}
		if strings.Contains(html, banned) {
			t.Errorf("clean stats section still renders raw provenance %q in %q", banned, html)
		}
	}
	if strings.Contains(html, "Stats &amp; provenance") || strings.Contains(html, "Stats & provenance") {
		t.Errorf("clean stats section still renders provenance summary: %q", html)
	}
	for _, want := range []string{"+26 Stamina", "+12 Agility"} {
		if !strings.Contains(outside, want) {
			t.Errorf("visible stats missing %q in %q", want, outside)
		}
	}
	doc := semtest.ParseHTML(t, html)
	setLink := doc.Find(`a[href="/item-sets/1"]`)
	if setLink.Length() != 1 {
		t.Fatalf("set link count = %d", setLink.Length())
	}
	if _, has := setLink.Attr("data-notthott"); has {
		t.Errorf("item-set link must not carry data-notthott")
	}
	// Escaping: set/member names are text, never raw HTML.
	if strings.Contains(html, "<Gladiator>\"") || strings.Contains(html, "The <Gladiator>") {
		t.Errorf("set name not escaped: %q", html)
	}
	cur := doc.Find(`a[href="/items/11729"][data-notthott="item:11729"]`)
	if cur.Length() != 1 || cur.AttrOr("aria-current", "") != "page" {
		t.Errorf("current member link = %v aria=%q, want one aria-current=page", cur.Length(), cur.AttrOr("aria-current", ""))
	}
	if got := doc.Find(`a[href="/items/11726"][data-notthott="item:11726"]`).First().Text(); got != "[Chain & Co]" {
		t.Errorf("member link text = %q, want %q", got, "[Chain & Co]")
	}
}

func TestBrowseRowsCarryDataNotthottWaveA(t *testing.T) {
	vm := BrowseViewModel{
		Meta:     kindMetas["item"],
		Total:    2,
		Page:     1,
		PageSize: 50,
		Start:    1,
		End:      2,
		NextHref: "/items?page=2",
		Items: []BrowseItem{
			{ID: "11729", Name: "Savage Gladiator Helm", Href: "/items/11729"},
			{ID: "19019", Name: "Plain Item", Href: "/items/19019"},
		},
	}
	var buf bytes.Buffer
	if err := BrowseResults(vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	doc := semtest.ParseHTML(t, buf.String())
	for _, id := range []string{"11729", "19019"} {
		sel := doc.Find(`a[href="/items/` + id + `"]`)
		if sel.Length() == 0 {
			t.Fatalf("browse row link for %s missing", id)
		}
		if got := sel.AttrOr("data-notthott", ""); got != "item:"+id {
			t.Errorf("browse row %s data-notthott = %q, want %q", id, got, "item:"+id)
		}
	}
	if got := doc.Find(`a[href="/items/11729"]`).First().Text(); got != "[Savage Gladiator Helm]" {
		t.Errorf("browse row text = %q", got)
	}
	if _, has := doc.Find(`a[href="/items?page=2"]`).Attr("data-notthott"); has {
		t.Errorf("pagination link must not carry data-notthott")
	}
	// Zone/faction hrefs never gain the attribute via detailRecordLink.
	var zbuf bytes.Buffer
	q := 1
	_ = q
	if err := detailRecordLink("/zones/10", "Duskwood", nil).Render(context.Background(), &zbuf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(zbuf.String(), "data-notthott") {
		t.Errorf("zone link carries data-notthott: %q", zbuf.String())
	}
	if err := detailRecordLink("/factions/47", "Ironforge", nil).Render(context.Background(), &zbuf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(zbuf.String(), "data-notthott") {
		t.Errorf("faction link carries data-notthott: %q", zbuf.String())
	}
}

func TestItemDetailWaveAFixtureHandler(t *testing.T) {
	base := platform.NewRouter(nil, Routes())
	stats := []ItemStatRaw{{StatTypeID: 7, ValueInt: 26, SourceField: "ItemSparse.StatPercentEditor_0"}}
	sets := []ItemSetRaw{{ID: "1", Name: "The Gladiator", MembersJSON: `[{"id": 11729, "name": "Savage Gladiator Helm"}]`}}
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := WithQuerier(r.Context(), tooltipTestQuerier{})
		ctx = WithItemWaveAForTest(ctx, stats, sets)
		base.ServeHTTP(w, r.WithContext(ctx))
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items/11729", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /items/11729 status = %d body=%q", rec.Code, rec.Body.String())
	}
	html := rec.Body.String()
	if !strings.Contains(html, "+26 Stamina") {
		t.Errorf("detail page missing visible stat")
	}
	if !strings.Contains(html, `href="/item-sets/1"`) {
		t.Errorf("detail page missing item-set link")
	}
	outside := waveAOutsideDetails(t, html)
	if strings.Contains(outside, "stat_type_id") {
		t.Errorf("detail page outside details leaks stat_type_id")
	}
	_ = render.PageMeta{}
}
