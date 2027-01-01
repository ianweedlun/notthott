package pgforeverdbcore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func syntheticDocJSON() string {
	return `{
  "meta": {
    "hash": "` + ExpectedDataHash + `",
    "build": "` + ExpectedMetaBuild + `",
    "counts": {"quest": 5, "obj": 4, "npc": 3},
    "sourceList": [
      {"name": "questie", "licence": "GPL-3.0 (see LICENSE-DATA.txt)", "repo": "Questie/QuestieDB"},
      {"name": "pfquest", "licence": "MIT", "repo": "shagu/pfQuest"}
    ]
  },
  "quest": {
    "421": ["Prove Your Worth", 11, 9],
    "422": ["", -1, 1.5],
    "423": "not-an-array",
    "badid": ["Bad Key", 1, 1],
    "0424": ["Leading Zero", 5, 3]
  },
  "obj": {
    "4": ["Old Lion Statue"],
    "5": [""],
    "6": [null],
    "7": []
  },
  "npc": {
    "3": ["Flesh Eater", null, 24, 25, 0],
    "19": ["", null, 0, 20, 1],
    "20": ["Short Tuple", "NPC", 5]
  }
}`
}

func decodeSynthetic(t *testing.T) *coreDoc {
	t.Helper()
	doc, err := decodeCoreDoc([]byte(syntheticDocJSON()), false)
	if err != nil {
		t.Fatalf("decodeCoreDoc: %v", err)
	}
	return doc
}

func TestBuildVaultAndParseSkips(t *testing.T) {
	doc := decodeSynthetic(t)
	recs, stats, err := buildVaultFromDoc(doc)
	if err != nil {
		t.Fatalf("buildVaultFromDoc: %v", err)
	}
	// quest 421, 422 (423 bad tuple, badid key, 0424 non-canonical skipped);
	// obj 4, 5, 6 (7 short); npc 3, 19 (20 short) -> 2+3+2 = 7 records.
	if len(recs) != 7 {
		t.Fatalf("records = %d, want 7", len(recs))
	}
	if stats.SkippedMalformedRows != 5 {
		t.Fatalf("SkippedMalformedRows = %d, want 5", stats.SkippedMalformedRows)
	}
	wantInvalid := map[string]int64{
		"quest.title": 1, "quest.level": 1, "quest.min_level": 1,
		"object.name": 2, "npc.name": 1, "npc.level": 1,
	}
	for k, w := range wantInvalid {
		if stats.InvalidValues[k] != w {
			t.Errorf("InvalidValues[%q] = %d, want %d", k, stats.InvalidValues[k], w)
		}
	}
	// Re-decode deterministically -> identical VaultDigest.
	recs2, _, err := buildVaultFromDoc(decodeSynthetic(t))
	if err != nil || VaultDigest(recs) != VaultDigest(recs2) {
		t.Fatalf("vault digest not deterministic: %v", err)
	}
}

func TestDecodeCoreDocGates(t *testing.T) {
	badHash := strings.Replace(syntheticDocJSON(), ExpectedDataHash, "deadbeef", 1)
	if _, err := decodeCoreDoc([]byte(badHash), false); err == nil {
		t.Fatal("expected meta.hash mismatch error")
	}
	badBuild := strings.Replace(syntheticDocJSON(), ExpectedMetaBuild, "1999-01-01", 1)
	if _, err := decodeCoreDoc([]byte(badBuild), false); err == nil {
		t.Fatal("expected meta.build mismatch error")
	}
	badCounts := strings.Replace(syntheticDocJSON(), `"quest": 5`, `"quest": 6`, 1)
	if _, err := decodeCoreDoc([]byte(badCounts), false); err == nil {
		t.Fatal("expected meta.counts mismatch error")
	}
	if _, err := decodeCoreDoc([]byte(syntheticDocJSON()), true); err == nil {
		t.Fatal("expected pinned row count mismatch under enforcePinnedCounts")
	}
}

func TestVerifyArtifactPinFailsClosedBeforeDecode(t *testing.T) {
	p := filepath.Join(t.TempDir(), "forever.json.gz")
	if err := os.WriteFile(p, []byte("not even gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyArtifactPin(p); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("want sha256 mismatch, got %v", err)
	}
	if _, err := PrepareLicenseEvidence(p); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("PrepareLicenseEvidence want sha256 mismatch, got %v", err)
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
	if sha != PinnedSHA256 || len(recs) != 34032 || stats.SkippedMalformedRows != 0 {
		t.Fatalf("sha=%s recs=%d malformed=%d", sha, len(recs), stats.SkippedMalformedRows)
	}
	ev, err := PrepareLicenseEvidence(DefaultArtifact)
	if err != nil || len(ev) != 2 {
		t.Fatalf("PrepareLicenseEvidence: %v ev=%d", err, len(ev))
	}
	if ev[0].Excerpt != AttributionText || !strings.Contains(ev[1].Excerpt, `"licence"`) {
		t.Fatalf("unexpected evidence excerpts: %q / %.80q", ev[0].Excerpt, ev[1].Excerpt)
	}
}
