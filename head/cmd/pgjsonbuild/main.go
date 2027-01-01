package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pgjsonsidecars"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultGapsJSON        = "/home/ian/projects/notthott/head/internal/surfaces/coverage/gaps.json"
	defaultNPCIconsJSON    = "/home/ian/projects/notthott/head/internal/surfaces/records/npc_icons.json"
	defaultClassicDiffJSON = "/home/ian/projects/notthott/head/internal/surfaces/itemsets/classic_diff.json"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: pgjsonbuild <ingest|run> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "ingest":
		err = runIngest(os.Args[2:])
	case "run":
		err = runRun(os.Args[2:])
	case "-h", "--help", "-help":
		fmt.Fprintln(os.Stderr, "usage: pgjsonbuild <ingest|run> [flags]")
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func dsnValue(flagVal string) string {
	if strings.TrimSpace(flagVal) != "" {
		return flagVal
	}
	if v := os.Getenv("NOTTHOTT_DSN"); v != "" {
		return v
	}
	return os.Getenv("DATABASE_URL")
}

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("--dsn (or NOTTHOTT_DSN/DATABASE_URL) is required")
	}
	return pgxpool.New(ctx, dsn)
}

func dumpJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

// ---- run: ONLY --dsn and --apply flags, pure PG-to-PG projection ----

func runRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN")
	apply := fs.Bool("apply", false, "Write sidecar rows to PostgreSQL (without --apply, dry-run)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	ctx := context.Background()
	pool, err := openPool(ctx, dsnValue(*dsn))
	if err != nil {
		return err
	}
	defer pool.Close()
	results, err := pgjsonsidecars.Run(ctx, pool, pgjsonsidecars.RunOptions{Apply: *apply})
	if err != nil {
		return err
	}
	return dumpJSON(map[string]any{"applied": *apply, "tables": results})
}

// ---- ingest: offline JSON files into Vault source_records ----

type vaultRecord struct {
	Kind    string
	Key     string
	Payload []byte
}

type originData struct {
	Entry       pgjsonsidecars.RegistryEntry
	ClientBuild string
	FilePath    string
	FileSHA     string
	Records     []vaultRecord
	Counts      map[string]int
}

func fileSHA256(path string) (string, []byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), b, nil
}

func rawStr(m map[string]json.RawMessage, key string) string {
	raw, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func rawInt(m map[string]json.RawMessage, key string) int64 {
	raw, ok := m[key]
	if !ok {
		return 0
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n
	}
	return 0
}

func marshalRaw(m map[string]json.RawMessage) []byte {
	b, _ := json.Marshal(m)
	return b
}

func metaRecord(kind string, key string, val json.RawMessage) vaultRecord {
	payload, _ := json.Marshal(map[string]json.RawMessage{
		"id":         json.RawMessage(strconv.Quote("meta:" + key)),
		"meta_key":   json.RawMessage(strconv.Quote(key)),
		"meta_value": val,
	})
	return vaultRecord{Kind: kind, Key: "meta:" + key, Payload: payload}
}

func readGaps(path string) (originData, error) {
	sha, b, err := fileSHA256(path)
	if err != nil {
		return originData{}, fmt.Errorf("read gaps json: %w", err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return originData{}, fmt.Errorf("parse gaps json: %w", err)
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(top["gaps"], &items); err != nil {
		return originData{}, fmt.Errorf("parse gaps array: %w", err)
	}
	if len(items) != 14 {
		return originData{}, fmt.Errorf("gaps: got %d items, want 14", len(items))
	}
	o := originData{
		FilePath: path, FileSHA: sha, Counts: map[string]int{},
		Entry: pgjsonsidecars.RegistryEntry{
			OriginKey: pgjsonsidecars.OriginCoverageGaps, OriginFamily: "curated",
			Name: "Coverage gaps catalogue (config)", LicenseSPDX: pgjsonsidecars.LicenseCurated,
			AttributionText: "Notthott project (curated coverage gap documentation)",
			RepoURL:         "", TrustTier: "community_designed",
			Notes: "Notthott curated coverage-gap documentation/config derived from gaps.json.",
		},
		ClientBuild: "",
	}
	for i, item := range items {
		id := rawStr(item, "id")
		if id == "" {
			return originData{}, fmt.Errorf("gaps[%d]: missing id", i)
		}
		payload := map[string]json.RawMessage{}
		for k, v := range item {
			payload[k] = v
		}
		payload["sort_idx"] = json.RawMessage(strconv.Itoa(i))
		o.Records = append(o.Records, vaultRecord{Kind: pgjsonsidecars.RecordKindCoverageGap, Key: id, Payload: marshalRaw(payload)})
		o.Counts[pgjsonsidecars.RecordKindCoverageGap]++
	}
	return o, nil
}

func readNPCIcons(path string) (originData, error) {
	sha, b, err := fileSHA256(path)
	if err != nil {
		return originData{}, fmt.Errorf("read npc_icons json: %w", err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return originData{}, fmt.Errorf("parse npc_icons json: %w", err)
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(top["entries"], &entries); err != nil {
		return originData{}, fmt.Errorf("parse npc_icons entries: %w", err)
	}
	if len(entries) != 540 {
		return originData{}, fmt.Errorf("npc_icons: got %d entries, want 540", len(entries))
	}
	derivation := rawStr(top, "derivation")
	sourcesRaw := top["sources"]
	notes := fmt.Sprintf("Derived npc icon entries. derivation: %s sources: %s", derivation, string(sourcesRaw))
	o := originData{
		FilePath: path, FileSHA: sha, Counts: map[string]int{},
		Entry: pgjsonsidecars.RegistryEntry{
			OriginKey: pgjsonsidecars.OriginNPCIcons, OriginFamily: "derived",
			Name: "NPC icon entries derived from eglink/client", LicenseSPDX: pgjsonsidecars.LicenseDerivedClient,
			AttributionText: "Derived from eglink creature display data and client CreatureDisplayInfo/CreatureFamily by the derivation recorded in npc_icons.json.",
			RepoURL:         "", TrustTier: "client_verified", Notes: notes,
		},
		ClientBuild: pgjsonsidecars.ClientBuildForever,
	}
	seen := map[int64]bool{}
	for _, e := range entries {
		npcID := rawInt(e, "npc_id")
		if seen[npcID] {
			return originData{}, fmt.Errorf("npc_icons: duplicate npc_id %d", npcID)
		}
		seen[npcID] = true
		o.Records = append(o.Records, vaultRecord{Kind: pgjsonsidecars.RecordKindNPCIconEntry, Key: strconv.FormatInt(npcID, 10), Payload: marshalRaw(e)})
		o.Counts[pgjsonsidecars.RecordKindNPCIconEntry]++
	}
	for _, k := range []string{"format", "generated_at", "derivation", "counts", "id_list_sha256", "sources"} {
		v, ok := top[k]
		if !ok {
			return originData{}, fmt.Errorf("npc_icons: missing top-level key %q", k)
		}
		o.Records = append(o.Records, metaRecord(pgjsonsidecars.RecordKindNPCIconMeta, k, v))
		o.Counts[pgjsonsidecars.RecordKindNPCIconMeta]++
	}
	return o, nil
}

func readClassicDiff(path string) (originData, error) {
	sha, b, err := fileSHA256(path)
	if err != nil {
		return originData{}, fmt.Errorf("read classic_diff json: %w", err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return originData{}, fmt.Errorf("parse classic_diff json: %w", err)
	}
	var sets []map[string]json.RawMessage
	if err := json.Unmarshal(top["sets"], &sets); err != nil {
		return originData{}, fmt.Errorf("parse classic_diff sets: %w", err)
	}
	if len(sets) != 545 {
		return originData{}, fmt.Errorf("classic_diff: got %d sets, want 545", len(sets))
	}
	liveBuild := rawStr(top, "live_build")
	eraBuild := rawStr(top, "era_build")
	liveSHA := rawStr(top, "live_sqlite_sha256")
	eraSHA := rawStr(top, "era_sqlite_sha256")
	notes := fmt.Sprintf("Derived client itemset diff: live %s vs era %s itemsets; live_sqlite_sha256=%s era_sqlite_sha256=%s.", liveBuild, eraBuild, liveSHA, eraSHA)
	o := originData{
		FilePath: path, FileSHA: sha, Counts: map[string]int{},
		Entry: pgjsonsidecars.RegistryEntry{
			OriginKey: pgjsonsidecars.OriginItemsetClassicDiff, OriginFamily: "derived",
			Name: "Itemset classic-vs-live diff", LicenseSPDX: pgjsonsidecars.LicenseDerivedClient,
			AttributionText: "Derived diff of client itemsets between live and classic-era builds.",
			RepoURL:         "", TrustTier: "client_verified", Notes: notes,
		},
		ClientBuild: liveBuild,
	}
	for _, s := range sets {
		id := rawInt(s, "id")
		o.Records = append(o.Records, vaultRecord{Kind: pgjsonsidecars.RecordKindItemsetDiffSet, Key: strconv.FormatInt(id, 10), Payload: marshalRaw(s)})
		o.Counts[pgjsonsidecars.RecordKindItemsetDiffSet]++
	}
	for _, k := range []string{"schema_version", "live_build", "era_build", "live_sqlite_sha256", "era_sqlite_sha256", "counts"} {
		v, ok := top[k]
		if !ok {
			return originData{}, fmt.Errorf("classic_diff: missing top-level key %q", k)
		}
		o.Records = append(o.Records, metaRecord(pgjsonsidecars.RecordKindItemsetDiffMeta, k, v))
		o.Counts[pgjsonsidecars.RecordKindItemsetDiffMeta]++
	}
	return o, nil
}

func ingestOrigin(ctx context.Context, pool *pgxpool.Pool, o originData) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var snapshotID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count)
		VALUES ($1, '', $2, $3, $4, $5, $6)
		ON CONFLICT (origin_key, file_path, file_sha256) DO UPDATE SET row_count = EXCLUDED.row_count
		RETURNING snapshot_id`,
		o.Entry.OriginKey, o.ClientBuild, o.FilePath, o.FileSHA, pgjsonsidecars.ParserVersion, int64(len(o.Records))).Scan(&snapshotID)
	if err != nil {
		return 0, fmt.Errorf("upsert snapshot %s: %w", o.Entry.OriginKey, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id = $1`, snapshotID); err != nil {
		return 0, err
	}
	if len(o.Records) > 0 {
		rowsData := make([][]any, 0, len(o.Records))
		for _, rec := range o.Records {
			sum := sha256.Sum256(rec.Payload)
			rowsData = append(rowsData, []any{snapshotID, rec.Kind, rec.Key, string(rec.Payload), hex.EncodeToString(sum[:])})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "source_records"}, []string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"}, pgx.CopyFromRows(rowsData)); err != nil {
			return 0, fmt.Errorf("copy source_records %s: %w", o.Entry.OriginKey, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return snapshotID, nil
}

func runIngest(args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN")
	apply := fs.Bool("apply", false, "Write Vault rows to PostgreSQL (without --apply, only reads and reports)")
	gapsPath := fs.String("gaps-json", defaultGapsJSON, "Path to gaps.json")
	npcPath := fs.String("npc-icons-json", defaultNPCIconsJSON, "Path to npc_icons.json")
	classicPath := fs.String("classic-diff-json", defaultClassicDiffJSON, "Path to classic_diff.json")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	gaps, err := readGaps(*gapsPath)
	if err != nil {
		return err
	}
	npcs, err := readNPCIcons(*npcPath)
	if err != nil {
		return err
	}
	classic, err := readClassicDiff(*classicPath)
	if err != nil {
		return err
	}
	origins := []originData{gaps, npcs, classic}

	type originSummary struct {
		OriginKey  string         `json:"origin_key"`
		SnapshotID int64          `json:"snapshot_id,omitempty"`
		RowCount   int            `json:"row_count"`
		FileSHA256 string         `json:"file_sha256"`
		Counts     map[string]int `json:"record_counts"`
	}
	if !*apply {
		out := make([]originSummary, 0, len(origins))
		for _, o := range origins {
			out = append(out, originSummary{OriginKey: o.Entry.OriginKey, RowCount: len(o.Records), FileSHA256: o.FileSHA, Counts: o.Counts})
		}
		return dumpJSON(map[string]any{"applied": false, "origins": out})
	}
	ctx := context.Background()
	pool, err := openPool(ctx, dsnValue(*dsn))
	if err != nil {
		return err
	}
	defer pool.Close()
	entries := make([]pgjsonsidecars.RegistryEntry, 0, len(origins))
	for _, o := range origins {
		entries = append(entries, o.Entry)
	}
	if err := pgjsonsidecars.EnsureRegistry(ctx, pool, entries); err != nil {
		return fmt.Errorf("ensure registry: %w", err)
	}
	if err := pgjsonsidecars.EnsureSchema(ctx, pool); err != nil {
		return fmt.Errorf("ensure schema: %w", err)
	}
	out := make([]originSummary, 0, len(origins))
	for _, o := range origins {
		sid, err := ingestOrigin(ctx, pool, o)
		if err != nil {
			return fmt.Errorf("ingest %s: %w", o.Entry.OriginKey, err)
		}
		out = append(out, originSummary{OriginKey: o.Entry.OriginKey, SnapshotID: sid, RowCount: len(o.Records), FileSHA256: o.FileSHA, Counts: o.Counts})
	}
	return dumpJSON(map[string]any{"applied": true, "origins": out})
}
