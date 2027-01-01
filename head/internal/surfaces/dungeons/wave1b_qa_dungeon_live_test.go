package dungeons_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
	"github.com/ianweedlun/notthott/head/internal/surfaces/dungeons"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWave1BQADungeon36OrderAndParityLive(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live RO dungeon QA test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect RO pool: %v", err)
	}
	defer pool.Close()

	ok, err := oracle2.QueryEntityExists(ctx, pool, "dungeon", "36")
	if err != nil || !ok {
		t.Skip("dungeon 36 not in DB (fixture); skipping")
	}

	inner := platform.NewRouter(nil, dungeons.Routes(), apiv1.Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner.ServeHTTP(w, r.WithContext(platform.WithPool(r.Context(), pool)))
	})
	get := func(path string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	hcode, hbody := get("/dungeons/36")
	if hcode != http.StatusOK {
		t.Fatalf("/dungeons/36 status = %d", hcode)
	}
	if strings.Contains(strings.ToLower(hbody), "wowhead") {
		t.Errorf("dungeon HTML contains forbidden brand string")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(hbody))
	if err != nil {
		t.Fatal(err)
	}
	sec := doc.Find(`section[aria-labelledby="loot-sources-heading"]`)
	caption := strings.TrimSpace(sec.Find("p.rmeta").Text())
	m := regexp.MustCompile(`Showing (\d+) of (\d+) item-source links`).FindStringSubmatch(caption)
	if len(m) != 3 {
		t.Fatalf("dungeon caption did not match 'Showing X of Y item-source links': %q", caption)
	}
	shown, _ := strconv.Atoi(m[1])
	htmlTotal, _ := strconv.Atoi(m[2])

	type htmlRow struct {
		itemID   string
		linkText string
		chance   string
	}
	var hrows []htmlRow
	sec.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
		a := tr.Find("td").First().Find(`a[href^='/items/']`).First()
		href, _ := a.Attr("href")
		hrows = append(hrows, htmlRow{
			itemID:   strings.TrimPrefix(href, "/items/"),
			linkText: strings.TrimSpace(a.Text()),
			chance:   strings.TrimSpace(tr.Find("td").Eq(2).Text()),
		})
	})

	acode, abody := get("/api/v1/dungeons/36")
	if acode != http.StatusOK {
		t.Fatalf("/api/v1/dungeons/36 status = %d", acode)
	}
	if strings.Contains(strings.ToLower(abody), "wowhead") {
		t.Errorf("dungeon API JSON contains forbidden brand string")
	}
	var aj struct {
		Fields struct {
			LootSources      []map[string]any `json:"loot_sources"`
			LootSourcesTotal int              `json:"loot_sources_total"`
		} `json:"fields"`
	}
	if err := json.Unmarshal([]byte(abody), &aj); err != nil {
		t.Fatalf("parse dungeon API JSON: %v", err)
	}

	t.Logf("/dungeons/36 caption=%q htmlTotal=%d api loot_sources_total=%d len(loot_sources)=%d rendered rows=%d", caption, htmlTotal, aj.Fields.LootSourcesTotal, len(aj.Fields.LootSources), len(hrows))
	if htmlTotal != aj.Fields.LootSourcesTotal {
		t.Errorf("HTML of N (%d) != API fields.loot_sources_total (%d)", htmlTotal, aj.Fields.LootSourcesTotal)
	}
	if len(hrows) != shown || len(aj.Fields.LootSources) != shown {
		t.Errorf("HTML rows (%d) / API loot_sources (%d) != caption shown (%d)", len(hrows), len(aj.Fields.LootSources), shown)
	}
	for i := 0; i < len(hrows) && i < len(aj.Fields.LootSources); i++ {
		apiItem, _ := strconv.ParseInt(fmt.Sprint(aj.Fields.LootSources[i]["item_id"]), 10, 64)
		htmlItem, _ := strconv.ParseInt(hrows[i].itemID, 10, 64)
		if apiItem != htmlItem {
			t.Errorf("row[%d] HTML item %d != API loot_sources item %d", i, htmlItem, apiItem)
		}
	}

	// Verify quality ordering and report top 5 rendered items via PG quality.
	qRows, err := pool.Query(ctx, `SELECT entity_id, value_json #>> '{}' FROM public.v_field_provenance WHERE kind='item' AND property='quality' AND entity_id = ANY($1::text[])`, func() []string {
		ids := make([]string, 0, len(hrows))
		for _, r := range hrows {
			ids = append(ids, r.itemID)
		}
		return ids
	}())
	if err != nil {
		t.Fatal(err)
	}
	qualByID := map[string]int64{}
	for qRows.Next() {
		var eid, qstr string
		if err := qRows.Scan(&eid, &qstr); err != nil {
			qRows.Close()
			t.Fatal(err)
		}
		if n, perr := strconv.ParseInt(strings.TrimSpace(qstr), 10, 64); perr == nil {
			qualByID[eid] = n
		}
	}
	qRows.Close()

	top5 := make([]string, 0, 5)
	prevQ := int64(9999)
	prevKnown := true
	for i, r := range hrows {
		q, hasQ := qualByID[r.itemID]
		if prevKnown && hasQ && q > prevQ {
			t.Errorf("row[%d] quality %d greater than previous row quality %d", i, q, prevQ)
		}
		if prevKnown && !hasQ {
			t.Errorf("row[%d] missing quality appeared before known-quality rows", i)
		}
		prevQ, prevKnown = q, hasQ
		if i < 5 {
			top5 = append(top5, fmt.Sprintf("%s (id %s, quality %d [known=%v], chance %s)", strings.Trim(r.linkText, "[]"), r.itemID, q, hasQ, r.chance))
		}
	}
	t.Logf("/dungeons/36 top 5 rendered items by quality sort:\n  %s", strings.Join(top5, "\n  "))
}
