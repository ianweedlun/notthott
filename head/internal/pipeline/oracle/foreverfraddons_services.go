package oracle

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Wave-2 foreverfraddons NPC service-flag layer (additive-only, no
// rules_version bump).
//
// Source: the same sha256-pinned foreverfraddons/forever-db slice sqlite
// (commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542). Table `kv`, tbl='nsvc' rows are keyed by
// the NPC ID (decimal string) and carry a JSON string of service letters
// (e.g. "vq", "t", "viq").
//
// Emits ONE additive `npc` statement per held NPC entity with property
// `service_flags`. Values are server npcflag-derived flags — NEVER labelled as
// observed in WoW Forever. Unknown letters are ignored and counted; rows whose
// NPC is not a held npc entity or whose decoded service list is empty are
// skipped and counted. Existing statements are never modified.
const (
	foreverServicesSource     = trainerExactProvenanceTemplate + " / nsvc"
	foreverServicesLayer      = foreverFillsLayer
	foreverServicesDerivation = "server_npcflag"
)

// foreverServiceFlagCodes maps the nsvc letter to the machine service code.
// Human labels live only in the Go view layer (oracle2.NPCServiceLabel).
var foreverServiceFlagCodes = map[rune]string{
	'v': "vendor",
	'r': "repair",
	'i': "innkeeper",
	't': "trainer",
	'b': "banker",
	'a': "auctioneer",
	's': "stable_master",
	'f': "flight_master",
	'q': "quest_giver",
}

// foreverServiceFlagsValue is the npc.service_flags value_json envelope.
type foreverServiceFlagsValue struct {
	Flags        []string `json:"flags"`
	Services     []string `json:"services"`
	Count        int      `json:"count"`
	Derivation   string   `json:"derivation"`
	Attribution  string   `json:"attribution"`
	Source       string   `json:"source"`
	TargetBuild  string   `json:"target_build"`
	SliceBuild   string   `json:"slice_build"`
	SourceCommit string   `json:"source_commit"`
}

// foreverServiceRow is one decoded nsvc row (services normalized/sorted).
type foreverServiceRow struct {
	NPCID    int64
	Flags    []string // sorted unique known raw letter codes
	Services []string // sorted unique machine service codes
}

// foreverServicesDecoded is the decoded `nsvc` table.
type foreverServicesDecoded struct {
	TotalRows     int
	SkippedBadKey int
	SkippedBadVal int
	EmptyValues   int
	UnknownChars  int
	Rows          []foreverServiceRow
}

// foreverServicesAccounting carries the join-gate reconciliation counts for the
// build log and tests. On the pinned slice:
//
//	raw_nsvc_rows = emitted_npc_rows + skipped_unknown_npc_rows +
//	                skipped_empty_flag_rows
type foreverServicesAccounting struct {
	RawNSVCRows          int            `json:"raw_nsvc_rows"`
	EmittedNPCRows       int            `json:"emitted_npc_rows"`
	SkippedUnknownNPC    int            `json:"skipped_unknown_npc_rows"`
	SkippedEmptyFlags    int            `json:"skipped_empty_flag_rows"`
	UnknownFlagChars     int            `json:"unknown_flag_chars"`
	FlagTotals           map[string]int `json:"flag_totals"`
	SkippedUnknownNPCIDs []int64        `json:"skipped_unknown_npc_ids,omitempty"`
}

// decodeNSVCValueString reads the nsvc value_json, normally a JSON string
// ("vq"). A bare unquoted plain string is accepted safely; non-string JSON is
// rejected as a bad value.
func decodeNSVCValueString(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	var s string
	if err := json.Unmarshal([]byte(trimmed), &s); err == nil {
		return s, true
	}
	if strings.HasPrefix(trimmed, `"`) || strings.HasPrefix(trimmed, `{`) || strings.HasPrefix(trimmed, `[`) {
		return "", false
	}
	// Plain string fallback: strip wrapping quotes if any survived.
	return strings.Trim(trimmed, `"`), true
}

// decodeForeverFraddonsServices reads tbl='nsvc'. Malformed rows are counted
// and skipped, never guessed.
func decodeForeverFraddonsServices(db *sql.DB) (*foreverServicesDecoded, error) {
	if db == nil {
		return nil, fmt.Errorf("foreverfraddons services: nil db handle")
	}
	doc := &foreverServicesDecoded{}
	rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'nsvc' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons nsvc: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		doc.TotalRows++
		npcID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || npcID <= 0 {
			doc.SkippedBadKey++
			continue
		}
		s, ok := decodeNSVCValueString(raw)
		if !ok {
			doc.SkippedBadVal++
			continue
		}
		if strings.TrimSpace(s) == "" {
			doc.EmptyValues++
			continue
		}
		flagSet := map[string]bool{}
		serviceSet := map[string]bool{}
		for _, r := range s {
			if code, known := foreverServiceFlagCodes[r]; known {
				flagSet[string(r)] = true
				serviceSet[code] = true
			} else {
				doc.UnknownChars++
			}
		}
		flags := make([]string, 0, len(flagSet))
		for f := range flagSet {
			flags = append(flags, f)
		}
		sort.Strings(flags)
		services := make([]string, 0, len(serviceSet))
		for code := range serviceSet {
			services = append(services, code)
		}
		services = oracle2.NormalizeNPCServices(services)
		doc.Rows = append(doc.Rows, foreverServiceRow{NPCID: npcID, Flags: flags, Services: services})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(doc.Rows, func(i, j int) bool { return doc.Rows[i].NPCID < doc.Rows[j].NPCID })
	return doc, nil
}

// addForeverFraddonsServices emits the additive npc.service_flags statements
// from the decoded nsvc rows, join-gated to held npc entities. Existing
// statements are never modified.
func addForeverFraddonsServices(b *builder, doc *foreverServicesDecoded) (foreverServicesAccounting, error) {
	acct := foreverServicesAccounting{RawNSVCRows: 0, FlagTotals: map[string]int{}}
	if doc == nil {
		return acct, nil
	}
	heldNPCs := heldEntityIDSet(b.stmts, "npc")
	acct.RawNSVCRows = doc.TotalRows
	acct.UnknownFlagChars = doc.UnknownChars
	for _, row := range doc.Rows {
		if !heldNPCs[row.NPCID] {
			acct.SkippedUnknownNPC++
			acct.SkippedUnknownNPCIDs = append(acct.SkippedUnknownNPCIDs, row.NPCID)
			continue
		}
		if len(row.Services) == 0 {
			acct.SkippedEmptyFlags++
			continue
		}
		val := foreverServiceFlagsValue{
			Flags:        row.Flags,
			Services:     row.Services,
			Count:        len(row.Services),
			Derivation:   foreverServicesDerivation,
			Attribution:  foreverFillsAttribution,
			Source:       foreverServicesSource,
			TargetBuild:  foreverFillsTargetBuild,
			SliceBuild:   foreverFillsSliceBuild,
			SourceCommit: foreverFillsSourceCommit,
		}
		if err := b.addBaseLayer("npc", row.NPCID, "service_flags", val, foreverServicesLayer, foreverServicesSource); err != nil {
			return acct, err
		}
		acct.EmittedNPCRows++
		for _, f := range row.Flags {
			acct.FlagTotals[f]++
		}
	}
	// Empty-value rows (skipped at decode with no flags) count as empty-flag skips
	// in the reconciliation so raw = emitted + unknown_npc + empty closes.
	acct.SkippedEmptyFlags += doc.EmptyValues
	acct.RawNSVCRows = acct.EmittedNPCRows + acct.SkippedUnknownNPC + acct.SkippedEmptyFlags + doc.SkippedBadKey + doc.SkippedBadVal
	fmt.Fprintf(os.Stderr,
		"foreverfraddons npc.service_flags layer: raw_nsvc_rows=%d emitted_npc_rows=%d skipped_unknown_npc_rows=%d skipped_empty_flag_rows=%d bad_key/value=%d/%d unknown_flag_chars=%d flag_totals=%v\n",
		acct.RawNSVCRows, acct.EmittedNPCRows, acct.SkippedUnknownNPC, acct.SkippedEmptyFlags,
		doc.SkippedBadKey, doc.SkippedBadVal, acct.UnknownFlagChars, acct.FlagTotals)
	return acct, nil
}

// Compile-time guard that the shared attribution constant stays in oracle2.
var _ = oracle2.ForeverFraddonsAttribution
