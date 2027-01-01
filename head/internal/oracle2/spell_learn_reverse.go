package oracle2

// SpellLearnEdge is one kept spell→item teach edge read back from the
// already-served `spell.learned_from_items` statements (served at runtime
// from the pg_spell_learn_edge sidecar; see item_teach_queries.go). The rules-v1.6
// item-learn availability gate runs at oracle build time (non-obsolete
// ItemClass AND >0 held acquisition sources), so every row here is
// source-backed by construction; zero-source DB2 links only exist in
// `learned_from_items_unconfirmed` and never appear here.
type SpellLearnEdge struct {
	SpellID       int64
	ItemID        int64
	RequiredLevel int64
	IconID        int64
	ItemEffectID  int64
	Layer         string
	Source        string
	TargetBuild   string
}
