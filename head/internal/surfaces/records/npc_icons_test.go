package records

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

func npcIconsTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("NPC_ICONS_TEST_PG_DSN")
	if strings.TrimSpace(dsn) == "" {
		t.Skip("NPC_ICONS_TEST_PG_DSN unset; skipping PG npc-icons subtest")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open NPC_ICONS_TEST_PG_DSN pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestNPCIconValidHermetic(t *testing.T) {
	good := NPCIcon{NPCID: 228771, Tier: NPCIconTierPortrait, FDID: 133016}
	good.Hash = npcIconHash(good.NPCID, good.Tier, good.FDID)
	if !npcIconValid(good) {
		t.Fatalf("valid icon rejected: %+v", good)
	}
	badHash := good
	badHash.Hash = npcIconHash(good.NPCID, good.Tier, 999)
	if npcIconValid(badHash) {
		t.Fatalf("corrupt-hash icon accepted: %+v", badHash)
	}
	if m := npcMediaFromLookup(badHash, true); m["icon_tier"] != "none" || m["icon_id"] != int64(0) {
		t.Fatalf("corrupt-hash media = %v, want none/0", m)
	}
	if _, exists := npcMediaFromLookup(badHash, true)["icon_url"]; exists {
		t.Fatalf("corrupt-hash media must not carry icon_url")
	}
	zero := NPCIcon{NPCID: 1, Tier: NPCIconTierFamily, FDID: 0}
	zero.Hash = npcIconHash(zero.NPCID, zero.Tier, zero.FDID)
	if npcIconValid(zero) {
		t.Fatalf("zero-fdid icon accepted")
	}
	badTier := NPCIcon{NPCID: 1, Tier: "other", FDID: 5}
	badTier.Hash = npcIconHash(badTier.NPCID, badTier.Tier, badTier.FDID)
	if npcIconValid(badTier) {
		t.Fatalf("bad-tier icon accepted")
	}
	// Nil pool fail-closed (legacy wrappers use DefaultPool; ensure nil here).
	platform.SetDefaultPool(nil)
	t.Cleanup(func() { platform.SetDefaultPool(nil) })
	if _, ok := LookupNPCIconWithPool(context.Background(), nil, 228771); ok {
		t.Fatalf("nil pool lookup must be false")
	}
	if _, ok := LookupNPCIcon(228771); ok {
		t.Fatalf("legacy nil-default-pool lookup must be false")
	}
	if m := NPCMediaWithPool(context.Background(), nil, 228771); m["icon_id"] != int64(0) || m["icon_tier"] != "none" || m["icon_source"] != "world:eglink" {
		t.Fatalf("nil pool media = %v", m)
	}
	if _, exists := NPCMediaWithPool(context.Background(), nil, 228771)["icon_url"]; exists {
		t.Fatalf("nil pool media must not carry icon_url")
	}
	if p, f, u, ok := NPCIconArtifactCountsWithPool(context.Background(), nil); ok || p != 0 || f != 0 || u != 0 {
		t.Fatalf("nil pool counts = %d/%d/%d/%v, want 0/0/0/false", p, f, u, ok)
	}
}

func TestNPCIconMediaFromLookupHermetic(t *testing.T) {
	good := NPCIcon{NPCID: 228771, Tier: NPCIconTierPortrait, FDID: 133016}
	good.Hash = npcIconHash(good.NPCID, good.Tier, good.FDID)
	m := npcMediaFromLookup(good, true)
	if m["icon_id"] != int64(133016) || m["icon_tier"] != "portrait" || m["icon_url"] != "/icons/133016.png" || m["icon_source"] != "world:eglink" || len(m) != 4 {
		t.Fatalf("media = %v", m)
	}
	none := npcMediaFromLookup(NPCIcon{}, false)
	if none["icon_id"] != int64(0) || none["icon_tier"] != "none" || len(none) != 3 {
		t.Fatalf("none media = %v", none)
	}
	if _, exists := none["icon_url"]; exists {
		t.Fatalf("none media must not carry icon_url: %v", none)
	}
}

func TestNPCIconArtifactIsPinned(t *testing.T) {
	pool := npcIconsTestPool(t)
	ctx := context.Background()
	portrait, family, union, ok := NPCIconArtifactCountsWithPool(ctx, pool)
	if !ok {
		t.Fatalf("PG npc icon counts failed/dropped=%d", NPCIconDroppedWithPool(ctx, pool))
	}
	if NPCIconDroppedWithPool(ctx, pool) != 0 {
		t.Fatalf("validation dropped %d entries", NPCIconDroppedWithPool(ctx, pool))
	}
	if union != 540 || portrait != 34 || family != 506 {
		t.Fatalf("counts = %d/%d/%d, want 34/506/540", portrait, family, union)
	}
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
		ic, ok := LookupNPCIconWithPool(ctx, pool, tc.id)
		if !ok {
			t.Errorf("npc %d missing", tc.id)
			continue
		}
		if ic.Tier != tc.tier || ic.FDID != tc.fdid || ic.Hash != npcIconHash(ic.NPCID, ic.Tier, ic.FDID) {
			t.Errorf("npc %d = %+v, want {%s,%d}", tc.id, ic, tc.tier, tc.fdid)
		}
	}
	if _, ok := LookupNPCIconWithPool(ctx, pool, 1213); ok {
		t.Errorf("npc 1213 must have no held icon")
	}
}

func TestNPCIconIDListPinsPG(t *testing.T) {
	pool := npcIconsTestPool(t)
	ctx := context.Background()
	idsFor := func(tier string) []int {
		t.Helper()
		var rows interface {
			Next() bool
			Scan(...any) error
			Err() error
			Close()
		}
		r, err := pool.Query(ctx, `SELECT npc_id FROM public.pg_npc_icon_entries WHERE origin_key=$1 AND tier=$2 ORDER BY npc_id`, npcIconOriginKey, tier)
		if err != nil {
			t.Fatalf("query ids tier=%s: %v", tier, err)
		}
		rows = r
		defer rows.Close()
		var ids []int
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("scan id: %v", err)
			}
			ids = append(ids, int(id))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return ids
	}
	all := append(idsFor("portrait"), idsFor("family")...)
	if got := sha256IDList(idsFor("portrait")); got != "a666be3614279566faa8bf513f365d6babaf6b8a43edeec928286d7223f898cd" {
		t.Errorf("portrait id-list sha256 = %s", got)
	}
	if got := sha256IDList(idsFor("family")); got != "ff258e29b6ec3ac3b1b6088c292a1c266834490381d9f3ef948842eb37b664ef" {
		t.Errorf("family-only id-list sha256 = %s", got)
	}
	if got := sha256IDList(all); got != "93474b79af057491e6bdb0b3d7aaa59f6178f153cd07a351331c9f8a279d14d9" {
		t.Errorf("union id-list sha256 = %s", got)
	}
}

func TestNPCIconBatchLookupPG(t *testing.T) {
	pool := npcIconsTestPool(t)
	ctx := context.Background()
	got := lookupNPCIconsWithPool(ctx, pool, []int64{228771, 272386, 1213})
	if len(got) != 2 {
		t.Fatalf("batch len = %d, want 2: %v", len(got), got)
	}
	if got[228771].FDID != 133016 || got[228771].Tier != "portrait" {
		t.Errorf("228771 = %+v", got[228771])
	}
	if _, ok := got[1213]; ok {
		t.Errorf("1213 must be absent from batch")
	}
	if ic, ok := lookupNPCIconIDWithPool(ctx, pool, "228771"); !ok || ic.FDID != 133016 {
		t.Errorf("lookupNPCIconIDWithPool 228771 = %+v,%v", ic, ok)
	}
	if _, ok := lookupNPCIconIDWithPool(ctx, pool, "notanint"); ok {
		t.Errorf("bad id must be false")
	}
}

func TestNPCIconDroppedPG(t *testing.T) {
	pool := npcIconsTestPool(t)
	if dropped := NPCIconDroppedWithPool(context.Background(), pool); dropped != 0 {
		t.Fatalf("dropped = %d, want 0", dropped)
	}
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

	if out := renderRow(t, "npc", BrowseItem{ID: "228771", Name: "held", IconID: 133016, IconTier: "portrait"}); !strings.Contains(out, `src="/icons/133016.png"`) {
		t.Errorf("npc held row missing icon tile: %s", out)
	}
	if out := renderRow(t, "npc", BrowseItem{ID: "1213", Name: "unheld"}); strings.Contains(out, "<img") {
		t.Errorf("npc unheld row rendered a tile: %s", out)
	}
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
	pool := npcIconsTestPool(t)
	ctx := context.Background()
	media := NPCMediaWithPool(ctx, pool, 228771)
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

	none := NPCMediaWithPool(ctx, pool, 1213)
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
