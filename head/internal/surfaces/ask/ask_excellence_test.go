package ask

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func i64p(v int64) *int64 { return &v }

func TestAskExcellenceTooltipSpecsAndRecLink(t *testing.T) {
	for href, wantSpec := range map[string]string{
		"/items/19019": "item:19019",
		"/spells/116":  "spell:116",
		"/quests/5":    "quest:5",
		"/npcs/197":    "npc:197",
		"/objects/33":  "object:33",
		"/zones/40":    "",
		"/factions/72": "",
		"/dungeons/36": "",
		"/items/abc":   "",
	} {
		if got := tooltipSpecFromHref(href); got != wantSpec {
			t.Errorf("tooltipSpecFromHref(%q) = %q, want %q", href, got, wantSpec)
		}
	}
	zoneLink := recLink("/zones/40", "Westfall")
	if strings.Contains(zoneLink, "data-notthott") || zoneLink != `<a href="/zones/40">[Westfall]</a>` {
		t.Errorf("zone recLink wrong: %s", zoneLink)
	}
	spellLink := recLink("/spells/116", "Frostbolt")
	if spellLink != `<a href="/spells/116" data-notthott="spell:116">[Frostbolt]</a>` {
		t.Errorf("spell recLink wrong: %s", spellLink)
	}
}

func TestAskExcellenceRichCandidateRowsSSRAndEscaping(t *testing.T) {
	qRare := int64(3)
	cands := []askengine.Candidate{
		{Kind: "spell", ID: 116, Name: "Frostbolt", Href: "/spells/116", Subtext: "Rank 1", PowerCost: "25 Mana", IconID: i64p(135846)},
	}
	for i := 2; i <= 13; i++ {
		cands = append(cands, askengine.Candidate{
			Kind: "spell", ID: int64(100 + i), Name: "Frostbolt", Href: fmt.Sprintf("/spells/%d", 100+i),
			Subtext: fmt.Sprintf("Rank %d", i), PowerCost: "35 Mana", IconID: nil, // no icon -> neutral tile, no <img>
		})
	}
	cands = append(cands,
		askengine.Candidate{Kind: "item", ID: 22011, Name: "Beastmaster's Bindings", Href: "/items/22011", QualityID: &qRare, ItemLevel: i64p(65)},
		askengine.Candidate{Kind: "reputation", ID: 47, Name: "Ironforge", Href: "/factions/47"},
		askengine.Candidate{Kind: "spell", ID: 888, Name: `<script>alert("xss")</script>`, Href: "/spells/888"},
	)
	vm := AskViewModel{
		Query: "What is the mana cost of Frostbolt?", HasResult: true,
		Resp: askengine.Response{Status: "ambiguous", Intent: "spell.fact", Candidates: cands},
		Main: "Frostbolt — 16 possible matches; Rank 1 (#116) costs 25 Mana",
	}
	buf := &strings.Builder{}
	if err := AskResult(vm).Render(context.Background(), buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, `<script>alert("xss")</script>`) {
		t.Fatalf("unescaped script injection in candidate name: %s", out)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	candList := doc.Find(`[data-candidate-list]`).First()
	firstUL := candList.ChildrenFiltered("ul").First()
	if got := firstUL.ChildrenFiltered("li").Length(); got != 12 {
		t.Fatalf("expected 12 visible candidate rows outside details, got %d", got)
	}
	summary := candList.Find("details summary").First()
	if got := strings.TrimSpace(summary.Text()); got != "Show all 16 matches" {
		t.Errorf("details summary = %q, want 'Show all 16 matches'", got)
	}
	// All candidate record links must still be present in SSR DOM (including inside <details>).
	seenSpell116 := false
	dnRe := regexp.MustCompile(`^(item|spell|quest|npc|object):\d+$`)
	candList.Find("li").Each(func(_ int, s *goquery.Selection) {
		a := s.Find("a").First()
		if a.Length() == 0 {
			return
		}
		href, _ := a.Attr("href")
		dn, hasDN := a.Attr("data-notthott")
		txt := strings.TrimSpace(a.Text())
		if strings.HasPrefix(txt, "<") {
			t.Errorf("unexpected raw tag text: %q", txt)
		}
		switch href {
		case "/spells/116":
			seenSpell116 = true
			if !hasDN || dn != "spell:116" || txt != "[Frostbolt]" {
				t.Errorf("spell 116 candidate link wrong: dn=%q has=%v txt=%q", dn, hasDN, txt)
			}
		case "/factions/47":
			if hasDN || txt != "[Ironforge]" {
				t.Errorf("faction candidate link must not have data-notthott and must have brackets: has=%v txt=%q", hasDN, txt)
			}
		default:
			if hasDN {
				if !dnRe.MatchString(dn) {
					t.Errorf("malformed data-notthott: %q", dn)
				}
				if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
					t.Errorf("record link missing brackets: %q", txt)
				}
			}
		}
	})
	if !seenSpell116 {
		t.Fatal("spell 116 link missing from candidate list")
	}
	// Only ONE positive icon_id in candidates list => exactly one <img>.
	imgs := candList.Find(`img[src^="/icons/"]`)
	if imgs.Length() != 1 {
		t.Fatalf("expected 1 candidate <img> (for positive icon_id only), got %d", imgs.Length())
	}
	src, _ := imgs.First().Attr("src")
	if src != "/icons/135846.png" {
		t.Errorf("unexpected icon src %q", src)
	}
	// Quality color for item 22011 and spell-blue for spell 116.
	itemA := candList.Find(`a[href="/items/22011"]`)
	if style, _ := itemA.Attr("style"); !strings.Contains(style, "#3d8fe8") {
		t.Errorf("rare item link missing quality color #3d8fe8: %q", style)
	}
	spA := candList.Find(`a[href="/spells/116"]`)
	if style, _ := spA.Attr("style"); !strings.Contains(style, "#8fb3e8") {
		t.Errorf("spell link missing spell-blue #8fb3e8: %q", style)
	}
	if !strings.Contains(out, "Rank 1") || !strings.Contains(out, "25 Mana") {
		t.Errorf("candidate meta missing rank/cost text")
	}
}

func TestAskExcellenceRewardMoneyNPCQuestHTML(t *testing.T) {
	c := int64(3)
	v := &askengine.ViewPayload{
		Kind: "dungeon_level", Mode: "quest_rewards", Alt: "rewards",
		Rows: []map[string]any{
			{"row_type": "item", "group": "received", "item_id": int64(22011), "name": "Beastmaster's Bindings", "count": nil, "icon_id": int64(132616), "href": "/items/22011"},
			{"row_type": "item", "group": "choice", "item_id": int64(22012), "name": "Other Ring", "count": c, "icon_id": nil, "href": "/items/22012"},
			{"row_type": "money", "money_text": "Turn-in cost: 20 gold (200,000 copper)", "money_kind": "cost", "money_copper": int64(-200000)},
			{"row_type": "reputation", "faction_id": int64(72), "faction_name": "Stormwind", "amount": float64(25), "prefix": "+25", "href": "/factions/72"},
		},
		Gaps: []askengine.GapEntry{},
	}
	htmlOut := renderAskView(v)
	if !strings.Contains(htmlOut, `<a href="/items/22011" data-notthott="item:22011">[Beastmaster&#39;s Bindings]</a>`) {
		t.Fatalf("missing item bracket+tooltip link: %s", htmlOut)
	}
	if !strings.Contains(htmlOut, `data-reward-money data-money-kind="cost">Turn-in cost: 20 gold (200,000 copper)</div>`) {
		t.Errorf("missing exact W7-A money label: %s", htmlOut)
	}
	if !strings.Contains(htmlOut, "You receive") || !strings.Contains(htmlOut, "Choose one") || !strings.Contains(htmlOut, "× 3") {
		t.Errorf("missing groups or count multiplier: %s", htmlOut)
	}
	if strings.Contains(htmlOut, "Bindings]</a><span") && strings.Contains(htmlOut, "× 1") {
		t.Errorf("must not fabricate ×1 suffix for null/1 counts")
	}
	facA := `<a href="/factions/72">[Stormwind]</a>`
	if !strings.Contains(htmlOut, facA) {
		t.Errorf("faction link should have brackets and NO data-notthott: %s", htmlOut)
	}
	if strings.Contains(htmlOut, "<h3") {
		t.Errorf("view must not emit h3 headings")
	}

	npcView := &askengine.ViewPayload{
		Kind: "dungeon_level", Mode: "npc_quests", Alt: "npc",
		Rows: []map[string]any{
			{"row_type": "given", "quest_id": int64(54), "title": "Charger's Training", "level": int64(4), "href": "/quests/54", "given_total": 1},
		},
	}
	nh := renderNPCQuestsViewHTML(npcView)
	if !strings.Contains(nh, `<a href="/quests/54" data-notthott="quest:54">[Charger&#39;s Training]</a>`) {
		t.Errorf("npc quest link missing: %s", nh)
	}
	if !strings.Contains(nh, "Level 4") {
		t.Errorf("npc quest level missing: %s", nh)
	}
}

func TestAskExcellencePageScriptChipsSuggestionsAndHeadings(t *testing.T) {
	vm := AskViewModel{
		Query:     `Tell me about <script>alert(1)</script>`,
		HasResult: true,
		Resp: askengine.Response{
			Status: "not_found", Intent: "item.fact", Reason: "item_not_found",
			Suggestions: []askengine.Candidate{{Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Href: "/quests/5"}},
		},
	}
	buf := &strings.Builder{}
	if err := AskPage(render.PageMeta{Title: "Ask"}, vm).Render(context.Background(), buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if n := strings.Count(out, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Fatalf("expected tooltip script exactly once, got %d", n)
	}
	if strings.Count(out, "/embed/tooltips.js") != 1 {
		t.Errorf("tooltip script referenced more than once")
	}
	if strings.Contains(out, "<script>alert(1)</script>") {
		t.Errorf("query XSS not escaped")
	}
	if strings.Contains(out, "item 19019 ilvl") || strings.Contains(out, ">ambiguous</a>") {
		t.Errorf("old cryptic demo chips still present")
	}
	for _, wantQ := range []string{
		"What is the mana cost of Frostbolt rank 1?",
		"How much gold does An Earnest Proposition cost?",
		"What are the rewards for Jitters' Growling Gut?",
		"What level is Westfall?",
		"What quests does Marshal McBride give?",
		"Where is Jitters?",
	} {
		if !strings.Contains(out, wantQ) {
			t.Errorf("missing demo chip question %q", wantQ)
		}
	}
	if strings.Contains(out, ">Frostbolt mana cost<") {
		t.Errorf("ambiguous Frostbolt mana cost chip label still present")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	sugA := doc.Find(`a[href="/quests/5"]`).First()
	dn, ok := sugA.Attr("data-notthott")
	if !ok || dn != "quest:5" || strings.TrimSpace(sugA.Text()) != "[Jitters' Growling Gut]" {
		t.Errorf("suggestion link missing data-notthott or brackets: dn=%q ok=%v text=%q", dn, ok, sugA.Text())
	}
	var levels []int
	headingRe := regexp.MustCompile(`<h([1-6])(?:\s[^>]*)?>`)
	for _, m := range headingRe.FindAllStringSubmatch(out, -1) {
		n, _ := strconv.Atoi(m[1])
		levels = append(levels, n)
	}
	for i := 1; i < len(levels); i++ {
		if levels[i]-levels[i-1] > 1 {
			t.Fatalf("heading levels skip: sequence %v", levels)
		}
	}
}
