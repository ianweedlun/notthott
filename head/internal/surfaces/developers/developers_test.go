package developers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func renderDevelopersHTML(t *testing.T) string {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/developers", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /developers status = %d, want 200", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
	return rec.Body.String()
}

func TestDevelopersRouteContract(t *testing.T) {
	rts := Routes()
	if len(rts) != 1 {
		t.Fatalf("Routes() count = %d, want 1", len(rts))
	}
	if rts[0].Method != http.MethodGet || rts[0].Pattern != "/developers" {
		t.Fatalf("route = %s %s, want GET /developers", rts[0].Method, rts[0].Pattern)
	}
	if strings.HasPrefix(rts[0].Pattern, "/api/v1") {
		t.Fatalf("HTML route must not mount under /api/v1: %s", rts[0].Pattern)
	}
}

func TestDevelopersPageHermetic(t *testing.T) {
	body := renderDevelopersHTML(t)
	for _, want := range []string{
		"Developer &amp; API guide",
		"Free and keyless",
		`href="/api/v1/openapi.json"`,
		`href="/coverage"`,
		`href="/ask"`,
		"https://github.com/ianweedlun/notthott",
		"https://github.com/LudiusMaximus/InFlight",
		"https://github.com/Questie/QuestieDB",
		buildVersion,
		"Access-Control-Allow-Origin: *",
		"Endpoint",
		"What it returns",
		"Example URL",
		"overflow-x-auto",
		"reprohash",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered page missing %q", want)
		}
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	rows := doc.Find("table tbody tr")
	if rows.Length() != len(endpointDirectory) {
		t.Fatalf("table rows = %d, want %d", rows.Length(), len(endpointDirectory))
	}
	if n := rows.Length(); n < 18 || n > 25 {
		t.Fatalf("endpoint row count = %d, want 18..25", n)
	}
	seenExample := map[string]bool{}
	rows.Each(func(_ int, s *goquery.Selection) {
		ths := s.Find("th, td")
		if ths.Length() != 3 {
			t.Errorf("row cell count = %d, want 3", ths.Length())
		}
		href, ok := s.Find("td").Eq(2).Find("a").Attr("href")
		if !ok || !strings.HasPrefix(href, "/api/v1/") {
			t.Errorf("example cell link href = %q", href)
		}
		seenExample[href] = true
	})
	for _, ep := range endpointDirectory {
		if !seenExample[ep.Example] {
			t.Errorf("missing example link %s", ep.Example)
		}
	}

	// Parallel-slice collection routes must not be presented as live <a href> links.
	doc.Find("a").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		switch href {
		case "/api/v1/spells", "/api/v1/item-sets", "/api/v1/events", "/api/v1/developers":
			t.Errorf("planned/unmounted path listed as live link: %s", href)
		}
	})

	counts := semtest.MeasureHTML(body)
	t.Logf("density reading words=%d dom=%d", counts.Reading, counts.DOM)
	if counts.Reading > 1600 {
		t.Errorf("page reading word count %d exceeds 1600", counts.Reading)
	}
}

func TestDevelopersPaginationMatchesOpenAPI(t *testing.T) {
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
	paramMax := func(path, name string) float64 {
		t.Helper()
		op, ok := spec.Paths[path]["get"]
		if !ok {
			t.Fatalf("OpenAPI missing GET %s", path)
		}
		for _, p := range op.Parameters {
			if p.In == "query" && p.Name == name && p.Schema.Maximum != nil {
				return *p.Schema.Maximum
			}
		}
		t.Fatalf("OpenAPI missing maximum for %s %s", path, name)
		return 0
	}
	psMaxima := map[float64]bool{}
	for p := range spec.Paths {
		if op, ok := spec.Paths[p]["get"]; ok {
			for _, prm := range op.Parameters {
				if prm.In == "query" && prm.Name == "page_size" && prm.Schema.Maximum != nil {
					psMaxima[*prm.Schema.Maximum] = true
				}
			}
		}
	}
	if len(psMaxima) != 2 || !psMaxima[100] || !psMaxima[200] {
		t.Fatalf("page_size maxima in OpenAPI = %v, want {100, 200}", psMaxima)
	}
	if got := paramMax("/api/v1/search", "limit"); got != 20 {
		t.Fatalf("search limit maximum = %v, want 20", got)
	}
	if got := paramMax("/api/v1/mounts", "limit"); got != 500 {
		t.Fatalf("mounts limit maximum = %v, want 500", got)
	}
	if got := paramMax("/api/v1/travel/flights", "limit"); got != 200 {
		t.Fatalf("travel/flights limit maximum = %v, want 200", got)
	}
	body := renderDevelopersHTML(t)
	for _, want := range []string{"default 50", "maximum is <strong>100</strong>", "<strong>200</strong>", "maximum <strong>20</strong>", "maximum <strong>500</strong>"} {
		if !strings.Contains(body, want) {
			t.Errorf("pagination copy missing %q", want)
		}
	}
}

func TestDevelopersLiveLinks(t *testing.T) {
	if gatekit.LiveDSN() == "" {
		t.Skip("NOTTHOTT_DSN / DATABASE_URL / DSN not set; skipping live gate")
	}
	base := gatekit.StartServer(t)
	client := &http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	get := func(path string) (int, http.Header, string) {
		t.Helper()
		res, err := client.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		return res.StatusCode, res.Header, string(data)
	}

	status, hdr, body := get("/developers")
	if status != http.StatusOK || !strings.Contains(hdr.Get("Content-Type"), "text/html") {
		t.Fatalf("/developers = %d %q, want 200 text/html", status, hdr.Get("Content-Type"))
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse /developers: %v", err)
	}
	uniq := map[string]bool{}
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if strings.HasPrefix(href, "/") {
			uniq[href] = true
		}
	})
	if len(uniq) < 40 {
		t.Fatalf("unique internal links found = %d, want >= 40", len(uniq))
	}
	links := make([]string, 0, len(uniq))
	for h := range uniq {
		links = append(links, h)
	}
	sort.Strings(links)
	for _, href := range links {
		code, _, _ := get(href)
		if code != http.StatusOK {
			t.Errorf("internal link %s returned %d, want 200", href, code)
		}
	}
	t.Logf("checked %d unique internal links -> all HTTP 200", len(links))

	for path, want := range map[string]int{
		"/api/v1/items?quality=abc":            http.StatusBadRequest,
		"/api/v1/search?q=Frostbolt&limit=100": http.StatusBadRequest,
		"/api/v1/items/999999999":              http.StatusNotFound,
		"/api/v1/developers":                   http.StatusNotFound,
	} {
		code, _, _ := get(path)
		if code != want {
			t.Errorf("GET %s = %d, want %d", path, code, want)
		}
	}
	_, mhdr, _ := get("/api/v1/manifest")
	if got := mhdr.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("manifest Access-Control-Allow-Origin = %q, want *", got)
	}
}
