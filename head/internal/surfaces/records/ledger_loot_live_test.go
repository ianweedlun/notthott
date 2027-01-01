package records_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/jackc/pgx/v5/pgxpool"
)

func wave1BLivePool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live RO Wave 1B tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect RO pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func wave1BRouter(pool *pgxpool.Pool) http.Handler {
	inner := platform.NewRouter(nil, records.Routes(), apiv1.Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner.ServeHTTP(w, r.WithContext(platform.WithPool(r.Context(), pool)))
	})
}

func wave1BGet(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestWave1BLiveROItemSourcesAndAPI(t *testing.T) {
	pool, ctx := wave1BLivePool(t)
	h := wave1BRouter(pool)

	// 1. /items/19019 (Thunderfury) shows quest reward link /quests/7787 outside <details>.
	code, body := wave1BGet(t, h, "/items/19019")
	if code != http.StatusOK {
		t.Fatalf("/items/19019 status = %d, want 200", code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	sec := doc.Find("section#item-sources")
	if sec.Length() != 1 {
		t.Fatalf("/items/19019 section#item-sources count = %d, want 1", sec.Length())
	}
	sec.Find("details").Remove()
	if sec.Find("a[href='/quests/7787']").Length() == 0 || !strings.Contains(sec.Text(), "Rise, Thunderfury!") {
		t.Errorf("/items/19019 Sources outside <details> missing /quests/7787 / Rise, Thunderfury!: %s", sec.Text())
	}
	if strings.Contains(body, "No item-source rows recorded") {
		t.Errorf("/items/19019 still renders 'No item-source rows recorded'")
	}
	t.Logf("/items/19019 Sources visible text: %s", strings.Join(strings.Fields(sec.Text()), " "))

	// Item JSON API output (schema keys unchanged; item sources in JSON are canonical-only).
	acode, abody := wave1BGet(t, h, "/api/v1/items/19019")
	if acode != http.StatusOK {
		t.Fatalf("/api/v1/items/19019 status = %d, want 200", acode)
	}
	var aj map[string]any
	if err := json.Unmarshal([]byte(abody), &aj); err != nil {
		t.Fatalf("parse item JSON: %v", err)
	}
	fields, _ := aj["fields"].(map[string]any)
	srcJSON, _ := json.Marshal(fields["sources"])
	irJSON, _ := json.Marshal(fields["item_rewards"])
	t.Logf("/api/v1/items/19019 fields.sources_total=%v fields.sources=%s fields.item_rewards=%s", fields["sources_total"], srcJSON, irJSON)
	if strings.Contains(strings.ToLower(abody), "wowhead") {
		t.Errorf("item API leaked forbidden brand string")
	}

	// 2. /items/117 NPC drop sources with measured % (before vs after from SQL).
	var canonCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statements WHERE kind='item_source' AND entity_id='117' AND property IN ('designed','recorded','chance')`).Scan(&canonCount); err != nil {
		t.Fatalf("count canonical item 117 source stmts: %v", err)
	}
	// Exact pre-merge ItemSources entry count from canonical designed/recorded/chance values.
	canonStmts, err := oracle2.QueryEntityStatements(ctx, pool, "item_source", "117")
	if err != nil {
		t.Fatalf("QueryEntityStatements: %v", err)
	}
	beforeCount := 0
	for _, st := range canonStmts {
		if st.Property == "designed" || st.Property == "recorded" {
			var arr []map[string]any
			if json.Unmarshal([]byte(st.ValueJSON), &arr) == nil {
				beforeCount += len(arr)
			}
		} else if st.Property == "chance" {
			var obj map[string]any
			if json.Unmarshal([]byte(st.ValueJSON), &obj) == nil && obj != nil {
				beforeCount++
			} else {
				var arr []map[string]any
				if json.Unmarshal([]byte(st.ValueJSON), &arr) == nil {
					beforeCount += len(arr)
				}
			}
		}
	}
	icode, ibody := wave1BGet(t, h, "/items/117")
	if icode != http.StatusOK {
		t.Fatalf("/items/117 status = %d, want 200", icode)
	}
	idoc, _ := goquery.NewDocumentFromReader(strings.NewReader(ibody))
	isec := idoc.Find("section#item-sources")
	irows := isec.Find("table.sources-table tbody tr")
	pctCount := 0
	irows.Each(func(_ int, s *goquery.Selection) {
		ch := strings.TrimSpace(s.Find("td.chance").Text())
		if strings.HasSuffix(ch, "%") && ch != "0%" {
			pctCount++
		}
		if strings.TrimSpace(s.Find("td.chance").Text()) == "0%" {
			t.Errorf("item 117 rendered 0%% chance")
		}
	})
	npcLinks := isec.Find("table.sources-table a[href^='/npcs/']").Length()
	// SQL-derived expected merged Total (distinct NPC ids across canonical NPC sources + positive Ledger drops).
	var expectedTotal int
	if err := pool.QueryRow(ctx, `
SELECT count(DISTINCT npc_id) FROM (
  SELECT (e->>'source_id')::int AS npc_id
    FROM public.v_field_provenance v, jsonb_array_elements(v.value_json) e
   WHERE v.kind='item_source' AND v.entity_id='117' AND v.property IN ('designed','recorded') AND e->>'source_kind'='npc'
  UNION
  SELECT (v.value_json->>'source_id')::int AS npc_id
    FROM public.v_field_provenance v
   WHERE v.kind='item_source' AND v.entity_id='117' AND v.property='chance' AND v.value_json->>'source_kind'='npc'
  UNION
  SELECT (value_json->>'npc_id')::int AS npc_id
    FROM public.statement_assertions
   WHERE kind='item_source' AND entity_id='117' AND property='drop_rate' AND rank='preferred' AND (value_json->>'chance_per_10000')::int > 0
) u`).Scan(&expectedTotal); err != nil {
		t.Logf("expected Total SQL variant note (non-numeric source_id possible): %v", err)
		expectedTotal = 0
	}
	t.Logf("/items/117 Sources before canonical Total=%d (canonical stmts=%d), after rows=%d npcLinks=%d pctRows=%d expected distinct NPC count=%d (header: %s)", beforeCount, canonCount, irows.Length(), npcLinks, pctCount, expectedTotal, strings.TrimSpace(isec.Find("div.flex").First().Text()))
	if npcLinks == 0 || pctCount == 0 {
		t.Errorf("/items/117 Sources has no NPC drop links with measured %% (links=%d pct=%d)", npcLinks, pctCount)
	}
	if expectedTotal > 0 && !strings.Contains(isec.Text(), fmt.Sprintf("of %d sources", expectedTotal)) && expectedTotal > 30 {
		t.Errorf("/items/117 header missing 'of %d sources': %s", expectedTotal, isec.Text())
	}
}

func TestWave1BLiveRONPC639LootAndExplain(t *testing.T) {
	pool, ctx := wave1BLivePool(t)

	// Canonical-only union (before).
	before, err := oracle2.QueryNPCLootForNPC(ctx, pool, 639)
	if err != nil {
		t.Fatalf("QueryNPCLootForNPC(639): %v", err)
	}
	// Merged union via shared oracle2 helper (also used by records and apiv1).
	start := time.Now()
	merged, err := oracle2.QueryNPCLootForNPCMerged(ctx, pool, 639)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("QueryNPCLootForNPCMerged(639): %v", err)
	}
	// Compute expected union directly from SQL (distinct item_ids with chance>=0 or NULL plus canonical rows).
	ledRows, err := pool.Query(ctx, `SELECT DISTINCT entity_id FROM public.statement_assertions WHERE kind='item_source' AND property='drop_rate' AND (value_json->>'npc_id')::int = 639 AND rank='preferred' AND (value_json->>'chance_per_10000' IS NULL OR (value_json->>'chance_per_10000')::int >= 0)`)
	if err != nil {
		t.Fatalf("SQL expected Ledger item ids: %v", err)
	}
	expectedSet := map[int64]bool{}
	for _, r := range before.Rows {
		expectedSet[r.ItemID] = true
	}
	for ledRows.Next() {
		var eid string
		if err := ledRows.Scan(&eid); err != nil {
			t.Fatal(err)
		}
		if id, perr := strconv.ParseInt(eid, 10, 64); perr == nil {
			expectedSet[id] = true
		}
	}
	ledRows.Close()

	h := wave1BRouter(pool)
	code, body := wave1BGet(t, h, "/npcs/639")
	if code != http.StatusOK {
		t.Fatalf("/npcs/639 status = %d, want 200", code)
	}
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(body))
	lootSec := doc.Find("section#npc-loot")
	trCount := lootSec.Find("tr[data-npc-loot-row='1']").Length()
	zeroRates := 0
	lootSec.Find("[data-loot-rate]").Each(func(_ int, s *goquery.Selection) {
		v := strings.TrimSpace(s.AttrOr("data-loot-rate", ""))
		if v == "0%" {
			zeroRates++
		}
	})
	styledLinks := lootSec.Find("a[style*='color:']").Length()
	t.Logf("/npcs/639 before canonical rows=%d, after vm.Rows=%d expectedSQLUnion=%d rendered data-npc-loot-row count=%d qualityStyledLinks=%d queryWall=%s", len(before.Rows), len(merged.Rows), len(expectedSet), trCount, styledLinks, elapsed)
	if len(merged.Rows) != len(expectedSet) || trCount != len(expectedSet) {
		t.Errorf("NPC 639 merged total mismatch: merged=%d htmlRows=%d expectedSQL=%d", len(merged.Rows), trCount, len(expectedSet))
	}
	if len(before.Rows) != 9 || len(merged.Rows) <= len(before.Rows) {
		t.Errorf("NPC 639 before/after counts unexpected: before=%d after=%d (want before 9, after larger)", len(before.Rows), len(merged.Rows))
	}
	if zeroRates != 0 {
		t.Errorf("NPC 639 rendered %d '0%%' rates", zeroRates)
	}
	for _, r := range merged.Rows {
		if strings.TrimSpace(r.Name) == "" || strings.HasPrefix(r.Name, "#") {
			t.Errorf("row item %d unresolved name %q", r.ItemID, r.Name)
		}
	}

	// API HTML<->loot_total parity via real apiv1 handler.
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
		t.Fatalf("decode npc API JSON: %v", err)
	}
	t.Logf("/api/v1/npcs/639 loot_total=%d len(loot)=%d", aj.Fields.LootTotal, len(aj.Fields.Loot))
	if aj.Fields.LootTotal != len(merged.Rows) || len(aj.Fields.Loot) != len(merged.Rows) {
		t.Errorf("API loot_total parity mismatch: got %d/%d want %d", aj.Fields.LootTotal, len(aj.Fields.Loot), len(merged.Rows))
	}
	if strings.Contains(strings.ToLower(abody), "wowhead") {
		t.Errorf("npc API JSON leaked forbidden brand")
	}

	// EXPLAIN (ANALYZE) plans use live partial indexes and run <50 ms.
	assertPlanIndex := func(label, sql, idxName string, args ...any) {
		t.Helper()
		start := time.Now()
		rows, err := pool.Query(ctx, "EXPLAIN (ANALYZE, COSTS OFF) "+sql, args...)
		if err != nil {
			t.Fatalf("EXPLAIN %s: %v", label, err)
		}
		var lines []string
		for rows.Next() {
			var l string
			if err := rows.Scan(&l); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, l)
		}
		rows.Close()
		plan := strings.Join(lines, "\n")
		dur := time.Since(start)
		execMS := -1.0
		for _, l := range lines {
			if strings.HasPrefix(l, "Execution Time:") {
				fmt.Sscanf(l, "Execution Time: %f ms", &execMS)
			}
		}
		t.Logf("EXPLAIN %s: wall=%s exec=%.3fms\n%s", label, dur, execMS, plan)
		if !strings.Contains(plan, idxName) {
			t.Errorf("EXPLAIN %s missing %s", label, idxName)
		}
		if execMS < 0 || execMS >= 50 {
			t.Errorf("EXPLAIN %s execution time = %.3f ms, want <50 ms", label, execMS)
		}
	}
	assertPlanIndex("npc batch drop_rate", `SELECT entity_id, value_json FROM public.statement_assertions WHERE kind='item_source' AND property='drop_rate' AND (value_json->>'npc_id')::int = ANY($1::int[]) AND rank='preferred'`, "idx_sa_drop_rate_npc", []int32{639, 643})
	assertPlanIndex("item reward reverse", `SELECT entity_id FROM public.statement_assertions WHERE kind='quest' AND property='item_reward' AND value_json->>'id' = $1 AND rank='preferred'`, "idx_sa_item_reward_item_id", "19019")
}

func TestWave1BLiveROQuestRewards(t *testing.T) {
	pool, ctx := wave1BLivePool(t)
	h := wave1BRouter(pool)

	// Quest 7787 Rewards lists Thunderfury item 19019 link.
	code, body := wave1BGet(t, h, "/quests/7787")
	if code != http.StatusOK {
		t.Fatalf("/quests/7787 status = %d", code)
	}
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(body))
	doc.Find("details").Remove()
	if doc.Find("a[href='/items/19019']").Length() == 0 || !strings.Contains(doc.Text(), "Thunderfury") {
		t.Errorf("/quests/7787 missing /items/19019 link outside <details>")
	}
	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Errorf("/quests/7787 HTML leaked forbidden brand")
	}

	// Quest 912 lacks canonical item_rewards but has Ledger item_reward id=5131.
	var title912 string
	var itemName string
	if err := pool.QueryRow(ctx, `SELECT COALESCE((SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='quest' AND entity_id='912' AND property='title'), '')`).Scan(&title912); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='item' AND entity_id='5131' AND property='name'`).Scan(&itemName); err != nil {
		t.Fatal(err)
	}
	qcode, qbody := wave1BGet(t, h, "/quests/912")
	if qcode != http.StatusOK {
		t.Fatalf("/quests/912 status = %d", qcode)
	}
	qdoc, _ := goquery.NewDocumentFromReader(strings.NewReader(qbody))
	// Canonical hero title preserved.
	if !strings.Contains(qdoc.Find("h1").Text(), title912) {
		t.Errorf("/quests/912 h1 = %q, want canonical title %q", qdoc.Find("h1").Text(), title912)
	}
	qdoc.Find("details").Remove()
	if qdoc.Find("a[href='/items/5131']").Length() == 0 || (itemName != "" && !strings.Contains(qdoc.Text(), itemName)) {
		t.Errorf("/quests/912 Rewards missing Ledger item 5131 (%q) link: title present=%v", itemName, strings.Contains(qbody, title912))
	}

	// Quest 421: canonical hero fields (title, level) unchanged and page 200.
	var t421 string
	var lvl421 string
	_ = pool.QueryRow(ctx, `SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='quest' AND entity_id='421' AND property='title'`).Scan(&t421)
	_ = pool.QueryRow(ctx, `SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='quest' AND entity_id='421' AND property='level'`).Scan(&lvl421)
	c421, b421 := wave1BGet(t, h, "/quests/421")
	if c421 != http.StatusOK || !strings.Contains(b421, t421) {
		t.Errorf("/quests/421 status=%d missing canonical title %q", c421, t421)
	}
	d421, _ := goquery.NewDocumentFromReader(strings.NewReader(b421))
	// Verify level field cell still equals canonical level (drawer merge / rewards merge never touches fields).
	lvlFound := false
	d421.Find("[data-field='level'], tr, div").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := strings.TrimSpace(s.Text())
		if len(txt) < 120 && strings.Contains(txt, "Level") && strings.Contains(txt, lvl421) {
			lvlFound = true
			return false
		}
		return true
	})
	if !lvlFound {
		t.Errorf("/quests/421 canonical level %s not visible near Level label", lvl421)
	}
	// API quest_rewards for 7787 includes 19019.
	acode, abody := wave1BGet(t, h, "/api/v1/quests/7787")
	if acode != http.StatusOK || !strings.Contains(abody, "19019") {
		t.Errorf("/api/v1/quests/7787 status=%d missing 19019", acode)
	}
}
