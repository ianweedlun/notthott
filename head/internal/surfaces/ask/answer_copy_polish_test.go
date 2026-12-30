package ask

import (
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestCleanDisplayBodyCopyPolishLiveInputs(t *testing.T) {
	cases := []struct {
		name string
		vm   AskViewModel
		want string
	}{
		{
			name: "spell_attr cast time",
			vm: AskViewModel{
				Resp: askengine.Response{
					Intent: "spell.attr",
					View:   nil,
				},
				Main: "Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)",
				Body: "Cast time 1500 ms (1.5 sec) from held client SpellCastTimes.Base (cast_time_ms) for spell #116; no template estimate. Source: client (1.60.1.71619).",
			},
			want: "",
		},
		{
			name: "item class mask",
			vm: AskViewModel{
				Resp: askengine.Response{
					Intent: "item.class_mask",
					View:   nil,
				},
				Main: "Ley Orb — Classes (client mask): Mage",
				Body: "From client AllowableClass mask; armor/skill proficiency rules are separate. Mask 128 decodes to: Mage (layer client). Source: client (1.60.1.71619).",
			},
			want: "From client AllowableClass mask; armor/skill proficiency rules are separate. Mask 128 decodes to: Mage.",
		},
		{
			name: "quest prereq",
			vm: AskViewModel{
				Resp: askengine.Response{
					Intent: "quest.prereq",
					View: &askengine.ViewPayload{
						Kind: "dungeon_level",
						Mode: "quest_prereq",
						Rows: []map[string]any{{"id": int64(163), "name": "Raven Hill", "breadcrumb": true}},
					},
				},
				Main: "Prerequisite for Jitters' Growling Gut (#5): Raven Hill (#163) — breadcrumb lead-in",
				Body: "Held quest.prereq group(s): mode all (all of): 1. Entries labelled breadcrumb lead-in carry breadcrumb: true in held data and are lead-in quests in the static chain, not asserted here as hard completion gates. Source: world:polestar (1.60.1.71346), world:eglink (1.60.1.71542), world:questie (1.60.1.69893), client (1.60.1.71619).",
			},
			want: "",
		},
		{
			name: "npc quests",
			vm: AskViewModel{
				Resp: askengine.Response{
					Intent: "npc.quests_given",
					View:   &askengine.ViewPayload{Kind: "dungeon_level", Mode: "npc_quests"},
				},
				Main: "Marshal McBride gives 13 quests",
				Body: "Marshal McBride is recorded as a giver on 13 quests and as a turn-in NPC on 5 quests (world:questie givers/finishers in v_field_provenance, matching the NPC record page).",
			},
			want: "",
		},
		{
			name: "quest rewards",
			vm: AskViewModel{
				Resp: askengine.Response{
					Intent: "quest.rewards",
					View:   &askengine.ViewPayload{Kind: "dungeon_level", Mode: "quest_rewards"},
				},
				Main: "Rewards for An Earnest Proposition: Beastmaster's Bindings; Turn-in cost: 20 gold (200,000 copper)",
				Body: "1 fixed item reward(s), 0 choice item reward(s), 0 reputation reward entr(y/ies). Turn-in cost: 20 gold (200,000 copper). Source layers: world:eglink (1.60.1.71542), world:questie (1.60.1.69893), client (1.60.1.71619).",
			},
			want: "",
		},
		{
			name: "zone npcs",
			vm: AskViewModel{
				Resp: askengine.Response{
					Intent: "zone.npcs",
					View:   &askengine.ViewPayload{Kind: "dungeon_level", Mode: "zone_npcs"},
				},
				Main: "Westfall: 110 NPCs in held zone data",
				Body: "First listed: Harvest Golem, Defias Smuggler, ... Source: npc.zone from world:questie (zone 40); first 20 of 110 linked; full spawn pin map on zone page.",
			},
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			origBody := tc.vm.Body
			got := cleanDisplayBody(tc.vm)
			if got != tc.want {
				t.Fatalf("cleanDisplayBody() = %q, want %q", got, tc.want)
			}
			for _, bad := range []string{".60.1", "quest.prereq", "breadcrumb: true"} {
				if strings.Contains(got, bad) {
					t.Errorf("cleanDisplayBody() contains forbidden %q: %q", bad, got)
				}
			}
			if tc.vm.Body != origBody {
				t.Errorf("cleanDisplayBody mutated vm.Body: %q -> %q", origBody, tc.vm.Body)
			}
		})
	}
}

func hasVersionDotFragment(s string) bool {
	for needle := ".60.1"; ; {
		idx := strings.Index(s, needle)
		if idx < 0 {
			return false
		}
		if idx == 0 || s[idx-1] < '0' || s[idx-1] > '9' {
			return true
		}
		s = s[idx+len(needle):]
	}
}

func TestCleanDisplayBodyCopyPolishPreservesBuildNumbers(t *testing.T) {
	got := cleanDisplayBody(AskViewModel{
		Resp: askengine.Response{Intent: "spell.attr"},
		Main: "Frostbolt cooldown: 6 sec",
		Body: "Cooldown measured on held build (build 1.60.1.71619) without template estimate. Source: client (1.60.1.71619).",
	})
	if hasVersionDotFragment(got) {
		t.Fatalf("build version truncated to fragment: %q", got)
	}
	if got != "" {
		t.Fatalf("provenance-only body must move to the drawer (no build/layer tokens outside <details>), got %q", got)
	}
	// The raw body is retained in the provenance drawer notes when suppressed.
	vm := AskViewModel{
		HasResult: true,
		Resp:      askengine.Response{Intent: "spell.attr", Status: "answered"},
		Main:      "Frostbolt cooldown: 6 sec",
		Body:      "Cooldown measured on held build (build 1.60.1.71619) without template estimate. Source: client (1.60.1.71619).",
	}
	finalizeAskPresentation(&vm)
	foundRaw := false
	for _, n := range vm.ProvenanceNotes {
		if strings.Contains(n, "1.60.1.71619") {
			foundRaw = true
		}
	}
	if !foundRaw {
		t.Fatalf("raw body with build version missing from provenance drawer notes: %v", vm.ProvenanceNotes)
	}

	otherSpell := cleanDisplayBody(AskViewModel{
		Resp: askengine.Response{Intent: "spell.attr"},
		Main: "Frostbolt cooldown: 6 sec",
		Body: "Cooldown is 6 sec from client SpellCooldowns (cooldown_ms). Source: client (1.60.1.71619).",
	})
	if otherSpell != "Cooldown is 6 sec from client SpellCooldowns (cooldown_ms)." {
		t.Fatalf("non-cast-time spell.attr body cleaner = %q", otherSpell)
	}
}

func TestStripMachineSentencesCopyPolish(t *testing.T) {
	in := "Valid fact with build 1.60.1.71619. Gaps: missing bits (1.60.1.71619). Source: client (1.60.1.71619). Resolved exact zone name to zone 40 (1.60.1.71619). Also valid."
	got := stripMachineSentences(in)
	if hasVersionDotFragment(got) {
		t.Fatalf("stripMachineSentences produced truncated build fragment: %q", got)
	}
	if !strings.Contains(got, "Valid fact with build 1.60.1.71619") || !strings.HasSuffix(got, "Also valid.") {
		t.Fatalf("unexpected kept sentences: %q", got)
	}
}

func TestFilterRedundantPrimaryPairsCopyPolish(t *testing.T) {
	inputFields := map[string]any{
		"cast_time_ms": int64(1500),
		"name":         "Frostbolt",
		"subtext":      "Rank 1",
		"power_cost":   "25 Mana",
	}
	primary, detail := partitionFieldPairs(inputFields, nil)
	// partitionFieldPairs is unchanged: cast_time_ms stays in primary (line 277 contract).
	pKeys := map[string]bool{}
	for _, fp := range primary {
		pKeys[fp.Key] = true
	}
	if !pKeys["cast_time_ms"] || !pKeys["name"] || !pKeys["subtext"] || !pKeys["power_cost"] {
		t.Fatalf("partitionFieldPairs primary missing expected keys: %v", primary)
	}
	if len(detail) != 0 {
		t.Fatalf("expected empty detail from partitionFieldPairs, got %v", detail)
	}

	gotP, gotD := filterRedundantPrimaryPairs("spell.attr", primary, detail)
	if len(gotP)+len(gotD) != len(inputFields) {
		t.Fatalf("filter lost keys: primary=%d detail=%d input=%d", len(gotP), len(gotD), len(inputFields))
	}
	newPK := map[string]bool{}
	for _, fp := range gotP {
		newPK[fp.Key] = true
	}
	newDK := map[string]bool{}
	for _, fp := range gotD {
		if newDK[fp.Key] {
			t.Errorf("duplicate key in detail: %s", fp.Key)
		}
		newDK[fp.Key] = true
	}
	for _, k := range []string{"cast_time_ms", "name", "subtext"} {
		if newPK[k] {
			t.Errorf("key %q must not remain in filtered primary", k)
		}
		if !newDK[k] {
			t.Errorf("key %q missing from filtered detail", k)
		}
	}
	if !newPK["power_cost"] || newDK["power_cost"] {
		t.Errorf("power_cost should be in primary only, primary=%v detail=%v", gotP, gotD)
	}

	// item.class_mask also filters allowable_class/allowed_classes/name/subtext.
	icP := []FieldPair{{Key: "allowable_class", Value: "128"}, {Key: "allowed_classes", Value: "Mage"}, {Key: "armor_type", Value: "Cloth"}}
	icD := []FieldPair{{Key: "name", Value: "Ley Orb"}}
	icGP, icGD := filterRedundantPrimaryPairs("item.class_mask", icP, icD)
	if len(icGP) != 1 || icGP[0].Key != "armor_type" || len(icGD) != 3 {
		t.Errorf("item.class_mask filter unexpected: primary=%v detail=%v", icGP, icGD)
	}

	// Other intents pass through unchanged.
	zp := []FieldPair{{Key: "name", Value: "Westfall"}, {Key: "level", Value: "10-20"}}
	zd := []FieldPair{{Key: "zone_id", Value: "40"}}
	zOutP, zOutD := filterRedundantPrimaryPairs("zone.level", zp, zd)
	if len(zOutP) != len(zp) || len(zOutD) != len(zd) || zOutP[0].Key != "name" {
		t.Errorf("zone.level should be unchanged, got primary=%v detail=%v", zOutP, zOutD)
	}
}

func TestAnswerTemplateHelpersSourceNoDotStarRegex(t *testing.T) {
	src, err := os.ReadFile("answer_template_helpers.go")
	if err != nil {
		t.Fatalf("read answer_template_helpers.go: %v", err)
	}
	if strings.Contains(string(src), `[^.]*`) {
		t.Fatal("answer_template_helpers.go must not contain literal [^.]* regex pattern")
	}
}
