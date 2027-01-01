package pgforeverdbloot

import (
	"bytes"
	"encoding/json"
	"testing"
)

func recordsToVaultRows(t *testing.T, recs []EncodedRecord) []VaultRow {
	t.Helper()
	out := make([]VaultRow, 0, len(recs))
	for _, r := range recs {
		dec := json.NewDecoder(bytes.NewReader([]byte(r.Payload)))
		dec.UseNumber()
		m := map[string]any{}
		if err := dec.Decode(&m); err != nil {
			t.Fatal(err)
		}
		out = append(out, VaultRow{OriginKey: OriginKey, RecordKind: r.RecordKind, RecordKey: r.RecordKey, Payload: m})
	}
	return out
}

func TestCreatureNPCIDAndRewardEntry(t *testing.T) {
	if n, ok := creatureNPCID("c288"); !ok || n != 288 {
		t.Fatalf("creatureNPCID(c288) = %d,%v want 288,true", n, ok)
	}
	for _, bad := range []string{"o288", "288", "c", "c012", "c-5", "c1.5"} {
		if _, ok := creatureNPCID(bad); ok {
			t.Errorf("creatureNPCID(%q) unexpectedly ok", bad)
		}
	}
	if id, cnt, ok := rewardEntry(json.Number("19019")); !ok || id != 19019 || cnt != 1 {
		t.Fatalf("bare reward = %d,%d,%v", id, cnt, ok)
	}
	if id, cnt, ok := rewardEntry([]any{json.Number("31"), json.Number("3")}); !ok || id != 31 || cnt != 3 {
		t.Fatalf("tuple reward = %d,%d,%v", id, cnt, ok)
	}
}

func TestBuildAssertionsMappingFilteringDeterminism(t *testing.T) {
	p, sha := writeSyntheticGz(t, syntheticLootDocJSON())
	recs, _, _, err := LoadVaultWithPin(p, sha, false)
	if err != nil {
		t.Fatal(err)
	}
	rows := recordsToVaultRows(t, recs)
	entitySet := map[string]bool{
		"item:45": true, "item:117": true, "npc:5623": true,
		// npc 475 (ch=0) and 476 (ch=-1) omitted from Ledger regardless of entity presence;
		// npc 476 not needed. item 20 / item 30 present, item 31 present.
		"item:10": true, "item:20": true, "item:30": true, "item:31": true,
		"npc:475": true, "npc:476": true,
		"quest:7787": true, "quest:5": true, "quest:6": true,
		"item:19019": true, "npc:288": true, "npc:823": true,
		// item:117 exists, drop from npc 478 missing npc entity -> skip.
	}
	got, missing := BuildAssertions(rows, entitySet)
	got2, _ := BuildAssertions(rows, entitySet)
	if AssertionDigest(got) != AssertionDigest(got2) {
		t.Fatal("BuildAssertions not deterministic across runs")
	}

	byKey := map[string]string{}
	for _, a := range got {
		if a.OriginKey != OriginKey || a.Layer != "community:foreverdb" || a.Rank != "preferred" || a.TargetBuild != ClientBuild {
			t.Fatalf("bad assertion metadata: %+v", a)
		}
		k := a.Kind + ":" + a.EntityID + ":" + a.Property + ":" + string(a.ValueJSON)
		byKey[k] = string(a.ValueJSON)
	}

	// drop 45: only npc 5623 ch=2 (ch=0 and ch=-1 skipped); item 117 npc 478 skipped missing npc.
	wantPresent := []string{
		`item_source:45:drop_rate:{"npc_id":5623,"chance_per_10000":2}`,
		`quest:7787:item_reward:{"id":19019,"kind":"item","count":1}`,
		`quest:7787:xp:99500`,
		`quest:5:money:2000`,
		`quest:5:xp:1200`,
		`quest:5:item_reward:{"id":10,"kind":"choice","count":1}`,
		`quest:5:item_reward:{"id":20,"kind":"choice","count":1}`,
		`quest:5:item_reward:{"id":30,"kind":"item","count":1}`,
		`quest:5:item_reward:{"id":31,"kind":"item","count":3}`,
		`quest:5:giver:{"id":288,"kind":"npc"}`,
		`quest:6:giver:{"id":823,"kind":"npc"}`,
	}
	for _, k := range wantPresent {
		if byKey[k] == "" {
			t.Errorf("missing expected assertion %s (all: %v)", k, byKey)
		}
	}
	// giver c288 duplicated in qg["5"] must dedupe to 1 row.
	giverCount := int64(0)
	for _, a := range got {
		if a.Kind == "quest" && a.EntityID == "5" && a.Property == PropertyGiver {
			giverCount++
		}
	}
	if giverCount != 1 {
		t.Fatalf("giver rows for quest 5 = %d, want 1 (deduped)", giverCount)
	}

	if missing["item_source.drop_rate"] != 1 { // npc 478 missing on item 117
		t.Errorf("item_source.drop_rate missing skips = %d, want 1 (%v)", missing["item_source.drop_rate"], missing)
	}
	if missing["quest.giver"] != 0 { // npc 823 present, o-prefixed skipped separately
		t.Errorf("quest.giver missing skips = %d, want 0", missing["quest.giver"])
	}

	// Thunderfury 7787 + overlap check: canonical already has 19019 on 7787.
	canonIdx := CanonicalRewardIndex(map[string][]byte{
		"7787": []byte(`[{"id": 19019, "kind": "item", "count": 1}]`),
	})
	rep := ComputeOverlap(got, canonIdx)
	if !rep.Thunderfury7787Included || rep.ItemRewardExisting != 1 || rep.ItemRewardNew != 4 {
		t.Fatalf("overlap report = %+v (want existing=1 new=4 thunderfury=true)", rep)
	}
}

func TestCompareWhatItDrops(t *testing.T) {
	plan := []AssertionOut{
		{Kind: "item_source", EntityID: "45", Property: PropertyDropRate, ValueJSON: []byte(`{"npc_id":5623,"chance_per_10000":2}`)},
		{Kind: "item_source", EntityID: "45", Property: PropertyDropRate, ValueJSON: []byte(`{"npc_id":475,"chance_per_10000":50}`)},
	}
	wid := []WhatItDropsPair{
		{ItemID: "45", NpcID: 5623, ChancePer10000: 2},
		{ItemID: "45", NpcID: 475, ChancePer10000: 60},
		{ItemID: "45", NpcID: 999, ChancePer10000: 10},
	}
	rep := CompareWhatItDrops(plan, wid, []string{"45"})
	if rep.CorroboratingPairs != 1 || rep.ConflictingChancePairs != 1 || rep.WhatItDropsOnlyPairs != 1 {
		t.Fatalf("CompareWhatItDrops = %+v", rep)
	}
}

func TestWriteInterlocksAndCanonicalGuard(t *testing.T) {
	for _, fn := range []func(string, bool, bool, string) error{AllowIngestWrite, AllowRunWrite} {
		if err := fn(ProdDBName, false, false, ""); err != nil {
			t.Fatalf("dry-run must never be blocked: %v", err)
		}
		if err := fn("scratch_db", true, false, ""); err != nil {
			t.Fatalf("non-prod apply must be allowed: %v", err)
		}
		if err := fn(ProdDBName, true, true, ""); err == nil {
			t.Fatal("prod apply without --confirm-db must fail")
		}
		if err := fn(ProdDBName, true, false, ProdDBName); err == nil {
			t.Fatal("prod apply without prod flag must fail")
		}
		if err := fn(ProdDBName, true, true, ProdDBName); err != nil {
			t.Fatalf("full prod interlock should pass: %v", err)
		}
	}
	a := CanonicalState{ReproHash: "abc", Statements: 10, Qualifiers: 2, Entities: 5}
	if err := CheckCanonicalUnchanged(a, a); err != nil {
		t.Fatal(err)
	}
	b := a
	b.Statements++
	if err := CheckCanonicalUnchanged(a, b); err == nil {
		t.Fatal("changed canonical statement count must fail")
	}
}
