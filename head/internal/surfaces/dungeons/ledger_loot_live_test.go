package dungeons

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWave1BDungeon36LiveLoot(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live RO dungeon loot test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect RO pool: %v", err)
	}
	defer pool.Close()

	q := poolQuerier{pool: pool}
	rec, err := q.Detail(ctx, "36")
	if err != nil || rec == nil {
		t.Fatalf("Detail(36): %v", err)
	}
	npcIDs, bossNames := matchedBossNPCs(rec)
	baseStmts, err := q.ItemSourceRows(ctx, npcIDs)
	if err != nil {
		t.Fatalf("ItemSourceRows: %v", err)
	}
	_, beforeTotal := collectMatchedLoot(baseStmts, bossNames)

	drops, err := oracle2.QueryLedgerDropRatesForNPCs(ctx, pool, npcIDs)
	if err != nil {
		t.Fatalf("QueryLedgerDropRatesForNPCs: %v", err)
	}
	lRows := ledgerDropRateStatements(drops, bossNames)
	mergedStmts := append(append([]oracle2.StatementRow(nil), baseStmts...), lRows...)
	// Full uncapped merged pair set via dedupeCollectedLoot to check notable pair membership.
	rawAll := make([]collectedLoot, 0)
	for _, st := range mergedStmts {
		for _, e := range parseItemSourceValue(st.ValueJSON) {
			if e.SourceKind != "npc" {
				continue
			}
			sid, ok := e.sourceIDInt()
			if !ok {
				continue
			}
			if _, matched := bossNames[sid]; !matched {
				continue
			}
			rawAll = append(rawAll, collectedLoot{itemID: st.EntityID, npcID: sid, chance: e.Chance, property: st.Property, layer: st.Layer})
		}
	}
	allMerged := dedupeCollectedLoot(rawAll)
	pairInFull := map[[2]string]bool{}
	for _, c := range allMerged {
		pairInFull[[2]string{c.itemID, strconv.FormatInt(c.npcID, 10)}] = true
	}

	afterRows, afterTotal, err := loadDungeonLoot(ctx, q, rec)
	if err != nil {
		t.Fatalf("loadDungeonLoot: %v", err)
	}
	t.Logf("/dungeons/36 lootTotal before=%d after=%d len(rows)=%d Ledger batch rows=%d matched pairs=%d", beforeTotal, afterTotal, len(afterRows), len(drops), len(allMerged))
	if beforeTotal != 25 || afterTotal <= beforeTotal || len(afterRows) <= 25 {
		t.Errorf("dungeon 36 loot expansion mismatch: before=%d afterTotal=%d len(afterRows)=%d (want before 25, afterTotal>25, rendered rows>25)", beforeTotal, afterTotal, len(afterRows))
	}
	if !pairInFull[[2]string{"5191", "639"}] && !pairInFull[[2]string{"7230", "646"}] {
		// Not a hard failure on specific IDs if upstream data shifted, but log and verify PG-derived examples instead.
		t.Logf("Cruel Barb (5191,639) / Smite's Mighty Hammer (7230,646) pair presence flags: %v / %v", pairInFull[[2]string{"5191", "639"}], pairInFull[[2]string{"7230", "646"}])
	}
	t.Logf("Cruel Barb (item 5191 from NPC 639) in merged pair set: %v; Smite's Mighty Hammer (item 7230 from NPC 646) in merged pair set: %v", pairInFull[[2]string{"5191", "639"}], pairInFull[[2]string{"7230", "646"}])

	// Verify every rendered row corresponds to a real PG canonical or Ledger (item,boss) drop pair.
	validPair := map[[2]string]bool{}
	for _, c := range allMerged {
		validPair[[2]string{c.itemID, strconv.FormatInt(c.npcID, 10)}] = true
	}
	examples := make([]string, 0, 5)
	for _, r := range afterRows {
		if !validPair[[2]string{r.ItemID, strconv.FormatInt(r.BossNPCID, 10)}] {
			t.Errorf("rendered row item %s boss %d not a verified PG pair", r.ItemID, r.BossNPCID)
		}
		if len(examples) < 5 {
			examples = append(examples, fmt.Sprintf("%s(%s) from NPC %d @ %s [%s]", r.ItemName, r.ItemID, r.BossNPCID, r.ChanceText, r.Basis))
		}
	}
	t.Logf("rendered examples: %s", strings.Join(examples, "; "))

	// HTTP handler end-to-end via real poolQuerier.
	recHTTP := newDetailReq(t, "/dungeons/36", q)
	if recHTTP.Code != 200 {
		t.Fatalf("/dungeons/36 status = %d", recHTTP.Code)
	}
	body := recHTTP.Body.String()
	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Errorf("dungeon HTML leaked forbidden brand")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	sec := doc.Find(`section[aria-labelledby="loot-sources-heading"]`)
	if got := sec.Find("tbody tr").Length(); got != len(afterRows) {
		t.Errorf("rendered loot tbody rows = %d, want %d", got, len(afterRows))
	}
	if !strings.Contains(sec.Text(), fmt.Sprintf("Showing %d of %d item-source links", len(afterRows), afterTotal)) {
		t.Errorf("dungeon loot caption mismatch: %s", sec.Find("p.rmeta").Text())
	}
	// Fresh-eyes guard: visible text outside <details> never leaks raw layer names.
	secCopy := sec.Clone()
	secCopy.Find("details").Remove()
	visText := secCopy.Text()
	for _, bad := range []string{"community:foreverdb", "annot:whatitdrops", "world:polestar", "drop_rate"} {
		if strings.Contains(visText, bad) {
			t.Errorf("visible loot section leaked %q: %s", bad, visText)
		}
	}
}
