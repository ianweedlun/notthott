package oracle2

import "sort"

// Shared read-only reader + view helpers for the additive annot:foreverfraddons
// npc.service_flags payload (server npcflag-derived service flags from the
// `nsvc` table of the pinned foreverfraddons/forever-db slice).
//
// The payload stores MACHINE service codes only (never prose labels); human
// labels live in this view-layer helper so the record API, the HTML record page
// and the ask engine render identical labels in identical order. These are
// server-derived npcflag flags, NEVER a player-observed census in Forever.

// NPCServiceLabel returns the human view label for one machine service code
// (empty string for an unknown code — never a guessed label).
func NPCServiceLabel(code string) string {
	switch code {
	case "vendor":
		return "Vendor"
	case "repair":
		return "Repairs"
	case "innkeeper":
		return "Innkeeper"
	case "trainer":
		return "Trainer"
	case "banker":
		return "Banker"
	case "auctioneer":
		return "Auctioneer"
	case "stable_master":
		return "Stable master"
	case "flight_master":
		return "Flight master"
	case "quest_giver":
		return "Quest giver"
	default:
		return ""
	}
}

// npcServiceOrder is the one canonical display order shared by every surface
// (API fields.services, HTML Services block, Ask answers): sorted by machine
// code ascending.
var npcServiceOrder = []string{
	"auctioneer", "banker", "flight_master", "innkeeper", "quest_giver",
	"repair", "stable_master", "trainer", "vendor",
}

// NormalizeNPCServices returns the sorted unique known machine service codes.
// Unknown codes are dropped (never emitted as services).
func NormalizeNPCServices(codes []string) []string {
	seen := map[string]bool{}
	for _, c := range codes {
		if NPCServiceLabel(c) == "" {
			continue
		}
		seen[c] = true
	}
	out := make([]string, 0, len(seen))
	for _, c := range npcServiceOrder {
		if seen[c] {
			out = append(out, c)
		}
	}
	return out
}

// HeldNPCServices is the parsed npc.service_flags payload for one NPC. Services
// are sorted unique machine codes; Flags are sorted unique raw slice letter
// codes.
type HeldNPCServices struct {
	NPCID         int64    `json:"npc_id,omitempty"`
	Flags         []string `json:"flags"`
	Services      []string `json:"services"`
	DeclaredCount int      `json:"count"`
	Derivation    string   `json:"derivation"`
	Attribution   string   `json:"attribution"`
	Source        string   `json:"source"`
	TargetBuild   string   `json:"target_build"`
	SliceBuild    string   `json:"slice_build"`
	SourceCommit  string   `json:"source_commit"`
	Layer         string   `json:"-"`
}

// ParseNPCServicesValue parses an npc.service_flags JSON value. ok is false
// when the value cannot be decoded or carries no known service codes.
func ParseNPCServicesValue(raw string) (*HeldNPCServices, bool) {
	var v struct {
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
	if !decodeStatementJSON(raw, &v) {
		return nil, false
	}
	services := NormalizeNPCServices(v.Services)
	if len(services) == 0 {
		return nil, false
	}
	flagSeen := map[string]bool{}
	flags := make([]string, 0, len(v.Flags))
	for _, f := range v.Flags {
		if f == "" || flagSeen[f] {
			continue
		}
		flagSeen[f] = true
		flags = append(flags, f)
	}
	sort.Strings(flags)
	return &HeldNPCServices{
		Flags:         flags,
		Services:      services,
		DeclaredCount: v.Count,
		Derivation:    v.Derivation,
		Attribution:   v.Attribution,
		Source:        v.Source,
		TargetBuild:   v.TargetBuild,
		SliceBuild:    v.SliceBuild,
		SourceCommit:  v.SourceCommit,
	}, true
}

// SelectNPCServicesStatement picks the npc.service_flags statement for one NPC
// from its entity statements (preferring the annot:foreverfraddons layer, then
// GUID order) and parses it. ok is false when no valid statement exists.
func SelectNPCServicesStatement(stmts []StatementRow) (StatementRow, *HeldNPCServices, bool) {
	var cands []StatementRow
	for _, st := range stmts {
		if st.Kind == "npc" && st.Property == "service_flags" {
			cands = append(cands, st)
		}
	}
	if len(cands) == 0 {
		return StatementRow{}, nil, false
	}
	sort.SliceStable(cands, func(i, j int) bool {
		li := cands[i].Layer == "annot:foreverfraddons"
		lj := cands[j].Layer == "annot:foreverfraddons"
		if li != lj {
			return li
		}
		return cands[i].GUID < cands[j].GUID
	})
	for _, st := range cands {
		if parsed, ok := ParseNPCServicesValue(st.ValueJSON); ok {
			parsed.Layer = st.Layer
			return st, parsed, true
		}
	}
	return StatementRow{}, nil, false
}
