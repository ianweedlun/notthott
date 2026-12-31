package developers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestDevelopersCopyMatchesLiveAPITruth(t *testing.T) {
	body := renderDevelopersHTML(t)

	for _, banned := range []string{
		"are being added in a parallel slice",
		"and are not listed as live",
		"allow GET, HEAD",
		"allow <code>GET, HEAD</code>",
	} {
		if strings.Contains(body, banned) {
			t.Errorf("rendered page still contains stale phrase %q", banned)
		}
	}
	for _, want := range []string{
		"Access-Control-Allow-Origin: *",
		"maximum is <strong>100</strong>",
		"<strong>200</strong>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered page missing %q", want)
		}
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		switch href {
		case "/api/v1/spells", "/api/v1/item-sets", "/api/v1/events", "/api/v1/developers":
			t.Errorf("non-directory path rendered as live link: %s", href)
		}
	})

	var vendorRow string
	doc.Find("table tbody tr").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Find("td").Eq(0).Text()) == "/api/v1/vendors" {
			vendorRow = s.Text()
		}
	})
	if vendorRow == "" {
		t.Fatal("endpoint directory missing /api/v1/vendors row")
	}
	if strings.Contains(vendorRow, "up to 200") {
		t.Errorf("/api/v1/vendors row still claims up to 200: %q", strings.TrimSpace(vendorRow))
	}
	if !strings.Contains(vendorRow, "up to 100") {
		t.Errorf("/api/v1/vendors row missing up to 100: %q", strings.TrimSpace(vendorRow))
	}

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
				} `json:"schema"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("parse openapi.json: %v", err)
	}
	pageSizeMax := func(path string) float64 {
		t.Helper()
		op, ok := spec.Paths[path]["get"]
		if !ok {
			t.Fatalf("OpenAPI missing GET %s", path)
		}
		for _, p := range op.Parameters {
			if p.In == "query" && p.Name == "page_size" && p.Schema.Maximum != nil {
				return *p.Schema.Maximum
			}
		}
		t.Fatalf("OpenAPI missing page_size maximum for %s", path)
		return 0
	}
	if got := pageSizeMax("/api/v1/vendors"); got != 100 {
		t.Errorf("OpenAPI /api/v1/vendors page_size maximum = %v, want 100", got)
	}
	for _, path := range []string{"/api/v1/trainers", "/api/v1/trainers/in_place"} {
		if got := pageSizeMax(path); got != 200 {
			t.Errorf("OpenAPI %s page_size maximum = %v, want 200", path, got)
		}
	}
}
