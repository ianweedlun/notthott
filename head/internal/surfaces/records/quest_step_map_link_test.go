package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

func TestQuestStepMapLinks(t *testing.T) {
	q := buildQuestChainFixtureQuerier()
	q.rows["npc/288"] = nil
	q.rows["npc/266"] = nil
	q.rows["quest/4242"] = []oracle2.FieldRow{
		qcField("4242", "title", `"Fixture quest"`, "test"),
		qcField("4242", "givers", `[{"id":288,"kind":"npc"},{"id":999999,"kind":"npc"},{"id":31,"kind":"object"}]`, "test"),
		qcField("4242", "finishers", `[{"id":266,"kind":"npc"}]`, "test"),
		qcField("4242", "typed_objectives", `[{"n":1,"kind":"talk","target":288}]`, "test"),
	}
	q.stmts = append(q.stmts, qcStmt("npc", "288", "name", `"Jitters"`, "test"))
	code, doc := doQuestChainHTML(t, q, "4242")
	if code != http.StatusOK {
		t.Fatalf("quest status = %d", code)
	}
	steps := doc.Find(`section[data-section="quest-steps"]`)
	for _, want := range []struct{ step, href, name string }{
		{"pickup", "/npcs/288", "[Jitters]"},
		{"turnin", "/npcs/266", "[Marshal Dughan]"},
	} {
		row := steps.Find(`li[data-step="` + want.step + `"]`)
		name := row.Find(`a[href="` + want.href + `"]`)
		if name.Length() != 1 || name.Text() != want.name {
			t.Errorf("%s name link = %q, want %q", want.step, name.Text(), want.name)
		}
		link := name.NextFiltered(`a[data-step-map-link]`)
		if link.Text() != "Show on map" || link.AttrOr("href", "") != want.href+"#npc-locations" {
			t.Errorf("%s map sibling = (%q, %q)", want.step, link.Text(), link.AttrOr("href", ""))
		}
	}
	if got := steps.Find(`a[data-step-map-link]`).Length(); got != 2 {
		t.Errorf("got %d map links, want only the two verified NPC endpoints", got)
	}
	steps.Find("a").Each(func(_ int, a *goquery.Selection) {
		text := strings.TrimSpace(a.Text())
		if strings.Contains(text, "Show on map") && text != "Show on map" {
			t.Errorf("map label must be separate, got %q", text)
		}
	})

	code, doc = doQuestChainHTML(t, q, "4243")
	turnin := doc.Find(`section[data-section="quest-steps"] li[data-step="turnin"]`)
	if code != http.StatusOK || turnin.Length() != 1 || turnin.Find("a").Length() != 0 {
		t.Error("an empty turn-in row must not have links")
	}
}

func TestNPCLocationsAnchor(t *testing.T) {
	q := buildQuestChainFixtureQuerier()
	router := platform.NewRouter(nil, records.Routes())
	for _, kind := range []string{"npc", "object"} {
		t.Run(kind, func(t *testing.T) {
			q.rows[kind+"/288"] = []oracle2.FieldRow{{Kind: kind, EntityID: "288", Property: "name", ValueJSON: `"Fixture record"`}}
			q.stmts = append(q.stmts, qcStmt(kind+"_spawn", "288", "points", `[{"x":25.5,"y":35.25,"map":40}]`, "world:questie"))
			req := httptest.NewRequest(http.MethodGet, "/"+kind+"s/288", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req.WithContext(records.WithQuerier(req.Context(), q)))
			if rec.Code != http.StatusOK {
				t.Fatalf("record status = %d", rec.Code)
			}
			doc, err := goquery.NewDocumentFromReader(rec.Body)
			if err != nil {
				t.Fatal(err)
			}
			locs := doc.Find(`section[data-section="locations"]`)
			if locs.Length() != 1 {
				t.Fatalf("locations section count = %d, want 1", locs.Length())
			}
			if kind == "npc" && locs.Find(`circle[data-pin]`).Length() == 0 {
				t.Error("expected map pin rendered inside NPC locations section with verified points")
			}
			ids := doc.Find(`[id="npc-locations"]`)
			if kind == "npc" {
				if ids.Length() != 1 || ids.Get(0) != locs.Get(0) {
					t.Error("expected exactly one npc-locations ID, on the NPC locations section")
				}
			} else if ids.Length() != 0 {
				t.Error("npc-locations ID leaked onto a non-NPC page")
			}

			// With 0 verified points (and no vendor/interior rows), Locations omits its section/drawer.
			q.rows[kind+"/289"] = []oracle2.FieldRow{{Kind: kind, EntityID: "289", Property: "name", ValueJSON: `"Empty record"`}}
			req0 := httptest.NewRequest(http.MethodGet, "/"+kind+"s/289", nil)
			rec0 := httptest.NewRecorder()
			router.ServeHTTP(rec0, req0.WithContext(records.WithQuerier(req0.Context(), q)))
			if rec0.Code != http.StatusOK {
				t.Fatalf("0-point record status = %d", rec0.Code)
			}
			doc0, err := goquery.NewDocumentFromReader(rec0.Body)
			if err != nil {
				t.Fatal(err)
			}
			if doc0.Find(`section[data-section="locations"]`).Length() != 0 || doc0.Find(`[id="npc-locations"]`).Length() != 0 {
				t.Error("0-point record must not render empty Locations section")
			}
		})
	}
}
