package apiv1

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/surfaces/ask"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type spellFactSample struct {
	id   int64
	name string
	sub  string
	desc string
	aura string
}

// Real client templates sampled from the pinned build for the card's 9 spell IDs.
func spellFactSamples() []spellFactSample {
	return []spellFactSample{
		{21992, "Thunderfury", "", "Blasts your enemy with lightning, dealing $s2 Nature damage and then jumping to additional nearby enemies.  Each jump reduces that victim's Nature resistance by $s1. Affects $x1 targets. Your primary target is also consumed by a cyclone, slowing its attack speed by $27648s1% for $d.", "Nature resistance reduced by $s1."},
		{116, "Frostbolt", "Rank 1", "Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d.", "Movement slowed by $w1%."},
		{133, "Fireball", "Rank 1", "Hurls a fiery ball that causes $s1 Fire damage and an additional $o2 Fire damage over $d.", "$s2 Fire damage every $t2 seconds."},
		{139, "Renew", "Rank 1", "Heals the target of $o1 damage over $d.", "Healing $s1 damage every $t1 seconds."},
		{172, "Corruption", "Rank 1", "Corrupts the target, causing $o1 Shadow damage over $d.", "$s1 Shadow damage every $t1 seconds."},
		{348, "Immolate", "Rank 1", "Burns the enemy for ${$m2*$<mult>} Fire damage and then an additional $o1 Fire damage over $d.", "$s1 Fire damage every $t1 seconds."},
		{585, "Smite", "Rank 1", "Smite an enemy for $s1 Holy damage.", ""},
		{1006, "Inner Fire", "Rank 4", "A burst of Holy energy fills the caster, increasing armor by $s1.  Each melee or ranged damage hit against the priest will remove one charge.  Lasts $d or until $n charges are used.", "Increases armor by $w1."},
		{451714, "Goblin Mortar", "", "$?$a446847[Teaches you how to craft a Goblin Mortar][]", ""},
	}
}

func checkSpellFactEnvelopeNoLeak(t *testing.T, body map[string]any, rawDesc string) {
	t.Helper()
	validateSchema(t, body, "AskResult")
	mainStr, _ := body["main"].(string)
	bodyStr, _ := body["body"].(string)
	if strings.Contains(mainStr, "$") {
		t.Errorf("main leaked $ token: %q", mainStr)
	}
	if strings.Contains(bodyStr, "$") {
		t.Errorf("body leaked $ token: %q", bodyStr)
	}
	if strings.Contains(mainStr, "(unresolved:") {
		t.Errorf("main leaked unresolved-token list: %q", mainStr)
	}
	trace, _ := body["trace"].([]any)
	foundRaw := false
	for _, el := range trace {
		s, ok := el.(string)
		if !ok {
			continue
		}
		if strings.HasPrefix(s, "raw template provenance") && strings.Contains(s, rawDesc) {
			foundRaw = true
		} else if strings.Contains(s, rawDesc) {
			t.Errorf("raw template appeared in unlabelled trace chip: %q", s)
		}
	}
	if rawDesc != "" && !foundRaw {
		t.Errorf("trace missing labelled verbatim raw template provenance for %q: %v", rawDesc, trace)
	}
}

func TestSpellFactAPITokenFreeDisplayAndRawProvenance(t *testing.T) {
	d := newFixtureData()
	for _, s := range spellFactSamples() {
		d.spells[s.id] = spellRecord(s.id, s.name, strptr(s.sub), strptr(s.desc), strptr(s.aura))
	}
	store := &fixtureStore{d: d}

	for _, s := range spellFactSamples() {
		t.Run(s.name, func(t *testing.T) {
			queries := []string{
				fmt.Sprintf("what does spell %d actually do", s.id),
				fmt.Sprintf("what does spell %d do?", s.id),
				fmt.Sprintf("spell %d description", s.id),
			}
			for _, q := range queries {
				code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q="+q)
				requireStatus(t, code, http.StatusOK, q)
				requireString(t, body, "intent", "spell.fact")
				checkSpellFactEnvelopeNoLeak(t, body, s.desc)
				mainStr := body["main"].(string)
				wantDesc := records.FormatSpellDescriptionDisplay(s.desc)
				if wantDesc != "" && !strings.Contains(mainStr, wantDesc) {
					t.Errorf("q=%q main %q missing formatted description %q", q, mainStr, wantDesc)
				}
			}
		})
	}
}

func TestSpellFactHTMLTokenFreeDisplayAndDrawerRaw(t *testing.T) {
	d := newFixtureData()
	for _, s := range spellFactSamples() {
		d.spells[s.id] = spellRecord(s.id, s.name, strptr(s.sub), strptr(s.desc), strptr(s.aura))
	}
	store := &fixtureStore{d: d}
	htmlHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(ask.WithStore(r.Context(), store.AskStore(r.Context())))
		ask.Routes()[0].Handler(w, r)
	})

	for _, s := range spellFactSamples() {
		q := fmt.Sprintf("what does spell %d actually do", s.id)
		req := httptest.NewRequest(http.MethodGet, "/ask?q="+url.QueryEscape(q), nil)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		htmlHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: HTML status %d", s.name, rec.Code)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
		if err != nil {
			t.Fatalf("parse html: %v", err)
		}
		// Visible primary description row is token-free and matches /spells/<id> display.
		primaryDD := doc.Find(`div[data-field="description"] dd`)
		if primaryDD.Length() == 0 {
			t.Fatalf("%s: missing primary description row", s.name)
		}
		wantDisplay := records.FormatSpellDescriptionDisplay(s.desc)
		gotPrimary := strings.TrimSpace(primaryDD.First().Text())
		if strings.Contains(gotPrimary, "$") || gotPrimary != wantDisplay {
			t.Errorf("%s: primary description = %q, want token-free %q", s.name, gotPrimary, wantDisplay)
		}
		// Outside the provenance <details> drawer, no raw $ tokens appear in text.
		visibleCopy := doc.Clone()
		visibleCopy.Find("details").Remove()
		if visText := strings.Join(strings.Fields(visibleCopy.Text()), " "); strings.Contains(visText, "$") {
			t.Errorf("%s: visible HTML outside provenance drawer leaked $: %q", s.name, visText)
		}
		// Raw template remains verbatim inside the labelled provenance disclosure.
		provText := doc.Find("details").Text()
		if !strings.Contains(provText, "raw description template (provenance)") || !strings.Contains(provText, s.desc) {
			t.Errorf("%s: provenance drawer missing labelled verbatim raw template (has $=%v)", s.name, strings.Contains(provText, "$"))
		}
	}
}

// Live check: real PostgreSQL store across all 9 card spell IDs; skipped when no
// live DSN is configured (hermetic CI).
func TestSpellFactTokenFreeLivePG(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	defer pool.Close()
	store := livePGStore{pool: pool}

	for _, s := range spellFactSamples() {
		q := fmt.Sprintf("what does spell %d actually do", s.id)
		code, body, _ := doRouter(t, store, Config{}, "/api/v1/ask?q="+q)
		if code != http.StatusOK {
			t.Fatalf("spell %d: HTTP %d", s.id, code)
		}
		// Read the verbatim raw template from spell provenance (fields.description now
		// carries the formatted display value on live records).
		spCode, spBody, _ := doRouter(t, store, Config{}, fmt.Sprintf("/api/v1/spells/%d?provenance=1", s.id))
		if spCode != http.StatusOK {
			t.Fatalf("spell %d record: HTTP %d", s.id, spCode)
		}
		provMap, _ := spBody["provenance"].(map[string]any)
		descProv, _ := provMap["description"].(map[string]any)
		rawDesc, _ := descProv["raw_template"].(string)
		if rawDesc == "" {
			fields, _ := spBody["fields"].(map[string]any)
			rawDesc, _ = fields["description"].(string)
		}
		if !strings.Contains(rawDesc, "$") {
			t.Errorf("spell %d: expected fixture assumption of $ in raw template, got %q", s.id, rawDesc)
		}
		checkSpellFactEnvelopeNoLeak(t, body, rawDesc)
		wantDisp := records.FormatSpellDescriptionDisplay(rawDesc)
		if !strings.Contains(body["main"].(string), wantDisp) {
			t.Errorf("spell %d main %q does not carry /spells display %q", s.id, body["main"], wantDisp)
		}
	}
}
