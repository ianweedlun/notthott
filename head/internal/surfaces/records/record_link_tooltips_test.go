package records

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

var (
	supportedRecordHrefRe = regexp.MustCompile(`^/(items|spells|quests|npcs|objects)/([0-9]+)$`)
	validDataNotthottRe   = regexp.MustCompile(`^(item|spell|quest|npc|object):[0-9]+$`)
	pluralToSingularKind  = map[string]string{
		"items":   "item",
		"spells":  "spell",
		"quests":  "quest",
		"npcs":    "npc",
		"objects": "object",
	}
)

type tooltipTestQuerier struct{}

func (tooltipTestQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001}, nil
}

func (tooltipTestQuerier) QueryBrowseOptions(context.Context, string) (oracle2.BrowseOptions, error) {
	return oracle2.BrowseOptions{}, nil
}

func (tooltipTestQuerier) QueryBrowseRecords(_ context.Context, _ string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.BrowseResult{
		Rows:     []oracle2.BrowseRow{{ID: "2", Name: "Sharptalon's Claw"}},
		Total:    1,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

func (tooltipTestQuerier) QueryEntityExists(context.Context, string, string) (bool, error) {
	return true, nil
}

func (tooltipTestQuerier) QueryFieldProvenance(_ context.Context, _, entityID string) ([]oracle2.FieldRow, error) {
	return []oracle2.FieldRow{
		{Kind: "quest", EntityID: entityID, Property: "title", ValueJSON: `"Sharptalon's Claw"`, Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "givers", ValueJSON: `"[{\"id\":16305,\"kind\":\"item\"}]"`, Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "item_rewards", ValueJSON: `[{"id":6414,"kind":"item","count":1}]`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "reputation_rewards", ValueJSON: `"[{\"amount\":25,\"faction\":47}]"`, Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}, nil
}

func (tooltipTestQuerier) QueryEntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func (tooltipTestQuerier) ResolveEntityNames(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return map[oracle2.EntityRef]string{
		{Kind: "item", ID: "16305"}: "Sharptalon's Claw",
		{Kind: "item", ID: "6414"}:  "Seal of Sylvanas",
		{Kind: "faction", ID: "47"}: "Ironforge",
	}, nil
}

func assertTooltipsContract(t *testing.T, doc *goquery.Document) int {
	t.Helper()
	covered := 0
	doc.Find("main a").Each(func(_ int, s *goquery.Selection) {
		if s.ParentsFiltered("details").Length() > 0 {
			return
		}
		href, _ := s.Attr("href")
		dn, hasDN := s.Attr("data-notthott")
		if m := supportedRecordHrefRe.FindStringSubmatch(href); m != nil {
			want := pluralToSingularKind[m[1]] + ":" + m[2]
			if !hasDN || dn != want {
				t.Errorf("link href=%q outside <details> has data-notthott=%q (present=%v), want %q", href, dn, hasDN, want)
				return
			}
			covered++
		} else if hasDN {
			t.Errorf("unsupported link href=%q must not carry data-notthott=%q", href, dn)
		}
	})
	doc.Find("a[data-notthott]").Each(func(_ int, s *goquery.Selection) {
		dn, _ := s.Attr("data-notthott")
		if !validDataNotthottRe.MatchString(dn) {
			href, _ := s.Attr("href")
			t.Errorf("invalid data-notthott=%q on href=%q", dn, href)
		}
	})
	return covered
}

func TestRecordDetailLinkTooltipsScriptAndAttributes(t *testing.T) {
	base := platform.NewRouter(nil, Routes())
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := WithQuerier(r.Context(), tooltipTestQuerier{})
		base.ServeHTTP(w, r.WithContext(ctx))
	})

	// DetailPage must load /embed/tooltips.js (defer) exactly once and annotate supported field links.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/quests/2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /quests/2 status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	scripts := doc.Find(`script[src="/embed/tooltips.js"]`)
	if scripts.Length() != 1 {
		t.Fatalf("DetailPage script[src=/embed/tooltips.js] count = %d, want 1", scripts.Length())
	}
	if _, hasDefer := scripts.First().Attr("defer"); !hasDefer {
		t.Errorf("DetailPage /embed/tooltips.js script missing defer attribute")
	}

	covered := assertTooltipsContract(t, doc)
	if covered < 2 {
		t.Errorf("DetailPage /quests/2 covered supported links = %d, want >= 2", covered)
	}

	// Verify [Name] brackets and hrefs are preserved on annotated links and faction links have no data-notthott.
	if got := doc.Find(`a[href="/items/16305"][data-notthott="item:16305"]`).First().Text(); got != "[Sharptalon's Claw]" {
		t.Errorf("item 16305 link text = %q, want %q", got, "[Sharptalon's Claw]")
	}
	if got := doc.Find(`a[href="/items/6414"][data-notthott="item:6414"]`).First().Text(); got != "[Seal of Sylvanas]" {
		t.Errorf("item 6414 link text = %q, want %q", got, "[Seal of Sylvanas]")
	}
	doc.Find(`a[href^="/factions/"]`).Each(func(_ int, s *goquery.Selection) {
		if dn, has := s.Attr("data-notthott"); has {
			t.Errorf("faction link must not carry data-notthott, got %q", dn)
		}
	})

	// BrowsePage loads /embed/tooltips.js once on the shell (outside #browse-results).
	bRec := httptest.NewRecorder()
	router.ServeHTTP(bRec, httptest.NewRequest(http.MethodGet, "/quests", nil))
	if bRec.Code != http.StatusOK {
		t.Fatalf("GET /quests status = %d, want 200", bRec.Code)
	}
	bDoc := semtest.ParseHTML(t, bRec.Body.String())
	if got := bDoc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 1 {
		t.Errorf("BrowsePage script[src=/embed/tooltips.js] count = %d, want 1", got)
	}
	if _, hasDefer := bDoc.Find(`script[src="/embed/tooltips.js"]`).First().Attr("defer"); !hasDefer {
		t.Errorf("BrowsePage /embed/tooltips.js script missing defer attribute")
	}
}

func TestRecordDetailSectionsAndChecklistTooltips(t *testing.T) {
	q2 := 2
	vm := DetailViewModel{
		ID:   "5",
		Name: "Jitters' Growling Gut",
		Meta: kindMetas["quest"],
		Fields: []DetailField{
			{
				Property: "givers",
				Label:    "Given by",
				Links: []LinkedEntity{
					{Href: "/npcs/288", Name: "Jitters"},
					{Href: "/zones/10", Name: "Duskwood"},
				},
			},
		},
		QuestSteps: &QuestStepsVM{
			Givers: []QuestStepNPC{{Href: "/npcs/288", Name: "Jitters"}},
			Objectives: []QuestStepObjectiveVM{
				{Prefix: "Inspect ", LinkHref: "/objects/31", LinkName: "Crate", Label: "Inspect Crate"},
			},
			Finishers: []QuestStepNPC{{Href: "/npcs/272", Name: "Chef Grual"}},
		},
		QuestChain: &QuestChainVM{
			HasLinks: true,
			Groups: []QuestChainGroupVM{
				{
					Key:   "prereq",
					Label: "Prerequisite",
					Items: []QuestChainItemVM{
						{ID: 163, Href: "/quests/163", Title: "Raven Hill"},
					},
				},
			},
		},
		QuestRewards: &W7QuestRewardsVM{
			HasAnyContent: true,
			Received: []W7RewardItemVM{
				{Href: "/items/6414", LinkText: "[Seal of Sylvanas]", Label: "[Seal of Sylvanas]"},
			},
			Reputation: []W7ReputationVM{
				{Href: "/reputation/47", Prefix: "+25 ", LinkText: "[Ironforge]", Label: "+25 [Ironforge]"},
			},
		},
		NPCQuests: &W7NPCQuestsVM{
			Given:    []W7NPCQuestItemVM{{ID: 5, Title: "Jitters' Growling Gut"}},
			Finished: []W7NPCQuestItemVM{{ID: 163, Title: "Raven Hill"}},
		},
		Trainers: &SpellTrainersVM{
			Total: 1,
			Rows: []SpellTrainerRowVM{
				{TrainerLink: LinkedEntity{Href: "/npcs/197", Name: "Marshal McBride", Quality: &q2}},
			},
		},
		QuestLocations: &QuestLocationsVM{
			Maps: []RecordMapVM{
				{
					ZoneHref: "/zones/10",
					ZoneName: "Duskwood",
					Pins: []MapPinVM{
						{Href: "/npcs/288", Label: "Jitters", XPct: 18.2, YPct: 56.4, Color: "#22c55e"},
						{Href: "/zones/10", Label: "Duskwood", XPct: 50, YPct: 50, Color: "#38bdf8"},
					},
					PinLinks: []LinkedEntity{
						{Href: "/npcs/288", Name: "Jitters"},
					},
				},
			},
		},
	}

	var buf bytes.Buffer
	meta := render.PageMeta{Title: "Jitters' Growling Gut", Build: "1.60.1.71619", StatementCount: 1}
	if err := DetailPage(meta, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("DetailPage.Render error: %v", err)
	}
	doc := semtest.ParseHTML(t, buf.String())

	if got := doc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 1 {
		t.Errorf("DetailPage script[src=/embed/tooltips.js] count = %d, want 1", got)
	}
	covered := assertTooltipsContract(t, doc)
	if covered < 11 {
		t.Errorf("DetailPage fixture covered links = %d, want >= 11", covered)
	}
	if got := doc.Find(`a[href="/objects/31"]`).AttrOr("data-notthott", ""); got != "object:31" {
		t.Errorf("object 31 data-notthott = %q, want %q", got, "object:31")
	}
	if got := doc.Find(`section[data-section="chain-quest-checklist"] a[href="/quests/163"]`).AttrOr("data-notthott", ""); got != "quest:163" {
		t.Errorf("checklist quest 163 data-notthott = %q, want %q", got, "quest:163")
	}
	if _, has := doc.Find(`a[href="/reputation/47"]`).Attr("data-notthott"); has {
		t.Errorf("/reputation/47 must not carry data-notthott")
	}
	if _, has := doc.Find(`a[href="/zones/10"]`).Attr("data-notthott"); has {
		t.Errorf("/zones/10 must not carry data-notthott")
	}
}
