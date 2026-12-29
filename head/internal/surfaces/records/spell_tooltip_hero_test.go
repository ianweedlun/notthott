package records_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// spellHeroQuerier returns a spell record with the three tooltip-card fields so
// the record-page hero contract is exercised end to end.
type spellHeroQuerier struct{ stubQuerier }

func (spellHeroQuerier) QueryFieldProvenance(_ context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	if kind == "spell" {
		return []oracle2.FieldRow{
			{Kind: "spell", EntityID: entityID, Property: "name", ValueJSON: `"Frostbolt"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "spell", EntityID: entityID, Property: "icon_id", ValueJSON: "135846", Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "spell", EntityID: entityID, Property: "subtext", ValueJSON: `"Rank 1"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "spell", EntityID: entityID, Property: "description", ValueJSON: `"Launches a bolt of frost, slowing movement speed by $s1% for $d."`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "spell", EntityID: entityID, Property: "aura_description", ValueJSON: `"Movement slowed by $w1%."`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		}, nil
	}
	return stubQuerier{}.QueryFieldProvenance(context.Background(), kind, entityID)
}

// TestSpellDetailRendersTooltipHeroCard guards QA-91 RED-7: the /coverage
// media_tooltip definition promises a record-page hero tooltip card live for
// item AND spell. Spell pages must carry the tooltip-hero card; item cards stay
// and non-item/non-spell kinds keep no hero card.
func TestSpellDetailRendersTooltipHeroCard(t *testing.T) {
	base := platform.NewRouter(nil, records.Routes())
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := records.WithQuerier(r.Context(), spellHeroQuerier{})
		base.ServeHTTP(w, r.WithContext(ctx))
	})

	get := func(path string) *goquery.Document {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		return semtest.ParseHTML(t, rec.Body.String())
	}

	spellDoc := get("/spells/116")
	hero := spellDoc.Find("div.tooltip-hero.spell-tooltip-hero")
	if hero.Length() != 1 {
		t.Fatalf("GET /spells/116 tooltip-hero cards = %d, want 1", hero.Length())
	}
	if got := strings.TrimSpace(hero.Find("h1").First().Text()); got != "Frostbolt" {
		t.Errorf("spell hero h1 = %q, want Frostbolt", got)
	}
	for _, prop := range []string{"description", "subtext", "aura_description"} {
		if hero.Find("[data-hero-field='"+prop+"']").Length() != 1 {
			t.Errorf("spell hero missing data-hero-field=%s line", prop)
		}
	}
	desc := hero.Find("[data-hero-field='description']").Text()
	if !strings.Contains(desc, "[value]") || !strings.Contains(desc, "[duration]") {
		t.Errorf("spell hero description = %q, want display placeholders from the Fields row formatter", desc)
	}
	if strings.Contains(desc+" "+hero.Find("[data-hero-field='aura_description']").Text(), "$") {
		t.Errorf("spell hero leaked raw client template token: %s", desc)
	}

	// Item hero card remains; quest and NPC pages render no tooltip hero card.
	if n := get("/items/10057").Find("div.tooltip-hero").Length(); n != 1 {
		t.Errorf("GET /items/10057 tooltip-hero cards = %d, want 1 (item card regression)", n)
	}
	if n := get("/quests/2").Find("div.tooltip-hero").Length(); n != 0 {
		t.Errorf("GET /quests/2 tooltip-hero cards = %d, want 0 (by design)", n)
	}
}
