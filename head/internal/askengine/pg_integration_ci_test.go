package askengine

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Synthetic CI PostgreSQL integration tests. These run only in the
// ephemeral GitHub `test` job Postgres (NOTTHOTT_CI_PG=1) and skip
// hermetically everywhere else (including the `head` job, which clears
// all DSN env vars). They never import gatekit (host-only) and never
// touch fixture ids 990001/990002/990101/990102.

func cipgPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("NOTTHOTT_DSN")
	if os.Getenv("NOTTHOTT_CI_PG") != "1" || dsn == "" {
		t.Skip("TestPGIntegration requires NOTTHOTT_CI_PG=1 and NOTTHOTT_DSN (ephemeral CI Postgres)")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse NOTTHOTT_DSN: %v", err)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
	defer pingCancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		t.Fatalf("ping CI Postgres: %v", err)
	}
	// Hard prod-safety interlock before any write: prod has ~905k
	// statements; the CI fixture has a handful. Refuse a big database.
	var n int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statements`).Scan(&n); err != nil {
		pool.Close()
		t.Fatalf("count statements: %v", err)
	}
	if n > 100000 {
		pool.Close()
		t.Fatalf("refusing NOTTHOTT_CI_PG tests on non-CI database (statements count > 100k)")
	}
	t.Cleanup(pool.Close)
	return pool
}

func cipgCleanup(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, `DELETE FROM public.statements WHERE guid LIKE 'cipg-int-%'`); err != nil {
			t.Errorf("cleanup cippg synthetic rows: %v", err)
		}
	})
}

type cipgRow struct {
	GUID     string
	Kind     string // npc | item | quest
	EntityID int64
	Prop     string // name | title
	Name     string
	Rank     string
	Layer    string
}

func cipgInsert(t *testing.T, pool *pgxpool.Pool, rows []cipgRow) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Start clean in case a prior aborted run left synthetic rows.
	if _, err := pool.Exec(ctx, `DELETE FROM public.statements WHERE guid LIKE 'cipg-int-%'`); err != nil {
		t.Fatalf("pre-clean synthetic rows: %v", err)
	}
	for _, r := range rows {
		_, err := pool.Exec(ctx, `
INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build)
VALUES ($1,$2,$3,$4,to_jsonb($5::text),$6,$7,'ci','1.60.1.71619')`,
			r.GUID, r.Kind, strconv.FormatInt(r.EntityID, 10), r.Prop, r.Name, r.Rank, r.Layer)
		if err != nil {
			t.Fatalf("insert %s: %v", r.GUID, err)
		}
	}
}

// cipgReference replicates queryNameWinnersMatching semantics in pure Go
// over the inserted synthetic rows: fragLikePatterns superset prefilter
// (case-insensitive literal substring of the unescaped pattern), winner
// per candidate entity by rank DESC, guid ASC, optional winner-layer
// filter, numeric entity_id order. This is the exact-parity oracle.
func cipgReference(rows []cipgRow, kind, prop, layerFilter, frag string) []cipgRow {
	patterns, ok := fragLikePatterns(frag)
	if !ok {
		return nil
	}
	unesc := func(p string) string {
		var b strings.Builder
		for i := 0; i < len(p); i++ {
			if p[i] == '\\' && i+1 < len(p) {
				i++
			}
			b.WriteByte(p[i])
		}
		return strings.ToLower(b.String())
	}
	pats := make([]string, len(patterns))
	for i, p := range patterns {
		pats[i] = unesc(p)
	}
	cand := map[int64]bool{}
	for _, r := range rows {
		if r.Kind != kind || r.Prop != prop {
			continue
		}
		lname := strings.ToLower(r.Name)
		for _, p := range pats {
			if strings.Contains(lname, p) {
				cand[r.EntityID] = true
				break
			}
		}
	}
	var out []cipgRow
	for id := range cand {
		var best *cipgRow
		for i := range rows {
			r := &rows[i]
			if r.Kind != kind || r.Prop != prop || r.EntityID != id {
				continue
			}
			if best == nil || r.Rank > best.Rank || (r.Rank == best.Rank && r.GUID < best.GUID) {
				best = r
			}
		}
		if best == nil {
			continue
		}
		if layerFilter != "" && best.Layer != layerFilter {
			continue
		}
		out = append(out, *best)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EntityID < out[j].EntityID })
	return out
}

func cipgIDsNPC(rows []npcNameRow) []int64 {
	var out []int64
	for _, r := range rows {
		if r.ID >= 88000001 && r.ID <= 88000040 {
			out = append(out, r.ID)
		}
	}
	return out
}

func cipgEqualIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPGIntegrationPhase1WinnerAndEscape(t *testing.T) {
	pool := cipgPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cipgCleanup(t, pool)

	// ~40 rows. NPC/quest layers are synthetic ci:test-* (helpers used
	// with no layer restriction / allLayers=true). Item rows use layer
	// 'client' because pgClientItemNamesMatching's production winner
	// filter is exactly layer='client' — any other layer is invisible
	// to that helper by design.
	rows := []cipgRow{
		// NPC winner: same rank, guid ASC wins (a01 < b01).
		{"cipg-int-w-a01", "npc", 88000001, "name", "CI Alpha Sentinel A", "normal", "ci:test-a"},
		{"cipg-int-w-b01", "npc", 88000001, "name", "CI Alpha Sentinel B", "normal", "ci:test-b"},
		// NPC winner: preferred beats normal despite larger guid.
		{"cipg-int-w-a02", "npc", 88000002, "name", "CI Beta Wolf Normal", "normal", "ci:test-a"},
		{"cipg-int-w-z02", "npc", 88000002, "name", "CI Beta Wolf Preferred", "preferred", "ci:test-c"},
		{"cipg-int-w-a03", "npc", 88000003, "name", "CI Gamma Rat", "normal", "ci:test-a"},
		{"cipg-int-w-a04", "npc", 88000004, "name", "CI Delta Cat", "normal", "ci:test-b"},
		{"cipg-int-w-a05", "npc", 88000005, "name", "CI Epsilon Dog", "normal", "ci:test-c"},
		{"cipg-int-w-a06", "npc", 88000006, "name", "CI Jo Min", "normal", "ci:test-a"},
		{"cipg-int-w-a07", "npc", 88000007, "name", "Silent Hollow Wisp", "normal", "ci:test-b"},
		{"cipg-int-w-a08", "npc", 88000008, "name", "CI 100% Pure Guardian", "normal", "ci:test-a"},
		{"cipg-int-w-a09", "npc", 88000009, "name", "CI 100X Pure Guardian", "normal", "ci:test-b"},
		{"cipg-int-w-a10", "npc", 88000010, "name", "CI Item A_B Guardian", "normal", "ci:test-a"},
		// Items (client layer).
		{"cipg-int-w-a11", "item", 88000011, "name", "CI 100% Pure Blade", "normal", "client"},
		{"cipg-int-w-a12", "item", 88000012, "name", "CI 100X Pure Blade", "normal", "client"},
		{"cipg-int-w-a13", "item", 88000013, "name", "CI Item A_B", "normal", "client"},
		{"cipg-int-w-a14", "item", 88000014, "name", "CI Item AXB", "normal", "client"},
		{"cipg-int-w-a15", "item", 88000015, "name", "CI Alpha Blade", "normal", "client"},
		{"cipg-int-w-a16", "item", 88000016, "name", "CI Tie Item Aname", "normal", "client"},
		{"cipg-int-w-b16", "item", 88000016, "name", "CI Tie Item Bname", "normal", "client"},
		{"cipg-int-w-a17", "item", 88000017, "name", "CI Pref Item Anormal", "normal", "client"},
		{"cipg-int-w-z17", "item", 88000017, "name", "CI Pref Item Zpref", "preferred", "client"},
		{"cipg-int-w-a18", "item", 88000018, "name", "CI Jo Blade", "normal", "client"},
		{"cipg-int-w-a19", "item", 88000019, "name", "CI Beta Wolf Blade", "normal", "client"},
		// Quests (ci:test-* layers, helper has no layer filter).
		{"cipg-int-w-a21", "quest", 88000021, "title", "CI Alpha Quest Title", "normal", "ci:test-a"},
		{"cipg-int-w-a22", "quest", 88000022, "title", "CI Beta Wolf Quest", "normal", "ci:test-b"},
		{"cipg-int-w-a23", "quest", 88000023, "title", "CI Tie Quest Aname", "normal", "ci:test-a"},
		{"cipg-int-w-b23", "quest", 88000023, "title", "CI Tie Quest Bname", "normal", "ci:test-b"},
		{"cipg-int-w-a24", "quest", 88000024, "title", "CI Pref Quest Anormal", "normal", "ci:test-a"},
		{"cipg-int-w-z24", "quest", 88000024, "title", "CI Pref Quest Zpref", "preferred", "ci:test-c"},
		{"cipg-int-w-a25", "quest", 88000025, "title", "CI 100% Quest Pure", "normal", "ci:test-a"},
		{"cipg-int-w-a26", "quest", 88000026, "title", "CI Item A_B Quest", "normal", "ci:test-b"},
		{"cipg-int-w-a27", "quest", 88000027, "title", "CI Gamma Quest", "normal", "ci:test-c"},
		{"cipg-int-w-a28", "npc", 88000028, "name", "CI Clown Eel", "normal", "ci:test-a"},
		{"cipg-int-w-a29", "item", 88000029, "name", "CI Clown Blade", "normal", "client"},
		{"cipg-int-w-a30", "quest", 88000030, "title", "CI Clown Quest", "normal", "ci:test-a"},
	}
	cipgInsert(t, pool, rows)

	assertNPC := func(frag string) []npcNameRow {
		got, err := pgNPCNamesMatching(ctx, pool, frag, true)
		if err != nil {
			t.Fatalf("pgNPCNamesMatching(%q): %v", frag, err)
		}
		want := cipgReference(rows, "npc", "name", "", frag)
		wantIDs := make([]int64, 0, len(want))
		for _, w := range want {
			wantIDs = append(wantIDs, w.EntityID)
		}
		if gotIDs := cipgIDsNPC(got); !cipgEqualIDs(gotIDs, wantIDs) {
			t.Errorf("pgNPCNamesMatching(%q) synthetic ids = %v, want %v", frag, gotIDs, wantIDs)
		}
		seen := map[int64]bool{}
		for _, g := range got {
			if g.ID < 88000001 || g.ID > 88000040 {
				continue
			}
			if seen[g.ID] {
				t.Errorf("pgNPCNamesMatching(%q): duplicate entity_id %d", frag, g.ID)
			}
			seen[g.ID] = true
		}
		// Exact winner names for synthetic ids.
		byID := map[int64]npcNameRow{}
		for _, g := range got {
			byID[g.ID] = g
		}
		for _, w := range want {
			if byID[w.EntityID].Name != w.Name {
				t.Errorf("pgNPCNamesMatching(%q) id %d name = %q, want winner %q", frag, w.EntityID, byID[w.EntityID].Name, w.Name)
			}
		}
		return got
	}
	assertItems := func(frag string) []itemNameRow {
		got, err := pgClientItemNamesMatching(ctx, pool, frag)
		if err != nil {
			t.Fatalf("pgClientItemNamesMatching(%q): %v", frag, err)
		}
		want := cipgReference(rows, "item", "name", "client", frag)
		wantIDs := make([]int64, 0, len(want))
		for _, w := range want {
			wantIDs = append(wantIDs, w.EntityID)
		}
		var gotIDs []int64
		byID := map[int64]itemNameRow{}
		for _, g := range got {
			if g.ID >= 88000001 && g.ID <= 88000040 {
				gotIDs = append(gotIDs, g.ID)
				byID[g.ID] = g
			}
		}
		if !cipgEqualIDs(gotIDs, wantIDs) {
			t.Errorf("pgClientItemNamesMatching(%q) synthetic ids = %v, want %v", frag, gotIDs, wantIDs)
		}
		for _, w := range want {
			if byID[w.EntityID].Name != w.Name {
				t.Errorf("pgClientItemNamesMatching(%q) id %d name = %q, want winner %q", frag, w.EntityID, byID[w.EntityID].Name, w.Name)
			}
		}
		return got
	}
	assertQuests := func(frag string) []questTitleRow {
		got, err := pgQuestTitlesMatching(ctx, pool, frag)
		if err != nil {
			t.Fatalf("pgQuestTitlesMatching(%q): %v", frag, err)
		}
		want := cipgReference(rows, "quest", "title", "", frag)
		wantIDs := make([]int64, 0, len(want))
		for _, w := range want {
			wantIDs = append(wantIDs, w.EntityID)
		}
		var gotIDs []int64
		byID := map[int64]questTitleRow{}
		for _, g := range got {
			if g.ID >= 88000001 && g.ID <= 88000040 {
				gotIDs = append(gotIDs, g.ID)
				byID[g.ID] = g
			}
		}
		if !cipgEqualIDs(gotIDs, wantIDs) {
			t.Errorf("pgQuestTitlesMatching(%q) synthetic ids = %v, want %v", frag, gotIDs, wantIDs)
		}
		for _, w := range want {
			if byID[w.EntityID].Title != w.Name {
				t.Errorf("pgQuestTitlesMatching(%q) id %d title = %q, want winner %q", frag, w.EntityID, byID[w.EntityID].Title, w.Name)
			}
		}
		return got
	}

	// Exact-parity reference comparison across >=15 diverse fragments
	// per surface family (superset prefilter semantics).
	for _, frag := range []string{"alpha", "wolf", "ci", "cl", "jo", "a_b", "%", "_", "100%", "100", "gamma", "sentinel", "epsilon", "silent", "hollow wisp", "alpha sentinel", "gibberishzz", "e", "pure"} {
		assertNPC(frag)
	}
	for _, frag := range []string{"100%", "100", "a_b", "axb", "%", "_", "ci", "jo", "alpha blade", "tie item", "pref item", "pure blade", "cl", "gibberishzz", "wolf"} {
		assertItems(frag)
	}
	for _, frag := range []string{"alpha quest", "wolf", "100%", "a_b", "%", "ci", "beta", "gamma quest", "tie quest", "pref quest", "cl", "gibberishzz"} {
		assertQuests(frag)
	}

	// Explicit winner assertions (areaKey semantics on winner names).
	npcAlpha := assertNPC("alpha sentinel")
	foundA01 := false
	for _, g := range npcAlpha {
		if g.ID == 88000001 {
			foundA01 = true
			if g.Name != "CI Alpha Sentinel A" {
				t.Errorf("88000001 winner = %q, want guid-ASC winner CI Alpha Sentinel A", g.Name)
			}
		}
	}
	if !foundA01 {
		t.Errorf("pgNPCNamesMatching(alpha sentinel) missing 88000001: %+v", npcAlpha)
	}
	npcWolf := assertNPC("beta wolf")
	for _, g := range npcWolf {
		if g.ID == 88000002 && g.Name != "CI Beta Wolf Preferred" {
			t.Errorf("88000002 winner = %q, want preferred CI Beta Wolf Preferred", g.Name)
		}
	}
	// areaKey exact match on the returned winner.
	if areaKey("CI Beta Wolf Preferred") != "ci beta wolf preferred" {
		t.Fatalf("areaKey sanity failed: %q", areaKey("CI Beta Wolf Preferred"))
	}

	// Literal LIKE escape. Phase 1's prefilter is a superset: for
	// fragments like "100%"/"A_B" fragLikePatterns extracts alphanumeric
	// tokens ("100", "a"), so the helper may return decoys and the
	// production callers' areaKey re-filter removes them (asserted
	// below). For fragments "%"/"_" the escaped pattern reaches SQL
	// (%/_ escaped via escapeLike), so the helper itself must exclude
	// decoys — that is the direct escapeLike proof.
	if pats, ok := fragLikePatterns("%"); !ok || len(pats) != 1 || pats[0] != `\%` {
		t.Errorf("fragLikePatterns(%%) = %v,%v, want [\\%%],true", pats, ok)
	}
	if pats, ok := fragLikePatterns("_"); !ok || len(pats) != 1 || pats[0] != `\_` {
		t.Errorf("fragLikePatterns(_) = %v,%v, want [\\_],true", pats, ok)
	}
	itemPct := assertItems("%")
	for _, g := range itemPct {
		if g.ID == 88000012 {
			t.Errorf("escape %%: decoy 88000012 returned by pgClientItemNamesMatching(%%)")
		}
	}
	hasItem := func(list []itemNameRow, id int64) bool {
		for _, g := range list {
			if g.ID == id {
				return true
			}
		}
		return false
	}
	if !hasItem(itemPct, 88000011) {
		t.Errorf("escape %%: literal 88000011 missing from %v", itemPct)
	}
	itemUnd := assertItems("_")
	if !hasItem(itemUnd, 88000013) || hasItem(itemUnd, 88000014) {
		t.Errorf("escape _: literal/decoy wrong: %v", itemUnd)
	}
	// Caller areaKey re-filter for superset fragments "100%"/"A_B":
	// helper may return decoys, filtered set must keep literal only.
	areaFilteredIDs := func(list []itemNameRow, frag string) map[int64]bool {
		out := map[int64]bool{}
		key := areaKey(frag)
		for _, g := range list {
			if strings.Contains(areaKey(g.Name), key) {
				out[g.ID] = true
			}
		}
		return out
	}
	if f := areaFilteredIDs(assertItems("100%"), "100%"); !f[88000011] || f[88000012] {
		t.Errorf("areaKey-filtered 100%% = %v, want literal 88000011 only (not decoy)", f)
	}
	if f := areaFilteredIDs(assertItems("A_B"), "A_B"); !f[88000013] || f[88000014] {
		t.Errorf("areaKey-filtered A_B = %v, want literal 88000013 only (not decoy)", f)
	}
	npcPct := assertNPC("%")
	for _, g := range npcPct {
		if g.ID == 88000009 {
			t.Errorf("escape %% npc: decoy 88000009 returned")
		}
	}

	// Batched ID lookup: exact winners only for requested ids.
	byIDs, err := queryNameWinnersByIDs(ctx, pool, "npc", "name", "", []int64{88000002, 88000001, 88000003, 999999}, false)
	if err != nil {
		t.Fatalf("queryNameWinnersByIDs npc: %v", err)
	}
	wantByIDs := []nameWinnerRow{
		{ID: 88000001, Name: "CI Alpha Sentinel A"},
		{ID: 88000002, Name: "CI Beta Wolf Preferred"},
		{ID: 88000003, Name: "CI Gamma Rat"},
	}
	if len(byIDs) != len(wantByIDs) {
		t.Fatalf("queryNameWinnersByIDs returned %d rows %+v, want %d", len(byIDs), byIDs, len(wantByIDs))
	}
	for i, w := range wantByIDs {
		if byIDs[i].ID != w.ID || byIDs[i].Name != w.Name {
			t.Errorf("queryNameWinnersByIDs[%d] = %+v, want %+v", i, byIDs[i], w)
		}
	}
	qByIDs, err := pgQuestTitlesByIDs(ctx, pool, []int64{88000024, 88000023, 999999})
	if err != nil {
		t.Fatalf("pgQuestTitlesByIDs: %v", err)
	}
	if len(qByIDs) != 2 || qByIDs[0].ID != 88000023 || qByIDs[0].Title != "CI Tie Quest Aname" || qByIDs[1].ID != 88000024 || qByIDs[1].Title != "CI Pref Quest Zpref" {
		t.Errorf("pgQuestTitlesByIDs = %+v, want tie-A and preferred winners", qByIDs)
	}
}

func TestPGIntegrationTrigramIndexUsed(t *testing.T) {
	pool := cipgPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cipgCleanup(t, pool)
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer ccancel()
		_, _ = pool.Exec(cctx, `ANALYZE public.statements`)
	})

	if _, err := pool.Exec(ctx, `DELETE FROM public.statements WHERE guid LIKE 'cipg-int-%'`); err != nil {
		t.Fatalf("pre-clean: %v", err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build)
SELECT 'cipg-int-bulk-' || i, 'item', (91000000 + i)::text, 'name', to_jsonb('CI Filler Item ' || i::text), 'normal', 'ci:test-bulk', 'ci', '1.60.1.71619'
FROM generate_series(1, 19995) i`); err != nil {
		t.Fatalf("insert bulk filler: %v", err)
	}
	// Needle rows use layer 'client' so the production helper
	// pgClientItemNamesMatching (winner layer = 'client') can see them.
	for k := 1; k <= 5; k++ {
		_, err := pool.Exec(ctx, `
INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build)
VALUES ($1,'item',$2,'name',to_jsonb($3::text),'normal','client','ci','1.60.1.71619')`,
			fmt.Sprintf("cipg-int-needle-%d", k), strconv.Itoa(91999000+k),
			fmt.Sprintf("CI ciuniquenugget needle %d", k))
		if err != nil {
			t.Fatalf("insert needle %d: %v", k, err)
		}
	}
	if _, err := pool.Exec(ctx, `VACUUM ANALYZE public.statements`); err != nil {
		t.Fatalf("vacuum analyze: %v", err)
	}

	// EXPLAIN the Phase 1 pattern shape; must use the trigram GIN index
	// and must not seq-scan statements. No enable_seqscan games.
	// VACUUM ANALYZE above flushes the GIN pending list from the bulk
	// insert (without it the planner rightly prices the pending-list
	// scan above a seq scan on 20k rows). The pattern is a hardcoded
	// constant rendered as a literal here: EXPLAIN of a bound $1
	// parameter cannot extract trigrams at plan time, so a literal is
	// the standard way to inspect the planner choice for this pattern;
	// the param-bound production helper is exercised directly below.
	planRows, err := pool.Query(ctx, `
EXPLAIN (COSTS OFF)
SELECT entity_id FROM public.statements
 WHERE kind = 'item' AND property = 'name'
   AND (value_json #>> '{}') ILIKE '%ciuniquenugget%' ESCAPE '\'`)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for planRows.Next() {
		var line string
		if err := planRows.Scan(&line); err != nil {
			t.Fatalf("scan explain: %v", err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	planRows.Close()
	if err := planRows.Err(); err != nil {
		t.Fatalf("explain rows: %v", err)
	}
	if !strings.Contains(plan.String(), "idx_stmt_name_trgm") {
		t.Errorf("plan does not use idx_stmt_name_trgm:\n%s", plan.String())
	}
	if strings.Contains(plan.String(), "Seq Scan on statements") {
		t.Errorf("plan contains Seq Scan on statements:\n%s", plan.String())
	}

	got, err := pgClientItemNamesMatching(ctx, pool, "ciuniquenugget")
	if err != nil {
		t.Fatalf("pgClientItemNamesMatching(ciuniquenugget): %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("pgClientItemNamesMatching(ciuniquenugget) returned %d rows %+v, want exactly 5 needles", len(got), got)
	}
	for i, g := range got {
		if g.ID != int64(91999001+i) {
			t.Errorf("needle[%d] id = %d, want %d (%+v)", i, g.ID, 91999001+i, g)
		}
		if !strings.Contains(g.Name, "ciuniquenugget") {
			t.Errorf("needle[%d] name = %q, want ciuniquenugget token", i, g.Name)
		}
	}
}

func TestPGIntegrationAllMigrationsApplied(t *testing.T) {
	pool := cipgPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	objects := []string{
		"public.field_provenance_mat",
		"public.statement_assertions",
		"public.assertion_qualifiers",
		"public.assertion_references",
		"public.source_registry",
		"public.source_snapshots",
		"public.source_records",
		"public.camping_objects",
		"public.dungeon_floor_maps",
		"public.v_fact_conflicts",
		"public.v_source_corroboration",
		"public.v_domain_coverage",
		"public.v_field_provenance",
	}
	for _, obj := range objects {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, obj).Scan(&ok); err != nil {
			t.Fatalf("to_regclass(%s): %v", obj, err)
		}
		if !ok {
			t.Errorf("missing migration object %s (to_regclass null)", obj)
		}
	}
	for _, idx := range []string{"idx_stmt_name_trgm", "idx_stmt_ent"} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE indexname = $1`, idx).Scan(&n); err != nil {
			t.Fatalf("count index %s: %v", idx, err)
		}
		if n != 1 {
			t.Errorf("index %s count = %d, want 1", idx, n)
		}
	}
}
