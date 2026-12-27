package askengine

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestNPCQuestNaturalRouting(t *testing.T) {
	s := newExFakeStore()
	for id, name := range map[int64]string{1: "Test Contact", 2: "Quiet Contact", 3: "Finish Contact", 4: "Busy Contact"} {
		s.records["npc"][id] = &RecordData{Kind: "npc", ID: id, Name: name}
		s.putProp("npc", id, "name", name, "world:questie")
	}
	s.npcGivers[1] = []int64{31}
	s.npcFinish[1] = []int64{31, 32}
	s.npcFinish[3] = []int64{33}
	s.npcGivers[4] = []int64{31, 32, 33, 34}
	for _, tc := range []struct{ query, status, reason, main string }{
		{"what quests does Test Contact start?", "answered", "", "Test Contact gives 1 quest"},
		{"what quest does Test Contact starts!", "answered", "", "Test Contact gives 1 quest"},
		{"what quests does Test Contact offer", "answered", "", "Test Contact gives 1 quest"},
		{"what quest does Test Contact offers.", "answered", "", "Test Contact gives 1 quest"},
		{"quests by Test Contact?", "answered", "", "Test Contact gives 1 quest"},
		{"quests Test Contact gives", "answered", "", "Test Contact gives 1 quest"},
		{"quest Busy Contact offers!", "answered", "", "Busy Contact gives 4 quests"},
		{"what quests end at Test Contact?", "answered", "", "Test Contact: 2 quest turn-ins"},
		{"what quest ends at NPC Test Contact.", "answered", "", "Test Contact: 2 quest turn-ins"},
		{"quests to turn in to Test Contact!", "answered", "", "Test Contact: 2 quest turn-ins"},
		{"quest turn in Test Contact?!", "answered", "", "Test Contact: 2 quest turn-ins"},
		{"quests Test Contact ends.", "answered", "", "Test Contact: 2 quest turn-ins"},
		{"quests Quiet Contact ends", "partial", "npc_quests_none_recorded", "Quiet Contact: 0 quest turn-ins"},
		{"what quest ends at Finish Contact", "partial", "npc_quests_none_recorded", "Finish Contact: 1 quest turn-in"},
		{"what quests does Unknown Contact start", "not_found", "npc_not_found", ""},
		{"what quests end at Unknown Contact", "not_found", "npc_not_found", ""},
		{"quests from Test Contact", "answered", "", "Test Contact gives 1 quest"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			r := Ask(context.Background(), s, tc.query, nil)
			if r.Intent != npcQuestsGivenIntent || r.Status != tc.status || r.Reason != tc.reason {
				t.Fatalf("got %s/%s/%s, want %s/%s/%s", r.Intent, r.Status, r.Reason, npcQuestsGivenIntent, tc.status, tc.reason)
			}
			if tc.main != "" {
				if main, _ := Headline(r); main != tc.main {
					t.Errorf("headline = %q, want %q", main, tc.main)
				}
			} else if r.Fields["mode"] != nil {
				t.Errorf("not-found response gained mode: %v", r.Fields)
			}
		})
	}
}
func TestNPCQuestNaturalCaptures(t *testing.T) {
	for _, tc := range []struct {
		patterns []*regexp.Regexp
		queries  []string
	}{
		{npcQuestsGivenPatterns, []string{"what quests does Test Contact start?", "what quest does Test Contact offers!", "quests by Test Contact.", "quests Test Contact gives?", "quest Test Contact offers!"}},
		{npcQuestsTurnInPatterns, []string{"what quests end at Test Contact?", "what quest ends at Test Contact.", "quests to turn in to Test Contact!", "quest turn in Test Contact?!", "quests Test Contact ends."}},
	} {
		for _, query := range tc.queries {
			matches := 0
			for _, pat := range tc.patterns {
				if m := pat.FindStringSubmatch(query); m != nil {
					matches++
					if len(m) != 2 || m[1] != "Test Contact" {
						t.Errorf("%q captures %q", query, m)
					}
				}
			}
			if matches != 1 {
				t.Errorf("%q matched %d patterns, want 1", query, matches)
			}
		}
	}
	for _, query := range []string{"quests in elwynn forest", "what quests does Test Contact give", "where do i turn in"} {
		for _, pat := range npcQuestsTurnInPatterns {
			if pat.MatchString(query) {
				t.Errorf("turn-in pattern hijacked %q", query)
			}
		}
	}
}

func TestNPCQuestNaturalEvalCollision(t *testing.T) {
	paths, err := filepath.Glob("../../../toolkit/validation/ask-eval-*.csv")
	if err != nil {
		t.Fatal(err)
	}
	patterns := append(append([]*regexp.Regexp(nil), npcQuestsGivenPatterns[3:]...), npcQuestsTurnInPatterns...)
	checked := 0
	for _, path := range paths {
		if filepath.Base(path) == "ask-eval-18-npc-quests.csv" {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		rows, err := r.ReadAll()
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if len(rows) == 0 || rows[0][0] != "query" {
			t.Fatalf("missing query header in %s", path)
		}
		for i, row := range rows[1:] {
			checked++
			for _, pat := range patterns {
				if pat.MatchString(strings.TrimSpace(row[0])) {
					t.Errorf("%s:%d: new NPC quest pattern matches %q", path, i+2, row[0])
				}
			}
		}
	}
	if checked < 365 {
		t.Fatalf("checked only %d existing queries", checked)
	}
	t.Logf("checked %d existing queries for new-pattern collisions", checked)
}
