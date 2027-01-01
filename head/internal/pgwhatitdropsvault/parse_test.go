package pgwhatitdropsvault

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func syntheticFiles() map[string][]byte {
	files := map[string][]byte{}
	for _, rel := range RelFiles() {
		files[rel] = nil
	}
	files[RelFiles()[0]] = []byte("m[475]=12\nd[475]={1, 19, 2.5}\nd[476]={0}\nm[476]=3\nd[999]={bad}\ne[475]={5, 19}\n")
	files[RelFiles()[1]] = []byte("d[475]={2, 19, 1.5, 20, 0}\n")
	return files
}

func TestParseRawDropRecordsSynthetic(t *testing.T) {
	recs, err := ParseRawDropRecords(syntheticFiles())
	if err != nil {
		t.Fatal(err)
	}
	// e[] creates no record; unparseable d[] is skipped.
	if len(recs) != 3 {
		t.Fatalf("len(recs)=%d want 3: %+v", len(recs), recs)
	}
	ek := RelFiles()[0]
	if recs[0].Kind != "whatitdrops_npc_drops" || recs[0].Key != "475:"+ek {
		t.Errorf("recs[0]=%+v", recs[0])
	}
	if recs[0].Payload["npc_id"] != int64(475) || recs[0].Payload["measured_corpses"] != int64(12) {
		t.Errorf("recs[0] payload=%v", recs[0].Payload)
	}
	vals, _ := recs[0].Payload["values"].([]float64)
	if len(vals) != 3 || vals[0] != 1 || vals[2] != 2.5 {
		t.Errorf("recs[0] values=%v", vals)
	}
	// m[] after the d[] line still counts (whole-file scan first).
	if recs[1].Payload["measured_corpses"] != int64(3) {
		t.Errorf("recs[1] measured=%v want 3", recs[1].Payload["measured_corpses"])
	}
	// Second file, missing measured -> 0.
	if recs[2].Key != "475:"+RelFiles()[1] || recs[2].Payload["measured_corpses"] != int64(0) {
		t.Errorf("recs[2]=%+v", recs[2])
	}
	// Exact JSON + sha as sourcedbload computes them.
	payload, sha := EncodeRecordPayload(recs[0].Payload)
	wantJSON := `{"file":"` + ek + `","measured_corpses":12,"npc_id":475,"values":[1,19,2.5]}`
	if payload != wantJSON {
		t.Errorf("payload=%s want %s", payload, wantJSON)
	}
	sum := sha256.Sum256([]byte(wantJSON))
	if sha != hex.EncodeToString(sum[:]) {
		t.Errorf("sha=%s", sha)
	}
}

func TestComputeFileDigestOrder(t *testing.T) {
	files := syntheticFiles()
	h := sha256.New()
	for _, rel := range RelFiles() {
		h.Write(files[rel])
	}
	if got, want := ComputeFileDigest(files), hex.EncodeToString(h.Sum(nil)); got != want {
		t.Errorf("digest=%s want %s", got, want)
	}
	if len(RelFiles()) != 5 || FilesOrder()[4] != "WhatItDrops_Outland/WhatItDrops_Outland_Vanilla.lua" {
		t.Errorf("files=%v", RelFiles())
	}
}

func TestParseRawDropRecordsEmpty(t *testing.T) {
	recs, err := ParseRawDropRecords(map[string][]byte{})
	if err != nil || len(recs) != 0 {
		t.Errorf("recs=%v err=%v", recs, err)
	}
}
