// Package provenance builds verified source-registry additions and
// license-evidence sidecar rows from already-read upstream texts.
//
// Pure builder: no filesystem, exec, or SQLite imports. Callers pass in
// file contents, hashes, git commits and repo URLs. Every verbatim quote
// emitted in a component or registry note is sliced directly out of the
// supplied source text and re-checked with strings.Contains before the
// plan is accepted, so a plan can never carry a fabricated license quote.
package provenance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// RegistryRow is one new public.source_registry row (INSERT ... ON
// CONFLICT (origin_key) DO NOTHING only; pre-existing rows never touched).
type RegistryRow struct {
	OriginKey       string `json:"origin_key"`
	OriginFamily    string `json:"origin_family"`
	Name            string `json:"name"`
	LicenseSPDX     string `json:"license_spdx"`
	AttributionText string `json:"attribution_text"`
	RepoURL         string `json:"repo_url"`
	TrustTier       string `json:"trust_tier"`
	Notes           string `json:"notes"`
}

// EvidenceRow is one public.source_license_evidence row.
// origin_key deliberately has no FK to source_registry: evidence may name
// component/upstream keys (e.g. a snapshot origin) that are not registry
// origins, and must be recordable before/without a registry row.
type EvidenceRow struct {
	OriginKey      string `json:"origin_key"`
	ArtifactKind   string `json:"artifact_kind"` // license_text | source_snapshot
	ArtifactLabel  string `json:"artifact_label"`
	SourceFilePath string `json:"source_file_path"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	RepoURL        string `json:"repo_url"`
	GitCommit      string `json:"git_commit"`
	BuildPin       string `json:"build_pin"`
	Excerpt        string `json:"excerpt"`
	FullText       string `json:"full_text"`
}

// ComponentRow is one public.source_origin_components row: a
// Wikidata-style "composed of" edge from an aggregate origin to a
// component source, with its license and verbatim terms quote.
type ComponentRow struct {
	ParentOriginKey       string `json:"parent_origin_key"`
	ComponentKey          string `json:"component_key"`
	ComponentName         string `json:"component_name"`
	ComponentLicense      string `json:"component_license"`
	LicenseTermsSummary   string `json:"license_terms_summary"`
	EvidenceArtifactLabel string `json:"evidence_artifact_label"`
	EvidenceSHA256        string `json:"evidence_sha256"`
}

// SnapshotInput describes one already-hashed source snapshot artifact.
type SnapshotInput struct {
	OriginKey      string `json:"origin_key"`
	ArtifactLabel  string `json:"artifact_label"`
	SourceFilePath string `json:"source_file_path"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	BuildPin       string `json:"build_pin"`
	RepoURL        string `json:"repo_url"`
	GitCommit      string `json:"git_commit"`
}

// PlanInput carries already-read upstream texts and pins into BuildPlan.
type PlanInput struct {
	QuestieLicenseText    string
	QuestieLicensePath    string
	QuestieLicenseSHA256  string // optional; verified against computed hash when set
	QuestieRepoURL        string
	QuestieGitCommit      string
	ForeverLicenseText    string
	ForeverLicensePath    string
	ForeverLicenseSHA256  string // optional; verified when set
	ForeverRepoURL        string
	ForeverGitCommit      string
	PolestarLicenseText   string
	PolestarLicensePath   string
	PolestarLicenseSHA256 string // optional; verified when set
	PolestarExceptionText string
	PolestarExceptionPath string
	PolestarRepoURL       string
	PolestarGitCommit     string
	// Datapackage pin read by the CLI from
	// <polestar-dir>/forever-db/datapackage.json (or <polestar-dir>/datapackage.json).
	PolestarDatapackageVersion        string
	PolestarDatapackageProducerCommit string
	Snapshots                         []SnapshotInput
}

// Plan is the deterministic, sorted output of BuildPlan.
type Plan struct {
	Registry      []RegistryRow  `json:"source_registry"`
	Evidence      []EvidenceRow  `json:"source_license_evidence"`
	Components    []ComponentRow `json:"source_origin_components"`
	ContentDigest string         `json:"content_digest"`
}

// Digest returns the SHA-256 of the plan's canonical JSON (digest excluded).
func (p Plan) Digest() string {
	cp := p
	cp.ContentDigest = ""
	b, _ := json.Marshal(cp)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

const (
	foreverEvidenceLabel = "ForeverDB LICENSE-DATA.txt"
	foreverParentOrigin  = "foreverdb-quest-rates"
	maxFullTextBytes     = 32 * 1024
	excerptChars         = 1200
)

type componentSpec struct {
	key     string
	name    string
	license string
	marker  string // bullet prefix locating the verbatim slice in LICENSE-DATA.txt
}

var foreverComponents = []componentSpec{
	{"questiedb", "QuestieDB", "GPL-3.0 with historic all-rights-reserved caveat (LicenseRef-QuestieDB-Mixed)", "- QuestieDB"},
	{"vmangos", "VMaNGOS world database", "GPL-2.0-or-later (incorporated into GPLv3 work per upstream note)", "- VMaNGOS"},
	{"cmangos-classic-db", "cMaNGOS classic-db", "GPL-3.0", "- cMaNGOS classic-db"},
	{"allthethings", "AllTheThings", "MIT", "- AllTheThings"},
	{"legacyforever", "LegacyForever", "GPL-3.0-or-later", "- LegacyForever"},
	{"shortest-path-forever", "Shortest Path Forever", "GPL-3.0-or-later", "- Shortest Path Forever"},
	{"pfquest", "pfQuest database", "MIT", "- pfQuest database"},
	{"drop-tables", "Drop Tables", "CC-BY-SA-4.0", "- Drop Tables"},
	{"kovarel", "Kovarel", "Permission-based notice (used with permission; credit/link required)", "- Kovarel"},
	{"client-terrain", "Client terrain (zone borders)", "Blizzard game data (non-open game client asset)", "- Zone borders"},
}

// ComponentKeys returns the ForeverDB component keys in plan order.
func ComponentKeys() []string {
	out := make([]string, len(foreverComponents))
	for i, c := range foreverComponents {
		out[i] = c.key
	}
	return out
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func excerptOf(text string) string {
	r := []rune(text)
	if len(r) <= excerptChars {
		return text
	}
	return string(r[:excerptChars])
}

func fullTextOf(text string) string {
	if len(text) < maxFullTextBytes {
		return text
	}
	return ""
}

// bulletSlice returns the verbatim bullet starting at marker, ending just
// before the next bullet ("\n- ") or end of text.
func bulletSlice(text, marker string) (string, error) {
	i := strings.Index(text, marker)
	if i < 0 {
		return "", fmt.Errorf("component marker %q not found in ForeverDB LICENSE-DATA.txt", marker)
	}
	rest := text[i:]
	if j := strings.Index(rest[len(marker):], "\n- "); j >= 0 {
		rest = rest[:len(marker)+j]
	}
	return strings.TrimSpace(rest), nil
}

// questieDisclaimer extracts the verbatim "All rights reserved disclaimer"
// section: from its heading line through the end of that section (next
// heading or EOF).
func questieDisclaimer(text string) (string, error) {
	idx := strings.Index(text, "All rights reserved disclaimer")
	if idx < 0 {
		return "", fmt.Errorf("QuestieDB LICENSE.md: 'All rights reserved disclaimer' section not found")
	}
	start := idx
	if nl := strings.LastIndex(text[:idx], "\n"); nl >= 0 {
		start = nl + 1
	}
	// Include the markdown heading hashes on the marker line, if any.
	lineStart := start
	for lineStart > 0 && (text[lineStart-1] == '#' || text[lineStart-1] == ' ') {
		lineStart--
	}
	rest := text[lineStart:]
	end := len(rest)
	for _, sep := range []string{"\n### ", "\n## ", "\n# "} {
		// Skip a separator at position 0 (the heading itself); search past line 1.
		searchFrom := strings.Index(rest, "\n")
		if searchFrom >= 0 {
			if j := strings.Index(rest[searchFrom:], sep); j >= 0 {
				if cand := searchFrom + j; cand < end {
					end = cand
				}
			}
		}
	}
	return strings.TrimSpace(rest[:end]), nil
}

// firstParagraph returns the first non-heading paragraph block verbatim.
func firstParagraph(text string) (string, error) {
	blocks := strings.Split(text, "\n\n")
	for _, b := range blocks {
		t := strings.TrimSpace(b)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return t, nil
	}
	return "", fmt.Errorf("no non-heading paragraph found")
}

// polestarSPDX applies the card rule to the Polestar main license preamble
// (text before any "Portions Copyright" third-party notice): or-later only
// when the preamble itself grants later versions.
func polestarSPDX(licenseText string) string {
	preamble := licenseText
	if i := strings.Index(preamble, "Portions Copyright"); i >= 0 {
		preamble = preamble[:i]
	}
	if strings.Contains(preamble, "either version 3") ||
		strings.Contains(preamble, "or (at your option) any later version") {
		return "GPL-3.0-or-later"
	}
	return "GPL-3.0"
}

// BuildPlan constructs the deterministic provenance plan or fails closed.
func BuildPlan(in PlanInput) (Plan, error) {
	for name, txt := range map[string]string{
		"questie license":    in.QuestieLicenseText,
		"forever license":    in.ForeverLicenseText,
		"polestar license":   in.PolestarLicenseText,
		"polestar exception": in.PolestarExceptionText,
	} {
		if strings.TrimSpace(txt) == "" {
			return Plan{}, fmt.Errorf("%s text is empty", name)
		}
	}
	questieSHA := sha256Hex(in.QuestieLicenseText)
	if in.QuestieLicenseSHA256 != "" && !strings.EqualFold(in.QuestieLicenseSHA256, questieSHA) {
		return Plan{}, fmt.Errorf("questie license sha256 mismatch: supplied %s computed %s", in.QuestieLicenseSHA256, questieSHA)
	}
	foreverSHA := sha256Hex(in.ForeverLicenseText)
	if in.ForeverLicenseSHA256 != "" && !strings.EqualFold(in.ForeverLicenseSHA256, foreverSHA) {
		return Plan{}, fmt.Errorf("forever license sha256 mismatch: supplied %s computed %s", in.ForeverLicenseSHA256, foreverSHA)
	}
	polestarSHA := sha256Hex(in.PolestarLicenseText)
	if in.PolestarLicenseSHA256 != "" && !strings.EqualFold(in.PolestarLicenseSHA256, polestarSHA) {
		return Plan{}, fmt.Errorf("polestar license sha256 mismatch: supplied %s computed %s", in.PolestarLicenseSHA256, polestarSHA)
	}
	exceptionSHA := sha256Hex(in.PolestarExceptionText)

	disclaimer, err := questieDisclaimer(in.QuestieLicenseText)
	if err != nil {
		return Plan{}, err
	}
	if !strings.Contains(in.QuestieLicenseText, disclaimer) {
		return Plan{}, fmt.Errorf("questie disclaimer is not a verbatim substring of LICENSE.md")
	}

	excFirst, err := firstParagraph(in.PolestarExceptionText)
	if err != nil {
		return Plan{}, fmt.Errorf("polestar LICENSE-EXCEPTION.md: %w", err)
	}
	if !strings.Contains(in.PolestarExceptionText, excFirst) {
		return Plan{}, fmt.Errorf("polestar exception first paragraph is not verbatim")
	}
	polestarNotes := "GPLv3 with additional permissions in LICENSE-EXCEPTION.md (guide-pack exception)\n" + excFirst
	if in.PolestarDatapackageVersion != "" {
		polestarNotes += "\ndatapackage version " + in.PolestarDatapackageVersion
	}
	if in.PolestarDatapackageProducerCommit != "" {
		polestarNotes += " producerCommit " + in.PolestarDatapackageProducerCommit
	}

	registry := []RegistryRow{
		{
			OriginKey:       "questiedb",
			OriginFamily:    "questiedb",
			Name:            "QuestieDB",
			LicenseSPDX:     "LicenseRef-QuestieDB-Mixed",
			AttributionText: "QuestieDB contributors (GPLv3 with historic all-rights-reserved notice; Questie name and logo excluded)",
			RepoURL:         in.QuestieRepoURL,
			TrustTier:       "community_designed",
			Notes:           disclaimer,
		},
		{
			OriginKey:       "polestar",
			OriginFamily:    "polestar",
			Name:            "Polestar Guide Data",
			LicenseSPDX:     polestarSPDX(in.PolestarLicenseText),
			AttributionText: "Polestar authors (GPLv3 with guide-pack additional permissions)",
			RepoURL:         in.PolestarRepoURL,
			TrustTier:       "community_designed",
			Notes:           polestarNotes,
		},
	}
	sort.Slice(registry, func(i, j int) bool { return registry[i].OriginKey < registry[j].OriginKey })

	evidence := []EvidenceRow{
		{
			OriginKey: "questiedb", ArtifactKind: "license_text", ArtifactLabel: "QuestieDB LICENSE.md",
			SourceFilePath: in.QuestieLicensePath, ArtifactSHA256: questieSHA,
			RepoURL: in.QuestieRepoURL, GitCommit: in.QuestieGitCommit,
			Excerpt: excerptOf(in.QuestieLicenseText), FullText: fullTextOf(in.QuestieLicenseText),
		},
		{
			OriginKey: foreverParentOrigin, ArtifactKind: "license_text", ArtifactLabel: foreverEvidenceLabel,
			SourceFilePath: in.ForeverLicensePath, ArtifactSHA256: foreverSHA,
			RepoURL: in.ForeverRepoURL, GitCommit: in.ForeverGitCommit,
			Excerpt: excerptOf(in.ForeverLicenseText), FullText: fullTextOf(in.ForeverLicenseText),
		},
		{
			OriginKey: "polestar", ArtifactKind: "license_text", ArtifactLabel: "Polestar LICENSE",
			SourceFilePath: in.PolestarLicensePath, ArtifactSHA256: polestarSHA,
			RepoURL: in.PolestarRepoURL, GitCommit: in.PolestarGitCommit, BuildPin: in.PolestarDatapackageVersion,
			Excerpt: excerptOf(in.PolestarLicenseText), FullText: fullTextOf(in.PolestarLicenseText),
		},
		{
			OriginKey: "polestar", ArtifactKind: "license_text", ArtifactLabel: "Polestar LICENSE-EXCEPTION.md",
			SourceFilePath: in.PolestarExceptionPath, ArtifactSHA256: exceptionSHA,
			RepoURL: in.PolestarRepoURL, GitCommit: in.PolestarGitCommit, BuildPin: in.PolestarDatapackageVersion,
			Excerpt: excerptOf(in.PolestarExceptionText), FullText: fullTextOf(in.PolestarExceptionText),
		},
	}
	for _, s := range in.Snapshots {
		if s.OriginKey == "" || s.ArtifactLabel == "" || len(s.ArtifactSHA256) != 64 {
			return Plan{}, fmt.Errorf("snapshot %q: origin_key, artifact_label and 64-hex artifact_sha256 are required", s.ArtifactLabel)
		}
		evidence = append(evidence, EvidenceRow{
			OriginKey: s.OriginKey, ArtifactKind: "source_snapshot", ArtifactLabel: s.ArtifactLabel,
			SourceFilePath: s.SourceFilePath, ArtifactSHA256: strings.ToLower(s.ArtifactSHA256),
			RepoURL: s.RepoURL, GitCommit: s.GitCommit, BuildPin: s.BuildPin,
		})
	}
	sort.Slice(evidence, func(i, j int) bool {
		if evidence[i].OriginKey != evidence[j].OriginKey {
			return evidence[i].OriginKey < evidence[j].OriginKey
		}
		if evidence[i].ArtifactLabel != evidence[j].ArtifactLabel {
			return evidence[i].ArtifactLabel < evidence[j].ArtifactLabel
		}
		return evidence[i].ArtifactSHA256 < evidence[j].ArtifactSHA256
	})

	components := make([]ComponentRow, 0, len(foreverComponents))
	for _, spec := range foreverComponents {
		quote, err := bulletSlice(in.ForeverLicenseText, spec.marker)
		if err != nil {
			return Plan{}, err
		}
		if !strings.Contains(in.ForeverLicenseText, quote) {
			return Plan{}, fmt.Errorf("component %s: extracted terms are not a verbatim substring (internal error)", spec.key)
		}
		components = append(components, ComponentRow{
			ParentOriginKey: foreverParentOrigin, ComponentKey: spec.key, ComponentName: spec.name,
			ComponentLicense: spec.license, LicenseTermsSummary: quote,
			EvidenceArtifactLabel: foreverEvidenceLabel, EvidenceSHA256: foreverSHA,
		})
	}

	plan := Plan{Registry: registry, Evidence: evidence, Components: components}
	plan.ContentDigest = plan.Digest()
	return plan, nil
}
