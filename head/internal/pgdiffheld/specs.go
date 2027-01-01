package pgdiffheld

// Origin keys (exact full strings) and families for the two Wave 3A artifacts.
const (
	OriginDiffArtifact = "artifact-diff-forever-vs-era"
	OriginHeldOracle   = "held-oracle-v14-20261223"

	FamilyDiffArtifact = "diff_artifact"
	FamilyHeldOracle   = "held_oracle"

	ParserVersion = "pgdiffheld-v1"
)

// ColKind is the PG-side conversion applied to one payload value.
type ColKind string

const (
	ColText ColKind = "text"
	ColInt  ColKind = "int"
)

// Column maps one sidecar PG column to its Vault payload key.
type Column struct {
	Name       string // PG column name
	PayloadKey string // key in source_records.payload (exact offline column name)
	Kind       ColKind
}

// TableSpec is one sidecar projection.
type TableSpec struct {
	Name           string // public sidecar table name
	OriginKey      string
	VaultKind      string // source_records.record_kind (= offline table name)
	ExpectedRows   int64
	Columns        []Column // after origin_key, snapshot_id
	RecordKeyParts []string // payload keys joined with ":" for ingest record_key
}

// Specs lists the eleven projections in deterministic order.
var Specs = []TableSpec{
	{
		Name: "pg_diff_entity", OriginKey: OriginDiffArtifact, VaultKind: "diff_entity", ExpectedRows: 77620,
		Columns: []Column{
			{"kind", "kind", ColText}, {"entity_id", "entity_id", ColText}, {"verdict", "verdict", ColText},
			{"changed_fields_json", "changed_fields_json", ColText}, {"live_hash", "live_hash", ColText}, {"era_hash", "era_hash", ColText},
		},
		RecordKeyParts: []string{"kind", "entity_id"},
	},
	{
		Name: "pg_diff_meta", OriginKey: OriginDiffArtifact, VaultKind: "diff_meta", ExpectedRows: 37,
		Columns:        []Column{{"meta_key", "key", ColText}, {"meta_value", "value", ColText}},
		RecordKeyParts: []string{"key"},
	},
	{
		Name: "pg_diff_kind_summary", OriginKey: OriginDiffArtifact, VaultKind: "diff_kind_summary", ExpectedRows: 20,
		Columns: []Column{
			{"kind", "kind", ColText}, {"verdict", "verdict", ColText}, {"count", "count", ColInt},
		},
		RecordKeyParts: []string{"kind", "verdict"},
	},
	{
		Name: "pg_diff_field_status", OriginKey: OriginDiffArtifact, VaultKind: "diff_field_status", ExpectedRows: 38,
		Columns: []Column{
			{"kind", "kind", ColText}, {"field", "field", ColText}, {"status", "status", ColText}, {"count", "count", ColInt},
		},
		// status is part of the key: (kind, field) repeats across statuses in the artifact.
		RecordKeyParts: []string{"kind", "field", "status"},
	},
	{
		Name: "pg_diff_table", OriginKey: OriginDiffArtifact, VaultKind: "diff_table", ExpectedRows: 1176,
		Columns: []Column{
			{"table_name", "table_name", ColText}, {"status", "status", ColText},
			{"live_rows", "live_rows", ColInt}, {"era_rows", "era_rows", ColInt}, {"both_rows", "both", ColInt},
			{"only_live", "only_live", ColInt}, {"only_era", "only_era", ColInt}, {"changed", "changed", ColInt},
			{"id_column_live", "id_column_live", ColText}, {"id_column_era", "id_column_era", ColText},
			{"only_live_columns", "only_live_columns", ColInt}, {"only_era_columns", "only_era_columns", ColInt},
			{"live_column_names_json", "live_column_names_json", ColText}, {"era_column_names_json", "era_column_names_json", ColText},
			{"duplicate_ids_live", "duplicate_ids_live", ColInt}, {"duplicate_ids_era", "duplicate_ids_era", ColInt},
		},
		RecordKeyParts: []string{"table_name"},
	},
	{
		Name: "pg_held_oracle_trainers", OriginKey: OriginHeldOracle, VaultKind: "oracle_trainers", ExpectedRows: 423,
		Columns: []Column{
			{"npc_id", "npc_id", ColInt}, {"name_oracle", "name_oracle", ColText}, {"eg_present", "eg_present", ColInt},
			{"trainer_type", "trainer_type", ColInt}, {"tradeskill", "tradeskill", ColInt}, {"services_count", "services_count", ColInt},
			{"sources_players", "sources_players", ColInt}, {"last_seen", "last_seen", ColText}, {"positions_json", "positions_json", ColText},
			{"cjber_class", "cjber_class", ColText}, {"cjber_trainer_index", "cjber_trainer_index", ColInt},
			{"cjber_sets_json", "cjber_sets_json", ColText}, {"rules_version", "rules_version", ColText},
		},
		RecordKeyParts: []string{"npc_id"},
	},
	{
		Name: "pg_held_oracle_trainer_services", OriginKey: OriginHeldOracle, VaultKind: "oracle_trainer_services", ExpectedRows: 867,
		Columns: []Column{
			{"npc_id", "npc_id", ColInt}, {"spell_id", "spell_id", ColInt}, {"rank_text", "rank_text", ColText},
			{"level", "level", ColInt},
			// skill is TEXT in PG: the artifact declares INTEGER affinity but every non-null value is text.
			{"skill", "skill", ColText}, {"skill_rank", "skill_rank", ColInt}, {"costs_json", "costs_json", ColText},
			{"entry_sources", "entry_sources", ColInt}, {"rules_version", "rules_version", ColText},
		},
		RecordKeyParts: []string{"npc_id", "spell_id"},
	},
	{
		Name: "pg_held_oracle_trainer_annotations", OriginKey: OriginHeldOracle, VaultKind: "oracle_trainer_annotations", ExpectedRows: 2207,
		Columns: []Column{
			{"kind", "kind", ColText}, {"key_a", "key_a", ColText}, {"key_b", "key_b", ColInt}, {"key_c", "key_c", ColInt},
			{"payload_json", "payload_json", ColText}, {"derivation", "derivation", ColText}, {"confidence", "confidence", ColText},
			{"label", "label", ColText}, {"attribution", "attribution", ColText}, {"source_commit", "source_commit", ColText},
			{"source_build", "source_build", ColText}, {"retrieved_at", "retrieved_at", ColText}, {"rules_version", "rules_version", ColText},
		},
		RecordKeyParts: []string{"kind", "key_a", "key_b", "key_c"},
	},
	{
		Name: "pg_held_oracle_zone_levels", OriginKey: OriginHeldOracle, VaultKind: "oracle_zone_levels", ExpectedRows: 826,
		Columns: []Column{
			{"area_id", "area_id", ColInt}, {"ui_map_id", "ui_map_id", ColInt}, {"min_level", "min_level", ColInt},
			{"max_level", "max_level", ColInt}, {"method", "method", ColText}, {"derivation", "derivation", ColText},
			{"label", "label", ColText}, {"attribution", "attribution", ColText}, {"tier", "tier", ColText},
			{"formula", "formula", ColText}, {"sample_n", "sample_n", ColInt}, {"inputs_json", "inputs_json", ColText},
			{"source_commit", "source_commit", ColText}, {"source_build", "source_build", ColText},
			{"retrieved_at", "retrieved_at", ColText}, {"rules_version", "rules_version", ColText},
		},
		RecordKeyParts: []string{"area_id"},
	},
	{
		Name: "pg_held_oracle_npcs", OriginKey: OriginHeldOracle, VaultKind: "npcs", ExpectedRows: 15829,
		Columns: []Column{
			{"id", "id", ColInt}, {"name", "name", ColText}, {"name_src", "name_src", ColText},
			{"level_min", "level_min", ColInt}, {"level_max", "level_max", ColInt}, {"level_src", "level_src", ColText},
			{"zone", "zone", ColInt}, {"zone_src", "zone_src", ColText}, {"subname", "subname", ColText},
			{"subname_src", "subname_src", ColText}, {"spawns", "spawns", ColText}, {"spawn_count", "spawn_count", ColInt},
			{"spawn_src", "spawn_src", ColText}, {"rare_status", "rare_status", ColText}, {"rare_src", "rare_src", ColText},
			{"rare_build", "rare_build", ColText}, {"present_in", "present_in", ColText},
		},
		RecordKeyParts: []string{"id"},
	},
	{
		Name: "pg_held_oracle_meta", OriginKey: OriginHeldOracle, VaultKind: "oracle_meta", ExpectedRows: 18,
		Columns:        []Column{{"meta_key", "key", ColText}, {"meta_value", "value", ColText}},
		RecordKeyParts: []string{"key"},
	},
}

// SpecByVaultKind returns the spec for a Vault record_kind, if any.
func SpecByVaultKind(kind string) (TableSpec, bool) {
	for _, s := range Specs {
		if s.VaultKind == kind {
			return s, true
		}
	}
	return TableSpec{}, false
}

// TableNames returns the eleven sidecar table names in spec order.
func TableNames() []string {
	out := make([]string, 0, len(Specs))
	for _, s := range Specs {
		out = append(out, s.Name)
	}
	return out
}
