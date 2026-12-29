package records

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestNPCIconArtifactIsPinned guards the committed Slice A artifact: 540 ids
// (34 portrait / 506 family), the brief's three id-list sha256 pins, per-entry
// hashes, no names/art, and the named spot-checks (including the single 237293
// extraction case). It fails closed if the artifact drifts from the oracle.
func TestNPCIconArtifactIsPinned(t *testing.T) {
	portrait, family, union, ok := NPCIconArtifactCounts()
	if !ok {
		t.Fatalf("npc_icons.json failed to load/validate (dropped=%d)", NPCIconDropped())
	}
	if NPCIconDropped() != 0 {
		t.Fatalf("artifact validation dropped %d entries", NPCIconDropped())
	}
	if union != 540 || portrait != 34 || family != 506 {
		t.Fatalf("artifact counts = %d/%d/%d, want 34/506/540", portrait, family, union)
	}

	// The brief's id-list pins (sorted ids, one per line + trailing newline).
	if got := sha256IDList(filteredIDs(t, "portrait")); got != "a666be3614279566faa8bf513f365d6babaf6b8a43edeec928286d7223f898cd" {
		t.Errorf("portrait id-list sha256 = %s", got)
	}
	if got := sha256IDList(filteredIDs(t, "family")); got != "ff258e29b6ec3ac3b1b6088c292a1c266834490381d9f3ef948842eb37b664ef" {
		t.Errorf("family-only id-list sha256 = %s", got)
	}
	if got := sha256IDList(allIDs(t)); got != "93474b79af057491e6bdb0b3d7aaa59f6178f153cd07a351331c9f8a279d14d9" {
		t.Errorf("union id-list sha256 = %s", got)
	}

	// Spot checks named by the brief, including the one-extraction FDID.
	for _, tc := range []struct {
		id   int64
		tier string
		fdid int64
	}{
		{228771, "portrait", 133016},
		{250783, "portrait", 237293},
		{250819, "portrait", 237293},
		{272386, "family", 132190},
		{30, "family", 132196},
	} {
		ic, ok := LookupNPCIcon(tc.id)
		if !ok {
			t.Errorf("npc %d missing from artifact", tc.id)
			continue
		}
		if ic.Tier != tc.tier || ic.FDID != tc.fdid {
			t.Errorf("npc %d = {%s,%d}, want {%s,%d}", tc.id, ic.Tier, ic.FDID, tc.tier, tc.fdid)
		}
	}
	if _, ok := LookupNPCIcon(1213); ok {
		t.Errorf("npc 1213 must have no held icon (placeholder), got a tile")
	}

	// No names, no art: entries carry only npc_id/tier/fdid/sha256.
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(npcIconsArtifact, &raw); err != nil {
		t.Fatalf("unmarshal artifact: %v", err)
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(raw["entries"], &entries); err != nil {
		t.Fatalf("unmarshal entries: %v", err)
	}
	for _, e := range entries {
		for _, key := range []string{"name", "icon_url", "png"} {
			if _, exists := e[key]; exists {
				t.Errorf("artifact entry carries %q (no names/art in git)", key)
			}
		}
	}
}

func mustEntries(t *testing.T) []NPCIcon {
	t.Helper()
	var doc struct {
		Entries []NPCIcon `json:"entries"`
	}
	if err := json.Unmarshal(npcIconsArtifact, &doc); err != nil {
		t.Fatalf("unmarshal artifact: %v", err)
	}
	return doc.Entries
}

func filteredIDs(t *testing.T, tier string) []int {
	t.Helper()
	ids := make([]int, 0, len(mustEntries(t)))
	for _, ic := range mustEntries(t) {
		if ic.Tier == tier {
			ids = append(ids, int(ic.NPCID))
		}
	}
	return ids
}

func allIDs(t *testing.T) []int {
	t.Helper()
	ids := make([]int, 0, len(mustEntries(t)))
	for _, ic := range mustEntries(t) {
		ids = append(ids, int(ic.NPCID))
	}
	return ids
}

func sha256IDList(ids []int) string {
	sorted := append([]int(nil), ids...)
	sort.Ints(sorted)
	var b strings.Builder
	for _, id := range sorted {
		b.WriteString(strconv.Itoa(id))
		b.WriteString("\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func TestNpcIconTileRendersOnlyWithFDID(t *testing.T) {
	var buf bytes.Buffer
	if err := NpcIconTile(0, NPCIconTierNone, "Godric Rothgar").Render(context.Background(), &buf); err != nil {
		t.Fatalf("render zero: %v", err)
	}
	if strings.Contains(buf.String(), "<img") {
		t.Fatalf("zero FDID rendered an <img> (OD-3 says no tile): %s", buf.String())
	}

	buf.Reset()
	if err := NpcIconTile(133016, NPCIconTierPortrait, "Electromantic Resonance Transducer").Render(context.Background(), &buf); err != nil {
		t.Fatalf("render portrait: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		`src="/icons/133016.png"`,
		`alt="Electromantic Resonance Transducer"`,
		`data-icon-tier="portrait"`,
		"world:eglink build 1.60.1.71542",
		"CreatureDisplayInfo.PortraitTextureFileDataID",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("portrait tile missing %q", want)
		}
	}
	if strings.Contains(out, "CreatureFamily.IconFileID") {
		t.Errorf("portrait tile mislabelled as family")
	}

	buf.Reset()
	if err := NpcIconTile(132190, NPCIconTierFamily, "family npc").Render(context.Background(), &buf); err != nil {
		t.Fatalf("render family: %v", err)
	}
	out = buf.String()
	for _, want := range []string{`src="/icons/132190.png"`, "CreatureFamily.IconFileID", "family icon"} {
		if !strings.Contains(out, want) {
			t.Errorf("family tile missing %q", want)
		}
	}
	if strings.Contains(out, "CreatureDisplayInfo.PortraitTextureFileDataID") {
		t.Errorf("family tile mislabelled as portrait")
	}
}

func TestBrowseIconDispatchesPerKind(t *testing.T) {
	renderRow := func(t *testing.T, kind string, item BrowseItem) string {
		t.Helper()
		var buf bytes.Buffer
		vm := BrowseViewModel{Meta: kindMeta{Kind: kind}}
		if err := BrowseIcon(vm, item).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render %s: %v", kind, err)
		}
		return buf.String()
	}

	// NPC: icon when held, no tile when not (OD-3).
	if out := renderRow(t, "npc", BrowseItem{ID: "228771", Name: "held", IconID: 133016, IconTier: "portrait"}); !strings.Contains(out, `src="/icons/133016.png"`) {
		t.Errorf("npc held row missing icon tile: %s", out)
	}
	if out := renderRow(t, "npc", BrowseItem{ID: "1213", Name: "unheld"}); strings.Contains(out, "<img") {
		t.Errorf("npc unheld row rendered a tile: %s", out)
	}

	// Non-npc: the shared IconTile behavior is untouched (0 => nothing, >0 => img).
	if out := renderRow(t, "item", BrowseItem{ID: "1", Name: "x", IconID: 0}); strings.Contains(out, "<img") {
		t.Errorf("item zero icon rendered a tile: %s", out)
	}
	if out := renderRow(t, "item", BrowseItem{ID: "1", Name: "x", IconID: 133016}); !strings.Contains(out, `src="/icons/133016.png"`) {
		t.Errorf("item held row missing shared tile: %s", out)
	}
	if out := renderRow(t, "quest", BrowseItem{ID: "1", Name: "x", IconID: 133016}); !strings.Contains(out, `src="/icons/133016.png"`) {
		t.Errorf("quest held row missing shared tile: %s", out)
	}
}

func TestNPCMediaAdditiveAndHonest(t *testing.T) {
	media := NPCMedia(228771)
	if media["icon_id"] != int64(133016) || media["icon_tier"] != "portrait" {
		t.Errorf("npc 228771 media = %v", media)
	}
	if media["icon_url"] != "/icons/133016.png" {
		t.Errorf("npc 228771 icon_url = %v", media["icon_url"])
	}
	if media["icon_source"] != "world:eglink" {
		t.Errorf("npc 228771 icon_source = %v", media["icon_source"])
	}
	if len(media) != 4 {
		t.Errorf("npc 228771 media keys = %d, want 4 (icon_id/icon_tier/icon_source/icon_url)", len(media))
	}

	none := NPCMedia(1213)
	if none["icon_id"] != int64(0) || none["icon_tier"] != "none" {
		t.Errorf("npc 1213 media = %v, want zero state", none)
	}
	if _, exists := none["icon_url"]; exists {
		t.Errorf("npc 1213 media must not carry an icon URL: %v", none)
	}
	if len(none) != 3 {
		t.Errorf("npc 1213 media keys = %d, want 3", len(none))
	}
}
