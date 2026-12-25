package oracle2

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestTrainerProvenancePreservesCJBERLayer(t *testing.T) {
	prov := trainerProvenance(true, true)
	ann, ok := prov["annotation"].(map[string]any)
	if !ok {
		t.Fatalf("annotation provenance missing: %#v", prov["annotation"])
	}
	if ann["layer"] != "annot:cjber" {
		t.Errorf("annotation.layer = %v, want annot:cjber", ann["layer"])
	}
}

func TestQueryTrainerServicesTextTolerantSkill(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "held.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE oracle_trainer_services (
			npc_id INTEGER,
			spell_id INTEGER,
			rank_text TEXT,
			level INTEGER,
			skill,
			skill_rank INTEGER,
			costs_json TEXT,
			entry_sources INTEGER
		)`,
		`INSERT INTO oracle_trainer_services VALUES (1430, 2539, NULL, 1, 'Cooking', 10, '{}', 1)`,
		`INSERT INTO oracle_trainer_services VALUES (1430, 2541, NULL, 1, '185', 50, '{}', 1)`,
		`INSERT INTO oracle_trainer_services VALUES (1430, 2544, NULL, 1, NULL, 75, '{}', 1)`,
		`INSERT INTO oracle_trainer_services VALUES (11031, 3922, NULL, 1, 'Engineering', 30, '{}', 1)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}

	rows, err := queryTrainerServices(db, 1430, nil)
	if err != nil {
		t.Fatalf("queryTrainerServices(1430) failed: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if got := rows[0]["skill"]; got != "Cooking" {
		t.Errorf("row[0].skill = %#v (%T), want string \"Cooking\"", got, got)
	}
	if got := rows[1]["skill"]; got != int64(185) {
		t.Errorf("row[1].skill = %#v (%T), want int64(185)", got, got)
	}
	if got := rows[2]["skill"]; got != nil {
		t.Errorf("row[2].skill = %#v (%T), want nil", got, got)
	}

	engRows, err := queryTrainerServices(db, 11031, nil)
	if err != nil {
		t.Fatalf("queryTrainerServices(11031) failed: %v", err)
	}
	if len(engRows) != 1 || engRows[0]["skill"] != "Engineering" {
		t.Errorf("11031 skill = %#v, want \"Engineering\"", engRows)
	}
}
