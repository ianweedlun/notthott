package records_test

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestNPCMapCaptionSingularAndPluralPointGrammar298(t *testing.T) {
	artDir := t.TempDir()
	writePNGSized(t, filepath.Join(artDir, "1429.png"), 1200, 800)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", artDir)

	cases := []struct {
		name   string
		points string
		want   string
		notIn  string
	}{
		{
			name:   "singular",
			points: `[{"x":33.33,"y":41.42,"map":12}]`,
			want:   "1 pin for 1 verified zone point here (1 total) · world:questie",
			notIn:  "1 verified zone points here",
		},
		{
			name:   "plural",
			points: `[{"x":33.33,"y":41.42,"map":12},{"x":60,"y":70,"map":12}]`,
			want:   "1 pin for 2 verified zone points here (2 total) · world:questie",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := &fakeExtraQuerier{
				fields: map[string][]oracle2.FieldRow{
					"npc:1213": {fieldRow("npc", "1213", "name", `"Godric Rothgar"`)},
				},
				stmts: []oracle2.StatementRow{
					stmtRow("zone", "12", "name", "client", `"Elwynn Forest"`),
					stmtRow("zone", "12", "uimap_id", "client", "1429"),
					stmtRow("npc_spawn", "1213", "points", "world:questie", tc.points),
				},
				names: map[oracle2.EntityRef]string{
					{Kind: "npc", ID: "1213"}: "Godric Rothgar",
					{Kind: "zone", ID: "12"}:  "Elwynn Forest",
				},
			}
			doc := semtest.ParseHTML(t, getDetailHTML(t, newExtraRouter(q), "/npcs/1213"))
			capText := doc.Find("section[data-section='locations'] figure.record-map figcaption").Text()
			if !strings.Contains(capText, tc.want) {
				t.Errorf("caption = %q, want substring %q", capText, tc.want)
			}
			if tc.notIn != "" && strings.Contains(capText, tc.notIn) {
				t.Errorf("caption = %q, must not contain %q", capText, tc.notIn)
			}
		})
	}
}

func TestItemSourceMapCaptionZoneScopeLabel298(t *testing.T) {
	artDir := t.TempDir()
	writePNGSized(t, filepath.Join(artDir, "1436.png"), 2000, 1000)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", artDir)

	var srcEntries []string
	var stmts []oracle2.StatementRow
	for i := 1; i <= 50; i++ {
		nid := 5000 + i
		srcEntries = append(srcEntries, fmt.Sprintf(`{"source_id":%d,"source_kind":"npc","chance":12.5}`, nid))
		arr := fmt.Sprintf(`[{"x":%.2f,"y":%.2f,"map":40}]`, float64(i), float64(i)+0.25)
		stmts = append(stmts, stmtRow("npc_spawn", strconv.Itoa(nid), "points", "world:questie", arr))
	}
	itemSrcArr := "[" + strings.Join(srcEntries, ",") + "]"
	stmts = append(stmts,
		stmtRow("item_source", "2589", "designed", "world:polestar", itemSrcArr),
		stmtRow("zone", "40", "name", "client", `"Westfall"`),
		stmtRow("zone", "40", "uimap_id", "client", "1436"),
	)
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"item:2589": {fieldRow("item", "2589", "name", `"Linen Cloth"`)},
		},
		stmts: stmts,
		names: map[oracle2.EntityRef]string{{Kind: "zone", ID: "40"}: "Westfall"},
	}

	body := getDetailHTML(t, newExtraRouter(q), "/items/2589")
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse item HTML: %v", err)
	}

	// Clean single-winner UI: item detail pages no longer render the Source map
	// section or its pins/captions.
	if n := doc.Find("section[data-section='item-source-map'], #item-source-map").Length(); n != 0 {
		t.Errorf("item page must not render source map section (count=%d)", n)
	}
	if n := doc.Find("a[href='#item-source-map']").Length(); n != 0 {
		t.Errorf("item page must not link to #item-source-map (count=%d)", n)
	}
	if pageText := doc.Text(); strings.Contains(pageText, "Source map") || strings.Contains(pageText, "positioned source NPCs") {
		t.Errorf("source-map caption leaked into item page HTML")
	}

	// The fixture's 50 item-source rows still drive the clean How to obtain
	// table cap (30 shown) and its count copy.
	sec := doc.Find("section[data-section='item-sources']")
	if sec.Length() != 1 {
		t.Fatalf("missing How to obtain section: %d", sec.Length())
	}
	if got := strings.TrimSpace(sec.Find("h2.rec-h2").First().Text()); got != "How to obtain" {
		t.Errorf("item sources heading = %q, want How to obtain", got)
	}
	if got := sec.Find("table.sources-table tbody tr").Length(); got != 30 {
		t.Fatalf("item source rows = %d, want 30 capped rows", got)
	}
	if got := sec.Text(); !strings.Contains(got, "Showing 30 of 50 sources") {
		t.Errorf("item sources cap copy missing: %q", got)
	}
}
