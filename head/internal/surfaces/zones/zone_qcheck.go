package zones

import "strings"

const zoneQCheckMaxItems = 150

// ZoneQCheckItemVM is one row in the local zone quest checklist.
type ZoneQCheckItemVM struct {
	ID       string
	Href     string
	Title    string
	LevelTxt string
}

// zoneQCheckItems builds checklist items from vm.Quests, keeping only quests
// with a non-empty digits-only numeric ID parsed from Href. Output is capped at
// zoneQCheckMaxItems; total returns the count of valid distinct items pre-cap.
func zoneQCheckItems(quests []QuestVM) (items []ZoneQCheckItemVM, total int) {
	seen := make(map[string]bool)
	for _, q := range quests {
		id := strings.TrimPrefix(q.Href, "/quests/")
		if id == "" || id == q.Href {
			continue
		}
		digitsOnly := true
		for i := 0; i < len(id); i++ {
			if id[i] < '0' || id[i] > '9' {
				digitsOnly = false
				break
			}
		}
		if !digitsOnly || seen[id] {
			continue
		}
		seen[id] = true
		items = append(items, ZoneQCheckItemVM{ID: id, Href: "/quests/" + id, Title: q.Title, LevelTxt: q.LevelTxt})
	}
	total = len(items)
	if len(items) > zoneQCheckMaxItems {
		items = items[:zoneQCheckMaxItems]
	}
	return items, total
}
