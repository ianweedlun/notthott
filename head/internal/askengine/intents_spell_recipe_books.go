package askengine

import (
	"context"
	"regexp"
	"strings"
)

// Slice 13: "how do I learn spell <id>" is a natural learn-source phrasing
// that previously fell through to spell.fact. Route it to the learn-sources
// handler ONLY when the spell resolves to an answered learn answer carrying
// held recipe-book items (item.recipe_teaches reverse links). Unresolved
// spells, ambiguous names and spells without recipe books keep their previous
// spell.fact behavior unchanged.
var spellLearnHowPattern = regexp.MustCompile(`(?i)^how\s+do\s+i\s+(?:learn|train)\s+(.+?)\s*[?.!]*$`)

func spellLearnHowPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	m := spellLearnHowPattern.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return nil, false
	}
	frag := strings.TrimSpace(m[1])
	if frag == "" {
		return nil, false
	}
	resp := trainerTaughtByAnswer(ctx, store, frag)
	if resp.Status != "answered" || resp.Entity == nil || resp.Entity.Kind != "spell" {
		return nil, false
	}
	n := len(fieldRowList(resp.Fields["recipe_book_items"]))
	if n == 0 {
		if v, okv := exIntDefaultOK(resp.Fields["recipe_book_items_total"]); okv && v > 0 {
			n = v
		} else {
			return nil, false
		}
	}
	resp.Query = strings.TrimSpace(text)
	return &resp, true
}

func exIntDefaultOK(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	}
	return 0, false
}
