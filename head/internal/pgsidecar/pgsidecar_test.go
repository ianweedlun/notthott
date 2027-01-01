package pgsidecar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func specByName(t *testing.T, name string) SidecarSpec {
	t.Helper()
	for _, s := range Specs {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no spec %s", name)
	return SidecarSpec{}
}

func TestExtractRowAllSpecs(t *testing.T) {
	cases := []struct {
		table   string
		key     string
		payload map[string]any
		want    []any
	}{
		{"pg_spell_class_options", "10", map[string]any{"id": int64(10), "spell_id": int64(116), "spell_class_set": int64(2), "mask_0": int64(1), "mask_1": int64(2), "mask_2": int64(3), "mask_3": int64(4)},
			[]any{int64(10), int64(116), int64(2), int64(1), int64(2), int64(3), int64(4)}},
		{"pg_spell_level", "7", map[string]any{"id": int64(7), "spell_id": int64(116), "spell_level": int64(5), "base_level": int64(1), "max_level": int64(60), "difficulty_id": int64(0)},
			[]any{int64(7), int64(116), int64(5), int64(1), int64(60), int64(0)}},
		{"pg_item_sparse_faction", "99", map[string]any{"id": int64(99), "min_faction_id": int64(1), "min_reputation": int64(-100)},
			[]any{int64(99), int64(1), int64(-100)}},
		{"pg_spell_rank_base", "116", map[string]any{"spell_id": int64(116), "name": "Frostbolt", "subtext": "Rank 1", "spell_level": int64(4)},
			[]any{int64(116), "Frostbolt", "Rank 1", int64(4)}},
		{"pg_spell_rank_effect", "116:1:679001", map[string]any{"spell_id": int64(116), "effect": int64(2), "effect_index": int64(1), "row_id": int64(679001), "base_val": 19.0, "second_val": nil, "die_sides": nil, "coef": nil},
			[]any{int64(679001), int64(116), int64(2), int64(1), 19.0, nil, nil, nil}},
	}
	for _, tc := range cases {
		got, err := ExtractRow(specByName(t, tc.table), tc.key, tc.payload)
		if err != nil {
			t.Fatalf("%s: %v", tc.table, err)
		}
		if len(got) != len(tc.want) {
			t.Fatalf("%s len %d want %d (%v)", tc.table, len(got), len(tc.want), got)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s col %d = %#v want %#v", tc.table, i, got[i], tc.want[i])
			}
		}
	}
}

func TestExtractRowRankCoalesceAndFloatPayloads(t *testing.T) {
	// Payloads decoded from JSONB arrive as float64 numbers.
	spec := specByName(t, "pg_spell_rank_base")
	got, err := ExtractRow(spec, "5", map[string]any{"spell_id": float64(5)})
	if err != nil {
		t.Fatal(err)
	}
	if got[1] != "" || got[2] != "" || got[3] != int64(0) {
		t.Fatalf("coalesce got %v", got)
	}
	spec2 := specByName(t, "pg_spell_rank_effect")
	got, err = ExtractRow(spec2, "5:0:42", map[string]any{"spell_id": float64(5), "effect": float64(2), "effect_index": float64(0), "row_id": float64(42), "base_val": float64(17), "second_val": nil, "die_sides": float64(3), "coef": float64(0.5)})
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != int64(42) || got[4] != 17.0 || got[6] != int64(3) || got[7] != 0.5 {
		t.Fatalf("effect got %v", got)
	}
}

func TestCanonicalJSONRoundTrip(t *testing.T) {
	payloads := []map[string]any{
		{"id": int64(10), "spell_id": int64(116), "spell_class_set": int64(2), "mask_0": int64(1), "mask_1": int64(2), "mask_2": int64(3), "mask_3": int64(4)},
		{"spell_id": int64(116), "effect": int64(2), "effect_index": int64(1), "row_id": int64(679001), "base_val": 19.0, "second_val": 0.10526315867900848, "die_sides": nil, "coef": 0.40700000524520874},
		{"spell_id": int64(116), "name": "Frostbolt", "subtext": "Rank 10", "spell_level": int64(50)},
	}
	for _, p := range payloads {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		raw2, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != string(raw2) {
			t.Fatalf("round trip mismatch %s vs %s", raw, raw2)
		}
		sum := sha256.Sum256(raw)
		sum2 := sha256.Sum256(raw2)
		if hex.EncodeToString(sum[:]) != hex.EncodeToString(sum2[:]) {
			t.Fatalf("hash mismatch")
		}
	}
}

func TestDeterminismShuffledDigest(t *testing.T) {
	spec := specByName(t, "pg_spell_level")
	mk := func() [][]any {
		var rows [][]any
		for _, id := range []int64{3, 1, 2} {
			r, err := ExtractRow(spec, "x", map[string]any{"id": id, "spell_id": int64(10 + id), "spell_level": int64(id), "base_level": int64(0), "max_level": int64(0), "difficulty_id": int64(0)})
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, r)
		}
		return rows
	}
	a := mk()
	d1 := DigestForSpec(spec, a)
	// Reverse order, digest must match.
	b := [][]any{a[2], a[1], a[0]}
	d2 := DigestForSpec(spec, b)
	if d1 != d2 {
		t.Fatalf("digest mismatch %s vs %s", d1, d2)
	}
	if a[0][0] != int64(1) {
		t.Fatalf("not sorted: %v", a)
	}
}

func TestNoSQLiteInSidecarCode(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(b)), "sqlite") {
			t.Fatalf("%s contains forbidden substring", name)
		}
	}
}

func TestSpecOriginsAndTables(t *testing.T) {
	if len(Specs) != 5 {
		t.Fatalf("want 5 specs got %d", len(Specs))
	}
	wantOrigins := map[string]string{
		"pg_spell_class_options": OriginSpellClassOptions,
		"pg_spell_level":         OriginSpellLevels,
		"pg_item_sparse_faction": OriginItemSparseFaction,
	}
	for name, origin := range wantOrigins {
		s := specByName(t, name)
		if len(s.OriginKeys) != 1 || s.OriginKeys[0] != origin {
			t.Fatalf("%s origins %v want %s", name, s.OriginKeys, origin)
		}
	}
	for _, name := range []string{"pg_spell_rank_base", "pg_spell_rank_effect"} {
		s := specByName(t, name)
		if len(s.OriginKeys) != 2 || s.OriginKeys[0] != OriginSpellRankForever || s.OriginKeys[1] != OriginSpellRankClassic {
			t.Fatalf("%s origins %v", name, s.OriginKeys)
		}
	}
	if OriginSpellClassOptions != "client-db2-spell-class-options" || OriginSpellLevels != "client-db2-spell-levels" || OriginItemSparseFaction != "client-db2-item-sparse-faction" {
		t.Fatalf("origin literals wrong")
	}
}
