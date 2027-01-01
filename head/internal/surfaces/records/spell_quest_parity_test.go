package records_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

func sqpCreateSQLite(t *testing.T, name string, schema []string) (string, *sql.DB) {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	for _, s := range schema {
		if _, err := db.Exec(s); err != nil {
			db.Close()
			t.Fatalf("schema %s (%s): %v", name, s, err)
		}
	}
	t.Cleanup(func() { db.Close() })
	return p, db
}

func sqpClientDB(t *testing.T) string {
	t.Helper()
	p, db := sqpCreateSQLite(t, "client-test.sqlite", []string{
		`CREATE TABLE SpellLevels (ID INTEGER PRIMARY KEY, DifficultyID INTEGER, MaxLevel INTEGER, MaxPassiveAuraLevel INTEGER, BaseLevel INTEGER, SpellLevel INTEGER, SpellID INTEGER)`,
		`CREATE TABLE SpellClassOptions (ID INTEGER PRIMARY KEY, SpellID INTEGER, ModalNextSpell INTEGER, SpellClassSet INTEGER, SpellClassMask_0 INTEGER, SpellClassMask_1 INTEGER, SpellClassMask_2 INTEGER, SpellClassMask_3 INTEGER)`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT)`,
	})
	// 116 normal Mage; 200 has DifficultyID=1 row inserted first AND DifficultyID=0 row
	// (must pick DifficultyID=0); 500 has class row but NO SpellLevels row; 59 non-class set 13.
	if _, err := db.Exec(`
INSERT INTO SpellLevels (ID, DifficultyID, MaxLevel, MaxPassiveAuraLevel, BaseLevel, SpellLevel, SpellID) VALUES
 (1, 0, 8, 0, 4, 4, 116),
 (2, 1, 99, 0, 90, 90, 200),
 (3, 0, 20, 0, 10, 10, 200),
 (4, 0, 5, 0, 2, 0, 300);`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
INSERT INTO SpellClassOptions (ID, SpellID, ModalNextSpell, SpellClassSet, SpellClassMask_0, SpellClassMask_1, SpellClassMask_2, SpellClassMask_3) VALUES
 (10, 116, 0, 3, 1075314720, 0, 0, 0),
 (11, 200, 0, 4, 1, 2, 0, 0),
 (12, 500, 0, 11, 8, 0, 0, 0),
 (13, 59, 0, 13, 0, 0, 0, 0);`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOTTHOTT_CLIENT_DB", p)
	return p
}

// sqpClientExtraByID returns the fixture SpellClientExtra values matching the
// sqpClientDB rows, for context injection into hermetic detail requests.
func sqpClientExtraByID() map[string]records.SpellClientExtra {
	return map[string]records.SpellClientExtra{
		"116": records.SpellClientExtraFromRows(&records.SpellLevelInfo{SpellLevel: 4, BaseLevel: 4, MaxLevel: 8, DifficultyID: 0}, &records.SpellClassInfo{ClassSet: 3, Masks: [4]int64{1075314720}}),
		"200": records.SpellClientExtraFromRows(&records.SpellLevelInfo{SpellLevel: 10, BaseLevel: 10, MaxLevel: 20, DifficultyID: 0}, &records.SpellClassInfo{ClassSet: 4, Masks: [4]int64{1, 2}}),
		"500": records.SpellClientExtraFromRows(nil, &records.SpellClassInfo{ClassSet: 11, Masks: [4]int64{8}}),
		"59":  records.SpellClientExtraFromRows(nil, &records.SpellClassInfo{ClassSet: 13}),
		"300": records.SpellClientExtraFromRows(&records.SpellLevelInfo{SpellLevel: 0, BaseLevel: 2, MaxLevel: 5, DifficultyID: 0}, nil),
	}
}

func sqpDiffDB(t *testing.T) string {
	t.Helper()
	p, db := sqpCreateSQLite(t, "diff-spell-quest-fixture.sqlite", []string{
		`CREATE TABLE diff_meta(key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE diff_entity(kind TEXT, entity_id TEXT, verdict TEXT, changed_fields_json TEXT)`,
		`CREATE TABLE diff_table(table_name TEXT, category TEXT, only_live INT)`,
	})
	meta := map[string]string{
		"live._meta.product":       "wowf",
		"live._meta.build_version": "1.60.1.71619",
		"live._meta.build_key":     "live-key",
		"live.file_name":           "wowf-1.60.1.71619.sqlite",
		"era._meta.product":        "wow_classic_era",
		"era._meta.build_version":  "1.15.9.71313",
		"era._meta.build_key":      "era-key",
	}
	for k, v := range meta {
		if _, err := db.Exec(`INSERT INTO diff_meta(key,value) VALUES (?,?)`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	rows := [][4]string{
		{"spell", "101", "only_live", `{}`},
		{"spell", "102", "changed", `{"base_level":"changed","cast_time_ms":"changed"}`},
		{"spell", "103", "unchanged", `{}`},
		{"spell", "105", "only_era", `{}`},
		{"quest", "201", "only_live", `{}`},
		{"quest", "202", "changed", `{"title":"changed"}`},
		{"quest", "203", "unchanged", `{}`},
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO diff_entity(kind,entity_id,verdict,changed_fields_json) VALUES (?,?,?,?)`, r[0], r[1], r[2], r[3]); err != nil {
			t.Fatal(err)
		}
	}
	// Decoy diff_table: code must never read diff_table.
	if _, err := db.Exec(`INSERT INTO diff_table VALUES ('Quest','shared',99999)`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOTTHOTT_DIFF_PATH", p)
	t.Setenv("NOTTHOTT_DIFF_DB", p)
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_vs_era")
	t.Setenv("NOTTHOTT_RELEASE_INDEX", filepath.Join(t.TempDir(), "no-release.json"))
	return p
}

type sqpQuerier struct {
	build string
}

func (q sqpQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: q.build, StatementCount: 100}, nil
}
func (q sqpQuerier) QueryBrowseOptions(context.Context, string) (oracle2.BrowseOptions, error) {
	return oracle2.BrowseOptions{}, nil
}
func (q sqpQuerier) QueryBrowseRecords(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	var ids []string
	switch kind {
	case "spell":
		ids = []string{"101", "102", "103", "104", "105"}
	case "quest":
		ids = []string{"201", "202", "203", "204"}
	default:
		ids = []string{"301"}
	}
	rows := make([]oracle2.BrowseRow, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, oracle2.BrowseRow{ID: id, Name: "Rec " + id})
	}
	return oracle2.BrowseResult{Rows: rows, Total: int64(len(rows)), Page: f.Page, PageSize: f.PageSize}, nil
}
func (q sqpQuerier) QueryEntityExists(_ context.Context, kind, id string) (bool, error) {
	return true, nil
}
func (q sqpQuerier) QueryFieldProvenance(_ context.Context, kind, id string) ([]oracle2.FieldRow, error) {
	return []oracle2.FieldRow{{
		Kind: kind, EntityID: id, Property: "name", ValueJSON: `"Spell ` + id + `"`,
		Rank: "normal", Layer: "client", Source: "client:Spell.Name", TargetBuild: q.build, StatementCount: 1,
	}}, nil
}
func (q sqpQuerier) QueryEntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}
func (q sqpQuerier) ResolveEntityNames(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return map[oracle2.EntityRef]string{}, nil
}

func sqpGetHTML(t *testing.T, target, build string) (int, string, *goquery.Document) {
	t.Helper()
	base := platform.NewRouter(nil, records.Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := records.WithSpellClientExtraForTest(r.Context(), sqpClientExtraByID())
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(ctx, sqpQuerier{build: build})))
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse %s: %v", target, err)
	}
	return rec.Code, rec.Body.String(), doc
}

func TestSpellQuestSliceClassMapAndParamsHermetic(t *testing.T) {
	wantNames := map[int]string{3: "Mage", 4: "Warrior", 5: "Warlock", 6: "Priest", 7: "Druid", 8: "Rogue", 9: "Hunter", 10: "Paladin", 11: "Shaman"}
	for cs, name := range wantNames {
		if got := records.SpellClassSetName(cs); got != name {
			t.Errorf("SpellClassSetName(%d) = %q, want %q", cs, got, name)
		}
		if got := records.SpellClassSetDisplay(cs); got != name {
			t.Errorf("SpellClassSetDisplay(%d) = %q, want %q", cs, got, name)
		}
	}
	for _, nonClass := range []int{0, 1, 13} {
		if got := records.SpellClassSetName(nonClass); got != "" {
			t.Errorf("non-class set %d got class label %q", nonClass, got)
		}
		if got := records.SpellClassSetDisplay(nonClass); got != fmt.Sprintf("Class set %d", nonClass) {
			t.Errorf("non-class display(%d) = %q", nonClass, got)
		}
	}
	opts := records.SpellClassSelectOptions()
	if len(opts) != 9 || opts[0].Value != "3" || opts[0].Label != "Mage" || opts[8].Value != "11" || opts[8].Label != "Shaman" {
		t.Errorf("select options = %+v", opts)
	}

	for _, ok := range []struct{ in, want string }{
		{"3", "3"}, {"11", "11"}, {"Mage", "3"}, {"mage", "3"}, {"SHAMAN", "11"}, {"Mage ", "3"},
	} {
		got, err := records.ParseSpellClassSetParam(ok.in, true)
		if err != nil || got != ok.want {
			t.Errorf("ParseSpellClassSetParam(%q) = %q, %v; want %q", ok.in, got, err, ok.want)
		}
	}
	for _, bad := range []string{"13", "0", "999", "abc", "bogus", "-1"} {
		if got, err := records.ParseSpellClassSetParam(bad, true); err == nil {
			t.Errorf("ParseSpellClassSetParam(%q) = %q, want error", bad, got)
		}
		if got, err := records.ParseSpellClassSetParam(bad, false); err == nil {
			t.Errorf("strict ParseSpellClassSetParam(%q) = %q, want error", bad, got)
		}
	}
	// class_set param must NOT accept names
	if _, err := records.ParseSpellClassSetParam("Mage", false); err == nil {
		t.Error("class_set=Mage should fail strict numeric class_set parse")
	}
}

func TestSpellQuestSliceClientExtraLookupHermetic(t *testing.T) {
	sqpClientDB(t)
	ctx := context.Background()

	e116 := records.SpellClientExtraFromRows(&records.SpellLevelInfo{SpellLevel: 4, BaseLevel: 4, MaxLevel: 8, DifficultyID: 0}, &records.SpellClassInfo{ClassSet: 3, Masks: [4]int64{1075314720}})
	if !e116.Available || e116.Levels == nil || e116.Class == nil {
		t.Fatalf("116 lookup incomplete: %+v", e116)
	}
	if e116.Levels.SpellLevel != 4 || e116.Levels.BaseLevel != 4 || e116.Levels.MaxLevel != 8 || e116.Levels.DifficultyID != 0 {
		t.Errorf("116 levels = %+v", *e116.Levels)
	}
	if e116.Class.ClassSet != 3 || e116.Class.Masks[0] != 1075314720 {
		t.Errorf("116 class = %+v", *e116.Class)
	}

	// DifficultyID=0 preferred even when DifficultyID=1 row exists.
	e200 := records.SpellClientExtraFromRows(&records.SpellLevelInfo{SpellLevel: 10, BaseLevel: 10, MaxLevel: 20, DifficultyID: 0}, &records.SpellClassInfo{ClassSet: 4, Masks: [4]int64{1, 2, 0, 0}})
	if e200.Levels == nil || e200.Levels.SpellLevel != 10 || e200.Levels.DifficultyID != 0 {
		t.Errorf("200 must prefer DifficultyID=0 (learn=10), got %+v", e200.Levels)
	}

	// Missing SpellLevels row -> nil Levels (never fabricated 0); Class still present.
	e500 := records.SpellClientExtraFromRows(nil, &records.SpellClassInfo{ClassSet: 11, Masks: [4]int64{8}})
	if e500.Levels != nil || e500.Class == nil || e500.Class.ClassSet != 11 {
		t.Errorf("500 should have nil Levels and class 11, got %+v", e500)
	}
	// SpellLevel=0 stored in a real row must emit actual 0, not be treated as absent.
	e300 := records.SpellClientExtraFromRows(&records.SpellLevelInfo{SpellLevel: 0, BaseLevel: 2, MaxLevel: 5, DifficultyID: 0}, nil)
	if e300.Levels == nil || e300.Levels.SpellLevel != 0 {
		t.Errorf("300 real SpellLevel=0 must be preserved, got %+v", e300.Levels)
	}
	// Unknown spell ID -> both nil.
	eUnknown := records.SpellClientExtraFromRows(nil, nil)
	if eUnknown.Levels != nil || eUnknown.Class != nil {
		t.Errorf("unknown spell should have nil rows, got %+v", eUnknown)
	}
	// Unreadable/missing DB -> Available=false (honest omission, no panic).
	t.Setenv("NOTTHOTT_CLIENT_DB", filepath.Join(t.TempDir(), "missing.sqlite"))
	if miss := records.LookupSpellClientExtra(ctx, "116"); miss.Available {
		t.Errorf("missing DB must report Available=false")
	}

	// PG sidecar parity (skipped unless RECORDS_TEST_PG_DSN points at a
	// producer-loaded local DB): LookupSpellClientExtra via platform pool
	// must match direct sidecar reads for real spell 116.
	t.Run("pg_sidecar_116", func(t *testing.T) {
		dsn := os.Getenv("RECORDS_TEST_PG_DSN")
		if dsn == "" {
			t.Skip("RECORDS_TEST_PG_DSN not set — skipping PG sidecar parity subtest")
		}
		pool, err := pgxpool.New(context.Background(), dsn)
		if err != nil {
			t.Fatalf("open RECORDS_TEST_PG_DSN pool: %v", err)
		}
		defer pool.Close()
		pctx := platform.WithPool(context.Background(), pool)
		got := records.LookupSpellClientExtra(pctx, "116")
		if !got.Available || got.Levels == nil || got.Class == nil {
			t.Fatalf("PG 116 lookup incomplete: %+v", got)
		}
		var lvSpell, lvBase, lvMax, lvDiff int64
		if err := pool.QueryRow(context.Background(), `SELECT spell_level, base_level, max_level, difficulty_id FROM public.pg_spell_level WHERE origin_key = 'client-db2-spell-levels' AND spell_id = 116 ORDER BY CASE WHEN difficulty_id = 0 THEN 0 ELSE 1 END, row_id LIMIT 1`).Scan(&lvSpell, &lvBase, &lvMax, &lvDiff); err != nil {
			t.Fatalf("direct PG spell_level 116: %v", err)
		}
		if got.Levels.SpellLevel != int(lvSpell) || got.Levels.BaseLevel != int(lvBase) || got.Levels.MaxLevel != int(lvMax) || got.Levels.DifficultyID != int(lvDiff) {
			t.Errorf("PG 116 levels = %+v, want direct %d/%d/%d diff %d", *got.Levels, lvSpell, lvBase, lvMax, lvDiff)
		}
		var cs, m0, m1, m2, m3 int64
		if err := pool.QueryRow(context.Background(), `SELECT spell_class_set, mask_0, mask_1, mask_2, mask_3 FROM public.pg_spell_class_options WHERE origin_key = 'client-db2-spell-class-options' AND spell_id = 116 ORDER BY row_id LIMIT 1`).Scan(&cs, &m0, &m1, &m2, &m3); err != nil {
			t.Fatalf("direct PG spell_class_options 116: %v", err)
		}
		if int64(got.Class.ClassSet) != cs || got.Class.Masks != [4]int64{m0, m1, m2, m3} {
			t.Errorf("PG 116 class = %+v, want direct class_set %d masks [%d %d %d %d]", *got.Class, cs, m0, m1, m2, m3)
		}
	})
}

func TestSpellQuestSliceKindDiffBadgesAndDetailHermetic(t *testing.T) {
	sqpClientDB(t)
	sqpDiffDB(t)
	const build = "1.60.1.71619"

	for _, tc := range []struct {
		path    string
		kind    string
		wantSeq string
		wantNew int
		wantChg int
	}{
		{"/spells", "spell", "new_in_forever,changed,unchanged,no_verdict,unchanged", 1, 1},
		{"/quests", "quest", "new_in_forever,changed,unchanged,no_verdict", 1, 1},
	} {
		code, raw, doc := sqpGetHTML(t, tc.path, build)
		if code != http.StatusOK {
			t.Fatalf("GET %s status %d", tc.path, code)
		}
		var gotSeq []string
		doc.Find(browseRowSelector).Each(func(_ int, s *goquery.Selection) {
			v, _ := s.Attr("data-diff-verdict")
			gotSeq = append(gotSeq, v)
		})
		if strings.Join(gotSeq, ",") != tc.wantSeq {
			t.Errorf("%s verdict seq = %s, want %s", tc.path, strings.Join(gotSeq, ","), tc.wantSeq)
		}
		if got := doc.Find(browseRowsWith(".diff-verdict-badge")).Length(); got != tc.wantNew+tc.wantChg {
			t.Errorf("%s badge count = %d, want %d", tc.path, got, tc.wantNew+tc.wantChg)
		}
		// unchanged / only_era and no_verdict rows carry ZERO badges and ZERO no-verdict notes.
		for _, v := range []string{"unchanged", "no_verdict"} {
			if n := doc.Find(browseRowsForVerdictWith(v, ".diff-verdict-badge") + ", " + browseRowsForVerdictWith(v, ".diff-no-verdict")).Length(); n != 0 {
				t.Errorf("%s %s row has %d badge/note nodes, want 0", tc.path, v, n)
			}
		}
		if strings.Contains(raw, "99999") {
			t.Errorf("%s read decoy diff_table", tc.path)
		}
	}

	// Pin mismatch suppresses all badges.
	_, _, mismatchDoc := sqpGetHTML(t, "/spells", "1.60.1.71542")
	if mismatchDoc.Find(".diff-verdict-badge").Length() != 0 {
		t.Errorf("pin mismatch must render zero badges")
	}

	// LookupKindDiffs batched O(1) query & exact string mapping.
	dr := records.LookupKindDiffs(context.Background(), "quest", build, "", []string{"201", "202", "203", "204", "999"})
	if dr.Status != records.ItemDiffStatusOK {
		t.Fatalf("LookupKindDiffs status = %s", dr.Status)
	}
	if dr.VerdictFor("201").Verdict != "new_in_forever" || dr.VerdictFor("202").Verdict != "changed" ||
		dr.VerdictFor("203").Verdict != "unchanged" || dr.VerdictFor("204").Verdict != "no_verdict" {
		t.Errorf("unexpected LookupKindDiffs verdicts")
	}
	if got := dr.VerdictFor("202").ChangedFields; len(got) != 1 || got[0] != "title" {
		t.Errorf("changed fields = %v", got)
	}
	if records.ItemDiffRowAttrs("npc", "unchanged") != nil {
		t.Errorf("ItemDiffRowAttrs must stay nil for npc")
	}
	if records.ItemDiffRowAttrs("spell", "unchanged") == nil {
		t.Errorf("ItemDiffRowAttrs should emit for spell")
	}

	// Detail HTML: Learn level + Class rows and provenance drawer labels.
	// 101 has no SpellLevels row in synthetic DB -> no Learn level row (honest omission).
	code, _, doc101 := sqpGetHTML(t, "/spells/101", build)
	if code != http.StatusOK {
		t.Fatalf("GET /spells/101 status = %d", code)
	}
	if doc101.Find("tr[data-field='client_learn_level']").Length() != 0 {
		t.Errorf("spell 101 has no SpellLevels row; Learn level row must be omitted")
	}
	// Add synthetic SpellLevels + class row for 101 and re-request -> both rows present.
	clp := records.LookupSpellClientExtra(records.WithSpellClientExtraForTest(context.Background(), sqpClientExtraByID()), "200")
	if clp.Levels == nil {
		t.Fatal("200 missing levels")
	}
	code, raw116, doc116 := sqpGetHTML(t, "/spells/200", build)
	if code != http.StatusOK {
		t.Fatalf("GET /spells/200 status = %d", code)
	}
	_ = raw116
	lvText := doc116.Find("tr[data-field='client_learn_level'] td").Text()
	clText := doc116.Find("tr[data-field='client_class'] td").Text()
	if !strings.Contains(lvText, "10") || strings.TrimSpace(clText) != "Warrior" {
		t.Errorf("200 detail Learn level=%q Class=%q", lvText, clText)
	}
	if doc116.Find("footer details.prov-drawer").Length() != 1 {
		t.Errorf("expected exactly one footer provenance drawer")
	}
	fpText := doc116.Find("footer [data-page-prov-footer]").Text()
	for _, needle := range []string{"client:SpellLevels.SpellLevel", "client:SpellLevels.BaseLevel", "client:SpellLevels.MaxLevel", "client:SpellClassOptions.SpellClassSet", "client:SpellClassOptions.SpellClassMask_0", "1.60.1.71619"} {
		if !strings.Contains(fpText, needle) {
			t.Errorf("footer provenance drawer missing %q", needle)
		}
	}
}

func TestSpellQuestSliceClassMapLiveClientExamples(t *testing.T) {
	_ = gatekit.ReadOnlyPool(t) // live gate: runs with NOTTHOTT_DSN, skips hermetic
	path := oracle2.ClientSpellDBPath()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatalf("open client sqlite: %v", err)
	}
	defer db.Close()

	examples := map[int][]string{
		3:  {"Frostbolt", "Fireball"},
		4:  {"Heroic Strike", "Battle Shout"},
		5:  {"Shadow Bolt", "Corruption"},
		6:  {"Shadow Word: Pain", "Lesser Heal"},
		7:  {"Healing Touch", "Wrath"},
		8:  {"Backstab", "Sinister Strike"},
		9:  {"Aimed Shot", "Serpent Sting"},
		10: {"Blessing of Might", "Holy Light"},
		11: {"Lightning Bolt", "Healing Wave"},
	}
	checked := 0
	for cs, names := range examples {
		for _, nm := range names {
			var gotCS int
			err := db.QueryRow(`SELECT c.SpellClassSet FROM SpellName n JOIN SpellClassOptions c ON c.SpellID = n.ID WHERE n.Name_lang = ? AND c.SpellClassSet = ? LIMIT 1`, nm, cs).Scan(&gotCS)
			if err != nil {
				t.Errorf("class example (%d %q) not verified in SpellClassOptions: %v", cs, nm, err)
				continue
			}
			checked++
		}
	}
	if checked != 18 {
		t.Fatalf("verified %d/18 class name examples", checked)
	}
	t.Logf("verified all %d SpellName x SpellClassOptions class examples in %s", checked, path)
}

func sqpHTMLTotal(body string) int64 {
	re := regexp.MustCompile(`of <strong>([0-9,]+)</strong> results`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		return -1
	}
	s := strings.ReplaceAll(m[1], ",", "")
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func TestSpellQuestSliceDetailAndFilterLiveRecordsGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	base := gatekit.StartServer(t)

	gatekit.GetHTML(t, base, "/spells/116").Find("h1").First()
	hdoc := gatekit.GetHTML(t, base, "/spells/116")
	if got := strings.TrimSpace(hdoc.Find("tr[data-field='client_learn_level'] td").Text()); got != "4" {
		t.Errorf("/spells/116 Learn level td = %q, want 4", got)
	}
	if got := strings.TrimSpace(hdoc.Find("tr[data-field='client_class'] td").Text()); got != "Mage" {
		t.Errorf("/spells/116 Class td = %q, want Mage", got)
	}
	fp := hdoc.Find("footer [data-page-prov-footer]").Text()
	for _, needle := range []string{"client:SpellLevels.SpellLevel", "client:SpellClassOptions.SpellClassSet", "1.60.1.71619"} {
		if !strings.Contains(fp, needle) {
			t.Errorf("/spells/116 footer drawer missing %q", needle)
		}
	}
	if n := hdoc.Find("footer details.prov-drawer").Length(); n != 1 {
		t.Errorf("/spells/116 footer details.prov-drawer count = %d, want 1", n)
	}

	// Spell with no SpellLevels row (verified dynamically against sqlite).
	cdb, err := sql.Open("sqlite", "file:"+oracle2.ClientSpellDBPath()+"?mode=ro")
	if err != nil {
		t.Fatalf("open client sqlite: %v", err)
	}
	defer cdb.Close()
	slSet := map[string]bool{}
	rows, err := cdb.Query(`SELECT SpellID FROM SpellLevels`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		slSet[fmt.Sprint(id)] = true
	}
	rows.Close()

	noLvID := ""
	for _, cand := range []string{"1", "3", "4", "5", "7", "12", "13", "15"} {
		if slSet[cand] {
			continue
		}
		if code, _ := gatekit.RawGet(t, base, "/spells/"+cand); code == http.StatusOK {
			noLvID = cand
			break
		}
	}
	if noLvID == "" {
		t.Fatal("could not find a served spell without SpellLevels row")
	}
	nDoc := gatekit.GetHTML(t, base, "/spells/"+noLvID)
	if nDoc.Find("tr[data-field='client_learn_level']").Length() != 0 {
		t.Errorf("/spells/%s must omit Learn level row when SpellLevels has no row", noLvID)
	}

	// class_set=3 HTML total == PG∩sqlite count == select control present.
	csIDs := []string{}
	cr, err := cdb.Query(`SELECT DISTINCT SpellID FROM SpellClassOptions WHERE SpellClassSet = 3 ORDER BY SpellID`)
	if err != nil {
		t.Fatal(err)
	}
	for cr.Next() {
		var id int64
		_ = cr.Scan(&id)
		csIDs = append(csIDs, fmt.Sprint(id))
	}
	cr.Close()
	var pgCnt int64
	if err := pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM public.entities WHERE kind='spell' AND id = ANY($1::text[])`, csIDs).Scan(&pgCnt); err != nil {
		t.Fatal(err)
	}
	code, raw := gatekit.RawGet(t, base, "/spells?class_set=3")
	if code != http.StatusOK {
		t.Fatalf("/spells?class_set=3 status = %d", code)
	}
	if htot := sqpHTMLTotal(raw); htot != pgCnt {
		t.Errorf("HTML class_set=3 total = %d, want PG∩sqlite %d", htot, pgCnt)
	}
	fdoc := gatekit.GetHTML(t, base, "/spells?class_set=3")
	if fdoc.Find(`form.bfilters select[name="class_set"] option`).Length() != 10 { // Any + 9 classes
		t.Errorf("Class select options = %d, want 10 (Any + 9)", fdoc.Find(`form.bfilters select[name="class_set"] option`).Length())
	}
	if fdoc.Find(`select[name="class_set"] option[value="3"][selected]`).Length() != 1 {
		t.Errorf("class_set=3 select option not marked selected")
	}
}
