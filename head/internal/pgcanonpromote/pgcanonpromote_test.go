package pgcanonpromote

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLayersValidDedupSorted(t *testing.T) {
	got, err := ParseLayers("world:cmangos, annot:whatitdrops ,world:cmangos")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"annot:whatitdrops", "world:cmangos"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v want %v", got, want)
	}
	got, err = ParseLayers("client:item-spell-trigger,world:cmangos,annot:whatitdrops,annot:dondata-quest-rates")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("default layers len=%d", len(got))
	}
}

func TestParseLayersRejects(t *testing.T) {
	for _, s := range []string{"", " ", "world:cmangos,,annot:whatitdrops", "world:cmangos,", ",world:cmangos", "bogus", "annot:whatitdrops,oneforall-camping"} {
		if _, err := ParseLayers(s); err == nil {
			t.Errorf("ParseLayers(%q) accepted", s)
		}
	}
	if _, err := ValidateLayers(nil); err == nil {
		t.Error("ValidateLayers(nil) accepted")
	}
	if _, err := ValidateLayers([]string{"unregistered"}); err == nil {
		t.Error("ValidateLayers unregistered accepted")
	}
}

func TestAllowWrite(t *testing.T) {
	cases := []struct {
		dbname string
		apply  bool
		allow  bool
		conf   string
		wantOK bool
	}{
		{ProdDBName, false, false, "", true},
		{"localdb", false, false, "", true},
		{"localdb", true, false, "", true},
		{ProdDBName, true, false, "", false},
		{ProdDBName, true, true, "", false},
		{ProdDBName, true, true, "wrong", false},
		{ProdDBName, true, true, ProdDBName, true},
		{ProdDBName, true, false, ProdDBName, false},
	}
	for _, c := range cases {
		err := AllowWrite(c.dbname, c.apply, c.allow, c.conf)
		if c.wantOK && err != nil {
			t.Errorf("AllowWrite(%q,%v,%v,%q) err=%v want nil", c.dbname, c.apply, c.allow, c.conf, err)
		}
		if !c.wantOK && err == nil {
			t.Errorf("AllowWrite(%q,%v,%v,%q) nil want error", c.dbname, c.apply, c.allow, c.conf)
		}
	}
}

func TestRegisteredRecipesExactlyFour(t *testing.T) {
	layers := RegisteredLayers()
	want := []string{"annot:dondata-quest-rates", "annot:whatitdrops", "client:item-spell-trigger", "world:cmangos"}
	if strings.Join(layers, ",") != strings.Join(want, ",") {
		t.Fatalf("layers=%v want %v", layers, want)
	}
	refs := map[string][2]string{
		"client:item-spell-trigger": {"", "client DB2 ItemXItemEffect+ItemEffect (build 1.60.1.71619)"},
		"annot:whatitdrops":         {"https://github.com/SokratisV/WhatItDrops", "WhatItDrops Forever Vanilla loot (GPL-3.0)"},
		"annot:dondata-quest-rates": {"https://foreverdb.net", "Data from ForeverDB.net (https://foreverdb.net)"},
		"world:cmangos":             {"https://github.com/cmangos/classic-db", "CMaNGOS classic-db creature_1_12_1 interior projection"},
	}
	for layer, wantRef := range refs {
		r, ok := RecipeFor(layer)
		if !ok {
			t.Fatalf("missing recipe %s", layer)
		}
		if r.RefURL != wantRef[0] || r.RefNote != wantRef[1] {
			t.Errorf("%s ref=%q/%q want %q/%q", layer, r.RefURL, r.RefNote, wantRef[0], wantRef[1])
		}
		if !strings.Contains(r.Select, "'"+layer+"'") && !strings.Contains(r.Select, layer) {
			t.Errorf("%s select does not mention layer", layer)
		}
	}
	for _, must := range []string{"whatitdrops-drop-tables", "whatitdrops-early", "whatitdrops-cmangos", "foreverdb-quest-rates"} {
		found := false
		for _, l := range layers {
			r, _ := RecipeFor(l)
			if strings.Contains(r.Select, "'"+must+"'") {
				found = true
			}
		}
		if !found {
			t.Errorf("origin %s not in any recipe", must)
		}
	}
}

func materializeBodyFromMigration(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.TrimSpace(string(b))
	start := strings.Index(s, "BEGIN;")
	end := strings.LastIndex(s, "COMMIT;")
	if start < 0 || end <= start {
		t.Fatalf("migration wrapper not found in %s", path)
	}
	if strings.TrimSpace(s[end+len("COMMIT;"):]) != "" {
		t.Fatalf("trailing content after COMMIT; in %s", path)
	}
	return strings.TrimSpace(s[start+len("BEGIN;") : end])
}

func TestMaterializeBodyMatchesMigrationExactly(t *testing.T) {
	migPath := filepath.Join("..", "oracle2", "migrations", "001_field_provenance_mat.sql")
	want := materializeBodyFromMigration(t, migPath)
	embedded := MaterializeSQL()
	if embedded != want {
		t.Fatalf("materialize_body.sql mismatch: embedded len=%d want len=%d", len(embedded), len(want))
	}
	loaderSrc, err := os.ReadFile(filepath.Join("..", "oracle2", "loader.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"materializeFieldProvenanceBody", "BEGIN;", "COMMIT;", "LastIndex"} {
		if !strings.Contains(string(loaderSrc), needle) {
			t.Errorf("loader.go missing %q (trim semantics reference)", needle)
		}
	}
	lower := strings.ToLower(embedded)
	forbidden := []string{
		"insert into public.statements", "insert into statements",
		"update statements", "update public.statements",
		"delete from statements", "delete from public.statements",
		"truncate statements", "truncate public.statements",
		"alter system", "create extension",
	}
	for _, f := range forbidden {
		if strings.Contains(lower, f) {
			t.Errorf("materialize body contains forbidden phrase %q", f)
		}
	}
	if !strings.Contains(lower, "create table public.field_provenance_mat") {
		t.Error("materialize body must create materialized field_provenance_mat table")
	}
}

func TestNonTestSourcesForbiddenScan(t *testing.T) {
	dirs := []string{".", filepath.Join("..", "..", "cmd", "pgcanonpromote")}
	forbidden := []string{
		".sqlite",
		"sql.Open",
		"insert into public.entities",
		"update public.entities",
		"delete from public.entities",
		"insert into public.qualifiers",
		"update public.qualifiers",
		"delete from public.qualifiers",
	}
	truncateForbidden := []string{
		"truncate public.statements",
		"truncate statements",
		"truncate public.qualifiers",
		"truncate qualifiers",
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			lower := strings.ToLower(string(b))
			for _, f := range forbidden {
				if strings.Contains(lower, f) {
					t.Errorf("%s/%s contains forbidden %q", dir, name, f)
				}
			}
			for _, f := range truncateForbidden {
				if strings.Contains(lower, f) {
					t.Errorf("%s/%s contains forbidden truncate %q", dir, name, f)
				}
			}
			// Non-test code must not import oracle2.
			if strings.Contains(string(b), "internal/oracle2") {
				t.Errorf("%s/%s imports oracle2 in non-test code", dir, name)
			}
		}
	}
}
