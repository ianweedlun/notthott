package pgderivedprov

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	_ "modernc.org/sqlite"
)

// Paths holds the four pinned input file paths.
type Paths struct {
	AnchorsJSON     string
	ClientSQLite    string
	FFDBSQLite      string
	NotthottLicense string
}

// DefaultPaths returns the standard on-host pinned paths.
func DefaultPaths() Paths {
	return Paths{
		AnchorsJSON:     DefaultAnchorsJSON,
		ClientSQLite:    DefaultClientSQLite,
		FFDBSQLite:      DefaultFFDBSQLite,
		NotthottLicense: DefaultNotthottLicense,
	}
}

// EncodedRecord is one source_records row with compact JSON payload and sha256.
type EncodedRecord struct {
	RecordKind string
	RecordKey  string
	Payload    string
	SHA256     string
}

// EvidenceRow is one source_license_evidence row.
type EvidenceRow struct {
	OriginKey      string
	ArtifactKind   string
	ArtifactLabel  string
	SourceFilePath string
	ArtifactSHA256 string
	RepoURL        string
	GitCommit      string
	BuildPin       string
	Excerpt        string
	FullText       string
}

// OriginData is one origin's registry identity, pinned snapshot file and records.
type OriginData struct {
	OriginKey   string
	Name        string
	Notes       string
	SnapshotAbs string
	FileSHA     string
	Records     []EncodedRecord
	KindCounts  map[string]int64
}

func SHA256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func VerifySHA256(path, want string) error {
	got, err := FileSHA256(path)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("sha256 mismatch for %s: got %s want %s", filepath.Base(path), got, want)
	}
	return nil
}

// EncodePayload marshals v as compact JSON and hashes that exact string.
func EncodePayload(v any) (string, string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", "", err
	}
	return string(b), SHA256Hex(b), nil
}

// VerifyPins checks every input pin (including the LICENSE sha256) before
// any database connection is opened or any record is parsed.
func VerifyPins(p Paths) error {
	if err := VerifySHA256(p.AnchorsJSON, PinnedAnchorsSHA256); err != nil {
		return fmt.Errorf("anchors json pin: %w", err)
	}
	if err := VerifySHA256(p.ClientSQLite, PinnedClientSHA256); err != nil {
		return fmt.Errorf("client sqlite pin: %w", err)
	}
	if err := VerifySHA256(p.FFDBSQLite, PinnedFFDBSHA256); err != nil {
		return fmt.Errorf("ffdb sqlite pin: %w", err)
	}
	if err := VerifySHA256(p.NotthottLicense, PinnedLicenseSHA256); err != nil {
		return fmt.Errorf("notthott LICENSE pin: %w", err)
	}
	return nil
}

func absPath(p string) (string, error) {
	return filepath.Abs(p)
}

func openSQLiteRO(path string) (*sql.DB, error) {
	abs, err := absPath(path)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", abs+"?mode=ro")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func excerpt240(s string) string {
	r := []rune(s)
	if len(r) > 240 {
		r = r[:240]
	}
	return string(r)
}

// decodeCompactAny unmarshals raw JSON preserving numbers with json.Number
// and re-marshals via compact json.Marshal for deterministic payloads.
func decodeCompactAny(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

type recordSet struct {
	recs []EncodedRecord
	seen map[string]bool
}

func newRecordSet() *recordSet {
	return &recordSet{seen: map[string]bool{}}
}

func (rs *recordSet) add(kind, key string, payload any) error {
	dk := kind + "\x1f" + key
	if rs.seen[dk] {
		return fmt.Errorf("duplicate (record_kind=%s, record_key=%s)", kind, key)
	}
	ps, sha, err := EncodePayload(payload)
	if err != nil {
		return err
	}
	rs.seen[dk] = true
	rs.recs = append(rs.recs, EncodedRecord{RecordKind: kind, RecordKey: key, Payload: ps, SHA256: sha})
	return nil
}

func kindCounts(recs []EncodedRecord) map[string]int64 {
	m := map[string]int64{}
	for _, r := range recs {
		m[r.RecordKind]++
	}
	return m
}

func sortRecords(recs []EncodedRecord) {
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].RecordKind != recs[j].RecordKind {
			return recs[i].RecordKind < recs[j].RecordKind
		}
		if recs[i].RecordKey != recs[j].RecordKey {
			return recs[i].RecordKey < recs[j].RecordKey
		}
		return recs[i].SHA256 < recs[j].SHA256
	})
}

type areaExplRow struct {
	ID               int64
	ExplorationLevel int64
	ParentAreaID     int64
	ContinentID      int64
}

func buildZoneRecords(anchorRaw []json.RawMessage, rulesVersion, retrievedDate string, areas []areaExplRow) ([]EncodedRecord, error) {
	rs := newRecordSet()
	for i, raw := range anchorRaw {
		v, err := decodeCompactAny(raw)
		if err != nil {
			return nil, fmt.Errorf("anchor %d decode: %w", i, err)
		}
		if err := rs.add("zone:anchor", strconv.Itoa(i), v); err != nil {
			return nil, err
		}
	}
	if err := rs.add("zone:anchors_meta", "meta", map[string]any{
		"rules_version":  rulesVersion,
		"retrieved_date": retrievedDate,
		"anchor_count":   len(anchorRaw),
	}); err != nil {
		return nil, err
	}
	for _, a := range areas {
		if err := rs.add("zone:area_expl", strconv.FormatInt(a.ID, 10), map[string]any{
			"ID":               a.ID,
			"ExplorationLevel": a.ExplorationLevel,
			"ParentAreaID":     a.ParentAreaID,
			"ContinentID":      a.ContinentID,
		}); err != nil {
			return nil, err
		}
	}
	if err := rs.add("zone:rule", "rule", map[string]any{
		"rules_version": RulesVersion,
		"formulas": map[string]any{
			"derived_client_exploration": "p10-p90",
			"derived_quest_levels":       "p15-p85",
			"derived_npc_levels":         "p20-p80",
			"fallback":                   "min-max",
		},
		"client_sqlite_sha256": PinnedClientSHA256,
		"input_layers": []string{
			"client:AreaTable.ExplorationLevel",
			"world:questie quest+npc zone levels",
			"annot:cjber anchors",
			"forever reference anchors",
		},
		"covered_layers": map[string]any{
			"oracle:zone_levels":         CoveredZoneLevels,
			"derived_client_exploration": CoveredClientExpl,
			"derived_quest_levels":       CoveredQuestLevels,
			"derived_npc_levels":         CoveredNPCLevels,
		},
	}); err != nil {
		return nil, err
	}
	sortRecords(rs.recs)
	return rs.recs, nil
}

func queryAreaExpl(db *sql.DB) ([]areaExplRow, error) {
	rows, err := db.Query(`SELECT ID, ExplorationLevel, ParentAreaID, ContinentID FROM AreaTable WHERE ExplorationLevel > 0 ORDER BY ID ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []areaExplRow
	for rows.Next() {
		var r areaExplRow
		if err := rows.Scan(&r.ID, &r.ExplorationLevel, &r.ParentAreaID, &r.ContinentID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type anchorsDoc struct {
	RulesVersion  string            `json:"rules_version"`
	RetrievedDate string            `json:"retrieved_date"`
	Anchors       []json.RawMessage `json:"anchors"`
}

func loadZoneOrigin(clientPath, anchorsPath string, wantAreaCount, wantAnchorCount int) (OriginData, error) {
	anchorAbs, err := absPath(anchorsPath)
	if err != nil {
		return OriginData{}, err
	}
	data, err := os.ReadFile(anchorAbs)
	if err != nil {
		return OriginData{}, err
	}
	var doc anchorsDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return OriginData{}, fmt.Errorf("anchors json parse: %w", err)
	}
	db, err := openSQLiteRO(clientPath)
	if err != nil {
		return OriginData{}, err
	}
	defer db.Close()
	areas, err := queryAreaExpl(db)
	if err != nil {
		return OriginData{}, err
	}
	if len(areas) != wantAreaCount {
		return OriginData{}, fmt.Errorf("AreaTable ExplorationLevel>0 count = %d, want %d", len(areas), wantAreaCount)
	}
	recs, err := buildZoneRecords(doc.Anchors, doc.RulesVersion, doc.RetrievedDate, areas)
	if err != nil {
		return OriginData{}, err
	}
	kc := kindCounts(recs)
	if kc["zone:anchor"] != int64(wantAnchorCount) || len(doc.Anchors) != wantAnchorCount ||
		kc["zone:anchors_meta"] != 1 || kc["zone:area_expl"] != int64(wantAreaCount) || kc["zone:rule"] != 1 {
		return OriginData{}, fmt.Errorf("zone kind counts = %v, want anchor=%d area_expl=%d meta=1 rule=1", kc, wantAnchorCount, wantAreaCount)
	}
	return OriginData{
		OriginKey:   ZoneOriginKey,
		Name:        ZoneOriginName,
		Notes:       ZoneNotes,
		SnapshotAbs: anchorAbs,
		FileSHA:     PinnedAnchorsSHA256,
		Records:     recs,
		KindCounts:  kc,
	}, nil
}

func queryFFDBByTable(db *sql.DB, kind, tbl string) ([]EncodedRecord, error) {
	rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl=? ORDER BY entity_key ASC`, tbl)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rs := newRecordSet()
	for rows.Next() {
		var key, val string
		if err := rows.Scan(&key, &val); err != nil {
			return nil, err
		}
		v, err := decodeCompactAny([]byte(val))
		if err != nil {
			return nil, fmt.Errorf("%s key %s value_json decode: %w", kind, key, err)
		}
		if err := rs.add(kind, key, v); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortRecords(rs.recs)
	return rs.recs, nil
}

func loadSynthOrigin(ffdbPath string, wantTrainer, wantTSpell int) (OriginData, error) {
	db, err := openSQLiteRO(ffdbPath)
	if err != nil {
		return OriginData{}, err
	}
	defer db.Close()
	trainers, err := queryFFDBByTable(db, "synth:ffdb_trainer", "trainer")
	if err != nil {
		return OriginData{}, err
	}
	tspells, err := queryFFDBByTable(db, "synth:ffdb_tspell", "tspell")
	if err != nil {
		return OriginData{}, err
	}
	if len(trainers) != wantTrainer || len(tspells) != wantTSpell {
		return OriginData{}, fmt.Errorf("ffdb counts trainer=%d tspell=%d, want %d/%d", len(trainers), len(tspells), wantTrainer, wantTSpell)
	}
	ruleRec, err := singleRuleRecord("synth:rule", map[string]any{
		"rule":            TrainerSynthRule,
		"exact_inputs":    "annot:foreverfraddons kv trainer+tspell rows (this snapshot)",
		"observed_inputs": "world:eglink creature_details (Vault origin eglink-world, snapshot 30)",
		"covered_layers":  map[string]any{"oracle:synth-trainer": CoveredSynthTrainer},
	})
	if err != nil {
		return OriginData{}, err
	}
	recs := make([]EncodedRecord, 0, len(trainers)+len(tspells)+1)
	recs = append(recs, trainers...)
	recs = append(recs, tspells...)
	recs = append(recs, ruleRec)
	sortRecords(recs)
	abs, err := absPath(ffdbPath)
	if err != nil {
		return OriginData{}, err
	}
	return OriginData{
		OriginKey:   SynthOriginKey,
		Name:        SynthOriginName,
		Notes:       SynthNotes,
		SnapshotAbs: abs,
		FileSHA:     PinnedFFDBSHA256,
		Records:     recs,
		KindCounts:  kindCounts(recs),
	}, nil
}

func singleRuleRecord(kind string, payload map[string]any) (EncodedRecord, error) {
	ps, sha, err := EncodePayload(payload)
	if err != nil {
		return EncodedRecord{}, err
	}
	return EncodedRecord{RecordKind: kind, RecordKey: "rule", Payload: ps, SHA256: sha}, nil
}

type factionRow struct {
	ID               int64
	Name             string
	Description      string
	ReputationIndex  int64
	ParentFactionID  int64
	Expansion        int64
	FriendshipRepID  int64
	ParagonFactionID int64
	RenownFactionID  int64
}

type factionTemplateRow struct {
	ID           int64
	Faction      int64
	FactionGroup int64
}

func buildFactionRecords(factions []factionRow, templates []factionTemplateRow) ([]EncodedRecord, error) {
	rs := newRecordSet()
	for _, f := range factions {
		if err := rs.add("faction:Faction", strconv.FormatInt(f.ID, 10), map[string]any{
			"ID":               f.ID,
			"Name_lang":        f.Name,
			"Description_lang": f.Description,
			"ReputationIndex":  f.ReputationIndex,
			"ParentFactionID":  f.ParentFactionID,
			"Expansion":        f.Expansion,
			"FriendshipRepID":  f.FriendshipRepID,
			"ParagonFactionID": f.ParagonFactionID,
			"RenownFactionID":  f.RenownFactionID,
		}); err != nil {
			return nil, err
		}
	}
	for _, t := range templates {
		if err := rs.add("faction:FactionTemplate", strconv.FormatInt(t.ID, 10), map[string]any{
			"ID":           t.ID,
			"Faction":      t.Faction,
			"FactionGroup": t.FactionGroup,
		}); err != nil {
			return nil, err
		}
	}
	if err := rs.add("faction:rule", "rule", map[string]any{
		"derivations": map[string]any{
			"parent_name":          "client Faction.Name_lang looked up for ParentFactionID",
			"internal_template":    "FactionTemplate id set per faction",
			"conflict_quest_count": "oracle reputation_rewards conflict counts grouped by faction (inputs via world:questie quest rep rewards)",
		},
		"covered_layers": map[string]any{"derived": CoveredDerived},
	}); err != nil {
		return nil, err
	}
	sortRecords(rs.recs)
	return rs.recs, nil
}

func queryFactionRows(db *sql.DB) ([]factionRow, error) {
	rows, err := db.Query(`SELECT ID, Name_lang, Description_lang, ReputationIndex, ParentFactionID, Expansion, FriendshipRepID, ParagonFactionID, RenownFactionID FROM Faction ORDER BY ID ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []factionRow
	for rows.Next() {
		var f factionRow
		if err := rows.Scan(&f.ID, &f.Name, &f.Description, &f.ReputationIndex, &f.ParentFactionID, &f.Expansion, &f.FriendshipRepID, &f.ParagonFactionID, &f.RenownFactionID); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func queryFactionTemplates(db *sql.DB) ([]factionTemplateRow, error) {
	rows, err := db.Query(`SELECT ID, Faction, FactionGroup FROM FactionTemplate ORDER BY ID ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []factionTemplateRow
	for rows.Next() {
		var t factionTemplateRow
		if err := rows.Scan(&t.ID, &t.Faction, &t.FactionGroup); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func loadFactionOrigin(clientPath string, wantFaction, wantTemplate int) (OriginData, error) {
	db, err := openSQLiteRO(clientPath)
	if err != nil {
		return OriginData{}, err
	}
	defer db.Close()
	factions, err := queryFactionRows(db)
	if err != nil {
		return OriginData{}, err
	}
	templates, err := queryFactionTemplates(db)
	if err != nil {
		return OriginData{}, err
	}
	if len(factions) != wantFaction || len(templates) != wantTemplate {
		return OriginData{}, fmt.Errorf("faction counts Faction=%d FactionTemplate=%d, want %d/%d", len(factions), len(templates), wantFaction, wantTemplate)
	}
	recs, err := buildFactionRecords(factions, templates)
	if err != nil {
		return OriginData{}, err
	}
	kc := kindCounts(recs)
	if kc["faction:Faction"] != int64(wantFaction) || kc["faction:FactionTemplate"] != int64(wantTemplate) || kc["faction:rule"] != 1 {
		return OriginData{}, fmt.Errorf("faction kind counts = %v", kc)
	}
	abs, err := absPath(clientPath)
	if err != nil {
		return OriginData{}, err
	}
	return OriginData{
		OriginKey:   FactionOriginKey,
		Name:        FactionOriginName,
		Notes:       FactionNotes,
		SnapshotAbs: abs,
		FileSHA:     PinnedClientSHA256,
		Records:     recs,
		KindCounts:  kc,
	}, nil
}

// LoadAll verifies all pins first (before any parsing or DB access) and then
// builds the 3 origins' Vault records and 6 license-evidence rows.
func LoadAll(p Paths) ([]OriginData, []EvidenceRow, error) {
	if err := VerifyPins(p); err != nil {
		return nil, nil, err
	}
	zone, err := loadZoneOrigin(p.ClientSQLite, p.AnchorsJSON, ExpectedAreaExplCount, ExpectedAnchorCount)
	if err != nil {
		return nil, nil, fmt.Errorf("zone origin: %w", err)
	}
	synth, err := loadSynthOrigin(p.FFDBSQLite, ExpectedTrainerCount, ExpectedTSpellCount)
	if err != nil {
		return nil, nil, fmt.Errorf("synth origin: %w", err)
	}
	faction, err := loadFactionOrigin(p.ClientSQLite, ExpectedFactionCount, ExpectedFactionTemplateCount)
	if err != nil {
		return nil, nil, fmt.Errorf("faction origin: %w", err)
	}
	origins := []OriginData{zone, synth, faction}
	licBytes, err := os.ReadFile(p.NotthottLicense)
	if err != nil {
		return nil, nil, err
	}
	licSHA := SHA256Hex(licBytes)
	if licSHA != PinnedLicenseSHA256 {
		return nil, nil, fmt.Errorf("LICENSE sha256 mismatch: %s", licSHA)
	}
	licAbs, err := absPath(p.NotthottLicense)
	if err != nil {
		return nil, nil, err
	}
	var ev []EvidenceRow
	for _, o := range origins {
		ev = append(ev, EvidenceRow{
			OriginKey:      o.OriginKey,
			ArtifactKind:   EvidenceKindSnapshot,
			ArtifactLabel:  filepath.Base(o.SnapshotAbs),
			SourceFilePath: o.SnapshotAbs,
			ArtifactSHA256: o.FileSHA,
			RepoURL:        RepoURL,
			GitCommit:      "",
			BuildPin:       ClientBuild,
			Excerpt:        fmt.Sprintf("Pinned %s sha256 %s", filepath.Base(o.SnapshotAbs), o.FileSHA),
			FullText:       "",
		}, EvidenceRow{
			OriginKey:      o.OriginKey,
			ArtifactKind:   EvidenceKindLicense,
			ArtifactLabel:  LicenseEvidenceLabel,
			SourceFilePath: licAbs,
			ArtifactSHA256: licSHA,
			RepoURL:        RepoURL,
			GitCommit:      "",
			BuildPin:       ClientBuild,
			Excerpt:        excerpt240(string(licBytes)),
			FullText:       string(licBytes),
		})
	}
	return origins, ev, nil
}
