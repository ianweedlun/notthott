package eglink

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreaturesTitle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "creature_details.enUS.json")
	raw := `{"creatures":{"251364":{"name":"Foreman","title":"Weapon Merchant"},"15078":{"name":"Sport","title":"Fishing Extravaganza Prizes"},"100":{"name":"NoTitle"}}}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Data{}
	if err := loadCreatures(path, d); err != nil {
		t.Fatalf("loadCreatures: %v", err)
	}
	if len(d.Creatures) != 3 {
		t.Fatalf("got %d creatures, want 3", len(d.Creatures))
	}
	byID := map[int64]CreatureRow{}
	for _, r := range d.Creatures {
		byID[r.CreatureID] = r
	}
	if r := byID[251364]; r.Title == nil || *r.Title != "Weapon Merchant" || r.Name == nil || *r.Name != "Foreman" {
		t.Errorf("251364 row = %+v, want Title %q and Name preserved", r, "Weapon Merchant")
	}
	if r := byID[15078]; r.Title == nil || *r.Title != "Fishing Extravaganza Prizes" {
		t.Errorf("15078 Title = %+v, want %q", r.Title, "Fishing Extravaganza Prizes")
	}
	if r := byID[100]; r.Title != nil {
		t.Errorf("100 Title = %q, want nil when missing", *r.Title)
	}
}

func TestLoadPinnedEGLink(t *testing.T) {
	if _, err := os.Stat(DefaultSrcDir); err != nil {
		t.Skipf("pinned eglink dir not present: %v", err)
	}
	d, rep, err := Load(Options{RetrievedAt: "2026-12-25T00:00:00Z"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if rep.DatasetsPresent != 27 || len(d.Quests) != 5378 {
		t.Fatalf("unexpected eglink report: %+v", rep)
	}
}
