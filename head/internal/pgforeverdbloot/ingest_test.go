package pgforeverdbloot

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func syntheticLootDocJSON() string {
	return `{
  "meta": {
    "hash": "` + ExpectedDataHash + `",
    "build": "` + ExpectedMetaBuild + `",
    "counts": {"drop": 3, "odrop": 2, "idrop": 2, "qrw": 4, "qg": 3, "qe": 2},
    "sourceList": [
      {"name": "droptables", "licence": "CC BY-SA 4.0 (data; includes Blackthornes Farmer MIT, EG Link CC BY 4.0, Everloot CC BY-SA 4.0)", "repo": "valcheffnet/DropTables"},
      {"name": "questie", "licence": "GPL-3.0 (see LICENSE-DATA.txt)", "repo": "Questie/QuestieDB"}
    ]
  },
  "drop": {
    "45": [[5623, 2], [475, 0], [476, -1]],
    "117": [[478, 5000]],
    "badkey": [[1, 5]]
  },
  "odrop": {
    "38": [[2846, 143], [2847, 0]],
    "39": []
  },
  "idrop": {
    "422": [[16882, 5]],
    "423": [[16883, 0]]
  },
  "qrw": {
    "7787": [0, 99500, null, [19019]],
    "5": [2000, 1200, [10, 20], [30, [31, 3]]],
    "6": [-1, 0, [], []],
    "7": "not-a-4-tuple"
  },
  "qg": {
    "5": ["c288", "o123", "c288"],
    "6": ["c823"],
    "7": ["o456"]
  },
  "qe": {
    "2": ["c12696", "o77"],
    "3": ["c272"]
  }
}`
}

func writeSyntheticGz(t *testing.T, raw string) (string, string) {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "forever.json.gz")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p, SHA256Hex(buf.Bytes())
}

func TestLoadVaultFixtureAndParseStats(t *testing.T) {
	p, sha := writeSyntheticGz(t, syntheticLootDocJSON())
	recs, stats, gotSHA, err := LoadVaultWithPin(p, sha, false)
	if err != nil {
		t.Fatalf("LoadVaultWithPin: %v", err)
	}
	if gotSHA != sha {
		t.Fatalf("sha=%s want %s", gotSHA, sha)
	}
	// drop: 2 valid keys, odrop: 2, idrop: 2, qrw: 3 (7 malformed), qg: 3, qe: 2 = 14 records.
	if len(recs) != 14 {
		t.Fatalf("records = %d, want 14", len(recs))
	}
	if stats.SkippedMalformedRows != 2 {
		t.Fatalf("SkippedMalformedRows = %d, want 2 (drop badkey + qrw 7)", stats.SkippedMalformedRows)
	}
	if stats.NonPositiveChance["drop"] != 2 || stats.NonPositiveChance["odrop"] != 1 || stats.NonPositiveChance["idrop"] != 1 {
		t.Fatalf("NonPositiveChance = %v", stats.NonPositiveChance)
	}
	if stats.NonCreaturePrefixRefs["qg.o"] != 2 || stats.NonCreaturePrefixRefs["qe.o"] != 1 {
		t.Fatalf("NonCreaturePrefixRefs = %v", stats.NonCreaturePrefixRefs)
	}
	// Raw zero-chance and 'o' refs must still be present verbatim in Vault payloads.
	foundRawZero := false
	for _, r := range recs {
		if r.RecordKind == RecordKindDrop && r.RecordKey == "45" && strings.Contains(r.Payload, "[475,0]") {
			foundRawZero = true
		}
	}
	if !foundRawZero {
		t.Fatal("Vault drop record 45 did not preserve raw ch=0 pair")
	}
	vc := VaultCountsFromRecords(recs)
	wantVC := map[string]int{RecordKindDrop: 2, RecordKindOdrop: 2, RecordKindIdrop: 2, RecordKindQrw: 3, RecordKindQg: 3, RecordKindQe: 2}
	for k, w := range wantVC {
		if vc[k] != w {
			t.Errorf("VaultCounts[%s]=%d want %d", k, vc[k], w)
		}
	}
}

func TestDecodeLootDocGatesAndPin(t *testing.T) {
	if _, err := decodeLootDoc([]byte(strings.Replace(syntheticLootDocJSON(), ExpectedDataHash, "deadbeef", 1)), false); err == nil {
		t.Fatal("expected meta.hash mismatch error")
	}
	if _, err := decodeLootDoc([]byte(strings.Replace(syntheticLootDocJSON(), ExpectedMetaBuild, "1999-01-01", 1)), false); err == nil {
		t.Fatal("expected meta.build mismatch error")
	}
	if _, err := decodeLootDoc([]byte(strings.Replace(syntheticLootDocJSON(), `"drop": 3`, `"drop": 4`, 1)), false); err == nil {
		t.Fatal("expected meta.counts mismatch error")
	}
	if _, err := decodeLootDoc([]byte(syntheticLootDocJSON()), true); err == nil {
		t.Fatal("expected pinned row count mismatch under enforcePinnedCounts=true")
	}
	p := filepath.Join(t.TempDir(), "forever.json.gz")
	if err := os.WriteFile(p, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyArtifactPin(p, PinnedSHA256); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("want sha256 mismatch, got %v", err)
	}
	if _, err := PrepareLicenseEvidence(p, PinnedSHA256, true); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("PrepareLicenseEvidence want sha256 mismatch, got %v", err)
	}
}

func TestPrepareLicenseEvidenceShapeAndAttribution(t *testing.T) {
	p, sha := writeSyntheticGz(t, syntheticLootDocJSON())
	ev, err := PrepareLicenseEvidence(p, sha, false)
	if err != nil {
		t.Fatalf("PrepareLicenseEvidence: %v", err)
	}
	if len(ev) != 3 {
		t.Fatalf("evidence rows = %d, want 3", len(ev))
	}
	for i, e := range ev {
		if e.OriginKey != OriginKey || e.ArtifactLabel == "" || e.ArtifactSHA256 == "" {
			t.Fatalf("evidence row %d missing key/label/sha: %+v", i, e)
		}
		if e.Excerpt == "" || e.RepoURL == "" || e.GitCommit != SourceCommit || e.BuildPin != ClientBuild {
			t.Fatalf("evidence row %d incomplete provenance: %+v", i, e)
		}
	}
	if ev[0].Excerpt != "Data from ForeverDB.net (https://foreverdb.net)" {
		t.Fatalf("snapshot attribution = %q", ev[0].Excerpt)
	}
	if !strings.Contains(ev[1].FullText, `"licence"`) || !strings.Contains(ev[1].FullText, "CC BY-SA 4.0") {
		t.Fatalf("component licence JSON missing verbatim licences: %s", ev[1].FullText)
	}
	if ev[2].Excerpt != "Drop Tables contributors, https://github.com/valcheffnet/DropTables" {
		t.Fatalf("Drop Tables verbatim attribution = %q", ev[2].Excerpt)
	}
	if OriginFamily != "foreverdb" || TrustTier != "community_measured" || LicenseSPDX != "GPL-3.0" || OriginKey != "foreverdb-loot-quests" {
		t.Fatalf("origin constants unexpected: key=%s family=%s tier=%s lic=%s", OriginKey, OriginFamily, TrustTier, LicenseSPDX)
	}
}

func TestPinnedArtifactSmokeIfPresent(t *testing.T) {
	if _, err := os.Stat(DefaultArtifact); err != nil {
		t.Skip("pinned ForeverDB artifact not present")
	}
	recs, stats, sha, err := LoadVault(DefaultArtifact)
	if err != nil {
		t.Fatalf("LoadVault: %v", err)
	}
	if sha != PinnedSHA256 || len(recs) != ExpectedTotalRecs || stats.SkippedMalformedRows != 0 {
		t.Fatalf("sha=%s recs=%d malformed=%d", sha, len(recs), stats.SkippedMalformedRows)
	}
	vc := VaultCountsFromRecords(recs)
	if vc[RecordKindDrop] != 11334 || vc[RecordKindOdrop] != 3788 || vc[RecordKindIdrop] != 2766 || vc[RecordKindQrw] != 4236 || vc[RecordKindQg] != 5734 || vc[RecordKindQe] != 6105 {
		t.Fatalf("real vault_counts mismatch: %v", vc)
	}
	// Verify no non-scalar entries exist in real qrw choices/fixed (checked during design).
	for _, r := range recs {
		if r.RecordKind != RecordKindQrw {
			continue
		}
		m := map[string]any{}
		dec := json.NewDecoder(strings.NewReader(r.Payload))
		dec.UseNumber()
		if err := dec.Decode(&m); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"choices", "fixed"} {
			arr, _ := m[k].([]any)
			for _, el := range arr {
				if _, ok := intStrict(el); !ok {
					t.Fatalf("unexpected non-scalar qrw %s entry %v in %s", k, el, r.RecordKey)
				}
			}
		}
	}
}
