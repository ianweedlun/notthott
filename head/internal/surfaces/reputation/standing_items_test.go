package reputation_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
	"github.com/ianweedlun/notthott/head/internal/surfaces/reputation"
	_ "modernc.org/sqlite"
)

func TestStandingTierLabelsAndGroupingHermetic(t *testing.T) {
	wantLabels := map[int]string{
		3: "Neutral", 4: "Friendly", 5: "Honored", 6: "Revered", 7: "Exalted",
	}
	for tier, want := range wantLabels {
		if got := reputation.StandingMinReputationLabel(tier); got != want {
			t.Errorf("StandingMinReputationLabel(%d) = %q, want %q", tier, got, want)
		}
	}
	if got := reputation.StandingMinReputationLabel(2); got != "Minimum reputation tier 2" {
		t.Errorf("unmapped tier label = %q, want numeric-only fallback", got)
	}

	sp := func(s string) *string { return &s }
	flat := []reputation.StandingRequirementItem{
		{ItemID: 30, Name: sp("beta"), MinReputation: 5, MinFactionID: 1},
		{ItemID: 10, Name: sp("Alpha"), MinReputation: 5, MinFactionID: 1},
		{ItemID: 11, Name: sp("alpha"), MinReputation: 5, MinFactionID: 1},
		{ItemID: 40, Name: sp("Top"), MinReputation: 7, MinFactionID: 1},
		{ItemID: 20, Name: sp("mid"), MinReputation: 3, MinFactionID: 1},
		{ItemID: 50, Name: nil, MinReputation: 5, MinFactionID: 1},
	}
	groups := reputation.GroupStandingItems(flat)
	var tiers []int
	var heads []string
	var concatenated []reputation.StandingRequirementItem
	for _, g := range groups {
		tiers = append(tiers, g.MinReputation)
		heads = append(heads, g.Heading)
		concatenated = append(concatenated, g.Items...)
	}
	if fmt.Sprint(tiers) != "[7 5 3]" {
		t.Fatalf("group tier order = %v, want [7 5 3]", tiers)
	}
	if fmt.Sprint(heads) != "[Exalted (7) Honored (5) Neutral (3)]" {
		t.Fatalf("group headings = %v", heads)
	}
	var gotOrder []int64
	for _, it := range concatenated {
		gotOrder = append(gotOrder, it.ItemID)
	}
	if fmt.Sprint(gotOrder) != "[40 10 11 30 50 20]" {
		t.Fatalf("item order = %v, want [40 10 11 30 50 20]", gotOrder)
	}
}

func TestLoadStandingItemsTempSQLiteHermetic(t *testing.T) {
	dir := t.TempDir()
	dbFile := filepath.Join(dir, "client.sqlite")
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, MinFactionID INTEGER, MinReputation INTEGER, Display_lang TEXT);
		INSERT INTO ItemSparse (ID, MinFactionID, MinReputation) VALUES
			(101, 509, 5), (102, 509, 7), (103, 509, 4), (104, 509, 5), (201, 510, 6), (999, 0, 7);
	`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	ctx := context.Background()
	items, err := reputation.LoadStandingRequirementItems(ctx, nil, 509, dbFile)
	if err != nil {
		t.Fatalf("LoadStandingRequirementItems: %v", err)
	}
	var ids []int64
	var reps []int
	for _, it := range items {
		ids = append(ids, it.ItemID)
		reps = append(reps, it.MinReputation)
		if it.MinFactionID != 509 {
			t.Fatalf("item %d min_faction_id = %d, want 509", it.ItemID, it.MinFactionID)
		}
		if it.Name != nil {
			t.Fatalf("item %d name = %v, want nil without PG names (never invented)", it.ItemID, *it.Name)
		}
	}
	if fmt.Sprint(ids) != "[102 101 104 103]" || fmt.Sprint(reps) != "[7 5 5 4]" {
		t.Fatalf("ids=%v reps=%v, want tier-desc order", ids, reps)
	}

	zero, err := reputation.LoadStandingRequirementItems(ctx, nil, 72, dbFile)
	if err != nil {
		t.Fatalf("zero-item faction load: %v", err)
	}
	if zero == nil || len(zero) != 0 {
		t.Fatalf("zero-item faction result = %#v, want non-nil empty slice", zero)
	}
	b, _ := json.Marshal(zero)
	if string(b) != "[]" {
		t.Fatalf("zero-item JSON = %s, want []", b)
	}

	t.Setenv("NOTTHOTT_CLIENT_DB", dbFile)
	if got := reputation.StandingItemDBPath(""); got != dbFile {
		t.Fatalf("StandingItemDBPath env override = %q, want %q", got, dbFile)
	}
}

func TestFactionStandingItemsLiveParity(t *testing.T) {
	rawDSN := os.Getenv("NOTTHOTT_DSN")
	if rawDSN == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live faction standing-item parity gate")
	}
	roDSN, err := gatekit.BuildReadOnlyServerDSN(rawDSN)
	if err != nil {
		t.Fatalf("build read-only DSN: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := platform.OpenPool(ctx, roDSN)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	// Independent read-only client SQLite ground truth.
	clientPath := reputation.StandingItemDBPath("")
	cdb, err := sql.Open("sqlite", "file:"+clientPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open client sqlite: %v", err)
	}
	defer cdb.Close()
	cdb.SetMaxOpenConns(1)

	h := apiv1.WithServerConfig(platform.NewRouter(pool, reputation.Routes(), apiv1.Routes()))
	srv := httptest.NewServer(h)
	defer srv.Close()

	client := &http.Client{Timeout: 15 * time.Second}
	get := func(path string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	// Non-regression gate on PR #491 / QA-87 reputation filters.
	code, body := get("/api/v1/reputation?view=quests&faction=72&conflict=1")
	if code != http.StatusOK {
		t.Fatalf("reputation conflict filter status=%d", code)
	}
	var repList map[string]any
	if err := json.Unmarshal(body, &repList); err != nil {
		t.Fatal(err)
	}
	if repList["total"] != float64(658) {
		t.Fatalf("reputation?view=quests&faction=72&conflict=1 total=%v, want 658", repList["total"])
	}

	// Top 3 factions by ItemSparse MinFactionID row count.
	topRows, err := cdb.QueryContext(ctx, `
		SELECT MinFactionID FROM ItemSparse WHERE MinFactionID > 0
		GROUP BY MinFactionID ORDER BY COUNT(*) DESC, MinFactionID ASC LIMIT 3`)
	if err != nil {
		t.Fatal(err)
	}
	var topFactions []int64
	for topRows.Next() {
		var f int64
		if err := topRows.Scan(&f); err != nil {
			t.Fatal(err)
		}
		topFactions = append(topFactions, f)
	}
	topRows.Close()
	if len(topFactions) != 3 {
		t.Fatalf("top factions = %v", topFactions)
	}

	expectedHeadings := map[int]string{3: "Neutral (3)", 4: "Friendly (4)", 5: "Honored (5)", 6: "Revered (6)", 7: "Exalted (7)"}

	for _, fid := range topFactions {
		t.Run("faction_"+strconv.FormatInt(fid, 10), func(t *testing.T) {
			want := map[int64]int{}
			srows, err := cdb.QueryContext(ctx, `SELECT ID, MinReputation FROM ItemSparse WHERE MinFactionID = ?`, fid)
			if err != nil {
				t.Fatal(err)
			}
			for srows.Next() {
				var id int64
				var rep int
				if err := srows.Scan(&id, &rep); err != nil {
					t.Fatal(err)
				}
				want[id] = rep
			}
			srows.Close()

			code, htmlBody := get("/factions/" + strconv.FormatInt(fid, 10))
			if code != http.StatusOK {
				t.Fatalf("HTML status=%d", code)
			}
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(htmlBody)))
			if err != nil {
				t.Fatal(err)
			}
			sec := doc.Find("section[data-standing-items-section]")
			if sec.Length() != 1 {
				t.Fatalf("standing section count = %d", sec.Length())
			}
			capTxt := sec.Find(".rmeta").Text()
			for _, needle := range []string{"ItemSparse", "MinFactionID", "MinReputation", reputation.StandingItemsClientBuild, "layer client", "not a claim that every item is sold"} {
				if !strings.Contains(capTxt, needle) {
					t.Errorf("caption missing %q: %q", needle, capTxt)
				}
			}
			provTxt := doc.Find("footer .prov-drawer, .prov-drawer").Text()
			for _, needle := range []string{"client:ItemSparse.MinFactionID", "client:ItemSparse.MinReputation", reputation.StandingItemsClientBuild, "client"} {
				if !strings.Contains(provTxt, needle) {
					t.Errorf("provenance drawer missing %q", needle)
				}
			}

			type htmlPair struct {
				id  int64
				rep int
			}
			var htmlItems []htmlPair
			var prevTier = 1 << 30
			sec.Find("[data-standing-group]").Each(func(_ int, g *goquery.Selection) {
				tier, _ := strconv.Atoi(g.AttrOr("data-standing-group", "0"))
				if tier > prevTier {
					t.Errorf("group tier %d came after %d (not descending)", tier, prevTier)
				}
				prevTier = tier
				head := strings.TrimSpace(g.Find("[data-standing-heading]").First().Text())
				if head != expectedHeadings[tier] {
					t.Errorf("group heading = %q, want %q", head, expectedHeadings[tier])
				}
				g.Find("li[data-item-id]").Each(func(_ int, li *goquery.Selection) {
					id, _ := strconv.ParseInt(li.AttrOr("data-item-id", "0"), 10, 64)
					rep, _ := strconv.Atoi(li.AttrOr("data-min-reputation", "0"))
					htmlItems = append(htmlItems, htmlPair{id: id, rep: rep})
					if r, ok := want[id]; !ok || r != rep {
						t.Errorf("HTML item %d rep %d not in sqlite rows", id, rep)
					}
					link := li.Find("a[href^='/items/']")
					if link.Length() == 1 {
						txt := strings.TrimSpace(link.Text())
						if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
							t.Errorf("linked item %d text %q is not house [Name]", id, txt)
						}
					}
				})
			})
			if len(htmlItems) != len(want) {
				t.Fatalf("HTML item count %d != sqlite count %d", len(htmlItems), len(want))
			}

			apiCode, apiBody := get("/api/v1/factions/" + strconv.FormatInt(fid, 10))
			if apiCode != http.StatusOK {
				t.Fatalf("API status=%d body=%s", apiCode, string(apiBody[:min(200, len(apiBody))]))
			}
			var rec struct {
				Items []reputation.StandingRequirementItem `json:"standing_requirement_items"`
			}
			if err := json.Unmarshal(apiBody, &rec); err != nil {
				t.Fatalf("API JSON decode: %v", err)
			}
			if len(rec.Items) != len(want) || len(rec.Items) != len(htmlItems) {
				t.Fatalf("API items %d, HTML items %d, sqlite %d", len(rec.Items), len(htmlItems), len(want))
			}
			for i, it := range rec.Items {
				if it.MinFactionID != fid {
					t.Errorf("API item %d min_faction_id=%d, want %d", it.ItemID, it.MinFactionID, fid)
				}
				if r, ok := want[it.ItemID]; !ok || r != it.MinReputation {
					t.Errorf("API item %d min_reputation=%d mismatch sqlite", it.ItemID, it.MinReputation)
				}
				if it.MinReputationLabel != reputation.StandingMinReputationLabel(it.MinReputation) {
					t.Errorf("API item %d label %q mismatch", it.ItemID, it.MinReputationLabel)
				}
				if htmlItems[i].id != it.ItemID || htmlItems[i].rep != it.MinReputation {
					t.Errorf("order mismatch at %d: HTML %+v vs API %+v", i, htmlItems[i], it)
				}
			}
		})
	}

	// Zero-requirement faction (72 = Stormwind, 0 MinFactionID rows).
	code, zeroHTML := get("/factions/72")
	if code != http.StatusOK || !strings.Contains(string(zeroHTML), "No client item reputation requirements recorded for this faction") {
		t.Fatalf("zero-item faction HTML status=%d missing zero note", code)
	}
	_, zeroAPI := get("/api/v1/factions/72")
	var zeroRec struct {
		Items *[]reputation.StandingRequirementItem `json:"standing_requirement_items"`
	}
	if err := json.Unmarshal(zeroAPI, &zeroRec); err != nil {
		t.Fatal(err)
	}
	if zeroRec.Items == nil || len(*zeroRec.Items) != 0 {
		t.Fatalf("zero-item faction API standing_requirement_items = %v, want []", zeroRec.Items)
	}
}
