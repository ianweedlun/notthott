package pgsidecarspell

import (
	"strings"
	"testing"
)

func TestOriginAndTables(t *testing.T) {
	if OriginKey != "client-db2-spell-tokens" {
		t.Fatalf("OriginKey = %q", OriginKey)
	}
	if OriginFamily != "client-db2" {
		t.Fatalf("OriginFamily = %q", OriginFamily)
	}
	want := []string{"pg_spell_effect_base", "pg_spell_duration_by_spell", "pg_spell_desc_vars_by_spell"}
	got := TableNames()
	if len(got) != len(want) {
		t.Fatalf("TableNames = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("TableNames[%d] = %q want %q", i, got[i], want[i])
		}
	}
	if ExpectedCounts["pg_spell_effect_base"] != 44371 || ExpectedCounts["pg_spell_duration_by_spell"] != 15620 || ExpectedCounts["pg_spell_desc_vars_by_spell"] != 193 {
		t.Fatalf("ExpectedCounts = %v", ExpectedCounts)
	}
}

func TestDDLContainsSidecars(t *testing.T) {
	for _, frag := range []string{
		"CREATE TABLE IF NOT EXISTS public.pg_spell_effect_base",
		"CREATE TABLE IF NOT EXISTS public.pg_spell_duration_by_spell",
		"CREATE TABLE IF NOT EXISTS public.pg_spell_desc_vars_by_spell",
		"CREATE TABLE IF NOT EXISTS public.pg_spelltokens_runs",
		"snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id)",
		"base_points DOUBLE PRECISION NOT NULL",
		"scaling_class BIGINT NOT NULL",
	} {
		if !strings.Contains(DDL, frag) {
			t.Fatalf("DDL missing %q", frag)
		}
	}
}

func TestProjectionSQLFilters(t *testing.T) {
	if !strings.Contains(effectSelectSQL, "(payload->>'DifficultyID')::bigint = 0") {
		t.Fatalf("effect select missing DifficultyID filter")
	}
	if !strings.Contains(effectSelectSQL, "COALESCE((payload->>'ScalingClass')::bigint, 0)") {
		t.Fatalf("effect select missing ScalingClass coalesce")
	}
	if !strings.Contains(durationSelectSQL, "(m.payload->>'DurationIndex')::bigint <> 0") {
		t.Fatalf("duration select missing DurationIndex filter")
	}
	if !strings.Contains(durationSelectSQL, "JOIN public.source_records d") {
		t.Fatalf("duration select missing join")
	}
	if !strings.Contains(descVarsSelectSQL, "JOIN public.source_records v") {
		t.Fatalf("desc vars select missing join")
	}
	if !strings.Contains(descVarsSelectSQL, "(v.payload->>'Variables')::text") {
		t.Fatalf("desc vars select must read Variables from v (SpellDescriptionVariables), not x")
	}
}

func TestContentDigestDeterministic(t *testing.T) {
	rows := [][]any{{int64(1), int64(2), 1.5}, {int64(3), int64(4), 2.5}}
	a := ContentDigest(rows)
	b := ContentDigest(rows)
	if a != b || len(a) != 64 {
		t.Fatalf("digest unstable or bad length: %q %q", a, b)
	}
	rows2 := [][]any{{int64(1), int64(2), 1.5}}
	if ContentDigest(rows2) == a {
		t.Fatalf("digest should differ on different rows")
	}
}
