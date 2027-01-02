package records

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func renderCleanUIHeroPage(t *testing.T, vm DetailViewModel) (string, *goquery.Document) {
	t.Helper()
	var b strings.Builder
	if err := DetailPage(render.PageMeta{Title: vm.Name, Build: "1.60.1.71619"}, vm).Render(context.Background(), &b); err != nil {
		t.Fatalf("render DetailPage (%s/%s): %v", vm.Meta.Kind, vm.ID, err)
	}
	raw := b.String()
	return raw, cleanUIParseDoc(t, raw)
}

func TestCleanUIHeroNoVerdictBadgeSuppressed(t *testing.T) {
	cases := []struct {
		kind string
		id   string
		name string
	}{
		{"item", "10006", "No Verdict Test Item"},
		{"quest", "349", "No Verdict Test Quest"},
		{"spell", "1005", "No Verdict Test Spell"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			badge := &ItemDiffBadgeVM{
				ShowNoVerdict: true,
				NoVerdictText: "no verdict in pinned diff",
				Title:         "wowf 1.60.1.71619 vs wow_classic_era 1.15.8 · diff test-pin",
			}
			vm := DetailViewModel{
				Meta:          kindMetas[tc.kind],
				ID:            tc.id,
				Name:          tc.name,
				TargetBuild:   "1.60.1.71619",
				DiffVerdict:   "no_verdict",
				ItemDiffBadge: badge,
			}
			raw, doc := renderCleanUIHeroPage(t, vm)
			if n := doc.Find(".diff-no-verdict").Length(); n != 0 {
				t.Errorf(".diff-no-verdict count = %d, want 0", n)
			}
			if strings.Contains(raw, "no verdict in pinned diff") || strings.Contains(raw, "pinned diff") {
				t.Errorf("full page HTML still contains pinned-diff no-verdict copy")
			}
			if n := doc.Find(".rec-diff-notes").Length(); n != 0 {
				t.Errorf(".rec-diff-notes wrapper count = %d, want 0 when only no-verdict state is present", n)
			}
			assertCleanUIAnchorsResolve(t, doc)
			h1 := strings.TrimSpace(doc.Find("h1").First().Text())
			if h1 == "" || !strings.Contains(h1, tc.name) {
				t.Errorf("<h1> = %q, want non-empty hero title containing %q", h1, tc.name)
			}
		})
	}
}

func TestCleanUIHeroCleanDiffBadgeStillRenders(t *testing.T) {
	for _, kind := range []string{"item", "quest", "spell"} {
		badge := BuildItemBadge(ItemDiffVerdict{Verdict: ItemVerdictNew}, nil, true)
		vm := DetailViewModel{
			Meta:          kindMetas[kind],
			ID:            "101",
			Name:          "Forever Addition " + kind,
			TargetBuild:   "1.60.1.71619",
			DiffVerdict:   ItemVerdictNew,
			ItemDiffBadge: &badge,
		}
		_, doc := renderCleanUIHeroPage(t, vm)
		got := strings.TrimSpace(doc.Find(".rec-diff-notes .diff-verdict-badge").Text())
		if got != "New in Forever" {
			t.Errorf("%s clean control badge text = %q, want New in Forever", kind, got)
		}
	}
}
