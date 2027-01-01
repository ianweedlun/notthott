package pgderivedprov

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func readOracleConst(t *testing.T, relFile, constName string) string {
	t.Helper()
	b, err := os.ReadFile(relFile)
	if err != nil {
		t.Fatalf("read %s: %v", relFile, err)
	}
	re := regexp.MustCompile(`(?m)\b` + constName + `\s*=\s*"([^"]+)"`)
	m := re.FindSubmatch(b)
	if m == nil {
		t.Fatalf("const %s not found in %s", constName, relFile)
	}
	return string(m[1])
}

func assertRecordsWellFormed(t *testing.T, recs []EncodedRecord) {
	t.Helper()
	seen := map[string]bool{}
	for _, r := range recs {
		dk := r.RecordKind + "\x1f" + r.RecordKey
		if seen[dk] {
			t.Fatalf("duplicate record (kind=%s key=%s)", r.RecordKind, r.RecordKey)
		}
		seen[dk] = true
		if SHA256Hex([]byte(r.Payload)) != r.SHA256 {
			t.Fatalf("sha256 mismatch for %s payload %s", dk, r.SHA256)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(r.Payload)); err != nil {
			t.Fatalf("payload not valid JSON for %s: %v", dk, err)
		}
		if compact.String() != r.Payload {
			t.Fatalf("payload not compact for %s: %q", dk, r.Payload)
		}
	}
}

func decodeMap(t *testing.T, payload string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		t.Fatalf("unmarshal %s: %v", payload, err)
	}
	return m
}

func findRecord(t *testing.T, recs []EncodedRecord, kind, key string) EncodedRecord {
	t.Helper()
	for _, r := range recs {
		if r.RecordKind == kind && r.RecordKey == key {
			return r
		}
	}
	t.Fatalf("record %s/%s not found", kind, key)
	return EncodedRecord{}
}

func TestRulesLiteralsMatchCodeConsts(t *testing.T) {
	gotRules := readOracleConst(t, filepath.Join("..", "pipeline", "oracle", "oracle.go"), "RulesVersion")
	if RulesVersion != gotRules || RulesVersion != "1.7.0" {
		t.Fatalf("RulesVersion literal %q != oracle.RulesVersion %q", RulesVersion, gotRules)
	}
	gotSynth := readOracleConst(t, filepath.Join("..", "pipeline", "oracle", "trainer_synthesis.go"), "trainerSynthRule")
	if TrainerSynthRule != gotSynth || TrainerSynthRule != "trainer-synthesis-v1.6.1" {
		t.Fatalf("TrainerSynthRule literal %q != trainerSynthRule %q", TrainerSynthRule, gotSynth)
	}
}

func TestBuildZoneRecordsDeterminismAndMeta(t *testing.T) {
	anchors := []json.RawMessage{
		json.RawMessage(`{ "min": 9, "area_id": 40, "max": 18 }`),
		json.RawMessage(`{"area_id":50,"min":11,"max":20}`),
	}
	areas := []areaExplRow{
		{ID: 18, ExplorationLevel: 7, ParentAreaID: 12, ContinentID: 0},
		{ID: 19, ExplorationLevel: 40, ParentAreaID: 33, ContinentID: 0},
	}
	r1, err := buildZoneRecords(anchors, "1.5", "2026-12-26", areas)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := buildZoneRecords(anchors, "1.5", "2026-12-26", areas)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Fatal("zone record build not deterministic")
	}
	assertRecordsWellFormed(t, r1)
	if len(r1) != len(anchors)+len(areas)+2 {
		t.Fatalf("len(r1)=%d", len(r1))
	}
	// anchor payload is the anchor object verbatim (compact, key-sorted)
	a0 := decodeMap(t, findRecord(t, r1, "zone:anchor", "0").Payload)
	if a0["area_id"].(float64) != 40 || a0["min"].(float64) != 9 || a0["max"].(float64) != 18 || len(a0) != 3 {
		t.Fatalf("anchor0 payload = %v", a0)
	}
	meta := decodeMap(t, findRecord(t, r1, "zone:anchors_meta", "meta").Payload)
	if meta["rules_version"] != "1.5" || meta["retrieved_date"] != "2026-12-26" || meta["anchor_count"].(float64) != 2 {
		t.Fatalf("meta = %v", meta)
	}
	rule := decodeMap(t, findRecord(t, r1, "zone:rule", "rule").Payload)
	if rule["rules_version"] != "1.7.0" || rule["client_sqlite_sha256"] != PinnedClientSHA256 {
		t.Fatalf("rule = %v", rule)
	}
	cl := rule["covered_layers"].(map[string]any)
	if cl["oracle:zone_levels"].(float64) != 1468 || cl["derived_client_exploration"].(float64) != 55 ||
		cl["derived_quest_levels"].(float64) != 58 || cl["derived_npc_levels"].(float64) != 63 {
		t.Fatalf("zone covered_layers = %v", cl)
	}
	form := rule["formulas"].(map[string]any)
	if form["derived_client_exploration"] != "p10-p90" || form["derived_quest_levels"] != "p15-p85" ||
		form["derived_npc_levels"] != "p20-p80" || form["fallback"] != "min-max" {
		t.Fatalf("formulas = %v", form)
	}
	wantInputs := []string{"client:AreaTable.ExplorationLevel", "world:questie quest+npc zone levels", "annot:cjber anchors", "forever reference anchors"}
	gotInputsAny := rule["input_layers"].([]any)
	var gotInputs []string
	for _, x := range gotInputsAny {
		gotInputs = append(gotInputs, x.(string))
	}
	if !reflect.DeepEqual(gotInputs, wantInputs) {
		t.Fatalf("input_layers = %v want %v", gotInputs, wantInputs)
	}
}

func TestBuildZoneDuplicateKeyRejected(t *testing.T) {
	_, err := buildZoneRecords([]json.RawMessage{json.RawMessage(`{"a":1}`)}, "1.5", "d", []areaExplRow{
		{ID: 5, ExplorationLevel: 1}, {ID: 5, ExplorationLevel: 2},
	})
	if err == nil {
		t.Fatal("duplicate AreaTable ID should error")
	}
}

func openSyntheticSQLite(t *testing.T, stmts []string, inserts []string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "synthetic.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range append(append([]string{}, stmts...), inserts...) {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %s: %v", s, err)
		}
	}
	return p
}

func TestSQLiteLoadersOnSyntheticDBs(t *testing.T) {
	// Faction + FactionTemplate + AreaTable in one client sqlite file.
	clientPath := openSyntheticSQLite(t,
		[]string{
			`CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, ExplorationLevel INTEGER, ParentAreaID INTEGER, ContinentID INTEGER)`,
			`CREATE TABLE Faction (ID INTEGER PRIMARY KEY, Name_lang TEXT, Description_lang TEXT, ReputationIndex INTEGER, ParentFactionID INTEGER, Expansion INTEGER, FriendshipRepID INTEGER, ParagonFactionID INTEGER, RenownFactionID INTEGER)`,
			`CREATE TABLE FactionTemplate (ID INTEGER PRIMARY KEY, Faction INTEGER, FactionGroup INTEGER)`,
		},
		[]string{
			`INSERT INTO AreaTable VALUES (10, 5, 1, 0), (11, 0, 1, 0), (12, 12, 1, 1)`, // only 2 have ExplorationLevel > 0
			`INSERT INTO Faction VALUES (1, 'Alliance', '', -1, 0, 0, 0, 0, 0), (2, 'Child', 'desc', 5, 1, 2, 3, 4, 5)`,
			// include one Faction=0 row: loader must read ALL rows (454 on real file, not 453).
			`INSERT INTO FactionTemplate VALUES (100, 1, 1), (101, 1, 2), (102, 0, 3)`,
		})
	anchorsPath := filepath.Join(t.TempDir(), "anchors.json")
	if err := os.WriteFile(anchorsPath, []byte(`{"rules_version":"1.5","retrieved_date":"2026-12-26","anchors":[{"area_id":10}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	z, err := loadZoneOrigin(clientPath, anchorsPath, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	assertRecordsWellFormed(t, z.Records)
	if len(z.Records) != 1+2+1+1 { // 1 anchor + 2 area_expl + meta + rule = 5
		t.Fatalf("synthetic zone records = %d, want 5", len(z.Records))
	}

	f, err := loadFactionOrigin(clientPath, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	assertRecordsWellFormed(t, f.Records)
	if f.KindCounts["faction:Faction"] != 2 || f.KindCounts["faction:FactionTemplate"] != 3 || f.KindCounts["faction:rule"] != 1 {
		t.Fatalf("faction kind counts = %v", f.KindCounts)
	}
	fp := decodeMap(t, findRecord(t, f.Records, "faction:Faction", "2").Payload)
	for _, col := range []string{"ID", "Name_lang", "Description_lang", "ReputationIndex", "ParentFactionID", "Expansion", "FriendshipRepID", "ParagonFactionID", "RenownFactionID"} {
		if _, ok := fp[col]; !ok {
			t.Errorf("faction payload missing column %s", col)
		}
	}
	if fp["ParentFactionID"].(float64) != 1 || fp["Name_lang"] != "Child" {
		t.Fatalf("faction payload = %v", fp)
	}
	frule := decodeMap(t, findRecord(t, f.Records, "faction:rule", "rule").Payload)
	if frule["covered_layers"].(map[string]any)["derived"].(float64) != 783 || len(frule["derivations"].(map[string]any)) != 3 {
		t.Fatalf("faction rule = %v", frule)
	}

	ffdbPath := openSyntheticSQLite(t,
		[]string{`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT)`},
		[]string{
			`INSERT INTO kv VALUES ('trainer', '10086', '{"t":3,"s":{"24521":[3600,0]}}')`,
			`INSERT INTO kv VALUES ('trainer', '10088', '{"t":4}')`,
			`INSERT INTO kv VALUES ('tspell', '24521', '{"name":"x"}')`,
			`INSERT INTO kv VALUES ('other_tbl', '999', '{"skip":true}')`,
		})
	s, err := loadSynthOrigin(ffdbPath, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	assertRecordsWellFormed(t, s.Records)
	if s.KindCounts["synth:ffdb_trainer"] != 2 || s.KindCounts["synth:ffdb_tspell"] != 1 || s.KindCounts["synth:rule"] != 1 {
		t.Fatalf("synth kind counts = %v", s.KindCounts)
	}
	for _, r := range s.Records {
		if r.RecordKind == "synth:ffdb_trainer" && r.RecordKey == "999" {
			t.Fatal("other_tbl leaked into trainer records")
		}
	}
	tp := decodeMap(t, findRecord(t, s.Records, "synth:ffdb_trainer", "10086").Payload)
	if tp["t"].(float64) != 3 {
		t.Fatalf("trainer payload = %v", tp)
	}
	srule := decodeMap(t, findRecord(t, s.Records, "synth:rule", "rule").Payload)
	if srule["rule"] != "trainer-synthesis-v1.6.1" || srule["covered_layers"].(map[string]any)["oracle:synth-trainer"].(float64) != 3730 {
		t.Fatalf("synth rule = %v", srule)
	}
}

func realPinnedFilesPresent() bool {
	for _, p := range []string{DefaultAnchorsJSON, DefaultClientSQLite, DefaultFFDBSQLite, DefaultNotthottLicense} {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

func TestLoadAllRealPinnedFilesCountsAndMeta(t *testing.T) {
	if !realPinnedFilesPresent() {
		t.Skip("pinned on-host snapshot files not present")
	}
	origins, ev, err := LoadAll(DefaultPaths())
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	origins2, ev2, err := LoadAll(DefaultPaths())
	if err != nil {
		t.Fatalf("LoadAll 2nd: %v", err)
	}
	if !reflect.DeepEqual(origins, origins2) || !reflect.DeepEqual(ev, ev2) {
		t.Fatal("LoadAll not deterministic")
	}
	if len(origins) != 3 || len(ev) != 6 {
		t.Fatalf("origins=%d ev=%d want 3/6", len(origins), len(ev))
	}
	byKey := map[string]OriginData{}
	for _, o := range origins {
		byKey[o.OriginKey] = o
		assertRecordsWellFormed(t, o.Records)
		// Verify snapshot file hash matches its declared pin.
		if FileSHA256OrEmpty(o.SnapshotAbs) != o.FileSHA {
			t.Errorf("snapshot sha mismatch for %s", o.OriginKey)
		}
	}
	z := byKey[ZoneOriginKey]
	if len(z.Records) != ExpectedAreaExplCount+ExpectedAnchorCount+2 { // 710
		t.Errorf("zone total = %d, want %d", len(z.Records), ExpectedAreaExplCount+ExpectedAnchorCount+2)
	}
	if z.KindCounts["zone:area_expl"] != 706 || z.KindCounts["zone:anchor"] != int64(ExpectedAnchorCount) ||
		z.KindCounts["zone:anchors_meta"] != 1 || z.KindCounts["zone:rule"] != 1 {
		t.Errorf("zone kind counts = %v", z.KindCounts)
	}
	meta := decodeMap(t, findRecord(t, z.Records, "zone:anchors_meta", "meta").Payload)
	if meta["anchor_count"].(float64) != float64(ExpectedAnchorCount) || meta["rules_version"] != "1.5" || meta["retrieved_date"] != "2026-12-26" {
		t.Errorf("zone meta = %v", meta)
	}
	zr := decodeMap(t, findRecord(t, z.Records, "zone:rule", "rule").Payload)
	wantRules := readOracleConst(t, filepath.Join("..", "pipeline", "oracle", "oracle.go"), "RulesVersion")
	if zr["rules_version"] != wantRules {
		t.Errorf("zone rule rules_version = %v want %s", zr["rules_version"], wantRules)
	}
	if z.Notes != "In-house zone-level derivation (percentile candidates + cjber/forever anchors; tier1 expl>quest>npc, tieRank, min-max fallback). Covers oracle:zone_levels, derived_client_exploration, derived_quest_levels, derived_npc_levels. Vault-only by owner ruling 2026-01-01 — never statement_assertions." {
		t.Errorf("zone notes mismatch")
	}

	s := byKey[SynthOriginKey]
	if len(s.Records) != 507+1882+1 || s.KindCounts["synth:ffdb_trainer"] != 507 || s.KindCounts["synth:ffdb_tspell"] != 1882 {
		t.Errorf("synth counts = %d %v", len(s.Records), s.KindCounts)
	}
	sr := decodeMap(t, findRecord(t, s.Records, "synth:rule", "rule").Payload)
	if sr["rule"] != readOracleConst(t, filepath.Join("..", "pipeline", "oracle", "trainer_synthesis.go"), "trainerSynthRule") {
		t.Errorf("synth rule = %v", sr)
	}

	f := byKey[FactionOriginKey]
	if len(f.Records) != 253+454+1 || f.KindCounts["faction:Faction"] != 253 || f.KindCounts["faction:FactionTemplate"] != 454 || f.KindCounts["faction:rule"] != 1 {
		t.Errorf("faction counts = %d %v", len(f.Records), f.KindCounts)
	}

	// Evidence checks
	licText, err := os.ReadFile(DefaultNotthottLicense)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range origins {
		var snapEv, licEv *EvidenceRow
		for i := range ev {
			if ev[i].OriginKey != o.OriginKey {
				continue
			}
			switch ev[i].ArtifactKind {
			case EvidenceKindSnapshot:
				snapEv = &ev[i]
			case EvidenceKindLicense:
				licEv = &ev[i]
			}
		}
		if snapEv == nil || licEv == nil {
			t.Fatalf("missing evidence for %s", o.OriginKey)
		}
		if snapEv.ArtifactLabel != filepath.Base(o.SnapshotAbs) || snapEv.ArtifactSHA256 != o.FileSHA || snapEv.FullText != "" || snapEv.Excerpt == "" {
			t.Errorf("snapshot evidence bad for %s: %+v", o.OriginKey, *snapEv)
		}
		if licEv.ArtifactLabel != "notthott LICENSE" || licEv.ArtifactSHA256 != PinnedLicenseSHA256 || licEv.FullText != string(licText) ||
			licEv.Excerpt != excerpt240(string(licText)) || licEv.GitCommit != "" || licEv.BuildPin != "1.60.1.71619" || licEv.RepoURL != RepoURL {
			t.Errorf("license evidence bad for %s", o.OriginKey)
		}
	}
}

func FileSHA256OrEmpty(p string) string {
	s, _ := FileSHA256(p)
	return s
}

func TestVerifyPinsRefuses1ByteCorruption(t *testing.T) {
	base := t.TempDir()
	// Small dummy files work on all hosts (they differ from pinned sha256);
	// additionally test 1-byte-corrupted real files when present on this host.
	type entry struct {
		field string
		real  string
		pin   string
	}
	entries := []entry{
		{"anchors", DefaultAnchorsJSON, PinnedAnchorsSHA256},
		{"client", DefaultClientSQLite, PinnedClientSHA256},
		{"ffdb", DefaultFFDBSQLite, PinnedFFDBSHA256},
		{"license", DefaultNotthottLicense, PinnedLicenseSHA256},
	}
	for _, e := range entries {
		orig := []byte("original bytes")
		if b, err := os.ReadFile(e.real); err == nil {
			orig = b
		}
		corrupt := append(append([]byte(nil), orig...), 'x') // append 1 byte -> valid structure for JSON/sqlite often, different sha256
		p := filepath.Join(base, e.field+".bin")
		if err := os.WriteFile(p, corrupt, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := VerifySHA256(p, e.pin); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
			t.Fatalf("1-byte corrupt %s not rejected by VerifySHA256: %v", e.field, err)
		}
		pd := DefaultPaths()
		switch e.field {
		case "anchors":
			pd.AnchorsJSON = p
		case "client":
			pd.ClientSQLite = p
		case "ffdb":
			pd.FFDBSQLite = p
		case "license":
			pd.NotthottLicense = p
		}
		origins, _, err := LoadAll(pd)
		if err == nil || origins != nil {
			t.Fatalf("LoadAll with corrupt %s returned err=%v origins=%v", e.field, err, origins != nil)
		}
	}
}

func TestAllowIngestWriteMatrix(t *testing.T) {
	cases := []struct {
		name      string
		dbname    string
		apply     bool
		allowProd bool
		confirmDB string
		wantOK    bool
	}{
		{"dry run prod no flags", ProdDBName, false, false, "", true},
		{"dry run prod stray confirm", ProdDBName, false, false, "other", true},
		{"apply non-prod no flags", "pgderivedprov_test", true, false, "", true},
		{"apply prod no flags", ProdDBName, true, false, "", false},
		{"apply prod allow only", ProdDBName, true, true, "", false},
		{"apply prod confirm only", ProdDBName, true, false, ProdDBName, false},
		{"apply prod wrong confirm", ProdDBName, true, true, "other", false},
		{"apply prod both flags", ProdDBName, true, true, ProdDBName, true},
	}
	for _, tc := range cases {
		err := AllowIngestWrite(tc.dbname, tc.apply, tc.allowProd, tc.confirmDB)
		if (err == nil) != tc.wantOK {
			t.Errorf("%s: err=%v wantOK=%v", tc.name, err, tc.wantOK)
		}
	}
}

func TestExcerpt240(t *testing.T) {
	s := strings.Repeat("a", 300)
	if got := excerpt240(s); len([]rune(got)) != 240 {
		t.Fatalf("excerpt240 len = %d", len(got))
	}
	if got := excerpt240("short"); got != "short" {
		t.Fatalf("short excerpt = %q", got)
	}
}

func TestConstantsLiteralPins(t *testing.T) {
	// Guard against accidental hex/typo edits in pin literals (64 hex chars).
	for _, s := range []string{PinnedAnchorsSHA256, PinnedClientSHA256, PinnedFFDBSHA256, PinnedLicenseSHA256} {
		if len(s) != 64 {
			t.Fatalf("pin len %d", len(s))
		}
		if _, err := strconv.ParseUint(s[:8], 16, 32); err != nil {
			t.Fatalf("pin not hex: %s", s)
		}
	}
}
