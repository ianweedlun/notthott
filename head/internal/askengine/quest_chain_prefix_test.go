package askengine

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

type questChainPrefixStore struct {
	*w2tStore
	chainCalls []string
}

func (s *questChainPrefixStore) QueryQuestChain(_ context.Context, query string) (*Response, error) {
	s.chainCalls = append(s.chainCalls, query)
	for name, id := range map[string]int64{"The Forgotten Heirloom": 64, "The Fargodeep Mine": 62, "A Threat Within": 783} {
		if query == "what comes after "+name {
			return &Response{Status: "answered", Intent: "chain", Entity: &Entity{Kind: "quest", ID: id, Name: name}}, nil
		}
	}
	return nil, nil
}

func TestNormalizeQuestChainQuery(t *testing.T) {
	for _, tc := range []struct{ query, want string }{
		{"quest chain for X", "chain for X"},
		{"QuEsT\tchain  of X?", "chain  of X?"},
		{"quest chain for quest 135", "chain for quest 135"},
		{"chain for quest 135", "chain for quest 135"},
		{"prereqs for X", "prereqs for X"},
		{"quest chain after X", "quest chain after X"},
	} {
		if got := normalizeQuestChainQuery(tc.query); got != tc.want {
			t.Errorf("normalizeQuestChainQuery(%q) = %q, want %q", tc.query, got, tc.want)
		}
	}
}

func TestQuestChainPrefixRouting(t *testing.T) {
	for _, tc := range []struct{ bare, alias, target string }{
		{"chain for The Forgotten Heirloom", "quest chain for The Forgotten Heirloom", "The Forgotten Heirloom"},
		{"chain for The Forgotten Heirloom", "Quest chain for The Forgotten Heirloom", "The Forgotten Heirloom"},
		{"chain of The Forgotten Heirloom", "quest chain of The Forgotten Heirloom", "The Forgotten Heirloom"},
		{"chain for The Fargodeep Mine", "quest chain for The Fargodeep Mine", "The Fargodeep Mine"},
		{"chain for A Threat Within", "quest chain for A Threat Within", "A Threat Within"},
	} {
		t.Run(tc.alias, func(t *testing.T) {
			store := &questChainPrefixStore{w2tStore: w2tNewStore()}
			bare := Ask(context.Background(), store, tc.bare, nil)
			alias := Ask(context.Background(), store, tc.alias, nil)
			if bare.Intent != "chain" || alias.Intent != "chain" || alias.Status != "answered" ||
				!reflect.DeepEqual(bare.Entity, alias.Entity) {
				t.Errorf("bare %s/%s (%v), alias %s/%s (%v)", bare.Status, bare.Intent, bare.Entity, alias.Status, alias.Intent, alias.Entity)
			}
			var translations []string
			for _, q := range store.chainCalls {
				if strings.HasPrefix(q, "what comes after ") {
					translations = append(translations, q)
				}
			}
			want := "what comes after " + tc.target
			if !reflect.DeepEqual(translations, []string{want, want}) {
				t.Errorf("Wave 2 translations = %q, want two %q", translations, want)
			}
		})
	}
}

func TestQuestChainPrefixFrozenNumericFallback(t *testing.T) {
	store := &questChainPrefixStore{w2tStore: w2tNewStore()}
	for _, q := range []string{"chain for quest 135", "quest chain for quest 135"} {
		r := Ask(context.Background(), store, q, nil)
		if r.Intent != "quest.fact" || r.Status != "answered" || r.Entity == nil || r.Entity.ID != 135 {
			t.Errorf("%q: want answered quest.fact for #135, got %s/%s (%v)", q, r.Status, r.Intent, r.Entity)
		}
	}
	for _, q := range store.chainCalls {
		if strings.HasPrefix(q, "what comes after ") {
			t.Errorf("frozen numeric query entered Wave 2: %q", q)
		}
	}
}
