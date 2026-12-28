package askengine

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
)

// q1r5ChainStore delegates to w4tStore (prereq/quest fixtures) and mirrors the
// live PG queryQuestChain behavior of answering "what comes after <title>".
type q1r5ChainStore struct {
	*w4tStore
}

func (s *q1r5ChainStore) QueryQuestChain(ctx context.Context, query string) (*Response, error) {
	if strings.TrimSpace(query) == "what comes after The Forgotten Heirloom" {
		id := int64(64)
		return &Response{
			Status: "answered",
			Intent: "chain",
			Entity: &Entity{Kind: "quest", ID: 64, Name: "The Forgotten Heirloom", Href: "/quests/64"},
			View:   &ViewPayload{Kind: "chain", FocusQuest: &ViewChainQuest{ID: id, Title: "The Forgotten Heirloom"}},
		}, nil
	}
	return s.w4tStore.QueryQuestChain(ctx, query)
}

func TestChainGrammarQ1R5Unit(t *testing.T) {
	ctx := context.Background()

	t.Run("chain for/of title resolves chain view", func(t *testing.T) {
		s := &q1r5ChainStore{w4tStore: newW4tStore(t)}
		for _, q := range []string{"chain for The Forgotten Heirloom", "chain of The Forgotten Heirloom"} {
			r := Ask(ctx, s, q, nil)
			if r.Intent != "chain" || r.Status != "answered" || r.Entity == nil || r.Entity.ID != 64 {
				t.Fatalf("Ask(%q): intent=%q status=%q entity=%+v, want chain/answered #64", q, r.Intent, r.Status, r.Entity)
			}
			if r.View == nil || r.View.Kind != "chain" || r.View.FocusQuest == nil || r.View.FocusQuest.ID != 64 {
				t.Fatalf("Ask(%q): view=%+v, want chain view focused on #64", q, r.View)
			}
		}
	})

	t.Run("prereqs for title resolves prereq view or honest missing never item.fact", func(t *testing.T) {
		s := &q1r5ChainStore{w4tStore: newW4tStore(t)}
		r := Ask(ctx, s, "prereqs for Jitters' Growling Gut", nil)
		if r.Intent != questPrereqIntent || r.Status != "answered" || r.Entity == nil || r.Entity.ID != 5 {
			t.Fatalf("prereqs for Jitters' Growling Gut: intent=%q status=%q entity=%+v", r.Intent, r.Status, r.Entity)
		}
		if got := int64SliceOfField(r.Fields["prereq_ids"]); !reflect.DeepEqual(got, []int64{163}) {
			t.Fatalf("prereq_ids = %v, want [163]", got)
		}
	})

	t.Run("frozen numeric and neighbouring controls unchanged", func(t *testing.T) {
		s := &q1r5ChainStore{w4tStore: newW4tStore(t)}
		for _, q := range []string{"chain for quest 135", "prereqs for quest 135"} {
			r := Ask(ctx, s, q, nil)
			if r.Intent != "quest.fact" || r.Entity == nil || r.Entity.ID != 135 {
				t.Errorf("frozen %q rerouted: intent=%q entity=%+v status=%q", q, r.Intent, r.Entity, r.Status)
			}
		}
		rSpell := Ask(ctx, s, "prereqs for Frostbolt", nil)
		if rSpell.Intent == questPrereqIntent || rSpell.Intent == "chain" {
			t.Errorf("non-quest prereqs for Frostbolt forced into %q", rSpell.Intent)
		}
	})
}

func TestQ1R5StragglerCSSShipped(t *testing.T) {
	assets, err := os.ReadFile("../../assets/app.css")
	if err != nil {
		t.Fatal(err)
	}
	staticCSS, err := os.ReadFile("../../static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(assets), ".sub, .rmeta { text-wrap: pretty; }") {
		t.Error("assets/app.css missing .sub/.rmeta text-wrap: pretty rule")
	}
	// Shipped static/app.css must carry the rule itself (a utility/class in a
	// template does not apply unless compiled or emitted into static/app.css).
	if !strings.Contains(string(staticCSS), ".sub,.rmeta{text-wrap:pretty;}") {
		t.Error("shipped static/app.css missing .sub,.rmeta text-wrap:pretty rule")
	}
}
