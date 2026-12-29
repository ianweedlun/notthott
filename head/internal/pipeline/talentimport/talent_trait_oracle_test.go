package talentimport

import (
	_ "embed"
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

// foreverdbOracleEntry is one node of the four exact-verified class lists from
// the provenance brief (Mage/Druid/Warrior/Priest, 210 (spell_id,name,tier)
// tuples). The live page render contributes the node ID, MaxRanks and column as
// well, so the assertion also pins the grid geometry (tier/column) and the
// rank count the surface derives from spell_ranks, not just the tuple.
type foreverdbOracleEntry struct {
	Class    string `json:"class"`
	ID       int64  `json:"id"`
	SpellID  int64  `json:"spell_id"`
	Name     string `json:"name"`
	MaxRanks int64  `json:"max_ranks"`
	Col      int64  `json:"col"`
	Tier     int64  `json:"tier"`
}

//go:embed testdata/foreverdb_oracle_210.json
var foreverdbOracleJSON []byte

var foreverdbOracle []foreverdbOracleEntry

// TestBuildStatementsMatchesForeverDBOracle replays fry's four exact-verified
// class lists against the new importer: for every one of the 210 live nodes the
// emitted (spell_id, name, tier, column_index, len(spell_ranks)) must equal the
// live grid tuple (0 diffs), and the four classes' counts must be 53/52/53/52.
//
// The oracle is a fixture, not a live fetch: it is the verified extraction from
// the ForeverDB pages (see provenance brief §4.1/§8), so the test stays hermetic
// and runs with no network.
func TestBuildStatementsMatchesForeverDBOracle(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("pinned client export not present: %v", err)
	}
	if err := json.Unmarshal(foreverdbOracleJSON, &foreverdbOracle); err != nil {
		t.Fatalf("unmarshal oracle: %v", err)
	}
	if len(foreverdbOracle) != 210 {
		t.Fatalf("oracle entries = %d, want 210", len(foreverdbOracle))
	}
	stmts, err := BuildStatements(Options{})
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	got := map[string]map[string]string{}
	for _, s := range stmts {
		if s.Kind != KindTalent {
			continue
		}
		m := got[s.EntityID]
		if m == nil {
			m = map[string]string{}
			got[s.EntityID] = m
		}
		m[s.Property] = s.ValueJSON
	}
	perClass := map[string]int{}
	diffs := 0
	for _, e := range foreverdbOracle {
		perClass[e.Class]++
		m, ok := got[strconv.FormatInt(e.ID, 10)]
		if !ok {
			t.Errorf("oracle node %d (%s/%s) not emitted", e.ID, e.Class, e.Name)
			diffs++
			continue
		}
		if m["spell_id"] != strconv.FormatInt(e.SpellID, 10) {
			t.Errorf("%d (%s): spell_id = %s, want %d", e.ID, e.Class, m["spell_id"], e.SpellID)
			diffs++
		}
		if m["name"] != strconv.Quote(e.Name) {
			t.Errorf("%d (%s): name = %s, want %q", e.ID, e.Class, m["name"], e.Name)
			diffs++
		}
		if m["tier"] != strconv.FormatInt(e.Tier, 10) {
			t.Errorf("%d (%s): tier = %s, want %d", e.ID, e.Class, m["tier"], e.Tier)
			diffs++
		}
		if m["column_index"] != strconv.FormatInt(e.Col, 10) {
			t.Errorf("%d (%s): column_index = %s, want %d", e.ID, e.Class, m["column_index"], e.Col)
			diffs++
		}
		var ranks []int64
		if err := json.Unmarshal([]byte(m["spell_ranks"]), &ranks); err != nil {
			t.Errorf("%d: spell_ranks: %v", e.ID, err)
			diffs++
			continue
		}
		if int64(len(ranks)) != e.MaxRanks {
			t.Errorf("%d (%s): len(spell_ranks) = %d, want MaxRanks %d", e.ID, e.Class, len(ranks), e.MaxRanks)
			diffs++
		}
	}
	if diffs != 0 {
		t.Fatalf("%d oracle diffs across %d entries", diffs, len(foreverdbOracle))
	}
	wantCounts := map[string]int{"Mage": 53, "Druid": 52, "Warrior": 53, "Priest": 52}
	if len(perClass) != len(wantCounts) {
		t.Fatalf("oracle classes = %v, want %v", perClass, wantCounts)
	}
	for cls, n := range wantCounts {
		if perClass[cls] != n {
			t.Errorf("oracle class %s = %d entries, want %d", cls, perClass[cls], n)
		}
	}
	// The oracle is a strict subset of the 467: the other five classes and the
	// remaining nodes in these four trees are covered by TestBuildStatementsPinnedExport.
	if len(got) != 467 {
		t.Errorf("emitted talents = %d, want 467", len(got))
	}
}
