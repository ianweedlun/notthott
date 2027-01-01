package pgcanonpromote

import (
	"context"
	"testing"
)

func TestPGScopedDryRunApplyAndQualifierGuard(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	// testPool seeds spell entity 200. Add 201 and the scoped origin.
	if _, err := pool.Exec(ctx, `INSERT INTO public.entities (kind,id) VALUES ('spell','201') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	var snap int64
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ('client-db2-spell-base','client-db2','Client DB2 Spell Base Facts','lic','attr','','client_verified','') ON CONFLICT (origin_key) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, file_path, file_sha256, row_count) VALUES ('client-db2-spell-base','','fixture','abc',0) RETURNING snapshot_id`).Scan(&snap); err != nil {
		t.Fatal(err)
	}
	assertions := []struct{ entity, prop, value, source string }{
		{"200", "name", `"Fireball"`, "client:SpellName.Name_lang"},
		{"201", "name", `"Frostbolt"`, "client:SpellName.Name_lang"},
		{"999", "name", `"Missing"`, "client:SpellName.Name_lang"},
		{"200", "icon_id", `42`, "client:SpellMisc.SpellIconFileDataID"},
	}
	for _, a := range assertions {
		if _, err := pool.Exec(ctx, `INSERT INTO public.statement_assertions (kind,entity_id,property,value_json,rank,origin_key,snapshot_id,layer,source,source_commit,target_build) VALUES ('spell',$1,$2,$3::jsonb,'preferred','client-db2-spell-base',$4,'client',$5,NULL,'1.60.1.71619')`,
			a.entity, a.prop, a.value, snap, a.source); err != nil {
			t.Fatal(err)
		}
	}

	scopes := []string{"client:spell:name", "client:spell:icon_id"}
	dry, err := ScopedDryRun(ctx, pool, scopes)
	if err != nil {
		t.Fatal(err)
	}
	if dry.ProjectedCounts["client:spell:name"] != 2 || dry.ProjectedCounts["client:spell:icon_id"] != 1 {
		t.Errorf("projected=%v want name=2 icon=1", dry.ProjectedCounts)
	}
	if dry.MissingGuids != 3 || dry.MatchesCurrentCanonical {
		t.Errorf("dry=%+v want missing=3 matches=false", dry)
	}

	res, err := ScopedApply(ctx, pool, ScopedApplyOptions{Scopes: scopes, CodeSHA: "test"})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if res.StatementCount != 3 || res.ReferencesCount != 0 || res.ReferencesDeleted != 0 {
		t.Errorf("apply=%+v want stmt=3 refs=0 deleted=0", res)
	}
	if got := countAll(t, pool, `SELECT count(*) FROM public.statements WHERE layer='client' AND kind='spell' AND property='name'`); got != 2 {
		t.Errorf("canonical name rows=%d want 2", got)
	}
	dry2, err := ScopedDryRun(ctx, pool, scopes)
	if err != nil {
		t.Fatal(err)
	}
	if !dry2.MatchesCurrentCanonical {
		t.Errorf("dry2=%+v want matches", dry2)
	}

	// Qualifier guard: attach a qualifier to a scoped guid, apply must fail
	// and roll back.
	if _, err := pool.Exec(ctx, `INSERT INTO public.qualifiers (guid, qualifier, value_json) VALUES ('spell:200:name:1','c2a_guard_test','"test"'::jsonb)`); err != nil {
		t.Fatal(err)
	}
	if _, err := ScopedApply(ctx, pool, ScopedApplyOptions{Scopes: []string{"client:spell:name"}}); err == nil {
		t.Fatal("qualifier guard accepted apply")
	}
	var val string
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.statements WHERE guid='spell:200:name:1'`).Scan(&val); err != nil {
		t.Fatal(err)
	}
	if val != `"Fireball"` {
		t.Errorf("row after guard rollback=%s", val)
	}
}
