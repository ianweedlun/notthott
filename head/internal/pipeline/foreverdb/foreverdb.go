// Package foreverdb imports the pinned forever.json.gz artifact from
// https://github.com/foreverfraddons/forever-db (the project behind the
// CurseForge ForeverDB addon; NOT foreverdb.net and NOT Polestar's forever-db).
// The data layer key is the legacy "annot:foreverdb-addon"; display attribution
// must use SourceAttribution, never "ForeverDB.net".
package foreverdb

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DefaultSrc = "/home/ian/notthott-external/forever.json.gz"
	// Layer is the durable DB/sidecar key for this annotation layer. The name
	// is legacy (it predates the attribution correction): it is kept for
	// row-key stability so already-imported sidecar/PG rows are not orphaned.
	// Display attribution must use SourceAttribution instead.
	Layer = "annot:foreverdb-addon"
	// SourceRepository is the truthful upstream of the forever.json.gz artifact.
	SourceRepository = "https://github.com/foreverfraddons/forever-db"
	// SourceAttribution is the required user-facing display attribution for
	// this layer (GPL-3.0 merged data with CC BY-SA 4.0 parts; never
	// "ForeverDB.net", which disclaims affiliation with the addon).
	SourceAttribution = "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)"
	ReleaseTag        = "v2026.12.22.302"
	SourceCommit      = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
	DataHash          = "0c26da723291724e"
	MetaBuild         = "2026-12-22"
	TargetBuild       = "1.60.1.71542"
	ExpectedSHA256    = "939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee"
)

var baseSubsetTables = []string{
	"drop", "seen", "seenr", "iprice", "vp", "vlim", "rprice",
	"idis", "dloot", "drule", "trainer", "tspell", "prank", "ptrn",
	"recipe", "skt", "sla", "smake", "rmade", "gnode",
	"ftime", "ftimeEst", "tcost", "legacy", "lcrit", "explore",
	"qrep", "nrep", "krep", "repitem", "repkill", "repnpc", "repquest",
	"qtext",
}

var excludedTables = map[string]bool{
	"kovrep": true, "kxp": true, "gold": true, "skin": true,
}

var tableEntityKind = map[string]string{
	"drop": "item", "iprice": "item", "vp": "npc", "vlim": "npc",
	"rprice": "item", "idis": "item", "dloot": "item", "drule": "item",
	"trainer": "npc", "tspell": "npc", "legacy": "item", "lcrit": "item",
	"qrep": "quest", "nrep": "npc", "krep": "npc", "qtext": "quest",
	"seen": "npc", "seenr": "npc",
}

// Options configures a ForeverDB addon import.
type Options struct {
	SrcPath          string
	SourceCommit     string
	ExpectedSHA256   string // "skip" disables sha256 check
	ExpectedDataHash string
	ExpectedBuild    string
	RetrievedAt      string
}

// Data holds the parsed ForeverDB subset tables and metadata.
type Data struct {
	Layer        string
	SourceCommit string
	DataHash     string
	MetaBuild    string
	TargetBuild  string
	RetrievedAt  string
	SHA256       string
	Tables       map[string]map[string]any
}

// StatementAccounting makes the import's silent drops explicit: every imported
// table is classified as either emitted (it has an entity-kind mapping in
// tableEntityKind and at least one statement per row can be built) or unmapped
// (loaded/counted but NOT emitted — its field semantics are unverified, so no
// mapping is fabricated). Warning names the unmapped tables and their skipped
// row counts.
type StatementAccounting struct {
	EmittedTables       []string         `json:"emitted_tables"`
	EmittedTableCount   int              `json:"emitted_table_count"`
	UnmappedTables      []string         `json:"unmapped_tables"`
	UnmappedTableCount  int              `json:"unmapped_table_count"`
	UnmappedRowCounts   map[string]int64 `json:"unmapped_row_counts"`
	UnmappedRowsSkipped int64            `json:"unmapped_rows_skipped"`
	Warning             string           `json:"warning,omitempty"`
}

// Report summarizes a ForeverDB addon import.
type Report struct {
	Layer               string           `json:"layer"`
	Source              string           `json:"source"`
	SourceRepository    string           `json:"source_repository"`
	SourceAttribution   string           `json:"source_attribution"`
	SourceCommit        string           `json:"source_commit"`
	ReleaseTag          string           `json:"release_tag"`
	DataHash            string           `json:"data_hash"`
	Build               string           `json:"build"`
	TargetBuild         string           `json:"target_build"`
	RetrievedAt         string           `json:"retrieved_at"`
	SHA256              string           `json:"sha256"`
	SrcPath             string           `json:"src_path"`
	ImportedTables      []string         `json:"imported_tables"`
	ExcludedTables      []string         `json:"excluded_tables"`
	Counts              map[string]int64 `json:"counts"`
	StatementAccounting                  // emitted/unmapped accounting (flattened in JSON)
	StatementsLoaded    int64            `json:"statements_loaded,omitempty"`
}

// statementAccounting classifies loaded tables into emitted vs unmapped. It is
// deterministic (sorted table names) and never invents a mapping for a table
// absent from tableEntityKind.
func (d *Data) statementAccounting() StatementAccounting {
	names := make([]string, 0, len(d.Tables))
	for name := range d.Tables {
		names = append(names, name)
	}
	sort.Strings(names)

	acct := StatementAccounting{
		EmittedTables:     []string{},
		UnmappedTables:    []string{},
		UnmappedRowCounts: map[string]int64{},
	}
	for _, name := range names {
		if _, ok := tableEntityKind[name]; ok {
			acct.EmittedTables = append(acct.EmittedTables, name)
			continue
		}
		n := int64(len(d.Tables[name]))
		acct.UnmappedTables = append(acct.UnmappedTables, name)
		acct.UnmappedRowCounts[name] = n
		acct.UnmappedRowsSkipped += n
	}
	acct.EmittedTableCount = len(acct.EmittedTables)
	acct.UnmappedTableCount = len(acct.UnmappedTables)
	if acct.UnmappedTableCount > 0 {
		parts := make([]string, 0, acct.UnmappedTableCount)
		for _, name := range acct.UnmappedTables {
			parts = append(parts, fmt.Sprintf("%s(%d rows)", name, acct.UnmappedRowCounts[name]))
		}
		acct.Warning = fmt.Sprintf(
			"WARNING: %d imported table(s) have no entity-kind mapping and their %d row(s) were NOT emitted as statements: %s",
			acct.UnmappedTableCount, acct.UnmappedRowsSkipped, strings.Join(parts, ", "),
		)
	}
	return acct
}

// Load reads, verifies, and parses forever.json.gz.
func Load(opts Options) (*Data, *Report, error) {
	src := opts.SrcPath
	if src == "" {
		src = DefaultSrc
	}
	commit := opts.SourceCommit
	if commit == "" {
		commit = SourceCommit
	}
	expSHA := opts.ExpectedSHA256
	if expSHA == "" {
		expSHA = ExpectedSHA256
	}
	expDataHash := opts.ExpectedDataHash
	if expDataHash == "" {
		expDataHash = DataHash
	}
	expBuild := opts.ExpectedBuild
	if expBuild == "" {
		expBuild = MetaBuild
	}
	ret := opts.RetrievedAt
	if ret == "" {
		ret = pipeline.NowUTC()
	}

	gotSHA, _, err := pipeline.SHA256File(src)
	if err != nil {
		return nil, nil, fmt.Errorf("hash %s: %w", src, err)
	}
	if expSHA != "skip" && gotSHA != expSHA {
		return nil, nil, fmt.Errorf("foreverdb sha256 %s != expected %s", gotSHA, expSHA)
	}

	f, err := os.Open(src)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s: %w", src, err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, fmt.Errorf("gzip %s: %w", src, err)
	}
	defer gz.Close()

	var raw map[string]any
	dec := json.NewDecoder(gz)
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return nil, nil, fmt.Errorf("decode %s: %w", src, err)
	}

	metaMap, ok := raw["meta"].(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("foreverdb missing meta object")
	}
	gotHash, _ := metaMap["hash"].(string)
	gotBuild, _ := metaMap["build"].(string)
	if expDataHash != "skip" && gotHash != expDataHash {
		return nil, nil, fmt.Errorf("foreverdb meta.hash %q != expected %q", gotHash, expDataHash)
	}
	if expBuild != "skip" && gotBuild != expBuild {
		return nil, nil, fmt.Errorf("foreverdb meta.build %q != expected %q", gotBuild, expBuild)
	}

	allowed := make(map[string]bool, len(baseSubsetTables))
	for _, t := range baseSubsetTables {
		allowed[t] = true
	}

	var imported, excluded []string
	tables := make(map[string]map[string]any)
	counts := make(map[string]int64)

	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		if k == "meta" || k == "loc" || k == "src" {
			continue
		}
		if excludedTables[k] || strings.Contains(strings.ToLower(k), "kov") {
			excluded = append(excluded, k)
			continue
		}
		if !allowed[k] && !strings.HasPrefix(k, "rep") {
			excluded = append(excluded, k)
			continue
		}
		tbl, ok := raw[k].(map[string]any)
		if !ok {
			return nil, nil, fmt.Errorf("foreverdb table %q is not a JSON object", k)
		}
		tables[k] = tbl
		imported = append(imported, k)
		counts[k] = int64(len(tbl))
	}
	if len(imported) == 0 {
		return nil, nil, fmt.Errorf("foreverdb: no subset tables found")
	}

	d := &Data{
		Layer:        Layer,
		SourceCommit: commit,
		DataHash:     gotHash,
		MetaBuild:    gotBuild,
		TargetBuild:  TargetBuild,
		RetrievedAt:  ret,
		SHA256:       gotSHA,
		Tables:       tables,
	}
	rep := &Report{
		Layer:               Layer,
		Source:              SourceAttribution,
		SourceRepository:    SourceRepository,
		SourceAttribution:   SourceAttribution,
		SourceCommit:        commit,
		ReleaseTag:          ReleaseTag,
		DataHash:            gotHash,
		Build:               gotBuild,
		TargetBuild:         TargetBuild,
		RetrievedAt:         ret,
		SHA256:              gotSHA,
		SrcPath:             src,
		ImportedTables:      imported,
		ExcludedTables:      excluded,
		Counts:              counts,
		StatementAccounting: d.statementAccounting(),
	}
	return d, rep, nil
}

// ToStatements converts mapped ForeverDB subset rows into layer statements.
// Unmapped tables are skipped; use ToStatementsWithReport (or the accounting
// fields on Report) to see exactly which tables were not emitted.
func (d *Data) ToStatements() ([]oracle2.StatementInput, error) {
	out, _, err := d.ToStatementsWithReport()
	return out, err
}

// ToStatementsWithReport is ToStatements plus honest accounting: every loaded
// table is classified as emitted or unmapped, with skipped row counts and a
// warning naming the unmapped tables. Unmapped tables are never silently
// dropped from the report.
func (d *Data) ToStatementsWithReport() ([]oracle2.StatementInput, StatementAccounting, error) {
	acct := d.statementAccounting()
	var out []oracle2.StatementInput
	for tblName, tbl := range d.Tables {
		kind, ok := tableEntityKind[tblName]
		if !ok {
			continue
		}
		for eid, val := range tbl {
			vj, err := pipeline.CanonJSON(val)
			if err != nil {
				return nil, acct, err
			}
			out = append(out, oracle2.StatementInput{
				GUID:         fmt.Sprintf("%s:%s:foreverdb_%s:%s", kind, eid, tblName, Layer),
				Kind:         kind,
				EntityID:     eid,
				Property:     "foreverdb_" + tblName,
				ValueJSON:    vj,
				Rank:         "normal",
				Layer:        Layer,
				Source:       Layer,
				SourceCommit: d.SourceCommit,
				TargetBuild:  d.TargetBuild,
				RetrievedAt:  d.RetrievedAt,
			})
		}
	}
	return out, acct, nil
}

// ImportToPG loads ForeverDB addon data and writes its layer statements straight to PostgreSQL.
func ImportToPG(ctx context.Context, pool *pgxpool.Pool, opts Options) (*Report, error) {
	d, rep, err := Load(opts)
	if err != nil {
		return nil, err
	}
	stmts, acct, err := d.ToStatementsWithReport()
	if err != nil {
		return nil, err
	}
	n, err := oracle2.UpsertLayerStatements(ctx, pool, Layer, stmts)
	if err != nil {
		return nil, err
	}
	rep.StatementAccounting = acct
	rep.StatementsLoaded = n
	return rep, nil
}
