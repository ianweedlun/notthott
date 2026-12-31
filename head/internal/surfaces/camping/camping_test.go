package camping

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

type stubQuerier struct {
	objects    []CampingObject
	links      []StationLink
	items      map[string]ItemInfo
	spells     map[string]string
	objPresent bool
	stPresent  bool
}

func (s stubQuerier) TablesPresent(ctx context.Context) (bool, bool, error) {
	return s.objPresent, s.stPresent, nil
}
func (s stubQuerier) CampingObjects(ctx context.Context) ([]CampingObject, error) {
	return s.objects, nil
}
func (s stubQuerier) StationLinks(ctx context.Context) ([]StationLink, error) { return s.links, nil }
func (s stubQuerier) ItemNamesIcons(ctx context.Context, ids []string) (map[string]ItemInfo, error) {
	out := map[string]ItemInfo{}
	for _, id := range ids {
		if v, ok := s.items[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (s stubQuerier) SpellNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if v, ok := s.spells[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func i64(v int64) *int64 { return &v }

const fixtureCommit = "6d12ea17559a5cc282dda002a30846e5e505c62a"
const fixtureSource = "annot:oneforall-camping"

func fixture() stubQuerier {
	return stubQuerier{
		objPresent: true,
		stPresent:  true,
		objects: []CampingObject{
			{
				ItemID: 279956, Profession: "alchemy", SkillRequired: i64(20),
				EffectText: "Restores mana at a well you place outdoors.",
				Reagents: []Reagent{
					{ItemID: i64(12345), Name: "Crystal Vial", Count: 1},
					{ItemID: nil, Name: "Primal Mana", Count: 2},
				},
				Source: fixtureSource, SourceCommit: fixtureCommit, SourceLicense: "GPL-3.0-or-later",
			},
			{
				ItemID: 279978, Profession: "Leatherworking", SkillRequired: i64(10),
				EffectText: "Pitch a sturdy camp tent.",
				Reagents:   []Reagent{{ItemID: i64(2318), Name: "Rugged Leather", Count: 3}},
				Source:     fixtureSource, SourceCommit: fixtureCommit, SourceLicense: "GPL-3.0-or-later",
			},
			{
				ItemID: 300001, Profession: "Alchemy", SkillRequired: i64(5),
				EffectText: "A small camp kit.",
				Reagents:   []Reagent{{ItemID: nil, Name: "Empty Vial", Count: 1}},
				Source:     fixtureSource, SourceCommit: fixtureCommit, SourceLicense: "GPL-3.0-or-later",
			},
			{
				// No canonical name lookup: fallback "Item 300002" must still link.
				ItemID: 300002, Profession: "Blacksmithing", SkillRequired: i64(25),
				EffectText: "A portable forge.",
				Source:     fixtureSource, SourceCommit: fixtureCommit, SourceLicense: "GPL-3.0-or-later",
			},
		},
		links: []StationLink{
			{RecipeSpellID: 102, StationName: "Sewing Machine", Source: fixtureSource, SourceCommit: fixtureCommit},
			{RecipeSpellID: 101, StationName: "Sewing Machine", Source: fixtureSource, SourceCommit: fixtureCommit},
			{RecipeSpellID: 201, StationName: "Master Forge", Source: fixtureSource, SourceCommit: fixtureCommit},
			{RecipeSpellID: 999, StationName: "Sewing Machine", Source: fixtureSource, SourceCommit: fixtureCommit},
		},
		items: map[string]ItemInfo{
			"279956": {Name: "Mana Well", IconID: 135760},
			"279978": {Name: "Camp Tent", IconID: 135761},
			"300001": {Name: "Camp Kit", IconID: 0},
			"12345":  {Name: "Crystal Vial", IconID: 135762},
			"2318":   {Name: "Rugged Leather", IconID: 135763},
		},
		spells: map[string]string{
			"101": "Bobbin Weave",
			"102": "Silk Garment",
			"201": "Masterwork Blade",
			// 999 intentionally missing: must be skipped, never blank link.
		},
	}
}

func serve(t *testing.T, q Querier, target string) (int, string) {
	t.Helper()
	handler := Routes()[0].Handler
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if q != nil {
		req = req.WithContext(WithQuerier(req.Context(), q))
	}
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec.Code, rec.Body.String()
}

func TestRoutesSignature(t *testing.T) {
	r := Routes()
	if len(r) != 1 {
		t.Fatalf("want 1 route, got %d", len(r))
	}
	if r[0].Method != http.MethodGet || r[0].Pattern != "/camping" || r[0].Handler == nil {
		t.Fatalf("bad route: %+v", r[0])
	}
}

func TestNormalizeProfession(t *testing.T) {
	cases := map[string]string{
		"alchemy":          "Alchemy",
		"ALCHEMY":          "Alchemy",
		"  Blacksmithing ": "Blacksmithing",
		"leatherworking":   "Leatherworking",
		"":                 "",
	}
	for in, want := range cases {
		if got := normalizeProfession(in); got != want {
			t.Errorf("normalizeProfession(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseReagentsNullVsInt(t *testing.T) {
	raw := []byte(`[{"item_id":12345,"name":"Crystal Vial","count":1},{"item_id":null,"name":"Primal Mana","count":2}]`)
	got, err := parseReagents(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 reagents, got %d", len(got))
	}
	if got[0].ItemID == nil || *got[0].ItemID != 12345 {
		t.Errorf("first item_id wrong: %v", got[0].ItemID)
	}
	if got[1].ItemID != nil {
		t.Errorf("second item_id must be nil, got %d", *got[1].ItemID)
	}
	if got[1].Name != "Primal Mana" || got[1].Count != 2 {
		t.Errorf("second reagent wrong: %+v", got[1])
	}
	if _, err := parseReagents(nil); err != nil {
		t.Errorf("nil raw: %v", err)
	}
}

func TestIconSidecarPresent(t *testing.T) {
	SetIconDir("")
	t.Cleanup(func() { SetIconDir("") })
	if !iconSidecarPresent(135760) {
		t.Error("empty dir: positive id must be present (hermetic)")
	}
	if iconSidecarPresent(0) || iconSidecarPresent(-1) {
		t.Error("non-positive must be absent")
	}
	dir := t.TempDir()
	SetIconDir(dir)
	if iconSidecarPresent(135760) {
		t.Error("missing PNG must be absent")
	}
	if err := os.WriteFile(filepath.Join(dir, "135760.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !iconSidecarPresent(135760) {
		t.Error("existing PNG must be present")
	}
}

func TestNilPoolNotLoaded200(t *testing.T) {
	SetIconDir("")
	code, body := serve(t, nil, "/camping")
	if code != http.StatusOK {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(body, "Camping data is not loaded yet.") {
		t.Error("missing not-loaded message")
	}
}

func TestMissingTablesNotLoaded200(t *testing.T) {
	SetIconDir("")
	q := fixture()
	q.objPresent, q.stPresent = false, false
	code, body := serve(t, q, "/camping")
	if code != http.StatusOK || !strings.Contains(body, "Camping data is not loaded yet.") {
		t.Fatalf("code=%d bodyHasMsg=%v", code, strings.Contains(body, "Camping data is not loaded yet."))
	}
}

func TestPopulatedPage(t *testing.T) {
	SetIconDir("")
	code, body := serve(t, fixture(), "/camping")
	if code != http.StatusOK {
		t.Fatalf("code=%d", code)
	}
	for _, want := range []string{
		`href="/items/279956" data-notthott="item:279956">[Mana Well]`,
		`href="/items/279978" data-notthott="item:279978">[Camp Tent]`,
		`href="/items/12345" data-notthott="item:12345">[Crystal Vial]`,
		"2x Primal Mana",
		"Requires skill 20",
		"Sewing Machine (3 recipes)",
		"Master Forge (1 recipes)",
		"Camping object data from OneForAll - Forever (GPL-3.0-or-later).",
		// Fallback name still linked.
		`href="/items/300002" data-notthott="item:300002">[Item 300002]`,
		"/camping?profession=Alchemy",
		"/camping?station=Sewing+Machine",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, `href="/items/0"`) || strings.Contains(body, "[Primal Mana]") {
		t.Error("null reagent must render plain text, not a link")
	}
	if strings.Contains(body, `href="#"`) {
		t.Error("href=# found")
	}
	if strings.Count(strings.ToLower(body), "wowhead") != 0 {
		t.Error("wowhead found")
	}
	// Icon only for Camp Kit has icon 0: no /icons/0.png.
	if strings.Contains(body, "/icons/0.png") {
		t.Error("icon 0 emitted")
	}
	if !strings.Contains(body, "/icons/135760.png") {
		t.Error("mana well icon missing")
	}
	// Skill sort within Alchemy: Camp Kit (5) before Mana Well (20).
	if strings.Index(body, "[Camp Kit]") > strings.Index(body, "[Mana Well]") {
		t.Error("objects not sorted by skill ascending")
	}
}

func TestProfessionFilter(t *testing.T) {
	SetIconDir("")
	code, body := serve(t, fixture(), "/camping?profession=alchemy")
	if code != http.StatusOK {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(body, "[Mana Well]") {
		t.Error("alchemy filter lost Mana Well")
	}
	if strings.Contains(body, "[Camp Tent]") {
		t.Error("alchemy filter leaked Leatherworking object")
	}
}

func TestStationFilter(t *testing.T) {
	SetIconDir("")
	code, body := serve(t, fixture(), "/camping?station=Sewing+Machine")
	if code != http.StatusOK {
		t.Fatalf("code=%d", code)
	}
	for _, want := range []string{
		"Recipes requiring Sewing Machine",
		`href="/spells/101" data-notthott="spell:101">[Bobbin Weave]`,
		`href="/spells/102" data-notthott="spell:102">[Silk Garment]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, "[Masterwork Blade]") {
		t.Error("station filter leaked other-station recipe")
	}
	if strings.Contains(body, "/spells/999") {
		t.Error("unnamed recipe must be skipped, never blank link")
	}
	// Alphabetical by spell name.
	if strings.Index(body, "[Bobbin Weave]") > strings.Index(body, "[Silk Garment]") {
		t.Error("recipes not sorted alphabetically")
	}
}

func TestRawTagsOnlyInDetailsAndHooks(t *testing.T) {
	SetIconDir("")
	_, body := serve(t, fixture(), "/camping?station=Sewing+Machine")
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	// Text outside any <details>.
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(body))
	doc2.Find("details").Remove()
	outside := doc2.Text()
	// HTML outside details: re-serialize without details.
	htmlOutside, _ := doc2.Html()
	for _, raw := range []string{fixtureSource, fixtureCommit} {
		if strings.Contains(outside, raw) || strings.Contains(htmlOutside, raw) {
			t.Errorf("raw %q appears outside <details>", raw)
		}
		if !strings.Contains(body, raw) {
			t.Errorf("raw %q missing inside details", raw)
		}
	}
	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Error("wowhead anywhere")
	}
	doc.Find("[data-notthott]").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("data-notthott")
		ok := false
		for _, p := range []string{"item:", "spell:", "quest:", "npc:"} {
			if strings.HasPrefix(v, p) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("bad data-notthott %q", v)
		}
	})
	doc.Find(`a[href="#"]`).Each(func(_ int, _ *goquery.Selection) {
		t.Error("href=# found")
	})
}
