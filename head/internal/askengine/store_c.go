package askengine

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

var dungeonIDArgRe = regexp.MustCompile(`^(?i)(?:(?:dungeon|instance|raid)\s+)?#?(\d+)$`)

func (s *Oracle2Store) queryDungeonLevelC(ctx context.Context, target string) (*Response, error) {
	var dungeonCount int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM public.entities WHERE kind = 'dungeon'`).Scan(&dungeonCount); err != nil {
		return nil, err
	}
	if dungeonCount == 0 {
		return nil, ErrLayerUnavailable
	}

	frag := strings.TrimSpace(strings.Trim(target, " ?.\"'"))
	var dungeonID int64
	if m := dungeonIDArgRe.FindStringSubmatch(frag); m != nil {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err == nil {
			dungeonID = id
		}
	}

	if dungeonID == 0 {
		matches, err := oracle2.QueryDungeonsMatching(ctx, s.pool, frag)
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 {
			return &Response{
				Status: "not_found",
				Intent: "dungeon.level",
				Reason: "dungeon_not_found",
			}, nil
		}
		if len(matches) > 1 {
			cands := make([]Candidate, 0, len(matches))
			for _, m := range matches {
				cands = append(cands, Candidate{
					Kind: "dungeon",
					ID:   m.ID,
					Name: m.Name,
					Href: kindHref("dungeon", m.ID),
				})
			}
			return &Response{
				Status:     "ambiguous",
				Intent:     "dungeon.level",
				Reason:     "dungeon_ambiguous",
				Candidates: cands,
			}, nil
		}
		dungeonID = matches[0].ID
	}

	rec, err := oracle2.QueryDungeonRecord(ctx, s.pool, dungeonID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return &Response{
			Status: "not_found",
			Intent: "dungeon.level",
			Reason: "dungeon_not_found",
		}, nil
	}

	fields := map[string]any{
		"name":                    rec.Name,
		"instance_type":           rec.InstanceType,
		"group_finder_activities": rec.GroupFinderActivities,
	}
	var missing []string
	if rec.MinLevel != nil {
		fields["min_level"] = *rec.MinLevel
	} else {
		missing = append(missing, "min_level")
	}
	if rec.MaxLevelSuggestion != nil {
		fields["max_level_suggestion"] = *rec.MaxLevelSuggestion
	} else {
		missing = append(missing, "max_level_suggestion")
	}
	if rec.MaxPlayers != nil {
		fields["max_players"] = *rec.MaxPlayers
	} else {
		missing = append(missing, "max_players")
	}

	status := "answered"
	if len(missing) > 0 {
		status = "partial"
	}

	build := s.BuildMeta(ctx)
	view := &ViewPayload{
		Kind: "dungeon_level", Alt: rec.Name, TotalMatch: intPtr(1), Cap: 1,
		Rows: []map[string]any{fields}, Provenance: []string{"client (" + build + ")"},
		Gaps: []GapEntry{},
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return &Response{
		Status:  status,
		Intent:  "dungeon.level",
		Entity:  &Entity{Kind: "dungeon", ID: rec.ID, Name: rec.Name, Href: kindHref("dungeon", rec.ID)},
		Fields:  fields,
		Missing: missing,
		View:    view,
		Build:   build,
	}, nil
}

func (s *Oracle2Store) queryVendorsSoldByC(ctx context.Context, item *RecordData) (*Response, error) {
	rows, err := oracle2.QueryVendorsSoldBy(ctx, s.pool, item.ID)
	if err != nil {
		if strings.Contains(err.Error(), "vendor layer empty") {
			return nil, ErrLayerUnavailable
		}
		return nil, err
	}

	var buyPrice any
	if item.Fields != nil {
		if bp, ok := item.Fields["buy_price"]; ok {
			buyPrice = bp
		}
	}

	vendorList := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		vendorList = append(vendorList, map[string]any{
			"npc_id":           r.NPCID,
			"name":             r.Name,
			"stack":            r.Stack,
			"costs":            r.Costs,
			"client_buy_price": r.ClientBuyPrice,
			"price_key5_match": r.PriceKey5Match,
			"href":             kindHref("vendor", r.NPCID),
		})
	}

	status := "answered"
	reason := ""
	var missing []string
	if len(rows) == 0 {
		status = "partial"
		reason = "sold_by_not_recorded"
		missing = []string{"sold_by"}
	}

	view := &ViewPayload{
		Kind:       "vendors_sold_by",
		Alt:        fmt.Sprintf("%d vendor(s) sell %s", len(rows), item.Name),
		TotalMatch: intPtr(len(rows)),
		Cap:        200,
		Rows:       vendorList,
		Provenance: []string{},
		Gaps:       []GapEntry{},
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return &Response{
		Status:  status,
		Intent:  "vendors.sold_by",
		Reason:  reason,
		Entity:  &Entity{Kind: "item", ID: item.ID, Name: item.Name, Href: kindHref("item", item.ID)},
		Missing: missing,
		Fields: map[string]any{
			"sold_by_count": len(rows),
			"buy_price":     buyPrice,
			"vendors":       vendorList,
		},
		View:  view,
		Build: s.BuildMeta(ctx),
	}, nil
}

func intPtr(v int) *int { return &v }

var _ = fmt.Sprintf
