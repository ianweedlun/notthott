package dungeons

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestDungeonLootQualityChanceItemIDOrderAndCap(t *testing.T) {
	rec := deadminesStubRec() // matched boss NPC 639 (and others); use NPC 639 below.
	// Deliberately scrambled input order.
	sourceRows := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "2001", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":80,"source_id":639,"source_kind":"npc"}]`}, // grey cloth q1 @ 80%
		{Kind: "item_source", EntityID: "2006", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":99,"source_id":639,"source_kind":"npc"}]`}, // nil quality @ 99%
		{Kind: "item_source", EntityID: "2005", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":20,"source_id":639,"source_kind":"npc"}]`}, // blue q3 @ 20% (tie item_id 2003 first)
		{Kind: "item_source", EntityID: "2002", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":10,"source_id":639,"source_kind":"npc"}]`}, // blue q3 @ 10%
		{Kind: "item_source", EntityID: "2004", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":5,"source_id":639,"source_kind":"npc"}]`},  // epic q4 @ 5%
		{Kind: "item_source", EntityID: "2003", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":20,"source_id":639,"source_kind":"npc"}]`}, // blue q3 @ 20%
	}
	drops := []oracle2.LedgerDropRate{
		{ItemID: 2007, NPCID: 639, ChancePer10000: 0, RateUnknown: true, Layer: "community:foreverdb"}, // blue q3 unknown chance
		// Unknown Ledger rate on 2004 must NOT displace its measured 5% chance.
		{ItemID: 2004, NPCID: 639, ChancePer10000: 0, RateUnknown: true, Layer: "annot:whatitdrops"},
	}
	meta := []oracle2.StatementRow{
		{Kind: "item", EntityID: "2001", Property: "name", ValueJSON: `"Linen Cloth"`},
		{Kind: "item", EntityID: "2001", Property: "quality", ValueJSON: `1`},
		{Kind: "item", EntityID: "2002", Property: "name", ValueJSON: `"Blue A"`},
		{Kind: "item", EntityID: "2002", Property: "quality", ValueJSON: `3`},
		{Kind: "item", EntityID: "2003", Property: "name", ValueJSON: `"Blue B"`},
		{Kind: "item", EntityID: "2003", Property: "quality", ValueJSON: `3`},
		{Kind: "item", EntityID: "2004", Property: "name", ValueJSON: `"Epic D"`},
		{Kind: "item", EntityID: "2004", Property: "quality", ValueJSON: `4`},
		{Kind: "item", EntityID: "2005", Property: "name", ValueJSON: `"Blue C"`},
		{Kind: "item", EntityID: "2005", Property: "quality", ValueJSON: `3`},
		{Kind: "item", EntityID: "2006", Property: "name", ValueJSON: `"Unknown Quality"`},
		{Kind: "item", EntityID: "2007", Property: "name", ValueJSON: `"Blue Unknown Rate"`},
		{Kind: "item", EntityID: "2007", Property: "quality", ValueJSON: `3`},
	}
	q := ledgerLootStubQuerier{
		lootStubQuerier: &lootStubQuerier{
			stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: rec},
			sourceRows:  sourceRows,
			metaRows:    meta,
		},
		drops: drops,
	}
	rows, total, err := loadDungeonLoot(context.Background(), q, rec)
	if err != nil {
		t.Fatalf("loadDungeonLoot: %v", err)
	}
	wantOrder := []string{"2004", "2003", "2005", "2002", "2007", "2001", "2006"}
	if total != len(wantOrder) || len(rows) != len(wantOrder) {
		t.Fatalf("total/rows = %d/%d, want %d", total, len(rows), len(wantOrder))
	}
	for i, wantID := range wantOrder {
		if rows[i].ItemID != wantID {
			t.Errorf("row[%d].ItemID = %s, want %s (full order %+v)", i, rows[i].ItemID, wantID, rows)
		}
		if rows[i].ChanceText == "0%" {
			t.Errorf("row[%d] ChanceText rendered 0%%: %+v", i, rows[i])
		}
	}
	if rows[0].ChanceText != "5%" {
		t.Errorf("item 2004 chance = %q, want 5%% (unknown Ledger rate must not displace)", rows[0].ChanceText)
	}
	if rows[4].ChanceText != "not recorded" {
		t.Errorf("unknown-rate blue item ChanceText = %q, want 'not recorded'", rows[4].ChanceText)
	}

	// Verify HTML caption and rendered row order via full detail handler.
	recHTTP := newDetailReq(t, "/dungeons/36", q)
	body := recHTTP.Body.String()
	if recHTTP.Code != 200 || !strings.Contains(body, "Showing 7 of 7 item-source links") {
		t.Errorf("HTML caption mismatch: code=%d bodyHasCaption=%v", recHTTP.Code, strings.Contains(body, "Showing 7 of 7 item-source links"))
	}

	// >30 rows: quality 3 items all come before quality 1 items regardless of item_id.
	var manySrc []oracle2.StatementRow
	var manyMeta []oracle2.StatementRow
	for i := 1; i <= 5; i++ {
		id := fmt.Sprint(100 + i) // low item_ids with quality 1
		manySrc = append(manySrc, oracle2.StatementRow{Kind: "item_source", EntityID: id, Property: "designed", Layer: "world:polestar", ValueJSON: fmt.Sprintf(`[{"chance":50,"source_id":639,"source_kind":"npc"}]`)})
		manyMeta = append(manyMeta, oracle2.StatementRow{Kind: "item", EntityID: id, Property: "quality", ValueJSON: `1`})
	}
	for i := 1; i <= 35; i++ {
		id := fmt.Sprint(9000 + i)
		manySrc = append(manySrc, oracle2.StatementRow{Kind: "item_source", EntityID: id, Property: "designed", Layer: "world:polestar", ValueJSON: fmt.Sprintf(`[{"chance":%d,"source_id":639,"source_kind":"npc"}]`, i)})
		manyMeta = append(manyMeta, oracle2.StatementRow{Kind: "item", EntityID: id, Property: "quality", ValueJSON: `3`})
	}
	capQ := ledgerLootStubQuerier{
		lootStubQuerier: &lootStubQuerier{
			stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: rec},
			sourceRows:  manySrc,
			metaRows:    manyMeta,
		},
	}
	capRows, capTotal, err := loadDungeonLoot(context.Background(), capQ, rec)
	if err != nil || capTotal != 40 || len(capRows) != 30 {
		t.Fatalf("cap loadDungeonLoot = total=%d len=%d err=%v", capTotal, len(capRows), err)
	}
	for i, r := range capRows {
		if r.Quality != 3 {
			t.Errorf("capRows[%d] quality = %d (item %s), want all top 30 quality 3", i, r.Quality, r.ItemID)
		}
	}
	if capRows[0].ChanceText != "35%" {
		t.Errorf("top q3 highest chance should be 35%%, got %s", capRows[0].ChanceText)
	}
}
