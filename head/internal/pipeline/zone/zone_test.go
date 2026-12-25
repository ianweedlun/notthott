package zone

import (
	"os"
	"testing"
)

func TestBuildStatementsZone(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("client db not present: %v", err)
	}
	stmts, err := BuildStatements(Options{})
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	if len(stmts) == 0 {
		t.Fatal("expected non-zero zone statements")
	}

	var hasRedridgeName, hasRedridgeUIMap, hasRedridgeLevel, hasQuestSort bool
	for _, s := range stmts {
		if s.Kind != "zone" {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.EntityID == "44" && s.Property == "name" && s.Layer == "client" {
			hasRedridgeName = true
		}
		if s.EntityID == "44" && s.Property == "uimap_id" && s.ValueJSON == "1433" {
			hasRedridgeUIMap = true
		}
		if s.EntityID == "44" && s.Property == "level_range" && s.Layer == "oracle:zone_levels" {
			hasRedridgeLevel = true
		}
		if s.EntityID == "-1" && s.Property == "state" && s.ValueJSON == `"quest_sort"` {
			hasQuestSort = true
		}
	}
	if !hasRedridgeName || !hasRedridgeUIMap {
		t.Fatalf("Redridge (44) missing expected client statements: name=%v uimap=%v", hasRedridgeName, hasRedridgeUIMap)
	}
	if _, err := os.Stat(DefaultOracleV14); err == nil && !hasRedridgeLevel {
		t.Fatal("Redridge (44) missing oracle:zone_levels level_range statement")
	}
	if !hasQuestSort {
		t.Fatal("expected negative QuestSort (-1) state=quest_sort statement")
	}
}
