package records

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// Shared item diff badge / verdict mapping used by BOTH the HTML /items browse
// and detail pages and the JSON /api/v1/items list so page and API verdict
// sequences agree by construction.
//
// Source of truth: ONLY the PG pg_diff_entity sidecar (never pg_diff_table)
// at origin_key 'artifact-diff-forever-vs-era'. Every lookup runs one batched
// pgx query for the page's IDs (plus one small pg_diff_meta read) and keeps
// NO package-level memo caches (D1). ItemDiffDBPath is retained only for the
// DiffID stem and artifact-path callers.

const (
	ItemVerdictNew       = "new_in_forever"
	ItemVerdictChanged   = "changed"
	ItemVerdictUnchanged = "unchanged"
	ItemVerdictNoVerdict = "no_verdict"
)

const (
	ItemDiffStatusOK          = "ok"
	ItemDiffStatusPinMismatch = "unavailable_pin_mismatch"
	ItemDiffStatusUnavailable = "diff_unavailable"
)

var itemDiffPTRBuildRe = regexp.MustCompile(`^1\.60\.2\.`)

// ItemDiffBuildPair is the additive top-level /api/v1/items pin metadata block.
type ItemDiffBuildPair struct {
	LiveVersion  string `json:"live_version"`
	EraVersion   string `json:"era_version"`
	LiveBuildKey string `json:"live_build_key,omitempty"`
	EraBuildKey  string `json:"era_build_key,omitempty"`
	DiffID       string `json:"diff_id"`
}

// ItemDiffVerdict is one live item row's badge verdict and changed field names.
type ItemDiffVerdict struct {
	Verdict       string
	ChangedFields []string
}

// ItemDiffResult is the pin-gated diff lookup result for one request's IDs.
type ItemDiffResult struct {
	Status  string
	Pair    *ItemDiffBuildPair
	Cross   bool
	PinNote string
	byID    map[string]ItemDiffVerdict
}

// VerdictFor returns the row's verdict when Status == ItemDiffStatusOK. IDs
// absent from diff_entity get ItemVerdictNoVerdict.
func (r *ItemDiffResult) VerdictFor(id string) ItemDiffVerdict {
	if r == nil || r.byID == nil {
		return ItemDiffVerdict{Verdict: ItemVerdictNoVerdict}
	}
	if v, ok := r.byID[id]; ok {
		return v
	}
	return ItemDiffVerdict{Verdict: ItemVerdictNoVerdict}
}

// ItemDiffBadgeVM is the pre-mapped presentation model for a single badge slot.
// Label is rendered once and NEVER repeated in Title, so counting the badge
// text in raw HTML equals the number of badge elements.
type ItemDiffBadgeVM struct {
	ShowBadge     bool
	Label         string
	DetailLabel   string
	BadgeClass    string
	Differs       bool
	FieldsSummary string
	FullFields    string
	Title         string
	ShowNoVerdict bool
	NoVerdictText string
	ProvText      string
}

// ItemDiffDBPath resolves the configured diff artifact path.
func ItemDiffDBPath() string {
	if v := strings.TrimSpace(os.Getenv("NOTTHOTT_DIFF_PATH")); v != "" {
		return v
	}
	return oracle2.ResolveDiffDBPath()
}

func itemDiffEffectivePolicy() string {
	var releases []oracle2.Release
	if p := strings.TrimSpace(oracle2.ResolveReleaseIndexPath()); p != "" {
		if rels, err := oracle2.LoadReleaseIndex(p); err == nil {
			releases = rels
		}
	}
	return oracle2.EffectiveDiffPolicy(oracle2.ResolveDiffPolicy(), releases)
}

// mapDiffEntityRow maps a diff_entity verdict onto the live-row verdict space.
// only_era rows that nevertheless exist in the live statement browse index
// never render an Era-only badge/verdict on live rows: they carry no change
// badge (same live-row presentation as unchanged). no_verdict is reserved for
// live rows with NO row in diff_entity.
func mapDiffEntityRow(rawVerdict, changedJSON string) ItemDiffVerdict {
	switch rawVerdict {
	case "only_live":
		return ItemDiffVerdict{Verdict: ItemVerdictNew}
	case "changed":
		return ItemDiffVerdict{Verdict: ItemVerdictChanged, ChangedFields: parseChangedFieldNames(changedJSON)}
	case "unchanged", "only_era":
		return ItemDiffVerdict{Verdict: ItemVerdictUnchanged}
	default:
		return ItemDiffVerdict{Verdict: ItemVerdictNoVerdict}
	}
}

func parseChangedFieldNames(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err == nil && obj != nil {
		names := make([]string, 0, len(obj))
		for k := range obj {
			names = append(names, k)
		}
		sort.Strings(names)
		return names
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		sort.Strings(arr)
		return arr
	}
	return nil
}

// diffFieldLabel maps raw diff field names to player-readable labels. Known
// fields get a curated label; anything else falls back to underscores→spaces.
func diffFieldLabel(name string) string {
	trimmed := strings.TrimSpace(name)
	switch trimmed {
	case "damage_range":
		return "damage range"
	case "spell_power_coefficient":
		return "spell power scaling"
	case "item_level":
		return "item level"
	case "required_level":
		return "required level"
	case "inventory_type":
		return "inventory type"
	case "buy_price":
		return "buy price"
	case "sell_price":
		return "sell price"
	case "spell_level":
		return "spell level"
	case "base_level":
		return "base level"
	case "subclass":
		return "item type"
	case "rank":
		return "spell tier"
	case "unique_bit_flag":
		return "unique flag"
	case "class", "quality", "name":
		return trimmed
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(trimmed, "_", " ")), " ")
}

func humanFieldsText(names []string) string {
	if len(names) == 0 {
		return ""
	}
	labels := make([]string, 0, len(names))
	for _, n := range names {
		labels = append(labels, diffFieldLabel(n))
	}
	const capN = 3
	if len(labels) <= capN {
		return strings.Join(labels, ", ")
	}
	return fmt.Sprintf("%s +%d more", strings.Join(labels[:capN], ", "), len(labels)-capN)
}

func conciseFieldsText(names []string) string {
	return humanFieldsText(names)
}

// diffBadgeFieldsText returns the visible companion text for the detail-page
// "Differs from Classic" badge (prefixed with a colon so the rendered text
// reads exactly "Differs from Classic: damage range, spell power scaling").
func diffBadgeFieldsText(b *ItemDiffBadgeVM) string {
	if b == nil || b.FieldsSummary == "" {
		return ""
	}
	if b.Differs {
		return ": " + b.FieldsSummary
	}
	return b.FieldsSummary
}

// detailDiffBadgeLabel returns the player-facing badge label on record detail
// pages ("Differs from Classic" for a changed record). Browse rows keep the
// short "Changed" chip (the parseable list label the API parity gate pins).
func detailDiffBadgeLabel(b *ItemDiffBadgeVM) string {
	if b == nil {
		return ""
	}
	if b.DetailLabel != "" {
		return b.DetailLabel
	}
	return b.Label
}

// BuildItemBadge maps the shared verdict into HTML badge/no-verdict view data.
func BuildItemBadge(v ItemDiffVerdict, pair *ItemDiffBuildPair, cross bool) ItemDiffBadgeVM {
	liveV, eraV, diffID := "", "", ""
	if pair != nil {
		liveV, eraV, diffID = pair.LiveVersion, pair.EraVersion, pair.DiffID
	}
	eraProduct := "Classic Era"
	if cross {
		eraProduct = "wow_classic_era"
	}
	pinsTitle := fmt.Sprintf("wowf %s vs %s %s · diff %s", liveV, eraProduct, eraV, diffID)

	switch v.Verdict {
	case ItemVerdictNew:
		label := "New in Forever"
		companion := fmt.Sprintf("Present in wowf %s, absent in %s %s · diff %s", liveV, eraProduct, eraV, diffID)
		if !cross {
			label = "Live only"
			companion = pinsTitle
		}
		return ItemDiffBadgeVM{
			ShowBadge:  true,
			Label:      label,
			BadgeClass: "badge badge-sm badge-success text-xs diff-verdict-badge",
			Title:      companion,
			ProvText:   fmt.Sprintf("Diff status: %s · %s · %s", v.Verdict, label, companion),
		}
	case ItemVerdictChanged:
		full := strings.Join(v.ChangedFields, ", ")
		title := pinsTitle
		if full != "" {
			title = "Changed fields: " + full + " · " + pinsTitle
		}
		return ItemDiffBadgeVM{
			ShowBadge:     true,
			Label:         "Changed",
			DetailLabel:   "Differs from Classic",
			BadgeClass:    "badge badge-sm badge-warning text-xs diff-verdict-badge",
			Differs:       true,
			FieldsSummary: conciseFieldsText(v.ChangedFields),
			FullFields:    full,
			Title:         title,
			ProvText:      fmt.Sprintf("Diff status: changed · fields: %s · %s", full, pinsTitle),
		}
	case ItemVerdictNoVerdict:
		return ItemDiffBadgeVM{
			ShowNoVerdict: true,
			NoVerdictText: "no verdict in pinned diff",
			Title:         pinsTitle,
			ProvText:      fmt.Sprintf("Diff status: no_verdict · %s", pinsTitle),
		}
	default:
		return ItemDiffBadgeVM{
			ProvText: fmt.Sprintf("Diff status: unchanged · %s", pinsTitle),
		}
	}
}

// ItemDiffRowAttrs returns templ attributes for a browse row. Non-item/spell/quest
// rows or pin-gate-closed requests get nil so other kind HTML is untouched.
func ItemDiffRowAttrs(kind, verdict string) templ.Attributes {
	if (kind != "item" && kind != "spell" && kind != "quest") || verdict == "" {
		return nil
	}
	return templ.Attributes{"data-diff-verdict": verdict}
}

// LookupItemDiffs reads the PG diff sidecar once for item rows.
func LookupItemDiffs(ctx context.Context, servedBuild, servedBuildKey string, ids []string) *ItemDiffResult {
	return LookupKindDiffs(ctx, "item", servedBuild, servedBuildKey, ids)
}

// LookupKindDiffsForDetail is the detail-surface variant of LookupKindDiffs.
// The pinned diff_entity spell verdict compares only SpellName/Spell/SpellLevels
// fields (name, rank, spell_level, base_level); it does NOT compare SpellEffect
// rows, so a spell whose damage range / spell power coefficient changed between
// Classic Era and Forever (e.g. Frostbolt 116: Forever 17-20 @ 0.407 vs Classic
// Era 18-20 @ 0.163) is stored as "unchanged" in diff_entity. For spell detail
// lookups this enriches an otherwise-unchanged verdict with the effect-level
// comparison of the pinned client exports (rank families matched by name+rank).
// Browse listings keep reading diff_entity directly so the /diff report and its
// parity contracts stay byte-identical.
func LookupKindDiffsForDetail(ctx context.Context, kind, servedBuild, servedBuildKey string, ids []string) *ItemDiffResult {
	res := LookupKindDiffs(ctx, kind, servedBuild, servedBuildKey, ids)
	if res == nil || res.Status != ItemDiffStatusOK || kind != "spell" {
		return res
	}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		v, ok := res.byID[id]
		if !ok || v.Verdict != ItemVerdictUnchanged {
			continue
		}
		fam := LookupSpellRankFamilyForDetail(ctx, id)
		if fam == nil || fam.Verdict != ItemVerdictChanged || len(fam.ChangedFields) == 0 {
			continue
		}
		res.byID[id] = ItemDiffVerdict{Verdict: ItemVerdictChanged, ChangedFields: fam.ChangedFields}
	}
	return res
}

// ItemDiffTestRow is one diff-entity row supplied to hermetic tests through
// WithItemDiffRowsForTest (the PG columns kind/entity_id/verdict/
// changed_fields_json).
type ItemDiffTestRow struct {
	Kind              string
	EntityID          string
	Verdict           string
	ChangedFieldsJSON string
}

type itemDiffFixture struct {
	meta map[string]string
	rows []ItemDiffTestRow
}

type itemDiffFixtureContextKey struct{}

// WithItemDiffRowsForTest injects diff meta/entity fixture rows for hermetic
// tests. Production requests never carry this hook and always hit PG.
func WithItemDiffRowsForTest(ctx context.Context, meta map[string]string, rows []ItemDiffTestRow) context.Context {
	return context.WithValue(ctx, itemDiffFixtureContextKey{}, itemDiffFixture{meta: meta, rows: rows})
}

func itemDiffIDStem() string {
	stem := filepath.Base(ItemDiffDBPath())
	if i := strings.LastIndex(stem, "."); i > 0 {
		stem = stem[:i]
	}
	if stem == "." || stem == "/" {
		return ""
	}
	return stem
}

// buildItemDiffResultFromRows applies the pin gate / policy checks and builds
// the result over meta and rows filtered to kind. Both the PG path and the
// test-injection path call it so assembly logic is shared exactly.
func buildItemDiffResultFromRows(ctx context.Context, meta map[string]string, rows []ItemDiffTestRow, kind, servedBuild, servedBuildKey string, ids []string) *ItemDiffResult {
	res := &ItemDiffResult{Status: ItemDiffStatusUnavailable}
	liveVer := meta["live._meta.build_version"]
	eraVer := meta["era._meta.build_version"]
	if liveVer == "" || eraVer == "" {
		return res
	}
	liveKey := meta["live._meta.build_key"]
	eraKey := meta["era._meta.build_key"]
	liveProd := meta["live._meta.product"]
	eraProd := meta["era._meta.product"]
	liveFile := meta["live.file_name"]

	res.Pair = &ItemDiffBuildPair{
		LiveVersion:  liveVer,
		EraVersion:   eraVer,
		LiveBuildKey: liveKey,
		EraBuildKey:  eraKey,
		DiffID:       itemDiffIDStem(),
	}
	cross := liveProd != eraProd && liveProd != "" && eraProd != ""
	res.Cross = cross

	// Publication policy gate identical to /diff's DiffPolicyDecision.
	policy := itemDiffEffectivePolicy()
	if policy != oracle2.DiffPolicyLiveOnly && policy != oracle2.DiffPolicyLiveVsEra {
		return res
	}
	if itemDiffPTRBuildRe.MatchString(liveVer) || itemDiffPTRBuildRe.MatchString(eraVer) {
		return res
	}
	if policy == oracle2.DiffPolicyLiveOnly && (liveProd == "" || liveProd != eraProd) {
		return res
	}

	// Pin gate: live build pin must equal the served build pin, and the diff
	// source artifact filename recorded for the live side must match that pin.
	pinOK := servedBuild != "" && liveVer == servedBuild
	if pinOK && servedBuildKey != "" && liveKey != servedBuildKey {
		pinOK = false
	}
	if pinOK && liveFile != "" && !strings.Contains(liveFile, liveVer) {
		pinOK = false
	}
	if !pinOK {
		pinLabel := liveVer
		if pinLabel == "" {
			pinLabel = liveKey
		}
		servedLabel := servedBuild
		if servedLabel == "" {
			servedLabel = "not recorded"
		}
		res.Status = ItemDiffStatusPinMismatch
		res.PinNote = fmt.Sprintf("diff pinned to %s; served build %s", pinLabel, servedLabel)
		return res
	}

	res.byID = make(map[string]ItemDiffVerdict, len(ids))
	seen := make(map[string]bool, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		uniq = append(uniq, id)
	}
	want := make(map[string]bool, len(uniq))
	for _, id := range uniq {
		want[id] = true
	}
	for _, row := range rows {
		if row.Kind != kind || !want[row.EntityID] {
			continue
		}
		res.byID[row.EntityID] = mapDiffEntityRow(row.Verdict, row.ChangedFieldsJSON)
	}
	res.Status = ItemDiffStatusOK
	return res
}

// LookupKindDiffs reads the PG pg_diff_* sidecars once, checks the
// publication policy and live build pin gate, and batch-reads pg_diff_entity
// for the given kind ('item', 'spell' or 'quest') in ids in a single query.
// Never reads pg_diff_table and never caches across calls.
func LookupKindDiffs(ctx context.Context, kind, servedBuild, servedBuildKey string, ids []string) *ItemDiffResult {
	res := &ItemDiffResult{Status: ItemDiffStatusUnavailable}
	if kind != "item" && kind != "spell" && kind != "quest" {
		return res
	}
	if fixture, ok := ctx.Value(itemDiffFixtureContextKey{}).(itemDiffFixture); ok {
		return buildItemDiffResultFromRows(ctx, fixture.meta, fixture.rows, kind, servedBuild, servedBuildKey, ids)
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		pool = platform.DefaultPool()
	}
	if pool == nil {
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	meta := map[string]string{}
	mrows, err := pool.Query(ctx, `SELECT meta_key, meta_value FROM public.pg_diff_meta WHERE origin_key='artifact-diff-forever-vs-era'`)
	if err != nil {
		return res
	}
	for mrows.Next() {
		var k string
		var v *string
		if err := mrows.Scan(&k, &v); err != nil {
			mrows.Close()
			return res
		}
		if v == nil {
			meta[k] = ""
		} else {
			meta[k] = *v
		}
	}
	if err := mrows.Err(); err != nil {
		mrows.Close()
		return res
	}
	mrows.Close()

	uniq := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		uniq = append(uniq, id)
	}

	testRows := []ItemDiffTestRow{}
	erows, err := pool.Query(ctx, `SELECT entity_id, verdict, changed_fields_json FROM public.pg_diff_entity WHERE origin_key='artifact-diff-forever-vs-era' AND kind=$1 AND entity_id = ANY($2::text[])`, kind, uniq)
	if err != nil {
		return res
	}
	for erows.Next() {
		var eid, verdict, fieldsJSON *string
		if err := erows.Scan(&eid, &verdict, &fieldsJSON); err != nil {
			erows.Close()
			return res
		}
		row := ItemDiffTestRow{Kind: kind}
		if eid != nil {
			row.EntityID = *eid
		}
		if verdict != nil {
			row.Verdict = *verdict
		}
		if fieldsJSON != nil {
			row.ChangedFieldsJSON = *fieldsJSON
		}
		testRows = append(testRows, row)
	}
	if err := erows.Err(); err != nil {
		erows.Close()
		return res
	}
	erows.Close()

	return buildItemDiffResultFromRows(ctx, meta, testRows, kind, servedBuild, servedBuildKey, ids)
}
