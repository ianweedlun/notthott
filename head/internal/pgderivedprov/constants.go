package pgderivedprov

// Vault-only provenance for the 6 derived-synthesis layers (owner ruling
// 2026-01-01, AGENTS.md PR #741). This package writes ONLY source_registry,
// source_snapshots, source_records and source_license_evidence. It has no
// Ledger projection and never touches canonical or assertion tables.

const (
	ParserVersion = "derived-vault-v1"
	ClientBuild   = "1.60.1.71619"
	ProdDBName    = "oracle_v3_gqfill_f882c777"

	OriginFamily = "derived"
	TrustTier    = "community_designed"
	LicenseSPDX  = "AGPL-3.0-only"
	RepoURL      = "https://github.com/ianweedlun/notthott"

	// RulesVersion is the literal RulesVersion const from
	// head/internal/pipeline/oracle/oracle.go (verified by unit test).
	RulesVersion = "1.7.0"
	// TrainerSynthRule is the literal trainerSynthRule const from
	// head/internal/pipeline/oracle/trainer_synthesis.go.
	TrainerSynthRule = "trainer-synthesis-v1.6.1"

	ZoneOriginKey    = "derived-zone-levels"
	SynthOriginKey   = "derived-synth-trainer"
	FactionOriginKey = "derived-faction-facts"

	DefaultAnchorsJSON     = "/home/ian/notthott-data/zone-level-anchors-forever-2026-12-26.json"
	PinnedAnchorsSHA256    = "bb04910e7749995777326e3ddf30da5ada7192f4267d93af957a16b85ae09536"
	DefaultClientSQLite    = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	PinnedClientSHA256     = "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad"
	DefaultFFDBSQLite      = "/home/ian/notthott-data/foreverfraddons-4d1999f.sqlite"
	PinnedFFDBSHA256       = "03146a90c9259b1ea8988f79e495963dd3d54538bfc51bc0df2fc24d09b909dd"
	DefaultNotthottLicense = "/home/ian/projects/notthott/LICENSE"
	PinnedLicenseSHA256    = "8486a10c4393cee1c25392769ddd3b2d6c242d6ec7928e1414efff7dfb2f07ef"
	LicenseEvidenceLabel   = "notthott LICENSE"
	EvidenceKindLicense    = "license"
	EvidenceKindSnapshot   = "source_snapshot"
)

const (
	ExpectedAnchorCount          = 2
	ExpectedAreaExplCount        = 706
	ExpectedTrainerCount         = 507
	ExpectedTSpellCount          = 1882
	ExpectedFactionCount         = 253
	ExpectedFactionTemplateCount = 454

	CoveredZoneLevels   = 1468
	CoveredClientExpl   = 55
	CoveredQuestLevels  = 58
	CoveredNPCLevels    = 63
	CoveredSynthTrainer = 3730
	CoveredDerived      = 783
)

const (
	ZoneOriginName    = "Derived zone levels"
	SynthOriginName   = "Derived trainer synthesis"
	FactionOriginName = "Derived faction facts"

	AttributionText = "Notthott in-house derived facts (AGPL-3.0-only, https://github.com/ianweedlun/notthott). Vault-only provenance; pinned input hashes in source_records and source_license_evidence."

	ZoneNotes = "In-house zone-level derivation (percentile candidates + cjber/forever anchors; tier1 expl>quest>npc, tieRank, min-max fallback). Covers oracle:zone_levels, derived_client_exploration, derived_quest_levels, derived_npc_levels. Vault-only by owner ruling 2026-01-01 — never statement_assertions."

	SynthNotes = "Trainer-service synthesis v1.6.1: union of foreverfraddons exact per-NPC trainer rows (this snapshot) and world:eglink observed rows (eglink-world Vault snapshot). Covers oracle:synth-trainer. Vault-only by owner ruling 2026-01-01."

	FactionNotes = "In-house faction/reputation derived facts (parent names, internal template sets, rep conflict counts). Covers derived. Vault-only by owner ruling 2026-01-01."
)

// OriginKeys returns the 3 origin keys in deterministic ingest order.
func OriginKeys() []string {
	return []string{ZoneOriginKey, SynthOriginKey, FactionOriginKey}
}
