package askengine

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func newNPCServicesFakeStore() *memStore {
	return &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"npc": {
				600: {
					Kind: "npc", ID: 600, Name: "Synthetic Vendor", Build: "1.60.1.71619",
					Fields: map[string]any{
						"name": "Synthetic Vendor",
						"service_flags": map[string]any{
							"flags":         []any{"r", "v"},
							"services":      []any{"repair", "vendor"},
							"count":         float64(2),
							"derivation":    "server_npcflag",
							"attribution":   "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
							"source":        "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc",
							"target_build":  "1.60.1.71542",
							"slice_build":   "2026-12-29",
							"source_commit": "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381",
						},
					},
				},
				601: {
					Kind: "npc", ID: 601, Name: "Synthetic Questgiver", Build: "1.60.1.71619",
					Fields: map[string]any{
						"name": "Synthetic Questgiver",
						"service_flags": map[string]any{
							"flags":        []any{"q"},
							"services":     []any{"quest_giver"},
							"count":        float64(1),
							"derivation":   "server_npcflag",
							"attribution":  "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
							"source":       "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc",
							"target_build": "1.60.1.71542",
						},
					},
				},
				602: {
					Kind: "npc", ID: 602, Name: "Synthetic NoFlags", Build: "1.60.1.71619",
					Fields: map[string]any{"name": "Synthetic NoFlags"},
				},
				603: {
					Kind: "npc", ID: 603, Name: "Twin Guard", Build: "1.60.1.71619",
					Fields: map[string]any{"name": "Twin Guard"},
				},
				604: {
					Kind: "npc", ID: 604, Name: "Twin Guard", Build: "1.60.1.71619",
					Fields: map[string]any{"name": "Twin Guard"},
				},
			},
		},
	}
}

func TestNPCServicesAskRoutingAndHonestAbsence(t *testing.T) {
	ctx := context.Background()
	store := newNPCServicesFakeStore()

	type tc struct {
		q          string
		intent     string
		status     string
		reason     string
		entID      int64
		mainHas    []string
		bodyHas    []string
		checkField func(t *testing.T, r Response)
	}
	cases := []tc{
		{
			q: "is Synthetic Vendor a vendor?", intent: intentNPCServicesFlag, status: "answered", entID: 600,
			mainHas: []string{"Yes — recorded as a Vendor", "Synthetic Vendor", "server service-flag data"},
			bodyHas: []string{"server_npcflag", "annot:foreverfraddons", "1.60.1.71542", "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)", "not a player-observed census in Forever"},
			checkField: func(t *testing.T, r Response) {
				if r.Fields["service"] != "vendor" || r.Fields["service_present"] != true || r.Fields["services_total"] != 2 {
					t.Errorf("fields = %v", r.Fields)
				}
				if r.Fields["derivation"] != "server_npcflag" {
					t.Errorf("derivation field = %v, want server_npcflag", r.Fields["derivation"])
				}
			},
		},
		{
			q: "is 600 a repairs?", intent: intentNPCServicesFlag, status: "answered", entID: 600,
			mainHas: []string{"Yes — recorded as a Repairs"},
		},
		{
			q: "is Synthetic Vendor a banker?", intent: intentNPCServicesFlag, status: "partial", reason: "service_flag_not_recorded", entID: 600,
			mainHas: []string{"No Banker flag is recorded", "Synthetic Vendor", "held server service-flag data"},
			bodyHas: []string{"not proof", "incomplete", "server_npcflag"},
			checkField: func(t *testing.T, r Response) {
				if r.Fields["service"] != "banker" || r.Fields["service_present"] != false {
					t.Errorf("fields = %v", r.Fields)
				}
			},
		},
		{
			q: "is Synthetic NoFlags a vendor?", intent: intentNPCServicesFlag, status: "partial", reason: "service_flags_not_recorded", entID: 602,
			mainHas: []string{"No Vendor flag is recorded", "Synthetic NoFlags"},
			bodyHas: []string{"not proof", "incomplete"},
		},
		{
			q: "is Twin Guard a vendor?", intent: intentNPCServicesFlag, status: "ambiguous",
			checkField: func(t *testing.T, r Response) {
				if len(r.Candidates) != 2 {
					t.Errorf("candidates = %+v, want 2", r.Candidates)
				}
			},
		},
		{
			q: "is Nobody Here a vendor?", intent: intentNPCServicesFlag, status: "not_found", reason: "npc_not_found",
		},
		{
			q: "what services does Synthetic Vendor offer?", intent: intentNPCServices, status: "answered", entID: 600,
			mainHas: []string{"Synthetic Vendor", "2 recorded service flag", "Repairs", "Vendor"},
			bodyHas: []string{"annot:foreverfraddons", "server_npcflag", "not a player-observed census in Forever"},
			checkField: func(t *testing.T, r Response) {
				if r.Fields["services_total"] != 2 {
					t.Errorf("services_total = %v, want 2", r.Fields["services_total"])
				}
				entries, _ := r.Fields["services"].([]map[string]any)
				if len(entries) != 2 || entries[0]["code"] != "repair" || entries[1]["code"] != "vendor" {
					t.Errorf("services = %v", r.Fields["services"])
				}
			},
		},
		{
			q: "services of Synthetic Questgiver", intent: intentNPCServices, status: "answered", entID: 601,
			mainHas: []string{"1 recorded service flag", "Quest giver"},
			checkField: func(t *testing.T, r Response) {
				if r.Fields["services_total"] != 1 {
					t.Errorf("services_total = %v, want 1", r.Fields["services_total"])
				}
			},
		},
		{
			q: "services at Synthetic NoFlags", intent: intentNPCServices, status: "partial", reason: "service_flags_not_recorded", entID: 602,
			mainHas: []string{"No server service-flag data is held", "Synthetic NoFlags"},
			bodyHas: []string{"not proof", "incomplete"},
		},
	}
	for _, c := range cases {
		r := Ask(ctx, store, c.q, nil)
		if r.Intent != c.intent || r.Status != c.status || (c.reason != "" && r.Reason != c.reason) {
			t.Errorf("%q: got intent=%s status=%s reason=%s, want %s/%s/%s", c.q, r.Intent, r.Status, r.Reason, c.intent, c.status, c.reason)
			continue
		}
		if c.entID != 0 && (r.Entity == nil || r.Entity.ID != c.entID) {
			t.Errorf("%q: entity = %+v, want npc %d", c.q, r.Entity, c.entID)
		}
		main, body := Headline(r)
		for _, s := range c.mainHas {
			if !strings.Contains(main, s) {
				t.Errorf("%q: main %q missing %q", c.q, main, s)
			}
		}
		for _, s := range c.bodyHas {
			if !strings.Contains(body, s) {
				t.Errorf("%q: body %q missing %q", c.q, body, s)
			}
		}
		if c.checkField != nil {
			c.checkField(t, r)
		}
		// Honest non-absence law: a missing server flag never asserts a flat "No, ... is not a ...".
		if r.Status == "partial" {
			lower := strings.ToLower(main + " " + body)
			for _, banned := range []string{"is not a vendor", "is not a banker", "is not a repair", "no, "} {
				if strings.Contains(lower, banned) {
					t.Errorf("%q: partial answer asserts flat negation %q: main=%q body=%q", c.q, banned, main, body)
				}
			}
		}
		// Zero wowhead strings in any response.
		raw, _ := json.Marshal(r)
		if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
			t.Errorf("%q: response mentions wowhead: %s", c.q, raw)
		}
	}
}

func TestNPCServicesPatternsCollideWithNoExistingEvalQuery(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "toolkit", "validation")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read validation dir: %v", err)
	}
	patterns := append([]*regexp.Regexp{npcServiceFlagPattern}, npcServiceListPatterns...)
	checked := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".csv") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("open %s: %v", e.Name(), err)
		}
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		recs, err := r.ReadAll()
		f.Close()
		if err != nil || len(recs) == 0 {
			continue
		}
		qi := -1
		for i, h := range recs[0] {
			if h == "query" {
				qi = i
				break
			}
		}
		if qi < 0 {
			continue
		}
		for _, row := range recs[1:] {
			if qi >= len(row) {
				continue
			}
			q := row[qi]
			checked++
			for _, re := range patterns {
				if re.MatchString(q) {
					t.Errorf("npc services pattern %s matches existing eval query %q (%s)", re.String(), q, e.Name())
				}
			}
		}
	}
	if checked < 300 {
		t.Fatalf("checked only %d eval queries, want >=300", checked)
	}
	t.Logf("npc services collision gate: %d patterns x %d existing eval queries -> 0 collisions", len(patterns), checked)
}
