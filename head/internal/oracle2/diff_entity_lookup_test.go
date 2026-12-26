package oracle2

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
)

func writeEntityLookupTestDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "diff-entity-lookup.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`PRAGMA user_version = 1`,
		`CREATE TABLE diff_meta(key TEXT, value TEXT)`,
		`CREATE TABLE diff_table(table_name TEXT, status TEXT, both INTEGER, only_live INTEGER, only_era INTEGER, changed INTEGER, id_column_live TEXT, id_column_era TEXT, live_rows INTEGER, era_rows INTEGER, live_column_names_json TEXT, era_column_names_json TEXT, only_live_columns INTEGER, only_era_columns INTEGER)`,
		`CREATE TABLE diff_entity(kind TEXT, entity_id TEXT, verdict TEXT, changed_fields_json TEXT, live_hash TEXT, era_hash TEXT)`,
		`CREATE TABLE diff_kind_summary(kind TEXT, verdict TEXT, count INTEGER)`,
		`CREATE TABLE diff_field_status(kind TEXT, field TEXT, status TEXT, count INTEGER)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	meta := map[string]string{
		"diff.kinds":               `["item","spell"]`,
		"diff.schema_version":      "1",
		"diff.tool_version":        "diff-v0-1",
		"live._meta.product":       "wowf",
		"live._meta.build_version": "1.60.1.71619",
		"era._meta.product":        "wow_classic_era",
		"era._meta.build_version":  "1.15.9.71313",
	}
	for k, v := range meta {
		if _, err := db.Exec(`INSERT INTO diff_meta(key, value) VALUES (?, ?)`, k, v); err != nil {
			t.Fatalf("insert meta %s: %v", k, err)
		}
	}
	rows := [][4]string{
		{"item", "40", "changed", `{"subclass":"changed","item_level":"changed"}`},
		{"item", "30", "only_live", `{}`},
		{"spell", "40", "only_era", `{}`},
	}
	for _, r := range rows {
		if _, err := db.Exec(
			`INSERT INTO diff_entity(kind, entity_id, verdict, changed_fields_json) VALUES (?, ?, ?, ?)`,
			r[0], r[1], r[2], r[3],
		); err != nil {
			t.Fatalf("insert diff_entity %v: %v", r, err)
		}
	}
	return path
}

func TestDiffStoreEntityByID(t *testing.T) {
	path := writeEntityLookupTestDB(t)
	store, err := OpenDiffStore(path)
	if err != nil {
		t.Fatalf("OpenDiffStore: %v", err)
	}
	defer store.Close()

	t.Run("changed_row_sorted_fields", func(t *testing.T) {
		row, err := store.EntityByID("item", "40")
		if err != nil {
			t.Fatalf("EntityByID error: %v", err)
		}
		if row == nil {
			t.Fatalf("expected row, got nil")
		}
		if row.Kind != "item" || row.EntityID != "40" || row.Verdict != "changed" {
			t.Fatalf("unexpected row metadata: %+v", row)
		}
		want := []string{"item_level", "subclass"}
		if !reflect.DeepEqual(row.ChangedFields, want) {
			t.Fatalf("ChangedFields = %#v, want %#v", row.ChangedFields, want)
		}
	})

	t.Run("empty_object_non_nil_slice", func(t *testing.T) {
		row, err := store.EntityByID("item", "30")
		if err != nil {
			t.Fatalf("EntityByID error: %v", err)
		}
		if row == nil {
			t.Fatalf("expected row, got nil")
		}
		if row.Verdict != "only_live" {
			t.Fatalf("Verdict = %q, want only_live", row.Verdict)
		}
		if row.ChangedFields == nil || len(row.ChangedFields) != 0 {
			t.Fatalf("ChangedFields = %#v, want non-nil empty []string{}", row.ChangedFields)
		}
	})

	t.Run("missing_id_returns_nil_nil", func(t *testing.T) {
		row, err := store.EntityByID("item", "999999999")
		if err != nil {
			t.Fatalf("expected nil error for missing ID, got %v", err)
		}
		if row != nil {
			t.Fatalf("expected nil row for missing ID, got %+v", row)
		}
	})

	t.Run("kind_isolation_same_entity_id", func(t *testing.T) {
		row, err := store.EntityByID("spell", "40")
		if err != nil {
			t.Fatalf("EntityByID error: %v", err)
		}
		if row == nil {
			t.Fatalf("expected spell row, got nil")
		}
		if row.Kind != "spell" || row.EntityID != "40" || row.Verdict != "only_era" {
			t.Fatalf("unexpected spell row: %+v", row)
		}
		if row.ChangedFields == nil || len(row.ChangedFields) != 0 {
			t.Fatalf("ChangedFields = %#v, want non-nil empty []string{}", row.ChangedFields)
		}
	})
}
