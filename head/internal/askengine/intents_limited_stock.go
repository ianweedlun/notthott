package askengine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Deterministic item.limited_stock intent: narrow restock-interval / limited-
// stock questions answered from the item-level aggregate of held
// annot:foreverfraddons npc.limited_stock statements (server npc_vendor
// maxcount / incrtime config):
//
//	"what is the restock interval for item <id/name>?"  -> item.limited_stock
//	"restock time of item <id/name>"                    -> item.limited_stock
//	"is item <id/name> limited stock?"                  -> item.limited_stock
//	"is <id/name> limited stock?"                       -> item.limited_stock
//	                                                       (only when the target
//	                                                       resolves to a held
//	                                                       item; every other
//	                                                       target falls through)
//
// restock_seconds is the BASE RESTOCK INTERVAL FROM SERVER CONFIG and
// max_count is the BASE STOCK CAPACITY — never live remaining stock, never a
// live countdown timer, never player-observed in Forever. A held item with no
// npc.limited_stock entry returns an honest partial answer (never a flat
// denial); an unresolved target falls through untouched. No LLM, zero wowhead.

const (
	intentItemLimitedStock = "item.limited_stock"
)

var (
	limitedStockRestockWhatRe = regexp.MustCompile(`(?i)^what\s+is\s+the\s+restock\s+(?:interval|time)\s+for\s+item\s+(.+?)\s*$`)
	limitedStockRestockRe     = regexp.MustCompile(`(?i)^restock\s+(?:interval|time)\s+(?:for|of)\s+item\s+(.+?)\s*$`)
	limitedStockIsItemRe      = regexp.MustCompile(`(?i)^is\s+item\s+(.+?)\s+limited\s+stock\s*$`)
	limitedStockIsRe          = regexp.MustCompile(`(?i)^is\s+(.+?)\s+limited\s+stock\s*$`)
	limitedStockItemPrefixRe  = regexp.MustCompile(`(?i)^item\s+(.+)$`)
)

// limitedStockItemStore is the optional store extension exposing the held
// item-level npc.limited_stock aggregate.
type limitedStockItemStore interface {
	LimitedStockForItem(ctx context.Context, itemID int64) (*oracle2.HeldLimitedStockForItem, error)
}

// LimitedStockForItem loads the held item-level npc.limited_stock aggregate
// from PostgreSQL.
func (s *Oracle2Store) LimitedStockForItem(ctx context.Context, itemID int64) (*oracle2.HeldLimitedStockForItem, error) {
	if s == nil || s.pool == nil {
		return nil, nil
	}
	return oracle2.QueryLimitedStockForItem(ctx, s.pool, itemID)
}

// normalizeLimitedStockQuery strips trailing sentence punctuation and
// collapses whitespace.
func normalizeLimitedStockQuery(text string) string {
	s := strings.TrimSpace(text)
	s = strings.TrimRight(s, "?!. \t\r\n")
	return strings.Join(strings.Fields(s), " ")
}

// matchLimitedStockQuery returns the captured item target for the four
// anchored phrasings. isItem bool reports whether the target was already
// explicitly item-prefixed (so the optional leading "item " strip is skipped).
func matchLimitedStockQuery(text string) (target string, explicitItem bool, ok bool) {
	norm := normalizeLimitedStockQuery(text)
	if norm == "" {
		return "", false, false
	}
	for _, re := range []*regexp.Regexp{limitedStockRestockWhatRe, limitedStockRestockRe, limitedStockIsItemRe} {
		if m := re.FindStringSubmatch(norm); m != nil {
			t := strings.TrimSpace(m[1])
			if t == "" {
				return "", false, false
			}
			return t, true, true
		}
	}
	if m := limitedStockIsRe.FindStringSubmatch(norm); m != nil {
		t := strings.TrimSpace(m[1])
		if t == "" {
			return "", false, false
		}
		// Strip an optional leading "item " inside the capture (covers
		// "is item <x> limited stock?" reaching this branch, e.g. with extra
		// whitespace); leave non-item targets untouched so they can resolve
		// only when they are actually held items.
		if pm := limitedStockItemPrefixRe.FindStringSubmatch(t); pm != nil {
			t = strings.TrimSpace(pm[1])
		}
		if t == "" {
			return "", false, false
		}
		return t, false, true
	}
	return "", false, false
}

// limitedStockNumericTarget reports whether the captured item target names an
// item by bare integer ID ("100" or "#100"). Numeric targets must resolve via
// exact item ID lookup — never substring name search, whose digit queries hit
// many item names.
func limitedStockNumericTarget(target string) (int64, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(target), "#")
	if !isAllDigits(s) {
		return 0, false
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// limitedStockPreDispatch routes the anchored restock / limited-stock
// phrasings. Runs early in dispatch. It intercepts ONLY when the target
// resolves to a held item; every unresolved / ambiguous / non-item target
// falls through unchanged so "is <npc> limited stock" never misfires.
func limitedStockPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	target, explicitItem, ok := matchLimitedStockQuery(text)
	if !ok {
		return nil, false
	}
	numericID, isNumeric := limitedStockNumericTarget(target)
	// The bare "is <id> limited stock" form is ambiguous when the numeric id
	// is also a held NPC (NPC and item ids share the number space): prefer the
	// NPC reading and fall through so "is <npc> limited stock" never misfires.
	// The explicit "is item <id> limited stock" form keeps its item meaning.
	if !explicitItem && isNumeric && numericID > 0 {
		if npc, nerr := store.GetRecord(ctx, "npc", numericID); nerr == nil && npc != nil {
			return nil, false
		}
	}
	var rec *RecordData
	if isNumeric {
		// Numeric targets always resolve by exact integer item ID. Never hand
		// a bare digit string to substring name search: digit strings match
		// many item names and an ambiguous multi-hit name lookup would mask
		// the exact ID (and a non-held numeric ID must fall through without
		// any name search at all).
		if numericID <= 0 {
			return nil, false
		}
		r, err := store.GetRecord(ctx, "item", numericID)
		if err != nil || r == nil || (r.Kind != "" && r.Kind != "item") {
			return nil, false
		}
		rec = r
	} else {
		var fail *Response
		rec, fail = resolveItemSourcesTarget(ctx, store, target)
		if fail != nil || rec == nil {
			return nil, false
		}
	}
	q, ok := store.(limitedStockItemStore)
	if !ok {
		return nil, false
	}
	res, err := q.LimitedStockForItem(ctx, rec.ID)
	if err != nil {
		if errors.Is(err, ErrLayerUnavailable) {
			return &Response{
				Status:  "partial",
				Intent:  intentItemLimitedStock,
				Query:   strings.TrimSpace(text),
				Reason:  "limited_stock_unavailable",
				Entity:  &Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)},
				Fields:  map[string]any{"item_id": rec.ID, "item_name": rec.Name},
				Missing: []string{"limited_stock"},
			}, true
		}
		return &Response{Status: "error", Intent: intentItemLimitedStock, Reason: err.Error()}, true
	}
	var resp Response
	if res == nil || len(res.Entries) == 0 {
		resp = limitedStockPartialResponse(rec, res)
		resp.Query = strings.TrimSpace(text)
		return &resp, true
	}
	resp = limitedStockAnswer(rec, res)
	resp.Query = strings.TrimSpace(text)
	return &resp, true
}

func limitedStockProvenance(res *oracle2.HeldLimitedStockForItem) (layer, build, source, attr, derivation, sliceBuild, sourceCommit string) {
	layer, build, source = oracle2.LimitedStockLayer, oracle2.LimitedStockBuild, oracle2.LimitedStockSource
	attr = oracle2.ForeverFraddonsAttribution
	derivation = oracle2.LimitedStockDerivation
	if res != nil {
		if res.Layer != "" {
			layer = res.Layer
		}
		if res.TargetBuild != "" {
			build = res.TargetBuild
		}
		if res.Source != "" {
			source = res.Source
		}
		if res.Attribution != "" {
			attr = res.Attribution
		}
		if res.Derivation != "" {
			derivation = res.Derivation
		}
		sliceBuild = res.SliceBuild
		sourceCommit = res.SourceCommit
	}
	return
}

func limitedStockItemName(rec *RecordData) string {
	if rec != nil && strings.TrimSpace(rec.Name) != "" {
		return strings.TrimSpace(rec.Name)
	}
	if rec != nil {
		return fmt.Sprintf("Item %d", rec.ID)
	}
	return "Item"
}

func limitedStockPartialResponse(rec *RecordData, res *oracle2.HeldLimitedStockForItem) Response {
	itemEnt := Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)}
	layer, build, source, attr, derivation, sliceBuild, sourceCommit := limitedStockProvenance(res)
	fields := map[string]any{
		"item_id":             rec.ID,
		"item_name":           limitedStockItemName(rec),
		"limited_stock_total": 0,
		"entries":             []map[string]any{},
		"restock_intervals":   []map[string]any{},
		"layer":               layer,
		"derivation":          derivation,
		"attribution":         attr,
		"source":              source,
		"target_build":        build,
		"slice_build":         sliceBuild,
		"source_commit":       sourceCommit,
	}
	ls := newLayerSet()
	ls.add(layer, build, source)
	return Response{
		Status:     "partial",
		Intent:     intentItemLimitedStock,
		Reason:     "limited_stock_not_recorded",
		Entity:     &itemEnt,
		Fields:     fields,
		Missing:    []string{"limited_stock"},
		Provenance: ls.provenance(),
		Layers:     ls.refs(),
		Build:      build,
	}
}

type limitedStockIntervalAgg struct {
	restockSeconds int64
	vendorCount    int
	maxCounts      map[int64]int
}

func limitedStockAnswer(rec *RecordData, res *oracle2.HeldLimitedStockForItem) Response {
	itemEnt := Entity{Kind: "item", ID: rec.ID, Name: rec.Name, Href: kindHref("item", rec.ID)}
	layer, build, source, attr, derivation, sliceBuild, sourceCommit := limitedStockProvenance(res)
	byRestock := map[int64]*limitedStockIntervalAgg{}
	entries := make([]map[string]any, 0, len(res.Entries))
	for _, e := range res.Entries {
		agg := byRestock[e.RestockSeconds]
		if agg == nil {
			agg = &limitedStockIntervalAgg{restockSeconds: e.RestockSeconds, maxCounts: map[int64]int{}}
			byRestock[e.RestockSeconds] = agg
		}
		agg.vendorCount++
		agg.maxCounts[e.MaxCount]++
		entries = append(entries, map[string]any{
			"npc_id":          e.NPCID,
			"max_count":       e.MaxCount,
			"restock_seconds": e.RestockSeconds,
		})
	}
	restocks := make([]int64, 0, len(byRestock))
	for rs := range byRestock {
		restocks = append(restocks, rs)
	}
	sort.Slice(restocks, func(i, j int) bool { return restocks[i] < restocks[j] })
	intervals := make([]map[string]any, 0, len(restocks))
	for _, rs := range restocks {
		agg := byRestock[rs]
		maxKeys := make([]int64, 0, len(agg.maxCounts))
		for m := range agg.maxCounts {
			maxKeys = append(maxKeys, m)
		}
		sort.Slice(maxKeys, func(i, j int) bool { return maxKeys[i] < maxKeys[j] })
		maxValues := make([]map[string]any, 0, len(maxKeys))
		for _, m := range maxKeys {
			maxValues = append(maxValues, map[string]any{"max_count": m, "vendor_count": agg.maxCounts[m]})
		}
		intervals = append(intervals, map[string]any{
			"restock_seconds": rs,
			"vendor_count":    agg.vendorCount,
			"max_counts":      maxValues,
		})
	}
	fields := map[string]any{
		"item_id":             rec.ID,
		"item_name":           limitedStockItemName(rec),
		"limited_stock_total": len(res.Entries),
		"restock_intervals":   intervals,
		"entries":             entries,
		"layer":               layer,
		"derivation":          derivation,
		"attribution":         attr,
		"source":              source,
		"target_build":        build,
		"slice_build":         sliceBuild,
		"source_commit":       sourceCommit,
	}
	if len(restocks) == 1 {
		fields["restock_seconds"] = restocks[0]
	}
	ls := newLayerSet()
	ls.add(layer, build, source)
	return Response{
		Status:     "answered",
		Intent:     intentItemLimitedStock,
		Entity:     &itemEnt,
		Fields:     fields,
		Provenance: ls.provenance(),
		Layers:     ls.refs(),
		Build:      build,
	}
}

// itemLimitedStockHeadline is the deterministic main/body projection shared by
// the JSON Ask API and the HTML Ask surface.
func itemLimitedStockHeadline(resp Response) (string, string) {
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	itemID := fieldInt64(f, "item_id")
	itemName := exStr(f["item_name"])
	if itemName == "" && resp.Entity != nil {
		itemName = resp.Entity.Name
		if itemID == 0 {
			itemID = resp.Entity.ID
		}
	}
	if itemName == "" {
		itemName = fmt.Sprintf("Item %d", itemID)
	}
	layer := exStr(f["layer"])
	if layer == "" {
		layer = oracle2.LimitedStockLayer
	}
	build := exStr(f["target_build"])
	if build == "" {
		build = buildOf(resp)
	}
	source := exStr(f["source"])
	if source == "" {
		source = oracle2.LimitedStockSource
	}
	attr := exStr(f["attribution"])
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	derivation := exStr(f["derivation"])
	if derivation == "" {
		derivation = oracle2.LimitedStockDerivation
	}

	if resp.Status != "answered" {
		main := fmt.Sprintf("No held limited-stock configuration entry for %s", itemName)
		body := fmt.Sprintf("No held limited-stock configuration entry for this item; that is not proof the item is unlimited-stock. %s (#%d) has no annot:foreverfraddons npc.limited_stock entry on target build %s (source: %s; %s; derivation %s). Server npc_vendor config can be incomplete; this is a measured empty held set, never a flat denial.",
			itemName, itemID, build, source, attr, derivation)
		return main, body
	}

	restocks := fieldInt64SliceFromAny(f["restock_intervals"], "restock_seconds")
	if len(restocks) == 0 {
		if rs, ok := exInt64(f["restock_seconds"]); ok {
			restocks = []int64{rs}
		}
	}
	if len(restocks) == 0 {
		return fallbackHeadline(resp)
	}

	intervalRows := fieldRowList(f["restock_intervals"])
	entries := fieldRowList(f["entries"])
	entryByNPC := make([]string, 0, len(entries))
	for _, e := range entries {
		npcID := fieldInt64(e, "npc_id")
		entryByNPC = append(entryByNPC, fmt.Sprintf("NPC #%d: base stock capacity %d, base restock interval %ds", npcID, fieldInt64(e, "max_count"), fieldInt64(e, "restock_seconds")))
	}

	var main, body string
	if len(restocks) == 1 && len(intervalRows) <= 1 {
		rs := restocks[0]
		maxDesc := limitedStockMaxCountsText(intervalRows)
		main = fmt.Sprintf("Base restock interval for %s (#%d): %d seconds (base restock interval from server config)", itemName, itemID, rs)
		body = fmt.Sprintf("Base restock interval from server config for %s (#%d): %d seconds; base stock capacity%s across %d vendor NPC(s). This is server npc_vendor config (derivation %s), not live remaining stock and not a live countdown timer. Source: %s %s (source: %s; %s; target build %s). Rows: %s.",
			itemName, itemID, rs, maxDesc, len(entries), derivation, layer, "npc.limited_stock", source, attr, build, strings.Join(entryByNPC, "; "))
		return main, body
	}

	parts := make([]string, 0, len(restocks))
	detailParts := make([]string, 0, len(restocks))
	for _, rs := range restocks {
		var vendorCount int
		maxDesc := ""
		for _, row := range intervalRows {
			if fieldInt64(row, "restock_seconds") == rs {
				vendorCount = int(fieldInt64(row, "vendor_count"))
				maxDesc = limitedStockMaxCountsTextFromRows(fieldRowList(row["max_counts"]))
				break
			}
		}
		parts = append(parts, fmt.Sprintf("%d seconds across %d vendors", rs, vendorCount))
		detailParts = append(detailParts, fmt.Sprintf("%d seconds at %d vendor NPC(s) with base stock capacity%s", rs, vendorCount, maxDesc))
	}
	main = fmt.Sprintf("Base restock intervals for %s (#%d): %s (base restock interval from server config)", itemName, itemID, strings.Join(parts, ", "))
	body = fmt.Sprintf("Base restock intervals from server config for %s (#%d): %s. Distinct vendor intervals exist for this item; each is listed exactly, never averaged. This is server npc_vendor config (derivation %s), not live remaining stock and not a live countdown timer. Source: %s npc.limited_stock (source: %s; %s; target build %s). Rows: %s.",
		itemName, itemID, strings.Join(detailParts, "; "), derivation, layer, source, attr, build, strings.Join(entryByNPC, "; "))
	return main, body
}

func limitedStockMaxCountsText(intervalRows []map[string]any) string {
	for _, row := range intervalRows {
		if mc := fieldRowList(row["max_counts"]); len(mc) > 0 {
			return limitedStockMaxCountsTextFromRows(mc)
		}
	}
	return ""
}

func limitedStockMaxCountsTextFromRows(mc []map[string]any) string {
	if len(mc) == 0 {
		return ""
	}
	parts := make([]string, 0, len(mc))
	for _, m := range mc {
		parts = append(parts, fmt.Sprintf("%d at %d vendor(s)", fieldInt64(m, "max_count"), fieldInt64(m, "vendor_count")))
	}
	return " " + strings.Join(parts, " / ")
}

// fieldInt64SliceFromAny extracts a sorted comparable int64 slice from a list
// of row maps under key.
func fieldInt64SliceFromAny(raw any, key string) []int64 {
	rows := fieldRowList(raw)
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		if v, ok := exInt64(r[key]); ok {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
