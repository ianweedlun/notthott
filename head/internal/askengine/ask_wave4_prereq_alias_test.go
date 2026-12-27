package askengine

import (
	"context"
	"reflect"
	"testing"
)

func TestShouldRoutePrereqAlias(t *testing.T) {
	cases := []struct {
		text       string
		wantTarget string
		wantOK     bool
	}{
		{text: "prereqs for quest 135", wantOK: false},
		{text: "  PREREQS FOR QUEST 135 ", wantOK: false},
		{text: "prereqs for quest 5", wantOK: false},
		{text: "What are the prerequisites for quest 135?", wantOK: false},
		{text: "previous quest for Jitters' Growling Gut", wantOK: false},
		{text: "What do I need to do before quest 5?", wantOK: false},
		{text: "prereqs for Jitters' Growling Gut", wantTarget: "Jitters' Growling Gut", wantOK: true},
		{text: "prereq of Jitters' Growling Gut", wantTarget: "Jitters' Growling Gut", wantOK: true},
		{text: "prerequisite for Jitters' Growling Gut", wantTarget: "Jitters' Growling Gut", wantOK: true},
		{text: "prerequisites for The Forgotten Heirloom", wantTarget: "The Forgotten Heirloom", wantOK: true},
		{text: "What are the prerequisites for The Forgotten Heirloom?", wantTarget: "The Forgotten Heirloom", wantOK: true},
		{text: "What are prerequisites of Jitters' Growling Gut?", wantTarget: "Jitters' Growling Gut", wantOK: true},
		{text: "prereqs for Quest for Glory", wantTarget: "Quest for Glory", wantOK: true},
	}
	for _, tc := range cases {
		gotTarget, gotOK := shouldRoutePrereqAlias(tc.text)
		if gotOK != tc.wantOK || gotTarget != tc.wantTarget {
			t.Errorf("shouldRoutePrereqAlias(%q) = (%q, %v), want (%q, %v)",
				tc.text, gotTarget, gotOK, tc.wantTarget, tc.wantOK)
		}
	}
}

func TestWave4PrereqAliasFallback(t *testing.T) {
	ctx := context.Background()
	s := newW4tStore(t)

	for _, q := range []string{
		"prereqs for Frostbolt",
		"prereqs for ZxqwNonexistentQuest999",
		"What are the prerequisites for Frostbolt?",
		"prereqs for quest 135",
	} {
		if r, ok := wave4PrereqAliasAnswer(ctx, s, q); ok || r != nil {
			t.Errorf("wave4PrereqAliasAnswer(%q) = (%+v, %v), want (nil, false)", q, r, ok)
		}
		if r, ok := wave4PreDispatch(ctx, s, q); ok || r != nil {
			t.Errorf("wave4PreDispatch(%q) = (%+v, %v), want (nil, false)", q, r, ok)
		}
	}
}

func TestAskPrereqTitleAliasEndToEnd(t *testing.T) {
	ctx := context.Background()
	s := newW4tStore(t)

	phrasings := []string{
		"prereqs for Jitters' Growling Gut",
		"prereq of Jitters' Growling Gut",
		"prerequisite for Jitters' Growling Gut",
		"prerequisites for Jitters' Growling Gut",
		"What are the prerequisites for Jitters' Growling Gut?",
		"What are prerequisites of Jitters' Growling Gut?",
	}
	for _, q := range phrasings {
		r := Ask(ctx, s, q, nil)
		if r.Intent != questPrereqIntent || r.Status != "answered" {
			t.Fatalf("%q: got intent=%q status=%q reason=%q, want %q/answered",
				q, r.Intent, r.Status, r.Reason, questPrereqIntent)
		}
		if r.Entity == nil || r.Entity.ID != 5 {
			t.Fatalf("%q: got entity=%+v, want quest 5", q, r.Entity)
		}
		gotIDs := int64SliceOfField(r.Fields["prereq_ids"])
		if !reflect.DeepEqual(gotIDs, []int64{163}) {
			t.Fatalf("%q: prereq_ids=%v, want [163]", q, gotIDs)
		}
	}

	r93 := Ask(ctx, s, "prereqs for Dusky Crab Cakes", nil)
	if r93.Intent != questPrereqIntent || r93.Status != "answered" || r93.Entity == nil || r93.Entity.ID != 93 {
		t.Fatalf("Dusky Crab Cakes: got %+v", r93)
	}
	if gotIDs := int64SliceOfField(r93.Fields["prereq_ids"]); !reflect.DeepEqual(gotIDs, []int64{5}) {
		t.Fatalf("Dusky Crab Cakes prereq_ids=%v, want [5]", gotIDs)
	}

	rAmb := Ask(ctx, s, "prereqs for Twin Task", nil)
	if rAmb.Intent != questPrereqIntent || rAmb.Status != "ambiguous" || rAmb.Reason != "quest_title_ambiguous" {
		t.Fatalf("Twin Task: got intent=%q status=%q reason=%q", rAmb.Intent, rAmb.Status, rAmb.Reason)
	}

	rEmpty := Ask(ctx, s, "prereqs for Empty Prereq Quest", nil)
	if rEmpty.Intent != questPrereqIntent || rEmpty.Status != "answered" || rEmpty.Entity == nil || rEmpty.Entity.ID != 601 {
		t.Fatalf("Empty Prereq Quest: got %+v", rEmpty)
	}

	rPartial := Ask(ctx, s, "prereqs for Raven Hill", nil)
	if rPartial.Intent != questPrereqIntent || rPartial.Status != "partial" || rPartial.Reason != "prereq_not_recorded" || rPartial.Entity == nil || rPartial.Entity.ID != 163 {
		t.Fatalf("Raven Hill: got %+v", rPartial)
	}

	rNonQuest := Ask(ctx, s, "prereqs for Frostbolt", nil)
	if rNonQuest.Intent == questPrereqIntent {
		t.Fatalf("Frostbolt must not be forced into quest.prereq, got %+v", rNonQuest)
	}
}
