package records_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func wave1BQALivePool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	pool, ctx := wave1BLivePool(t)
	ok, err := oracle2.QueryEntityExists(ctx, pool, "npc", "639")
	if err != nil {
		t.Fatalf("check npc 639 exists: %v", err)
	}
	if !ok {
		t.Skip("NPC 639 not in database (synthetic fixture); skipping live Wave 1B QA test")
	}
	return pool, ctx
}

func TestWave1BQAItems5191And414NamesLive(t *testing.T) {
	pool, ctx := wave1BQALivePool(t)
	h := wave1BRouter(pool)

	totalRaw := 0
	for _, id := range []string{"5191", "414"} {
		code, body := wave1BGet(t, h, "/items/"+id)
		if code != http.StatusOK {
			t.Fatalf("/items/%s status = %d", id, code)
		}
		rawCnt := strings.Count(body, "[NPC ")
		totalRaw += rawCnt
		if rawCnt != 0 {
			t.Errorf("/items/%s contains %d raw '[NPC ' substrings, want 0", id, rawCnt)
		}
		if strings.Contains(strings.ToLower(body), "wowhead") {
			t.Errorf("/items/%s contains forbidden brand string", id)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		sec := doc.Find("section#item-sources")
		sec.Find("details").Remove()
		rows := sec.Find("table.sources-table tbody tr")
		if rows.Length() == 0 || rows.Length() > 30 {
			t.Fatalf("/items/%s Sources rows = %d, want 1..30", id, rows.Length())
		}
		npcIDs := make([]string, 0, rows.Length())
		rows.Each(func(_ int, tr *goquery.Selection) {
			a := tr.Find("td").First().Find("a[href^='/npcs/']").First()
			if a.Length() == 0 {
				t.Errorf("/items/%s Sources row has no /npcs/ link: %s", id, tr.Text())
				return
			}
			href, _ := a.Attr("href")
			npcID := strings.TrimPrefix(href, "/npcs/")
			npcIDs = append(npcIDs, npcID)
			txt := strings.TrimSpace(a.Text())
			if strings.HasPrefix(txt, "[NPC ") || !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
				t.Errorf("/items/%s NPC link text not bracketed real name: %q", id, txt)
			}
		})

		// Verify every displayed NPC name matches PG winning `name` value exactly.
		if len(npcIDs) > 0 {
			prows, err := pool.Query(ctx, `SELECT entity_id, value_json #>> '{}' FROM public.v_field_provenance WHERE kind='npc' AND property='name' AND entity_id = ANY($1::text[])`, npcIDs)
			if err != nil {
				t.Fatalf("query npc names: %v", err)
			}
			pgNames := map[string]string{}
			for prows.Next() {
				var eid, name string
				if err := prows.Scan(&eid, &name); err != nil {
					prows.Close()
					t.Fatal(err)
				}
				pgNames[eid] = name
			}
			prows.Close()
			rows.Each(func(_ int, tr *goquery.Selection) {
				a := tr.Find("td").First().Find("a[href^='/npcs/']").First()
				if a.Length() == 0 {
					return
				}
				href, _ := a.Attr("href")
				npcID := strings.TrimPrefix(href, "/npcs/")
				want := "[" + pgNames[npcID] + "]"
				if got := strings.TrimSpace(a.Text()); got != want {
					t.Errorf("/items/%s npc %s link text = %q, want PG winner %q", id, npcID, got, want)
				}
			})
		}

		if id == "5191" {
			vanCleefLinks := sec.Find(`a[href='/npcs/639']`)
			if vanCleefLinks.Length() > 0 {
				foundText := false
				vanCleefLinks.Each(func(_ int, a *goquery.Selection) {
					if strings.Contains(a.Text(), "Edwin VanCleef") {
						foundText = true
					}
				})
				if !foundText {
					t.Errorf("/items/5191 NPC 639 link does not show Edwin VanCleef")
				}
			}
			t.Logf("/items/5191 Sources rows=%d raw [NPC count=%d npc639InTop=%v", rows.Length(), rawCnt, vanCleefLinks.Length() > 0)
		} else {
			t.Logf("/items/%s Sources rows=%d raw [NPC count=%d header=%q", id, rows.Length(), rawCnt, strings.TrimSpace(sec.Find("div.flex").First().Text()))
		}
	}
	if totalRaw != 0 {
		t.Fatalf("red_raw_npc_count = %d, want 0", totalRaw)
	}
}

func TestWave1BQAItem19019GapNoteLive(t *testing.T) {
	pool, ctx := wave1BQALivePool(t)
	ok, err := oracle2.QueryEntityExists(ctx, pool, "item", "19019")
	if err != nil || !ok {
		t.Skip("item 19019 not present (fixture DB); skipping")
	}
	h := wave1BRouter(pool)
	code, body := wave1BGet(t, h, "/items/19019")
	if code != http.StatusOK {
		t.Fatalf("/items/19019 status = %d", code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	sec := doc.Find("section#item-sources")
	secCopy := sec.Clone()
	secCopy.Find("details").Remove()
	if secCopy.Find(`a[href='/quests/7787']`).Length() == 0 || !strings.Contains(secCopy.Text(), "Rise, Thunderfury!") {
		t.Errorf("/items/19019 Sources missing /quests/7787 reward link outside <details>: %s", secCopy.Text())
	}
	gapNodes := doc.Find("[data-item-data-gap]")
	gapText := strings.TrimSpace(gapNodes.Text())
	t.Logf("/items/19019 gap note count=%d text=%q sourcesText=%q", gapNodes.Length(), gapText, strings.Join(strings.Fields(secCopy.Text()), " "))
	if strings.Contains(strings.ToLower(gapText), "source") || strings.Contains(strings.ToLower(body), "drop-source details") {
		t.Errorf("/items/19019 still claims source/drop-source details missing: gap=%q", gapText)
	}
	if strings.Contains(body, "No verified source details recorded yet.") || strings.Contains(body, "No item-source rows recorded") {
		t.Errorf("/items/19019 still renders a no-source-details note")
	}
	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Errorf("/items/19019 HTML leaked forbidden brand")
	}
}

func TestWave1BQANPC639NullRatesLive(t *testing.T) {
	pool, ctx := wave1BQALivePool(t)
	before, err := oracle2.QueryNPCLootForNPC(ctx, pool, 639)
	if err != nil {
		t.Fatal(err)
	}
	beforeSet := map[int64]bool{}
	for _, r := range before.Rows {
		beforeSet[r.ItemID] = true
	}
	expectedSet := map[int64]bool{}
	prevMergedSet := map[int64]bool{}
	for id := range beforeSet {
		expectedSet[id] = true
		prevMergedSet[id] = true
	}
	lrows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id, (value_json->>'chance_per_10000' IS NULL OR (value_json->>'chance_per_10000')::int <= 0) AS is_unknown
  FROM public.statement_assertions
 WHERE kind='item_source' AND property='drop_rate' AND rank='preferred'
   AND (value_json->>'npc_id')::int = 639
   AND (value_json->>'chance_per_10000' IS NULL OR (value_json->>'chance_per_10000')::int >= 0)`)
	if err != nil {
		t.Fatal(err)
	}
	unknownSet := map[int64]bool{}
	for lrows.Next() {
		var eid string
		var unk bool
		if err := lrows.Scan(&eid, &unk); err != nil {
			lrows.Close()
			t.Fatal(err)
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr == nil {
			expectedSet[id] = true
			if unk {
				unknownSet[id] = true
			}
		}
	}
	lrows.Close()

	// Compute exact recovered NULL-only items (in Ledger NULL set but neither in
	// canonical union nor in positive-chance Ledger set).
	posRows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id FROM public.statement_assertions
 WHERE kind='item_source' AND property='drop_rate' AND rank='preferred'
   AND (value_json->>'npc_id')::int = 639 AND (value_json->>'chance_per_10000')::int > 0`)
	if err != nil {
		t.Fatal(err)
	}
	posSet := map[int64]bool{}
	for posRows.Next() {
		var eid string
		if err := posRows.Scan(&eid); err != nil {
			posRows.Close()
			t.Fatal(err)
		}
		if id, perr := strconv.ParseInt(eid, 10, 64); perr == nil {
			posSet[id] = true
			prevMergedSet[id] = true
		}
	}
	posRows.Close()
	var recovered []int64
	for id := range unknownSet {
		if !beforeSet[id] && !posSet[id] {
			recovered = append(recovered, id)
		}
	}

	h := wave1BRouter(pool)
	code, body := wave1BGet(t, h, "/npcs/639")
	if code != http.StatusOK {
		t.Fatalf("/npcs/639 status = %d", code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	lootSec := doc.Find("section#npc-loot")
	trs := lootSec.Find("tr[data-npc-loot-row='1']")
	zeroRates := 0
	lootSec.Find("[data-loot-rate]").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.AttrOr("data-loot-rate", "")) == "0%" || strings.TrimSpace(s.Text()) == "0%" {
			zeroRates++
		}
	})
	lootSec.Find("td.rate-c").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "0%" {
			zeroRates++
		}
	})
	t.Logf("/npcs/639 canonical before=%d merged expectedSQL=%d html tr=%d zeroRates=%d recovered NULL-only=%v", len(before.Rows), len(expectedSet), trs.Length(), zeroRates, recovered)
	if trs.Length() != len(expectedSet) {
		t.Errorf("NPC 639 rendered loot rows = %d, want SQL union %d", trs.Length(), len(expectedSet))
	}
	if len(expectedSet) != len(prevMergedSet)+len(recovered) {
		t.Errorf("NPC 639 merged total = %d, want previous positive-merged %d + recovered NULL %d", len(expectedSet), len(prevMergedSet), len(recovered))
	}
	if zeroRates != 0 {
		t.Errorf("NPC 639 has %d 0%% rate cells, want 0", zeroRates)
	}
	for _, id := range recovered {
		sel := fmt.Sprintf(`tr[data-item-id='%d']`, id)
		rows := lootSec.Find(sel)
		if rows.Length() != 1 {
			t.Errorf("recovered NULL item %d rendered %d times, want 1", id, rows.Length())
			continue
		}
		rt := strings.TrimSpace(rows.Find("td[data-loot-rate]").Text())
		t.Logf("recovered NULL item %d rendered rate label = %q", id, rt)
		if !strings.Contains(strings.ToLower(rt), "unknown") || rt == "0%" {
			t.Errorf("recovered NULL item %d rate label = %q, want honest unknown label", id, rt)
		}
	}

	acode, abody := wave1BGet(t, h, "/api/v1/npcs/639")
	if acode != http.StatusOK {
		t.Fatalf("/api/v1/npcs/639 status = %d", acode)
	}
	var aj struct {
		Fields struct {
			Loot      []map[string]any `json:"loot"`
			LootTotal int              `json:"loot_total"`
		} `json:"fields"`
	}
	if err := json.Unmarshal([]byte(abody), &aj); err != nil {
		t.Fatalf("decode npc loot JSON: %v", err)
	}
	if aj.Fields.LootTotal != len(expectedSet) || len(aj.Fields.Loot) != len(expectedSet) {
		t.Errorf("/api/v1/npcs/639 loot_total=%d len(loot)=%d, want %d", aj.Fields.LootTotal, len(aj.Fields.Loot), len(expectedSet))
	}
}
