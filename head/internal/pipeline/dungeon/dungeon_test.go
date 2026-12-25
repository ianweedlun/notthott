package dungeon

import (
	"os"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

func TestLoadPinnedDungeons(t *testing.T) {
	if _, err := os.Stat(cjber.DefaultSrcDir); err != nil {
		t.Skipf("pinned cjber dir not present: %v", err)
	}
	if _, err := os.Stat(client.DefaultClientDB); err != nil {
		t.Skipf("client db not present: %v", err)
	}
	cj, _, err := cjber.Load(cjber.Options{})
	if err != nil {
		t.Fatalf("cjber.Load: %v", err)
	}
	rows, err := Load("", cj, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(rows) != 48 {
		t.Fatalf("expected 48 dungeons, got %d", len(rows))
	}

	byID := make(map[int64]DungeonRow, len(rows))
	for _, r := range rows {
		byID[r.MapID] = r
	}

	if _, excluded := byID[13]; excluded {
		t.Fatal("test map 13 must be excluded")
	}
	if m3002, ok := byID[3002]; !ok || m3002.Name != "" {
		t.Fatalf("expected encounter-only map 3002 with empty name, got %+v", m3002)
	}

	uld, ok := byID[70]
	if !ok {
		t.Fatal("missing Uldaman (70)")
	}
	if uld.MinLevel == nil || *uld.MinLevel != 41 || uld.MaxLevelSuggestion == nil || *uld.MaxLevelSuggestion != 51 || uld.MaxPlayers == nil || *uld.MaxPlayers != 5 {
		t.Fatalf("unexpected Uldaman levels: %+v", uld)
	}
	if uld.Entrance == nil || uld.Entrance.UIMap != 1418 {
		t.Fatalf("expected Uldaman cjber entrance on 1418, got %+v", uld.Entrance)
	}

	bfd, ok := byID[48]
	if !ok {
		t.Fatal("missing Blackfathom Deeps (48)")
	}
	if bfd.MinLevel != nil || bfd.MaxPlayers != nil {
		t.Fatalf("expected nil disagreed min_level/max_players on BFD, got min=%v players=%v", bfd.MinLevel, bfd.MaxPlayers)
	}
	if bfd.MaxLevelSuggestion == nil || *bfd.MaxLevelSuggestion != 32 {
		t.Fatalf("expected agreed max_level_suggestion=32 on BFD, got %v", bfd.MaxLevelSuggestion)
	}

	gnom, ok := byID[90]
	if !ok {
		t.Fatal("missing Gnomeregan (90)")
	}
	if gnom.MinLevel != nil || gnom.MaxLevelSuggestion != nil || gnom.MaxPlayers != nil {
		t.Fatalf("expected nil disagreed levels on Gnomeregan, got %+v", gnom)
	}
	if len(gnom.GroupFinderActivities) != 2 {
		t.Fatalf("expected 2 GroupFinderActivity rows on Gnomeregan, got %d", len(gnom.GroupFinderActivities))
	}

	stmts, err := ToStatements(rows, "1.60.1.71619")
	if err != nil {
		t.Fatalf("ToStatements: %v", err)
	}
	if len(stmts) == 0 {
		t.Fatal("expected non-empty statements")
	}
}
