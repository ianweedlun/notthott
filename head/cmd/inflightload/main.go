// Command inflightload loads MIT-licensed InFlight measured flight durations
// (layer world:inflight) into the flight_durations sidecar table without touching
// statements, entities, qualifiers, or field_provenance_mat (reprohash unchanged).
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

const (
	defaultInputPath   = "/home/ian/notthott-data/inflight-38c6a71a/Defaults.lua"
	defaultLicensePath = "/home/ian/notthott-data/inflight-38c6a71a/LICENSE"
	defaultSQLitePath  = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	pinnedInputSHA256  = "5ca83a5650f13aca1643ece94e955e641c485833ca3d6d01056b1015320ce8dd"
	pinnedLicenseSHA   = "e5f058cf153f069d5b93e3742b8b9ea1013e0ba4a5248bc60414b954699ed4e3"
	upstreamCommit     = "38c6a71a612f9dc0b0fa756f985bc518f21d36e4"
	upstreamURL        = "https://github.com/LudiusMaximus/InFlight"
	layerLabel         = oracle2.FlightLayer
	targetBuildNote    = "Forever (WOW_PROJECT_CAMELOT): InFlight ApplyEraTable order global_classic then global_forever overwrite per faction; cross-faction shared (src,dst) deduplicated by min (gen_transit convention); node names prefer client DB2 TaxiNodes.Name_lang (build 1.60.1.71619) cross-checked with held PG taxi_node node_name"
)

type pairKey struct {
	Src int
	Dst int
}

type sectionData struct {
	// pairsByFaction maps faction -> (src,dst) -> seconds after intra-section dedup.
	pairsByFaction      map[string]map[pairKey]int
	srcNodesByFaction   map[string]map[int]bool
	duplicateCollisions int
	// stringSourceTables counts non-numeric sub-tables (e.g. ["Nighthaven"] gossip flights).
	stringSourceTables int
	// stringDurationEntries counts non-numeric destination keys (= seconds) skipped.
	stringDurationEntries int
}

type crossConflict struct {
	From          int `json:"from"`
	To            int `json:"to"`
	HordeSeconds  int `json:"horde_seconds"`
	AllianceSecs  int `json:"alliance_seconds"`
	ChosenSeconds int `json:"chosen_seconds"`
}

type mergeStats struct {
	ClassicHordePairs    int
	ClassicAlliancePairs int
	ClassicUnionPairs    int
	ForeverRawPairs      int
	ForeverOverwrites    int
	ForeverHordePairs    int
	ForeverAlliancePairs int
	CrossFactionShared   int
	MergedPairs          int
}

type mergedData struct {
	// pairs maps (src,dst) -> seconds (deterministic min across factions).
	pairs     map[pairKey]int
	conflicts []crossConflict
	stats     mergeStats
}

// extractLuaTableBlock returns the inner content of a `local <name> = { ... }`
// table using brace matching outside double-quoted strings.
func extractLuaTableBlock(content, marker string) (string, error) {
	idx := strings.Index(content, marker)
	if idx < 0 {
		return "", fmt.Errorf("section marker %q not found", marker)
	}
	openRel := strings.Index(content[idx:], "{")
	if openRel < 0 {
		return "", fmt.Errorf("opening brace for %q not found", marker)
	}
	start := idx + openRel
	depth := 0
	inStr := false
	escaped := false
	for i := start; i < len(content); i++ {
		c := content[i]
		if inStr {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return content[start+1 : i], nil
			}
		}
	}
	return "", fmt.Errorf("unbalanced braces in section %q", marker)
}

// parseSection parses one InFlight era table (nested ["Faction"] -> [src] -> [dest] = sec).
// Only numeric source and destination TaxiNode IDs are collected; InFlight
// ["name"] labels and named gossip sub-tables (["Nighthaven"]) have no TaxiNode
// key and are counted as skipped string entries. Duplicate numeric (src,dst)
// keys inside the same faction+section take min seconds (deterministic).
func parseSection(block string) (sectionData, error) {
	out := sectionData{
		pairsByFaction:    map[string]map[pairKey]int{},
		srcNodesByFaction: map[string]map[int]bool{},
	}
	// Stack of context tags: "root", "faction:Horde", "node:<src>", "other".
	stack := []string{"root"}
	pop := func() {
		if len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
	}
	for lineNo, raw := range strings.Split(block, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		if line == "}" || line == "}," {
			pop()
			continue
		}
		cur := stack[len(stack)-1]
		// 1. Faction table: ["Horde"] = { or ["Alliance"] = {
		if strings.HasPrefix(line, `["Horde"]`) || strings.HasPrefix(line, `["Alliance"]`) {
			if strings.Contains(line, "= {") {
				fac := "Horde"
				if strings.HasPrefix(line, `["Alliance"]`) {
					fac = "Alliance"
				}
				if out.pairsByFaction[fac] == nil {
					out.pairsByFaction[fac] = map[pairKey]int{}
					out.srcNodesByFaction[fac] = map[int]bool{}
				}
				stack = append(stack, "faction:"+fac)
				continue
			}
		}
		// 2. Numeric source node table: [10] = { (only directly inside a faction table).
		if strings.HasPrefix(line, "[") {
			closeIdx := strings.Index(line, "]")
			if closeIdx > 1 {
				lhs := line[1:closeIdx]
				after := strings.TrimSpace(line[closeIdx+1:])
				if src, err := strconv.Atoi(lhs); err == nil && strings.HasPrefix(after, "= {") {
					if strings.HasPrefix(cur, "faction:") {
						fac := strings.TrimPrefix(cur, "faction:")
						out.srcNodesByFaction[fac][src] = true
						stack = append(stack, "node:"+strconv.Itoa(src))
					} else {
						stack = append(stack, "other")
					}
					continue
				}
				// 3. Non-numeric string-keyed sub-table, e.g. ["Nighthaven"] = {
				if strings.HasPrefix(after, "= {") {
					if strings.HasPrefix(cur, "faction:") {
						out.stringSourceTables++
					}
					stack = append(stack, "other")
					continue
				}
				// 4. Leaf key/value entry: [dest] = seconds, or ["key"] = val,
				eq := strings.Index(after, "=")
				if eq >= 0 {
					rhsRaw := strings.TrimSpace(after[eq+1:])
					hasComma := strings.HasSuffix(rhsRaw, ",")
					rhs := strings.TrimSpace(strings.TrimSuffix(rhsRaw, ","))
					if dst, err := strconv.Atoi(lhs); err == nil {
						if !strings.HasPrefix(cur, "node:") {
							return out, fmt.Errorf("line %d: numeric duration outside source node table", lineNo+1)
						}
						sec, err := strconv.Atoi(rhs)
						if err != nil {
							return out, fmt.Errorf("line %d: non-integer duration %q", lineNo+1, line)
						}
						if sec <= 0 {
							return out, fmt.Errorf("line %d: non-positive duration %d", lineNo+1, sec)
						}
						src, _ := strconv.Atoi(strings.TrimPrefix(cur, "node:"))
						fac := ""
						for i := len(stack) - 2; i >= 0; i-- {
							if strings.HasPrefix(stack[i], "faction:") {
								fac = strings.TrimPrefix(stack[i], "faction:")
								break
							}
						}
						if fac == "" {
							return out, fmt.Errorf("line %d: duration outside faction table", lineNo+1)
						}
						m := out.pairsByFaction[fac]
						k := pairKey{Src: src, Dst: dst}
						if prev, ok := m[k]; ok {
							out.duplicateCollisions++
							if sec < prev {
								m[k] = sec
							}
						} else {
							m[k] = sec
						}
						continue
					}
					// Non-numeric key (e.g. ["Thunder Bluff"] = 543 or ["name"] = "...").
					if lhs != "name" && hasComma {
						if _, numErr := strconv.Atoi(rhs); numErr == nil {
							out.stringDurationEntries++
						}
					}
					continue
				}
			}
		}
	}
	return out, nil
}

func copyPairMap(in map[pairKey]int) map[pairKey]int {
	out := make(map[pairKey]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// mergeEras mirrors InFlight's Forever ApplyEraTable sequence:
// global_classic first, then global_forever overwriting per faction; then
// collapses the two faction tables to one (src,dst) -> seconds map using min
// (matching gen_transit.py's min rule for shared endpoints, deterministic
// regardless of Go map iteration order).
func mergeEras(classic, forever sectionData) mergedData {
	factions := []string{"Horde", "Alliance"}
	perFaction := map[string]map[pairKey]int{}
	for _, fac := range factions {
		m := copyPairMap(classic.pairsByFaction[fac])
		for k, v := range forever.pairsByFaction[fac] {
			m[k] = v // InFlight ApplyEraTable overwrite semantics
		}
		perFaction[fac] = m
	}

	allKeys := map[pairKey]bool{}
	for _, m := range perFaction {
		for k := range m {
			allKeys[k] = true
		}
	}
	sortedKeys := make([]pairKey, 0, len(allKeys))
	for k := range allKeys {
		sortedKeys = append(sortedKeys, k)
	}
	sort.Slice(sortedKeys, func(i, j int) bool {
		if sortedKeys[i].Src != sortedKeys[j].Src {
			return sortedKeys[i].Src < sortedKeys[j].Src
		}
		return sortedKeys[i].Dst < sortedKeys[j].Dst
	})

	merged := make(map[pairKey]int, len(sortedKeys))
	conflicts := []crossConflict{}
	shared := 0
	for _, k := range sortedKeys {
		hv, hok := perFaction["Horde"][k]
		av, aok := perFaction["Alliance"][k]
		if hok && aok {
			shared++
		}
		switch {
		case hok && aok:
			if hv < av {
				merged[k] = hv
			} else {
				merged[k] = av
			}
			if hv != av {
				chosen := av
				if hv < av {
					chosen = hv
				}
				conflicts = append(conflicts, crossConflict{From: k.Src, To: k.Dst, HordeSeconds: hv, AllianceSecs: av, ChosenSeconds: chosen})
			}
		case hok:
			merged[k] = hv
		case aok:
			merged[k] = av
		}
	}

	unionKeys := map[pairKey]bool{}
	for k := range classic.pairsByFaction["Horde"] {
		unionKeys[k] = true
	}
	for k := range classic.pairsByFaction["Alliance"] {
		unionKeys[k] = true
	}

	return mergedData{
		pairs:     merged,
		conflicts: conflicts,
		stats: mergeStats{
			ClassicHordePairs:    len(classic.pairsByFaction["Horde"]),
			ClassicAlliancePairs: len(classic.pairsByFaction["Alliance"]),
			ClassicUnionPairs:    len(unionKeys),
			ForeverRawPairs:      len(forever.pairsByFaction["Horde"]) + len(forever.pairsByFaction["Alliance"]),
			ForeverOverwrites:    countForeverOverwrites(classic, forever),
			ForeverHordePairs:    len(perFaction["Horde"]),
			ForeverAlliancePairs: len(perFaction["Alliance"]),
			CrossFactionShared:   shared,
			MergedPairs:          len(merged),
		},
	}
}

func countForeverOverwrites(classic, forever sectionData) int {
	n := 0
	for fac, fm := range forever.pairsByFaction {
		for k := range fm {
			if _, ok := classic.pairsByFaction[fac][k]; ok {
				n++
			}
		}
	}
	return n
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func loadClientTaxiNames(sqlitePath string) (map[int]string, error) {
	out := map[int]string{}
	if sqlitePath == "" {
		return out, nil
	}
	db, err := sql.Open("sqlite", "file:"+sqlitePath+"?mode=ro")
	if err != nil {
		return out, fmt.Errorf("open client sqlite read-only: %w", err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT ID, Name_lang FROM TaxiNodes`)
	if err != nil {
		return out, fmt.Errorf("query TaxiNodes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return out, err
		}
		if name.Valid {
			out[id] = strings.TrimSpace(name.String)
		}
	}
	return out, rows.Err()
}

func loadPGTaxiNames(ctx context.Context, pool *pgxpool.Pool, nodeIDs []int) (map[int]string, error) {
	out := map[int]string{}
	if len(nodeIDs) == 0 {
		return out, nil
	}
	var hasMat bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.field_provenance_mat') IS NOT NULL`).Scan(&hasMat); err != nil {
		return out, err
	}
	ids := make([]string, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		ids = append(ids, strconv.Itoa(id))
	}
	query := `SELECT entity_id, value_json #>> '{}' FROM public.field_provenance_mat
 WHERE kind = 'taxi_node' AND property = 'node_name' AND entity_id = ANY($1::text[])`
	if !hasMat {
		query = `SELECT entity_id, value_json #>> '{}' FROM public.v_field_provenance
 WHERE kind = 'taxi_node' AND property = 'node_name' AND entity_id = ANY($1::text[])`
	}
	rows, err := pool.Query(ctx, query, ids)
	if err != nil {
		return out, fmt.Errorf("query PG taxi_node node_name: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var eid, val string
		if err := rows.Scan(&eid, &val); err != nil {
			return out, err
		}
		id, err := strconv.Atoi(eid)
		if err != nil {
			continue
		}
		out[id] = strings.TrimSpace(val)
	}
	return out, rows.Err()
}

type skippedPair struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type nameDisagreement struct {
	NodeID     int    `json:"node_id"`
	ClientName string `json:"client_name"`
	PGName     string `json:"pg_name"`
}

func main() {
	dsnFlag := flag.String("dsn", "", "PostgreSQL DSN (or NOTTHOTT_DSN / DATABASE_URL)")
	inputPath := flag.String("input", defaultInputPath, "InFlight Defaults.lua path")
	licensePath := flag.String("license", defaultLicensePath, "InFlight LICENSE path")
	sqlitePath := flag.String("sqlite", defaultSQLitePath, "Client export SQLite with DB2 TaxiNodes (read-only)")
	allowUnpinned := flag.Bool("allow-unpinned", false, "Allow unpinned input sha256 (never use in prod)")
	commitFlag := flag.String("commit", upstreamCommit, "Upstream InFlight commit pin")
	sourceURLFlag := flag.String("source-url", upstreamURL, "Upstream InFlight repository URL")
	flag.Parse()

	dsn := *dsnFlag
	if dsn == "" {
		dsn = platform.DefaultDSN()
	}
	if dsn == "" {
		log.Fatal("-dsn or NOTTHOTT_DSN is required")
	}

	inputBytes, err := os.ReadFile(*inputPath)
	if err != nil {
		log.Fatalf("read input: %v", err)
	}
	inputSHA := sha256Hex(inputBytes)
	if inputSHA != pinnedInputSHA256 && !*allowUnpinned {
		log.Fatalf("input sha256 mismatch: got %s, pinned %s (refusing unpinned input without -allow-unpinned)", inputSHA, pinnedInputSHA256)
	}

	licenseBytes, err := os.ReadFile(*licensePath)
	if err != nil {
		log.Fatalf("read license: %v", err)
	}
	licenseSHA := sha256Hex(licenseBytes)
	_ = pinnedLicenseSHA

	classicBlock, err := extractLuaTableBlock(string(inputBytes), "local global_classic = {")
	if err != nil {
		log.Fatalf("parse global_classic: %v", err)
	}
	foreverBlock, err := extractLuaTableBlock(string(inputBytes), "local global_forever = {")
	if err != nil {
		log.Fatalf("parse global_forever: %v", err)
	}
	classic, err := parseSection(classicBlock)
	if err != nil {
		log.Fatalf("parse classic section: %v", err)
	}
	forever, err := parseSection(foreverBlock)
	if err != nil {
		log.Fatalf("parse forever section: %v", err)
	}
	merged := mergeEras(classic, forever)
	merged.stats.ForeverOverwrites = countForeverOverwrites(classic, forever)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		log.Fatalf("open db pool: %v", err)
	}
	defer pool.Close()

	clientNames, err := loadClientTaxiNames(*sqlitePath)
	if err != nil {
		log.Printf("warning: client TaxiNodes lookup unavailable, using PG names where present: %v", err)
	}

	nodeSet := map[int]bool{}
	for k := range merged.pairs {
		nodeSet[k.Src] = true
		nodeSet[k.Dst] = true
	}
	nodeIDs := make([]int, 0, len(nodeSet))
	for id := range nodeSet {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Ints(nodeIDs)

	pgNames, err := loadPGTaxiNames(ctx, pool, nodeIDs)
	if err != nil {
		log.Fatalf("resolve PG taxi_node names: %v", err)
	}

	chosenNames := map[int]string{}
	disagreements := []nameDisagreement{}
	for _, id := range nodeIDs {
		cn, pn := clientNames[id], pgNames[id]
		if cn != "" && pn != "" && cn != pn {
			disagreements = append(disagreements, nameDisagreement{NodeID: id, ClientName: cn, PGName: pn})
		}
		name := cn
		if name == "" {
			name = pn
		}
		chosenNames[id] = name
	}

	type loadRow struct {
		from, to         int
		fromName, toName string
		seconds          int
	}
	keys := make([]pairKey, 0, len(merged.pairs))
	for k := range merged.pairs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Src != keys[j].Src {
			return keys[i].Src < keys[j].Src
		}
		return keys[i].Dst < keys[j].Dst
	})

	loaded := make([]loadRow, 0, len(keys))
	skipped := []skippedPair{}
	for _, k := range keys {
		fn, tn := chosenNames[k.Src], chosenNames[k.Dst]
		if fn == "" || tn == "" {
			skipped = append(skipped, skippedPair{From: k.Src, To: k.Dst})
			continue
		}
		loaded = append(loaded, loadRow{from: k.Src, to: k.Dst, fromName: fn, toName: tn, seconds: merged.pairs[k]})
	}

	// Apply migration + replace sidecar contents + upsert source metadata in ONE transaction.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(ctx, oracle2.FlightDurationsMigrationSQL); err != nil {
		log.Fatalf("apply migration 002: %v", err)
	}
	if _, err := tx.Exec(ctx, `TRUNCATE public.flight_durations`); err != nil {
		log.Fatalf("truncate sidecar flight_durations: %v", err)
	}

	copyRows := make([][]any, 0, len(loaded))
	for _, r := range loaded {
		copyRows = append(copyRows, []any{
			r.from, r.to, r.fromName, r.toName, r.seconds,
			false, layerLabel, *commitFlag, inputSHA,
		})
	}
	copied, err := tx.CopyFrom(ctx,
		pgx.Identifier{"public", "flight_durations"},
		[]string{"from_node", "to_node", "from_name", "to_name", "seconds", "estimated", "layer", "source_commit", "source_sha256"},
		pgx.CopyFromRows(copyRows))
	if err != nil {
		log.Fatalf("copy flight_durations rows: %v", err)
	}
	if int(copied) != len(loaded) {
		log.Fatalf("CopyFrom inserted %d rows, expected %d", copied, len(loaded))
	}

	// loaded_at intentionally omitted from DO UPDATE so re-runs are fully idempotent
	// across every column of both tables.
	_, err = tx.Exec(ctx, `
INSERT INTO public.flight_duration_sources
  (layer, source_url, source_commit, license, input_sha256, pair_count, target_build_note, loaded_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now())
ON CONFLICT (layer) DO UPDATE SET
  source_url      = EXCLUDED.source_url,
  source_commit   = EXCLUDED.source_commit,
  license         = EXCLUDED.license,
  input_sha256    = EXCLUDED.input_sha256,
  pair_count      = EXCLUDED.pair_count,
  target_build_note = EXCLUDED.target_build_note`,
		layerLabel, *sourceURLFlag, *commitFlag, oracle2.FlightLicense, inputSHA, len(loaded), targetBuildNote)
	if err != nil {
		log.Fatalf("upsert flight_duration_sources: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("commit tx: %v", err)
	}

	summary := map[string]any{
		"layer":                           layerLabel,
		"source":                          oracle2.FlightSourceName,
		"license":                         oracle2.FlightLicense,
		"license_file_sha256":             licenseSHA,
		"source_url":                      *sourceURLFlag,
		"source_commit":                   *commitFlag,
		"input_sha256":                    inputSHA,
		"pinned_sha256_matched":           inputSHA == pinnedInputSHA256,
		"loaded_pairs":                    len(loaded),
		"skipped_pairs":                   len(skipped),
		"skipped_keys":                    skipped,
		"merged_post_overlay":             merged.stats.MergedPairs,
		"stats":                           merged.stats,
		"cross_faction_conflicts":         merged.conflicts,
		"duplicate_collisions":            classic.duplicateCollisions + forever.duplicateCollisions,
		"string_source_tables_skipped":    classic.stringSourceTables + forever.stringSourceTables,
		"string_duration_entries_skipped": classic.stringDurationEntries + forever.stringDurationEntries,
		"name_disagreements_count":        len(disagreements),
		"name_disagreements":              disagreements,
		"client_taxi_nodes_count":         len(clientNames),
		"pg_taxi_names_resolved":          len(pgNames),
		"estimated_rows":                  0,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(summary); err != nil {
		log.Fatal(err)
	}
}
