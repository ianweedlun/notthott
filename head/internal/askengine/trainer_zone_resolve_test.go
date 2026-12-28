package askengine

import (
	"regexp"
	"slices"
	"testing"
)

func TestTrainerProfessionGrammar(t *testing.T) {
	for _, tc := range []struct {
		query, skill, zone string
		pattern            *regexp.Regexp
	}{
		{"fishing trainer in stormwind", "fishing", "stormwind", expandBareProfTrainerRe},
		{"Fishing Trainer in Elwynn Forest?", "Fishing", "Elwynn Forest", expandBareProfTrainerRe},
		{"who trains Mining in Orgrimmar?", "Mining", "Orgrimmar", expandProfWhoRe},
		{"where is the mining trainer in Ironforge", "mining", "Ironforge", expandProfWhereRe},
	} {
		t.Run(tc.query, func(t *testing.T) {
			rule, match, ok := matchExpandRule(tc.query)
			if !ok || rule.re != tc.pattern || rule.kind != "profession" || rule.intent != intentProfTrainer ||
				!slices.Equal(match, []string{tc.query, tc.skill, tc.zone}) {
				t.Fatalf("got rule=%+v captures=%q matched=%t", rule, match, ok)
			}
		})
	}
	for _, query := range []string{
		"trainers in stormwind", "where is the fishing trainer in stormwind",
		"quests in elwynn forest", "what does Jitters drop?", "how much does training cost?",
	} {
		if expandBareProfTrainerRe.MatchString(query) {
			t.Errorf("bare trainer rule unexpectedly matched %q", query)
		}
	}
}

func TestTrainerExactZoneDisambiguation(t *testing.T) {
	ids := []int64{30, 20, 10, 30}
	for _, tc := range []struct {
		name   string
		counts map[int64]int
		want   bool
	}{
		{"one quest-bearing candidate", map[int64]int{20: 3}, true},
		{"tie", map[int64]int{10: 3, 20: 3}, false},
		{"multiple quest-bearing candidates with unequal counts", map[int64]int{10: 1, 20: 3}, false},
		{"all zero", map[int64]int{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chosen, discarded, ok := disambiguateExactZonesByQuests(ids, tc.counts)
			if ok != tc.want || (ok && (chosen != 20 || !slices.Equal(discarded, []int64{10, 30}))) {
				t.Fatalf("got chosen=%d discarded=%v ok=%t", chosen, discarded, ok)
			}
		})
	}
}
