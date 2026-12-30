package ask

import (
	"context"
	"strings"
	"testing"
)

func TestGiverFieldGroupsSplitGivenByAndStartedBy(t *testing.T) {
	raw := []any{
		map[string]any{"id": int64(7724), "kind": "npc", "name": "Giver One"},
		map[string]any{"id": int64(100), "kind": "item", "name": "Starter Item"},
		map[string]any{"id": int64(200), "kind": "object", "name": "Starter Object"},
	}
	groups := giverFieldGroups(context.Background(), nil, raw)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups (Given by / Started by), got %d: %+v", len(groups), groups)
	}
	if groups[0].Label != "givers" || len(groups[0].Links) != 1 || groups[0].Links[0].Href != "/npcs/7724" || groups[0].Links[0].Name != "Giver One" {
		t.Errorf("npc giver group = %+v", groups[0])
	}
	if groups[1].Label != "quest_starters" || len(groups[1].Links) != 2 {
		t.Errorf("starter group = %+v", groups[1])
	}
	if groups[1].Links[0].Href != "/items/100" || groups[1].Links[1].Href != "/objects/200" {
		t.Errorf("starter hrefs = %+v", groups[1].Links)
	}
	// Link href multiset identical to the flat legacy giverFieldLinks list.
	flat := giverFieldLinks(context.Background(), nil, raw)
	var fh, gh []string
	for _, l := range flat {
		fh = append(fh, l.Href+"|"+l.Name)
	}
	for _, g := range groups {
		for _, l := range g.Links {
			gh = append(gh, l.Href+"|"+l.Name)
		}
	}
	if strings.Join(fh, ",") != strings.Join(gh, ",") {
		t.Errorf("grouped links differ from flat links: flat=%v grouped=%v", fh, gh)
	}
	if linkGroupDisplayLabel("givers") != "Given by" || linkGroupDisplayLabel("quest_starters") != "Started by" {
		t.Errorf("labels = %q / %q, want Given by / Started by", linkGroupDisplayLabel("givers"), linkGroupDisplayLabel("quest_starters"))
	}
}
