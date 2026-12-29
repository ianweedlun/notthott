package apiv1

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	_ "modernc.org/sqlite"
)

func apiTestRankFamily() *records.SpellRankFamily {
	return &records.SpellRankFamily{
		SpellID:        116,
		Name:           "Frostbolt",
		Total:          2,
		Compared:       2,
		Changed:        2,
		Less:           2,
		Verdict:        "changed",
		Summary:        "Less damage (2 of 2 ranks) · spell power coefficient differs on 2 of 2 ranks",
		ChangedFields:  []string{"damage_range", "spell_power_coefficient"},
		ForeverBuild:   "1.60.1.71619",
		ClassicBuild:   "1.15.9.71313",
		ClassicProduct: "wow_classic_era",
		ClassicNote:    "Classic Era comparison data (wow_classic_era 1.15.9.71313) against Forever 1.60.1.71619; Classic Era values are not Forever values.",
		Rows: []records.SpellRankRow{
			{
				Rank: 1, RankText: "Rank 1", SpellID: 116, Href: "/spells/116", Level: 4, LevelText: "4",
				Forever: &records.SpellRankValue{Min: 17, Max: 20, Text: "17 to 20"},
				Classic: &records.SpellRankValue{Min: 18, Max: 20, Text: "18 to 20"},
				ClassicSpellID: 116, CoefficientText: "0.407", ClassicCoefficientText: "0.163",
				Verdict: "changed", Direction: "less", ChangedFields: []string{"damage_range", "spell_power_coefficient"},
			},
			{
				Rank: 2, RankText: "Rank 2", SpellID: 205, Href: "/spells/205", Level: 8, LevelText: "8",
				Forever: &records.SpellRankValue{Min: 27, Max: 30, Text: "27 to 30"},
				Classic: &records.SpellRankValue{Min: 31, Max: 35, Text: "31 to 35"},
				ClassicSpellID: 205, CoefficientText: "0.489", ClassicCoefficientText: "0.269",
				Verdict: "changed", Direction: "less", ChangedFields: []string{"damage_range", "spell_power_coefficient"},
			},
		},
	}
}

func TestAPISpellClassicComparisonInjected(t *testing.T) {
	ctx := records.WithSpellRankFamilyForTest(context.Background(), map[string]*records.SpellRankFamily{
		"116": apiTestRankFamily(),
	})
	rec := map[string]any{}
	attachSpellClassicComparison(ctx, 116, false, rec)
	cc, ok := rec["classic_comparison"].(*records.SpellRankFamily)
	if !ok || cc == nil {
		t.Fatalf("classic_comparison missing: %#v", rec)
	}
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	ccm := m["classic_comparison"].(map[string]any)
	if ccm["verdict"] != "changed" || ccm["total"].(float64) != 2 || !strings.Contains(ccm["summary"].(string), "Less damage (2 of 2 ranks)") {
		t.Errorf("classic_comparison summary fields wrong: %v", ccm)
	}
	if ccm["forever_build"] != "1.60.1.71619" || ccm["classic_build"] != "1.15.9.71313" || ccm["classic_product"] != "wow_classic_era" {
		t.Errorf("classic_comparison provenance wrong: %v", ccm)
	}
	ranks := ccm["ranks"].([]any)
	if len(ranks) != 2 {
		t.Fatalf("ranks len = %d, want 2", len(ranks))
	}
	r0 := ranks[0].(map[string]any)
	if r0["rank"].(float64) != 1 || r0["rank_text"] != "Rank 1" || r0["href"] != "/spells/116" {
		t.Errorf("rank 1 identity wrong: %v", r0)
	}
	if r0["forever"].(map[string]any)["text"] != "17 to 20" || r0["classic"].(map[string]any)["text"] != "18 to 20" {
		t.Errorf("rank 1 ranges wrong: %v", r0)
	}
	if r0["spell_power_coefficient_text"] != "0.407" || r0["classic_spell_power_coefficient_text"] != "0.163" {
		t.Errorf("rank 1 coefficients wrong: %v", r0)
	}
	// No injection -> field omitted (fixture stores never fabricate).
	empty := map[string]any{}
	attachSpellClassicComparison(context.Background(), 116, false, empty)
	if _, has := empty["classic_comparison"]; has {
		t.Errorf("classic_comparison must be omitted without live data or injection")
	}
}

// TestAPISpellDetailDiffEnrichesFromRankFamily proves the API detail verdict is
// enriched from the pinned rank comparison while the underlying diff_entity row
// stays "unchanged" (the root cause: diff_entity spell rows do not compare
// SpellEffect damage/coefficient).
func TestAPISpellDetailDiffEnrichesFromRankFamily(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "diff-fixture-71619.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer db.Close()
	for _, s := range []string{
		`CREATE TABLE diff_meta(key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE diff_entity(kind TEXT, entity_id TEXT, verdict TEXT, changed_fields_json TEXT)`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	for k, v := range map[string]string{
		"live._meta.product":       "wowf",
		"live._meta.build_version": "1.60.1.71619",
		"live._meta.build_key":     "live-key",
		"live.file_name":           "wowf-1.60.1.71619.sqlite",
		"era._meta.product":        "wow_classic_era",
		"era._meta.build_version":  "1.15.9.71313",
		"era._meta.build_key":      "era-key",
	} {
		if _, err := db.Exec(`INSERT INTO diff_meta(key,value) VALUES (?,?)`, k, v); err != nil {
			t.Fatalf("meta: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO diff_entity(kind,entity_id,verdict,changed_fields_json) VALUES ('spell','116','unchanged','{}')`); err != nil {
		t.Fatalf("entity: %v", err)
	}
	t.Setenv("NOTTHOTT_DIFF_PATH", path)
	t.Setenv("NOTTHOTT_DIFF_DB", path)
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_vs_era")
	t.Setenv("NOTTHOTT_RELEASE_INDEX", filepath.Join(dir, "no-release-index.json"))

	info := BuildInfo{Version: "1.60.1.71619", BuildKey: "live-key"}
	// Without a rank family the detail verdict stays the raw diff_entity one.
	// (Inject an empty fixture map so this stays hermetic even on hosts that
	// hold the pinned client exports.)
	emptyCtx := records.WithSpellRankFamilyForTest(context.Background(), map[string]*records.SpellRankFamily{})
	raw := map[string]any{}
	attachKindDiffDetailExtra(emptyCtx, "spell", 116, info, raw)
	if raw["diff_verdict"] != records.ItemVerdictUnchanged {
		t.Fatalf("baseline diff_verdict = %v, want unchanged from diff_entity", raw["diff_verdict"])
	}
	// With the pinned rank family the detail verdict becomes changed.
	ctx := records.WithSpellRankFamilyForTest(context.Background(), map[string]*records.SpellRankFamily{
		"116": apiTestRankFamily(),
	})
	rec := map[string]any{}
	attachKindDiffDetailExtra(ctx, "spell", 116, info, rec)
	if rec["diff_verdict"] != records.ItemVerdictChanged {
		t.Fatalf("enriched diff_verdict = %v, want changed", rec["diff_verdict"])
	}
	cf, ok := rec["changed_fields"].([]string)
	if !ok || len(cf) != 2 || cf[0] != "damage_range" || cf[1] != "spell_power_coefficient" {
		t.Errorf("changed_fields = %#v, want [damage_range spell_power_coefficient]", rec["changed_fields"])
	}
}

func TestAPIAttachSectionItemTeachesInjected(t *testing.T) {
	res := &records.ItemTeachesResult{
		Total: 1,
		Rule:  records.ItemLearnedFromGateRule,
		Layer: "client",
		Build: "1.60.1.71619",
		Source: "client:ItemXItemEffect+ItemEffect.TriggerType=6",
		Note:  "source-backed only",
		Spells: []records.ItemTeachesSpell{{
			SpellID: 116, Name: "Frostbolt", RankText: "Rank 1", Href: "/spells/116",
			RequiredLevel: 4, Description: "Launches a bolt of frost at the enemy, causing 17 to 20 Frost damage and slowing movement speed by 40% for 5 sec.",
			DescriptionSource: "client:Spell.Description_lang", DescriptionBuild: "1.60.1.71619", DescriptionStatus: "resolved",
		}},
	}
	ctx := records.WithItemTeachesForTest(context.Background(), map[string]*records.ItemTeachesResult{"4000": res})

	fields := map[string]any{}
	attachSectionItemTeaches(ctx, nil, nil, "4000", fields)
	total, ok := fields["teaches_spells_total"].(int)
	if !ok || total != 1 {
		t.Fatalf("teaches_spells_total = %#v, want 1", fields["teaches_spells_total"])
	}
	rows, ok := fields["teaches_spells"].([]records.ItemTeachesSpell)
	if !ok || len(rows) != 1 || rows[0].Name != "Frostbolt" || rows[0].Href != "/spells/116" || rows[0].RankText != "Rank 1" {
		t.Fatalf("teaches_spells = %#v", fields["teaches_spells"])
	}
	b, _ := json.Marshal(fields)
	if !strings.Contains(string(b), `"spell_id":116`) || !strings.Contains(string(b), `"href":"/spells/116"`) {
		t.Errorf("API JSON missing teaches fields: %s", b)
	}
	// Zero-source item (3090) has no kept edge -> no fields at all.
	zero := map[string]any{}
	attachSectionItemTeaches(ctx, nil, nil, "3090", zero)
	if len(zero) != 0 {
		t.Errorf("item 3090 without kept edge must add no fields, got %#v", zero)
	}
	// Empty context / nil store -> no fields.
	plain := map[string]any{}
	attachSectionItemTeaches(context.Background(), nil, nil, "4000", plain)
	if len(plain) != 0 {
		t.Errorf("no injection/querier must add no fields, got %#v", plain)
	}
}
