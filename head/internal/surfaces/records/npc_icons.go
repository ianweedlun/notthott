package records

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NPCIconTier values for held NPC icons.
const (
	NPCIconTierPortrait = "portrait"
	NPCIconTierFamily   = "family"
	NPCIconTierNone     = "none"
)

const npcIconOriginKey = "derived-npc-icons-eglink"

// NPCIcon is one held NPC icon: the tier and the client icon FDID that resolves
// through the display-only sidecar at /icons/<fdid>.png. Hash is sha256 of the
// canonical line "<npc_id>|<tier>|<fdid>\n" and is verified on lookup so a
// hand-edited or corrupt PG row fails closed instead of rendering a stale pairing.
type NPCIcon struct {
	NPCID int64  `json:"npc_id"`
	Tier  string `json:"tier"`
	FDID  int64  `json:"fdid"`
	Hash  string `json:"sha256"`
}

func npcIconHash(npcID int64, tier string, fdid int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%d\n", npcID, tier, fdid)))
	return hex.EncodeToString(sum[:])
}

func npcIconValid(ic NPCIcon) bool {
	if ic.FDID <= 0 {
		return false
	}
	if ic.Tier != NPCIconTierPortrait && ic.Tier != NPCIconTierFamily {
		return false
	}
	return ic.Hash == npcIconHash(ic.NPCID, ic.Tier, ic.FDID)
}

func npcMediaFromLookup(ic NPCIcon, ok bool) map[string]any {
	if !ok || !npcIconValid(ic) {
		return map[string]any{
			"icon_id":     int64(0),
			"icon_tier":   NPCIconTierNone,
			"icon_source": "world:eglink",
		}
	}
	return map[string]any{
		"icon_id":     ic.FDID,
		"icon_tier":   ic.Tier,
		"icon_source": "world:eglink",
		"icon_url":    fmt.Sprintf("/icons/%d.png", ic.FDID),
	}
}

// LookupNPCIconWithPool queries the PG npc-icons sidecar per ID (PK lookup).
func LookupNPCIconWithPool(ctx context.Context, pool *pgxpool.Pool, npcID int64) (NPCIcon, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	if pool == nil {
		return NPCIcon{}, false
	}
	var ic NPCIcon
	err := pool.QueryRow(ctx, `SELECT npc_id, tier, fdid, sha256 FROM public.pg_npc_icon_entries WHERE origin_key=$1 AND npc_id=$2 LIMIT 1`, npcIconOriginKey, npcID).Scan(&ic.NPCID, &ic.Tier, &ic.FDID, &ic.Hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NPCIcon{}, false
		}
		return NPCIcon{}, false
	}
	if ic.NPCID != npcID || !npcIconValid(ic) {
		return NPCIcon{}, false
	}
	return ic, true
}

// LookupNPCIcon is the legacy wrapper using the process-default pool (nil-safe).
func LookupNPCIcon(npcID int64) (NPCIcon, bool) {
	return LookupNPCIconWithPool(context.Background(), platform.DefaultPool(), npcID)
}

// lookupNPCIconsWithPool batches a page of IDs in one ANY query; the returned
// map is request-local only, never a package cache.
func lookupNPCIconsWithPool(ctx context.Context, pool *pgxpool.Pool, ids []int64) map[int64]NPCIcon {
	out := make(map[int64]NPCIcon)
	if ctx == nil {
		ctx = context.Background()
	}
	if pool == nil || len(ids) == 0 {
		return out
	}
	rows, err := pool.Query(ctx, `SELECT npc_id, tier, fdid, sha256 FROM public.pg_npc_icon_entries WHERE origin_key=$1 AND npc_id = ANY($2)`, npcIconOriginKey, ids)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var ic NPCIcon
		if err := rows.Scan(&ic.NPCID, &ic.Tier, &ic.FDID, &ic.Hash); err != nil {
			continue
		}
		if npcIconValid(ic) {
			out[ic.NPCID] = ic
		}
	}
	return out
}

func npcIconFormatWithPool(ctx context.Context, pool *pgxpool.Pool) (string, bool) {
	if pool == nil {
		return "", false
	}
	var metaText *string
	var metaJSON *string
	err := pool.QueryRow(ctx, `SELECT meta_text, meta_value_json::text FROM public.pg_npc_icon_meta WHERE origin_key=$1 AND meta_key='format' LIMIT 1`, npcIconOriginKey).Scan(&metaText, &metaJSON)
	if err != nil {
		return "", false
	}
	if metaText != nil {
		return *metaText, true
	}
	if metaJSON == nil {
		return "", false
	}
	s := strings.TrimSpace(*metaJSON)
	var quoted string
	if err := json.Unmarshal([]byte(s), &quoted); err == nil {
		return quoted, true
	}
	return s, true
}

// NPCIconArtifactCountsWithPool verifies the sidecar format meta and counts
// valid-tier rows in PG (fail-closed: nil pool/error/bad format -> 0,0,0,false).
func NPCIconArtifactCountsWithPool(ctx context.Context, pool *pgxpool.Pool) (portrait, family, union int, ok bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	if pool == nil {
		return 0, 0, 0, false
	}
	format, found := npcIconFormatWithPool(ctx, pool)
	if !found || format != "npc-icons/v1" {
		return 0, 0, 0, false
	}
	var p, f, u int64
	err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE tier='portrait'), count(*) FILTER (WHERE tier='family'), count(*) FROM public.pg_npc_icon_entries WHERE origin_key=$1 AND fdid > 0 AND tier IN ('portrait','family')`, npcIconOriginKey).Scan(&p, &f, &u)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(p), int(f), int(u), true
}

// NPCIconArtifactCounts is the legacy wrapper using the process-default pool.
func NPCIconArtifactCounts() (portrait, family, union int, ok bool) {
	return NPCIconArtifactCountsWithPool(context.Background(), platform.DefaultPool())
}

// NPCIconDroppedWithPool counts sidecar rows failing validation (diagnostic only).
func NPCIconDroppedWithPool(ctx context.Context, pool *pgxpool.Pool) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if pool == nil {
		return 0
	}
	rows, err := pool.Query(ctx, `SELECT npc_id, tier, fdid, sha256 FROM public.pg_npc_icon_entries WHERE origin_key=$1 ORDER BY npc_id`, npcIconOriginKey)
	if err != nil {
		return 0
	}
	defer rows.Close()
	dropped := 0
	seen := make(map[int64]bool)
	for rows.Next() {
		var ic NPCIcon
		if err := rows.Scan(&ic.NPCID, &ic.Tier, &ic.FDID, &ic.Hash); err != nil {
			dropped++
			continue
		}
		if seen[ic.NPCID] || !npcIconValid(ic) {
			dropped++
			continue
		}
		seen[ic.NPCID] = true
	}
	return dropped
}

// NPCIconDropped is the legacy wrapper using the process-default pool.
func NPCIconDropped() int {
	return NPCIconDroppedWithPool(context.Background(), platform.DefaultPool())
}

func npcIconTitle(tier string) string {
	if tier == NPCIconTierPortrait {
		return "portrait icon · world:eglink build 1.60.1.71542 · CreatureDisplayInfo.PortraitTextureFileDataID"
	}
	return "family icon · world:eglink build 1.60.1.71542 · CreatureFamily.IconFileID"
}

// lookupNPCIconIDWithPool parses a browse row id and returns its held icon, if any.
func lookupNPCIconIDWithPool(ctx context.Context, pool *pgxpool.Pool, raw string) (NPCIcon, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return NPCIcon{}, false
	}
	return LookupNPCIconWithPool(ctx, pool, id)
}

// lookupNPCIconID is the legacy wrapper using the process-default pool.
func lookupNPCIconID(raw string) (NPCIcon, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return NPCIcon{}, false
	}
	return LookupNPCIcon(id)
}

// NPCMediaWithPool is the additive /api/v1/npcs/{id} media object (Slice A).
func NPCMediaWithPool(ctx context.Context, pool *pgxpool.Pool, npcID int64) map[string]any {
	ic, ok := LookupNPCIconWithPool(ctx, pool, npcID)
	return npcMediaFromLookup(ic, ok)
}

// NPCMedia is the legacy wrapper using the process-default pool.
func NPCMedia(npcID int64) map[string]any {
	return NPCMediaWithPool(context.Background(), platform.DefaultPool(), npcID)
}
