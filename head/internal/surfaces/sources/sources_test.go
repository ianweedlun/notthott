package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
)

type stubQuerier struct {
	present bool
	sources []SourceRow
	snaps   []SnapshotRow
	stats   []StatRow
	confN   int64
	confOK  bool
	confErr error
	confs   []ConflictRow
}

func (s stubQuerier) TablesPresent(context.Context) (bool, error)  { return s.present, nil }
func (s stubQuerier) Sources(context.Context) ([]SourceRow, error) { return s.sources, nil }
func (s stubQuerier) Snapshots(context.Context) ([]SnapshotRow, error) {
	return s.snaps, nil
}
func (s stubQuerier) Stats(context.Context) ([]StatRow, error) { return s.stats, nil }
func (s stubQuerier) ConflictCount(context.Context) (int64, bool, error) {
	return s.confN, s.confOK, s.confErr
}
func (s stubQuerier) ConflictDetails(context.Context) ([]ConflictRow, error) {
	return s.confs, nil
}

func serveSources(t *testing.T, q Querier) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	r := chi.NewRouter()
	for _, rt := range Routes() {
		r.Method(rt.Method, rt.Pattern, rt.Handler)
	}
	ctx := context.Background()
	if q != nil {
		ctx = WithQuerier(ctx, q)
	}
	req := httptest.NewRequest(http.MethodGet, "/sources", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	return rec, doc
}

func outsideDetailsSrc(t *testing.T, body string) string {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	doc.Find("script, style, noscript, template, details, svg").Remove()
	if m := doc.Find("main"); m.Length() > 0 {
		return m.Text()
	}
	return doc.Text()
}

func TestSourcesRouteContract(t *testing.T) {
	rts := Routes()
	if len(rts) != 1 || rts[0].Method != http.MethodGet || rts[0].Pattern != "/sources" {
		t.Fatalf("Routes() = %+v, want one GET /sources", rts)
	}
}

func TestSourcesTablesAbsentEmptyState(t *testing.T) {
	rec, _ := serveSources(t, stubQuerier{present: false})
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200 (never 500 on missing tables)", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "The source ledger has not been populated yet.") {
		t.Errorf("empty-state panel missing")
	}
	if !strings.Contains(body, "provenance-first") {
		t.Errorf("empty-state description missing")
	}
	// Nil querier / no pool behaves the same.
	rec2, _ := serveSources(t, nil)
	if rec2.Code != 200 || !strings.Contains(rec2.Body.String(), "The source ledger has not been populated yet.") {
		t.Fatalf("nil-querier path status=%d body=%q", rec2.Code, rec2.Body.String()[:200])
	}
	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Errorf("wowhead present in empty page")
	}
	if strings.Contains(body, `href="#"`) {
		t.Errorf("placeholder href present")
	}
}

func populatedStub() stubQuerier {
	return stubQuerier{
		present: true,
		sources: []SourceRow{
			{
				OriginKey: "whatitdrops-drop-tables", OriginFamily: "drop-tables",
				Name: "WhatItDrops (Forever loot)", LicenseSPDX: "CC-BY-SA-4.0",
				AttributionText: "annot:whatitdrops Drop Tables contributors (CC BY-SA 4.0) full verbatim credit",
				RepoURL:         "https://github.com/SokratisV/WhatItDrops", TrustTier: "community_measured",
			},
			{
				OriginKey: "foreverdb-quest-rates", OriginFamily: "foreverdb",
				Name: "ForeverDB quest rates", LicenseSPDX: "GPL-3.0",
				AttributionText: "Data from ForeverDB.net (https://foreverdb.net)",
				RepoURL:         "https://example.invalid/not-a-link-check", TrustTier: "community_measured",
			},
			{
				OriginKey: "bad-source", OriginFamily: "misc",
				Name: "annot:weird Raw Source", LicenseSPDX: "MIT",
				AttributionText: "some raw attribution", RepoURL: "http://wowhead.example/x",
			},
		},
		snaps: []SnapshotRow{
			{OriginKey: "whatitdrops-drop-tables", SourceCommit: "c57f44bf9a47983972a80bf13f4d543580f7940d", ClientBuild: "1.60.1.71619", FilePath: "WhatItDrops/Data/Forever/x.lua", FileSHA256: "abc123", RowCount: 42},
			{OriginKey: "whatitdrops-drop-tables", SourceCommit: "c57f44bf9a47983972a80bf13f4d543580f7940d", ClientBuild: "1.60.1.71619", FilePath: "WhatItDrops/Data/Forever/y.lua", FileSHA256: "def456", RowCount: 8},
		},
		stats: []StatRow{
			{Metric: "interior_floor_count", ValueNum: 24},
			{Metric: "dondata_zero_prior_item_source_items", ValueNum: 202},
			{Metric: "spell_trigger_canonical_count", ValueNum: 77},
			{Metric: "totally_unknown_metric_xyz", ValueNum: 5},
		},
		confN: 3, confOK: true,
		confs: []ConflictRow{
			{Kind: "item", EntityID: "2589", Property: "dropped_by", ValueJSON: `{"npcs":[]}`, OriginKey: "whatitdrops-drop-tables", Rank: "preferred"},
			{Kind: "weirdkind", EntityID: "999", Property: "some_field", ValueJSON: `1`, OriginKey: "bad-source", Rank: "normal"},
		},
	}
}

func TestSourcesPopulatedPage(t *testing.T) {
	rec, doc := serveSources(t, populatedStub())
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	visible := outsideDetailsSrc(t, body)

	for _, want := range []string{
		"Sources &amp; provenance",
		"Every upstream source behind Notthott's facts, with its license, pinned version, and coverage.",
		"WhatItDrops (Forever loot)",
		"CC-BY-SA-4.0",
		"2 pinned files",
		"50 records archived",
		"Data from ForeverDB.net (https://foreverdb.net)",
		"Dungeon floor maps",
		"Quest items gaining their first drop source",
		"Item spell effect links",
		"Cross-source differences currently tracked:",
	} {
		if !strings.Contains(body, want) && !strings.Contains(visible, want) {
			t.Errorf("populated page missing %q", want)
		}
	}
	// Repo link rendered cleanly for the legit https source.
	if !strings.Contains(body, `href="https://github.com/SokratisV/WhatItDrops"`) {
		t.Errorf("clean repo link missing")
	}
	if !strings.Contains(body, `rel="noopener noreferrer"`) {
		t.Errorf("repo link must carry noopener noreferrer")
	}
	// Bad repo URL (http + forbidden host substring) never linked.
	if strings.Contains(body, "wowhead") {
		t.Errorf("forbidden substring present in populated page")
	}
	for _, bad := range []string{"whatitdrops-drop-tables", "totally_unknown_metric_xyz", "annot:", "bad-source"} {
		if strings.Contains(visible, bad) {
			t.Errorf("raw string %q visible outside <details>: %q", bad, visible)
		}
	}
	// Raw values remain verbatim inside drawers.
	detailsText := ""
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		detailsText += s.Text() + "\n"
	})
	for _, want := range []string{"whatitdrops-drop-tables", "drop-tables", "totally_unknown_metric_xyz",
		"c57f44bf9a47983972a80bf13f4d543580f7940d", "WhatItDrops/Data/Forever/x.lua", "abc123"} {
		if !strings.Contains(detailsText, want) {
			t.Errorf("raw value %q missing inside <details>", want)
		}
	}
	// Conflict preview: known kinds link, weird kinds do not fabricate a route.
	if !strings.Contains(body, `href="/items/2589"`) {
		t.Errorf("item conflict record link missing")
	}
	if strings.Contains(body, `href="/weirdkind/`+"999\"") {
		t.Errorf("weird kind must not fabricate a record link")
	}
	if !strings.Contains(visible, "Dropped by") {
		t.Errorf("humanized conflict field missing outside drawer: %q", visible)
	}
	if strings.Contains(body, `href="#"`) {
		t.Errorf("placeholder href present")
	}
}

func TestSourcesConflictErrorIsClean(t *testing.T) {
	q := populatedStub()
	q.confErr = errors.New("internal sql detail should never surface")
	rec, _ := serveSources(t, q)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Checking source agreement") {
		t.Errorf("clean checking line missing on conflict error")
	}
	if strings.Contains(body, "internal sql detail") {
		t.Errorf("SQL error leaked to user")
	}
}

func TestCleanHelpers(t *testing.T) {
	if got := cleanDisplayName("annot:weird Raw Source"); got != "Raw Source" {
		t.Errorf("cleanDisplayName = %q", got)
	}
	if got := cleanRepoURL("https://github.com/x/y"); got == "" {
		t.Errorf("clean https repo URL rejected")
	}
	if got := cleanRepoURL("http://github.com/x/y"); got != "" {
		t.Errorf("non-https repo URL kept: %q", got)
	}
	if got := recordHref("spell", "116"); got != "/spells/116" {
		t.Errorf("recordHref spell = %q", got)
	}
	if got := recordHref("mount", "5"); got != "" {
		t.Errorf("unsupported kind href = %q", got)
	}
}
