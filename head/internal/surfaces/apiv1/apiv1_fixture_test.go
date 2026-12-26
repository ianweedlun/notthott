package apiv1

// Fixture store for the ported /api/v1 contract tests. It mirrors the Python
// fixture export (toolkit/tests/test_notthott.make_db): items 17/18/25 (17 has
// an Item row but no ItemSparse row), spells 1/2/3, and the pinned build meta.
// The real askengine runs against this store, so the 12 ask assertions exercise
// the engine + envelope, not a canned response.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fixtureRecord struct {
	kind   string
	id     int64
	name   string
	fields map[string]any
	sparse bool // item: has an ItemSparse row; spell: text rows exist
}

type fixtureData struct {
	build   BuildInfo
	items   map[int64]*fixtureRecord
	spells  map[int64]*fixtureRecord
	quests  map[int64]*fixtureRecord
	npcs    map[int64]*fixtureRecord
	objects map[int64]*fixtureRecord
	effects map[int64]map[string]string
	ask     *fixtureAskStore
}

func itemRecord(id int64, name string, level, req, quality, icon int64, desc string, sparse bool) *fixtureRecord {
	fields := map[string]any{
		"name":           name,
		"description":    desc,
		"item_level":     level,
		"required_level": req,
		"quality_id":     quality,
		"icon_id":        icon,
		"inventory_type": int64(21),
		"class_id":       int64(2),
		"subclass_id":    int64(7),
		"material":       int64(1),
	}
	if !sparse {
		// Item row only: no ItemSparse text/level row.
		fields["name"] = nil
		fields["description"] = nil
		fields["item_level"] = nil
		fields["required_level"] = nil
		fields["quality_id"] = nil
	}
	return &fixtureRecord{kind: "item", id: id, name: name, fields: fields, sparse: sparse}
}

func spellRecord(id int64, name string, subtext, description, aura *string) *fixtureRecord {
	fields := map[string]any{"name": name}
	if subtext != nil {
		fields["subtext"] = *subtext
	}
	if description != nil {
		fields["description"] = *description
	}
	if aura != nil {
		fields["aura_description"] = *aura
	}
	return &fixtureRecord{kind: "spell", id: id, name: name, fields: fields, sparse: true}
}

func strptr(s string) *string { return &s }

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func newFixtureData() *fixtureData {
	d := &fixtureData{
		build: BuildInfo{
			Version:        "1.60.1.71542",
			BuildKey:       "8974db196b2e67b4609f41ce1a88f552",
			Locale:         "enUS",
			Source:         "local",
			HotfixStatus:   "applied",
			HotfixSHA:      "abc123",
			ExportedAt:     "2026-12-21T23:15:02Z",
			StatementCount: 380319,
		},
		items:   map[int64]*fixtureRecord{},
		spells:  map[int64]*fixtureRecord{},
		quests:  map[int64]*fixtureRecord{},
		npcs:    map[int64]*fixtureRecord{},
		objects: map[int64]*fixtureRecord{},
		effects: map[int64]map[string]string{
			2: {"$s1": "50%", "$s2": "25%"},
		},
	}
	d.items[17] = itemRecord(17, "", 0, 0, 0, 0, "", false)
	d.items[18] = itemRecord(18, "Test Sword", 5, 5, 2, 135274, "A test sword.", true)
	d.items[25] = itemRecord(25, "Worn Shortsword", 2, 1, 1, 135274, "", true)
	d.spells[1] = spellRecord(1, "Word of Recall (OLD)", strptr(""), strptr(""), strptr(""))
	multi := "Attack speed increased by $s1\r\nMovement speed increased by $s2"
	d.spells[2] = spellRecord(2, "Spark", strptr("Sub"), strptr(multi), strptr(multi))
	d.spells[3] = spellRecord(3, "Test Null", nil, nil, nil)
	d.quests[1] = &fixtureRecord{kind: "quest", id: 1, name: "Test Quest", fields: map[string]any{
		"name": "Test Quest", "description": "A test quest.", "zone_id": int64(1), "zone_kind": "zone", "level": int64(1),
	}}
	d.npcs[1] = &fixtureRecord{kind: "npc", id: 1, name: "Test NPC", fields: map[string]any{
		"name": "Test NPC", "description": "An NPC.", "zone_id": int64(1),
	}}
	d.objects[1] = &fixtureRecord{kind: "object", id: 1, name: "Test Object", fields: map[string]any{
		"name": "Test Object", "description": "An object.", "zone_id": int64(1),
	}}
	d.ask = &fixtureAskStore{d: d}
	return d
}

func (d *fixtureData) record(kind string, id int64) *fixtureRecord {
	switch kind {
	case "item":
		return d.items[id]
	case "spell":
		return d.spells[id]
	case "quest":
		return d.quests[id]
	case "npc":
		return d.npcs[id]
	case "object":
		return d.objects[id]
	}
	return nil
}

type fixtureStore struct {
	d  *fixtureData
	mu sync.Mutex
}

func newFixtureStore() *fixtureStore { return &fixtureStore{d: newFixtureData()} }

func (s *fixtureStore) BuildInfo(ctx context.Context) (BuildInfo, error) { return s.d.build, nil }

func (s *fixtureStore) EntityExists(ctx context.Context, kind, entityID string) (bool, error) {
	id, err := strconv.ParseInt(entityID, 10, 64)
	if err != nil {
		return false, nil
	}
	return s.d.record(kind, id) != nil, nil
}

func (s *fixtureStore) FieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	id, err := strconv.ParseInt(entityID, 10, 64)
	if err != nil {
		return nil, nil
	}
	r := s.d.record(kind, id)
	if r == nil {
		return nil, nil
	}
	keys := make([]string, 0, len(r.fields))
	for k, v := range r.fields {
		if v == nil {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]oracle2.FieldRow, 0, len(keys))
	for _, k := range keys {
		raw, _ := json.Marshal(r.fields[k])
		out = append(out, oracle2.FieldRow{
			Kind:           kind,
			EntityID:       entityID,
			Property:       k,
			ValueJSON:      string(raw),
			Rank:           "1",
			Layer:          "client",
			Source:         "client:" + k,
			TargetBuild:    s.d.build.Version,
			StatementCount: 1,
		})
	}
	return out, nil
}

// EntityStatements mirrors the live store by projecting the fixture's
// winning field rows into statement rows at the client layer.
func (s *fixtureStore) EntityStatements(ctx context.Context, kind, entityID string) ([]oracle2.StatementRow, error) {
	rows, err := s.FieldProvenance(ctx, kind, entityID)
	if err != nil {
		return nil, err
	}
	out := make([]oracle2.StatementRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, oracle2.StatementRow{
			GUID:        fmt.Sprintf("%s:%s:%s:1", kind, entityID, r.Property),
			Kind:        kind,
			EntityID:    entityID,
			Property:    r.Property,
			ValueJSON:   r.ValueJSON,
			Rank:        "normal",
			Layer:       r.Layer,
			Source:      r.Source,
			TargetBuild: r.TargetBuild,
		})
	}
	return out, nil
}

type fixtureHit struct {
	kind    string
	id      int64
	name    string
	quality *int64
	icon    *int64
}

func (d *fixtureData) search(q string, limit int) SearchPage {
	q = strings.TrimSpace(q)
	type hit struct {
		kind    string
		id      int64
		name    string
		quality *int64
		icon    *int64
	}
	var hits []hit
	add := func(r *fixtureRecord) {
		h := hit{kind: r.kind, id: r.id, name: r.name}
		if r.sparse {
			if qv, ok := r.fields["quality_id"].(int64); ok {
				h.quality = &qv
			}
			if iv, ok := r.fields["icon_id"].(int64); ok && iv > 0 {
				h.icon = &iv
			}
		}
		hits = append(hits, h)
	}
	if q != "" && isAllDigits(q) {
		id, _ := strconv.ParseInt(q, 10, 64)
		if r := d.record("item", id); r != nil {
			add(r)
		}
		if r := d.record("spell", id); r != nil {
			add(r)
		}
	} else {
		needle := strings.ToLower(q)
		for _, r := range d.items {
			if strings.Contains(strings.ToLower(r.name), needle) {
				add(r)
			}
		}
		for _, r := range d.spells {
			if strings.Contains(strings.ToLower(r.name), needle) {
				add(r)
			}
		}
		sort.Slice(hits, func(i, j int) bool {
			if hits[i].kind != hits[j].kind {
				return hits[i].kind < hits[j].kind
			}
			return hits[i].id < hits[j].id
		})
	}
	total := len(hits)
	if limit > 0 && limit < total {
		hits = hits[:limit]
	}
	page := SearchPage{Total: int64(total)}
	page.Hits = make([]SearchHitRow, 0, len(hits))
	for _, h := range hits {
		var quality *int
		if h.quality != nil {
			v := int(*h.quality)
			quality = &v
		}
		page.Hits = append(page.Hits, SearchHitRow{
			Kind: h.kind, ID: strconv.FormatInt(h.id, 10), Name: h.name,
			QualityID: quality, IconID: h.icon,
		})
	}
	return page
}

func (s *fixtureStore) Search(ctx context.Context, query string, limit int) (SearchPage, error) {
	return s.d.search(query, limit), nil
}

func (s *fixtureStore) Browse(ctx context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.BrowseResult{}, nil
}

func (s *fixtureStore) AskStore(ctx context.Context) askengine.Store { return s.d.ask }

func (s *fixtureStore) SpellEffectValues(ctx context.Context, spellID int64) (map[string]string, error) {
	if s.d.effects == nil {
		return nil, nil
	}
	return s.d.effects[spellID], nil
}

func (s *fixtureStore) Coverage(ctx context.Context) (oracle2.CoverageData, error) {
	return oracle2.CoverageData{}, nil
}

func (s *fixtureStore) ReputationFactions(ctx context.Context) ([]oracle2.ReputationFactionRow, error) {
	return nil, nil
}

func (s *fixtureStore) QuestReputationRows(ctx context.Context) ([]oracle2.QuestReputationRow, error) {
	return nil, nil
}

func (s *fixtureStore) FactionQuests(ctx context.Context, factionID int64) ([]oracle2.FactionQuestRow, error) {
	return nil, nil
}

func (s *fixtureStore) VendorsIndex(ctx context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	return nil, 0, nil
}

func (s *fixtureStore) VendorRecord(ctx context.Context, npcID int64) (*oracle2.VendorRecord, error) {
	return nil, nil
}

func (s *fixtureStore) AskCandidateFields(ctx context.Context, kind string, id int64) (map[string]any, error) {
	r := s.d.record(kind, id)
	if r == nil {
		return nil, nil
	}
	out := make(map[string]any, len(r.fields))
	for k, v := range r.fields {
		if v != nil {
			out[k] = v
		}
	}
	return out, nil
}

func (s *fixtureStore) AskSuggestions(ctx context.Context, query string) ([]askengine.Candidate, error) {
	frag := suggestionFragment(query)
	if frag == "" {
		return nil, nil
	}
	type cand struct {
		kind string
		id   int64
		name string
	}
	var all []cand
	for _, r := range s.d.items {
		all = append(all, cand{"item", r.id, r.name})
	}
	for _, r := range s.d.spells {
		all = append(all, cand{"spell", r.id, r.name})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].kind != all[j].kind {
			return all[i].kind < all[j].kind
		}
		return all[i].id < all[j].id
	})
	type scored struct {
		c    cand
		dist int
	}
	best := make([]scored, 0, 3)
	for _, c := range all {
		if strings.Contains(strings.ToLower(c.name), "deprecated") {
			continue
		}
		d := editDistanceWithin(frag, c.name, 2)
		if d > 2 {
			continue
		}
		best = append(best, scored{c, d})
	}
	sort.Slice(best, func(i, j int) bool {
		if best[i].dist != best[j].dist {
			return best[i].dist < best[j].dist
		}
		if best[i].c.kind != best[j].c.kind {
			return best[i].c.kind < best[j].c.kind
		}
		return best[i].c.id < best[j].c.id
	})
	out := make([]askengine.Candidate, 0, len(best))
	for _, b := range best {
		if len(out) >= 3 {
			break
		}
		out = append(out, askengine.Candidate{Kind: b.c.kind, ID: b.c.id, Name: b.c.name})
	}
	return out, nil
}

type fixtureAskStore struct {
	d *fixtureData
}

func (f *fixtureAskStore) BuildMeta(ctx context.Context) string { return f.d.build.Version }

func (f *fixtureAskStore) recordData(kind string, id int64) *askengine.RecordData {
	r := f.d.record(kind, id)
	if r == nil {
		return nil
	}
	return &askengine.RecordData{
		Kind:       kind,
		ID:         id,
		Name:       r.name,
		Build:      f.d.build.Version,
		Layer:      "client",
		Fields:     r.fields,
		Provenance: []string{"client (" + f.d.build.Version + ")"},
	}
}

func (f *fixtureAskStore) GetRecord(ctx context.Context, kind string, id int64) (*askengine.RecordData, error) {
	return f.recordData(kind, id), nil
}

func (f *fixtureAskStore) SearchRecordsByName(ctx context.Context, kind, name string) ([]askengine.RecordData, error) {
	needle := strings.ToLower(name)
	var out []*fixtureRecord
	switch kind {
	case "item":
		for _, r := range f.d.items {
			if strings.Contains(strings.ToLower(r.name), needle) {
				out = append(out, r)
			}
		}
	case "spell":
		for _, r := range f.d.spells {
			if strings.Contains(strings.ToLower(r.name), needle) {
				out = append(out, r)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	res := make([]askengine.RecordData, 0, len(out))
	for _, r := range out {
		res = append(res, *f.recordData(kind, r.id))
	}
	return res, nil
}

func (f *fixtureAskStore) AllNames(ctx context.Context, kind string) ([]askengine.Candidate, error) {
	var out []askengine.Candidate
	ids := make([]int64, 0)
	switch kind {
	case "item":
		for id := range f.d.items {
			ids = append(ids, id)
		}
	case "spell":
		for id := range f.d.spells {
			ids = append(ids, id)
		}
	default:
		return nil, nil
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		r := f.recordData(kind, id)
		if r == nil {
			continue
		}
		out = append(out, askengine.Candidate{Kind: kind, ID: id, Name: r.Name, Href: askKindHref(kind, id)})
	}
	return out, nil
}

func askKindHref(kind string, id int64) string {
	switch kind {
	case "item":
		return fmt.Sprintf("/items/%d", id)
	case "spell":
		return fmt.Sprintf("/spells/%d", id)
	}
	return ""
}

func (f *fixtureAskStore) RankItems(ctx context.Context, req askengine.RankRequest) (*askengine.RankResult, error) {
	if req.Unsupported != "" || !strings.Contains(strings.ToLower(req.RawQuery), "item level") {
		return nil, askengine.ErrLayerUnavailable
	}
	type row struct {
		r *askengine.RecordData
	}
	var rows []row
	for _, r := range f.d.items {
		if r.fields["item_level"] == nil {
			continue
		}
		rows = append(rows, row{r: f.recordData("item", r.id)})
	}
	sort.Slice(rows, func(i, j int) bool {
		li := rows[i].r.Fields["item_level"].(int64)
		lj := rows[j].r.Fields["item_level"].(int64)
		if li != lj {
			return li > lj
		}
		return rows[i].r.ID < rows[j].r.ID
	})
	total := len(rows)
	if total > 5 {
		total = 5
	}
	out := make([]askengine.RecordData, 0, total)
	for i := 0; i < total; i++ {
		out = append(out, *rows[i].r)
	}
	return &askengine.RankResult{Rows: out, TotalMatching: len(rows)}, nil
}

func (f *fixtureAskStore) QueryArea(ctx context.Context, req askengine.AreaRequest) (*askengine.ViewPayload, string, string, error) {
	return nil, "", "", askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryDungeonLevel(ctx context.Context, query string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryDungeonTopic(ctx context.Context, intent, target string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryItemSet(ctx context.Context, query string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryItemSources(ctx context.Context, item *askengine.RecordData) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryVendorsSoldBy(ctx context.Context, item *askengine.RecordData) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryTrainersTaughtBy(ctx context.Context, spell *askengine.RecordData) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryReputation(ctx context.Context, query string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryRareNPCs(ctx context.Context, zoneQuery string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryFlightRoute(ctx context.Context, fromQuery, toQuery string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryQuestChain(ctx context.Context, query string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryMapLocate(ctx context.Context, query string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

func (f *fixtureAskStore) QueryDiff(ctx context.Context, query string) (*askengine.Response, error) {
	return nil, askengine.ErrLayerUnavailable
}

// withDeprecatedClone adds item 26, the DEPRECATED clone used by the
// ambiguity assertions.
func (d *fixtureData) withDeprecatedClone() {
	d.items[26] = itemRecord(26, "Worn Shortsword DEPRECATED", 3, 1, 1, 135274, "", true)
}

// withUnresolvedSpell sets spell 2 to the unresolved-placeholder text.
func (d *fixtureData) withUnresolvedSpell() {
	d.spells[2] = spellRecord(2, "Spark", strptr("Sub"), strptr("Stuns for $d."), strptr("Stuns for $d."))
	d.effects[2] = nil
}

// QueryAreaText keeps the fixture a complete askengine.Store now that the
// interface carries the area-text lookup (S6).
func (f *fixtureAskStore) QueryAreaText(ctx context.Context, text string) (*askengine.Response, error) {
	return nil, nil
}
