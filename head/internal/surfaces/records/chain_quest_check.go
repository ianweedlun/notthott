package records

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Browser-local quest chain checklist on /quests/{id}. Interoperates with the
// zone checklist via the shared localStorage key 'notthott.questcheck.v1'
// (JSON object mapping quest ID string -> true).

const chainQCheckMaxRows = 40

type ChainQCheckItem struct {
	ID    string
	Href  string
	Title string
}

type ChainQCheckVM struct {
	Items    []ChainQCheckItem
	Total    int
	OnlySelf bool
}

func chainQCheckNormID(raw string) (string, int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return "", 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return strconv.FormatInt(n, 10), n, true
}

func chainQCheckCleanTitle(title, idStr string) string {
	t := strings.TrimSpace(title)
	if len(t) >= 2 && strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
		t = strings.TrimSpace(t[1 : len(t)-1])
	}
	if t == "" {
		return fmt.Sprintf("Quest #%s", idStr)
	}
	return t
}

// chainQCheckBuildItems returns current quest first followed by unique chain
// quest IDs sorted by numeric quest ID ascending, capped at 40 total rows.
// Returns items and the uncapped total row count (current + unique chain).
func chainQCheckBuildItems(curID, curTitle string, chainIDs []string, chainTitles map[string]string) ([]ChainQCheckItem, int) {
	items := make([]ChainQCheckItem, 0, chainQCheckMaxRows)
	curNorm := ""
	if idStr, n, ok := chainQCheckNormID(curID); ok {
		_ = n
		curNorm = idStr
		items = append(items, ChainQCheckItem{
			ID:    idStr,
			Href:  "/quests/" + idStr,
			Title: chainQCheckCleanTitle(curTitle, idStr),
		})
	}

	seen := map[int64]string{}
	type entry struct {
		id  string
		num int64
	}
	var uniq []entry
	for _, raw := range chainIDs {
		idStr, num, ok := chainQCheckNormID(raw)
		if !ok || idStr == curNorm {
			continue
		}
		if _, exists := seen[num]; exists {
			continue
		}
		seen[num] = idStr
		uniq = append(uniq, entry{id: idStr, num: num})
	}
	sort.Slice(uniq, func(i, j int) bool { return uniq[i].num < uniq[j].num })

	total := len(items) + len(uniq)
	for _, u := range uniq {
		if len(items) >= chainQCheckMaxRows {
			break
		}
		title := chainTitles[u.id]
		items = append(items, ChainQCheckItem{
			ID:    u.id,
			Href:  "/quests/" + u.id,
			Title: chainQCheckCleanTitle(title, u.id),
		})
	}
	return items, total
}

func chainQCheckBuildVM(curID, curTitle string, c QuestChainVM) ChainQCheckVM {
	var ids []string
	titles := map[string]string{}
	for _, g := range c.Groups {
		for _, it := range g.Items {
			idStr := strconv.FormatInt(it.ID, 10)
			ids = append(ids, idStr)
			if _, ok := titles[idStr]; !ok {
				titles[idStr] = it.Title
			}
		}
	}
	items, total := chainQCheckBuildItems(curID, curTitle, ids, titles)
	return ChainQCheckVM{
		Items:    items,
		Total:    total,
		OnlySelf: len(items) <= 1,
	}
}
