package developers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestDevelopersPaginationTruth(t *testing.T) {
	body := renderDevelopersHTML(t)

	for _, want := range []string{
		"default 50",
		"maximum is <strong>100</strong>",
		"<strong>200</strong>",
		"maximum <strong>20</strong>",
		"maximum <strong>500</strong>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered page missing pinned literal %q", want)
		}
	}
	for _, banned := range []string{
		"are being added in a parallel slice",
		"and are not listed as live",
		"allow GET, HEAD",
		"allow <code>GET, HEAD</code>",
	} {
		if strings.Contains(body, banned) {
			t.Errorf("rendered page contains banned phrase %q", banned)
		}
	}
	for _, want := range []string{
		"factions/{factionId}/quests",
		"diff/{kind}",
		"item-sets",
		"spells",
		"page_size of 25",
		"/api/v1/corrections",
		"log_kind",
		"invalid_param",
		"invalid_page_size",
		"invalid_filters",
		"limit_exceeds_max",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered page missing new truth string %q", want)
		}
	}
	// events must appear in the limit/max-500 context, not only elsewhere.
	if !strings.Contains(body, "pet-families and events maximum <strong>500</strong>") {
		t.Errorf("rendered page missing events in max-500 limit context")
	}
	if !strings.Contains(body, "offset</code> default 0 also applies to mounts, titles, pet-families and events") {
		t.Errorf("rendered page missing offset-default-0 clause for mounts/titles/pet-families/events")
	}
	// item-sets/spells must appear in the max-100 page_size list context.
	if !strings.Contains(body, "data-releases, spells, item-sets, diff/{kind} and factions/{factionId}/quests") {
		t.Errorf("rendered page missing extended max-100 page_size list")
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		switch href {
		case "/api/v1/spells", "/api/v1/item-sets", "/api/v1/events", "/api/v1/developers":
			t.Errorf("banned live link rendered as <a href>: %s", href)
		}
		if href == "/api/v1/corrections" {
			t.Errorf("/api/v1/corrections must be plain <code> text, not a live link")
		}
	})

	// Cross-check the newly claimed numbers against the embedded OpenAPI spec.
	raw, err := os.ReadFile(filepath.Join("..", "apiv1", "openapi.json"))
	if err != nil {
		t.Fatalf("read apiv1 openapi.json: %v", err)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name   string `json:"name"`
				In     string `json:"in"`
				Schema struct {
					Maximum *float64 `json:"maximum"`
					Default any      `json:"default"`
				} `json:"schema"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("parse openapi.json: %v", err)
	}
	param := func(path, name string) (max *float64, def any, ok bool) {
		op, exists := spec.Paths[path]["get"]
		if !exists {
			return nil, nil, false
		}
		for _, p := range op.Parameters {
			if p.In == "query" && p.Name == name {
				return p.Schema.Maximum, p.Schema.Default, true
			}
		}
		return nil, nil, false
	}
	for _, path := range []string{
		"/api/v1/items", "/api/v1/quests", "/api/v1/reputation", "/api/v1/vendors",
		"/api/v1/data-releases", "/api/v1/spells", "/api/v1/item-sets",
		"/api/v1/diff/{kind}", "/api/v1/factions/{factionId}/quests",
	} {
		max, _, ok := param(path, "page_size")
		if !ok || max == nil || *max != 100 {
			t.Errorf("%s page_size maximum = %v (ok=%v), want 100", path, max, ok)
		}
	}
	for _, path := range []string{"/api/v1/trainers", "/api/v1/trainers/in_place"} {
		max, _, ok := param(path, "page_size")
		if !ok || max == nil || *max != 200 {
			t.Errorf("%s page_size maximum = %v (ok=%v), want 200", path, max, ok)
		}
	}
	for _, path := range []string{"/api/v1/mounts", "/api/v1/titles", "/api/v1/pet-families", "/api/v1/events"} {
		max, _, ok := param(path, "limit")
		if !ok || max == nil || *max != 500 {
			t.Errorf("%s limit maximum = %v (ok=%v), want 500", path, max, ok)
		}
		_, def, ok := param(path, "offset")
		if !ok || def != float64(0) {
			t.Errorf("%s offset default = %v (ok=%v), want 0", path, def, ok)
		}
	}
	// corrections: no page_size parameter at all (fixed 25); page + log_kind only.
	if _, _, ok := param("/api/v1/corrections", "page_size"); ok {
		t.Errorf("/api/v1/corrections unexpectedly declares a page_size parameter")
	}
	if _, _, ok := param("/api/v1/corrections", "log_kind"); !ok {
		t.Errorf("/api/v1/corrections missing log_kind parameter")
	}
}
