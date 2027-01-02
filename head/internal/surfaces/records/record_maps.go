package records

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultRecordMapArtDir = "/home/ian/notthott-maps/zone/art"
	locationTableCap       = 10
	itemSourceRowCap       = 30
	trainerRowCap          = 100
	questMapCap            = 3
)

// StatementQuerier fetches raw statements for several kinds and entity IDs at once.
// It is an optional extension on top of Querier so hermetic tests can supply
// statement rows without PostgreSQL.
type StatementQuerier interface {
	QueryStatementsByKinds(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error)
}

type pgStatementQuerier struct {
	pool *pgxpool.Pool
}

func (p pgStatementQuerier) QueryStatementsByKinds(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	out := make([]oracle2.StatementRow, 0)
	if p.pool == nil || len(kinds) == 0 || len(entityIDs) == 0 {
		return out, nil
	}
	rows, err := p.pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = ANY($1) AND entity_id = ANY($2)
 ORDER BY kind, entity_id, property, rank DESC, guid ASC`, kinds, entityIDs)
	if err != nil {
		return nil, fmt.Errorf("query related statements: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r oracle2.StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan related statement: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// VendorStockQuerier is the optional exact item-membership vendor stock read
// used by the Sold by union so the item page matches the API and ask answer.
type VendorStockQuerier interface {
	VendorStockStatementsForItem(ctx context.Context, itemID int64) ([]oracle2.StatementRow, error)
}

func (p pgStatementQuerier) VendorStockStatementsForItem(ctx context.Context, itemID int64) ([]oracle2.StatementRow, error) {
	return oracle2.VendorStockStatementsForItem(ctx, p.pool, itemID)
}

// ItemLearnEdgesForItem implements ItemLearnEdgeForItemQuerier via the
// pg_spell_learn_edge sidecar (one indexed query).
func (p pgStatementQuerier) ItemLearnEdgesForItem(ctx context.Context, itemID int64) ([]oracle2.SpellLearnEdge, error) {
	return oracle2.ItemLearnEdgesForItemPG(ctx, p.pool, itemID)
}

// ItemRecipeTeachForItem implements ItemRecipeTeachForItemQuerier via the
// pg_item_recipe_teach_item sidecar (one indexed query).
func (p pgStatementQuerier) ItemRecipeTeachForItem(ctx context.Context, itemID int64) (*oracle2.HeldRecipeTeach, error) {
	return oracle2.ItemRecipeTeachForItemPG(ctx, p.pool, itemID)
}

// ItemRecipeTeachBooksForSpellQuerier is the targeted spell-page extension
// checked first; live PG queriers implement it via the recipe-link sidecar.
type ItemRecipeTeachBooksForSpellQuerier interface {
	ItemRecipeBookMatchesForSpell(ctx context.Context, spellID int64) ([]oracle2.RecipeBookMatch, error)
}

// ItemRecipeBookMatchesForSpell implements ItemRecipeTeachBooksForSpellQuerier.
func (p pgStatementQuerier) ItemRecipeBookMatchesForSpell(ctx context.Context, spellID int64) ([]oracle2.RecipeBookMatch, error) {
	return oracle2.RecipeBookMatchesForSpellPG(ctx, p.pool, spellID)
}

// MapPinVM is one plotted marker at 0-100 zone-percent coordinates. Pins never
// draw text inside <svg> so Method M map_label_words stays 0.
type MapPinVM struct {
	XPct  float64
	YPct  float64
	Href  string
	Color string
	Label string // short aria-label describing the pin
}

// RecordMapVM renders one zone UiMap either with sidecar client art (pixel
// viewBox) or, only when art is genuinely absent, a 0-100 schematic grid.
type RecordMapVM struct {
	ZoneAreaID string
	ZoneName   string
	ZoneHref   string
	UIMapID    int64
	HasArt     bool
	ArtURL     string
	ArtW       int
	ArtH       int
	Pins       []MapPinVM
	PinLinks   []LinkedEntity
	Legend     string
	Note       string
	Build      string
}

func mapPinCX(m RecordMapVM, xpct float64) string {
	if m.HasArt && m.ArtW > 0 {
		return strconv.FormatFloat(xpct*float64(m.ArtW)/100.0, 'f', 2, 64)
	}
	return strconv.FormatFloat(xpct, 'f', 2, 64)
}

func mapPinCY(m RecordMapVM, ypct float64) string {
	if m.HasArt && m.ArtH > 0 {
		return strconv.FormatFloat(ypct*float64(m.ArtH)/100.0, 'f', 2, 64)
	}
	return strconv.FormatFloat(ypct, 'f', 2, 64)
}

func mapPinRadius(m RecordMapVM) string {
	if m.HasArt && m.ArtW > 0 {
		r := float64(m.ArtW) * 0.011
		return strconv.FormatFloat(r, 'f', 2, 64)
	}
	return "2.4"
}

func mapPinStrokeWidth(m RecordMapVM) string {
	if m.HasArt && m.ArtW > 0 {
		return strconv.FormatFloat(float64(m.ArtW)*0.002, 'f', 2, 64)
	}
	return "0.45"
}

func mapViewBox(m RecordMapVM) string {
	if m.HasArt && m.ArtW > 0 && m.ArtH > 0 {
		return fmt.Sprintf("0 0 %d %d", m.ArtW, m.ArtH)
	}
	return "0 0 100 100"
}

func recordMapArtDir() string {
	if d := strings.TrimSpace(os.Getenv("NOTTHOTT_MAP_ART_DIR")); d != "" {
		return d
	}
	return defaultRecordMapArtDir
}

// findRecordMapArt locates a <uimap>.png in the sidecar directory and decodes
// its real pixel dimensions. The served URL matches the /map-art/{file} route
// registered by the zones surface.
func findRecordMapArt(uimapID int64) (artURL string, w, h int, ok bool) {
	if uimapID <= 0 {
		return "", 0, 0, false
	}
	dir := recordMapArtDir()
	file := strconv.FormatInt(uimapID, 10) + ".png"
	cands := []string{
		filepath.Join(dir, file),
		filepath.Join(dir, "zone", "art", file),
		filepath.Join(dir, "zone", file),
	}
	for _, full := range cands {
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			continue
		}
		f, err := os.Open(full)
		if err != nil {
			continue
		}
		cfg, _, derr := image.DecodeConfig(f)
		_ = f.Close()
		if derr == nil && cfg.Width > 0 && cfg.Height > 0 {
			return "/map-art/" + file, cfg.Width, cfg.Height, true
		}
	}
	return "", 0, 0, false
}

func newRecordMapVM(areaID int64, zoneName string, uimapID int64, build string, pins []MapPinVM) RecordMapVM {
	zid := strconv.FormatInt(areaID, 10)
	m := RecordMapVM{
		ZoneAreaID: zid,
		ZoneName:   zoneName,
		ZoneHref:   "/zones/" + zid,
		UIMapID:    uimapID,
		Pins:       pins,
		Build:      build,
	}
	if url, w, h, ok := findRecordMapArt(uimapID); ok {
		m.HasArt = true
		m.ArtURL = url
		m.ArtW = w
		m.ArtH = h
	}
	return m
}

// View models for the additive detail sections.

type LocationRowVM struct {
	ZoneHref string
	ZoneName string
	XPct     string
	YPct     string
	Layer    string
}

type LocationsSectionVM struct {
	Kind        string
	Rows        []LocationRowVM
	TotalPoints int
	PrimaryMap  *RecordMapVM
	OtherZones  []LinkedEntity
	HasPolestar bool
	Build       string
	VendorLink  *LinkedEntity
	// InteriorLinks are the distinct dungeon interiors from npc_spawn
	// interior_points statements (empty/nil keeps legacy markup identical).
	InteriorLinks []NPCInteriorLinkVM
	InteriorTotal int
	InteriorProv  []string
}

type QuestLocationsVM struct {
	Maps      []RecordMapVM
	Unplotted []LinkedEntity
	MoreZones int
	Build     string
}

type VendorStockRowVM struct {
	ItemLink    LinkedEntity
	IconID      int64
	StackText   string
	LimitText   string
	HasLimit    bool
	PriceText   string
	PriceCopper int64
}

type VendorPositionRowVM struct {
	ZoneLink LinkedEntity
	Coords   string
}

type VendorExtrasVM struct {
	Stock          []VendorStockRowVM
	StockTotal     int
	HasLimitColumn bool
	Positions      []VendorPositionRowVM
	PositionsTotal int
	PositionMap    *RecordMapVM
	NPCPageLink    *LinkedEntity
	Build          string
}

type ItemSourceRowVM struct {
	SourceHref string
	SourceName string
	SourceText string
	Basis      string
	ChanceText string
	Layer      string
}

type ItemSourcesVM struct {
	Rows            []ItemSourceRowVM
	QuestRewards    []LinkedEntity
	Total           int
	LayersText      string
	LayerBuildsText string
	Build           string
	GapNote         string
}

// ForeverFraddonsAttribution is the slice-level display attribution for the
// annot:foreverfraddons layer (Wave-2 vend/start fills). Per-row src badges are
// absent from the pinned slice, so attribution is slice-level only.
const ForeverFraddonsAttribution = "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)"

// ItemSoldByRowVM is one vendor NPC row in the Sold by section. Note carries
// the optional base-stock / base-restock annotation for limited-stock items
// (empty for non-limited vendors).
type ItemSoldByRowVM struct {
	LinkedEntity
	Note string
}

// ItemSoldByVM lists the vendor NPCs that sell an item from the additive
// annot:foreverfraddons item_source.sold_by statement.
type ItemSoldByVM struct {
	Rows        []ItemSoldByRowVM
	Total       int
	Layer       string
	Build       string
	Source      string
	Attribution string
}

// QuestStarterItemsVM lists the items that start a quest from the additive
// annot:foreverfraddons quest.starter_items statement (never NPC givers).
type QuestStarterItemsVM struct {
	Rows        []LinkedEntity
	Total       int
	Layer       string
	Build       string
	Source      string
	Attribution string
}

// ItemDroppedByRowVM is one NPC loot-drop source for the Dropped by section.
// ChancePer10000 is the raw per-10,000 integer (0 = rate unknown, rendered as
// "rate unknown", never "0%").
type ItemDroppedByRowVM struct {
	NPC            LinkedEntity
	ChancePer10000 int64
	ChanceText     string
}

// ItemDroppedByVM lists the NPC loot-drop sources from the additive
// annot:foreverfraddons item_source.dropped_by statement.
type ItemDroppedByVM struct {
	Rows        []ItemDroppedByRowVM
	Total       int
	Layer       string
	Build       string
	Source      string
	Attribution string
}

// ItemCraftedByReagentVM is one exact reagent row for the Crafted by section.
type ItemCraftedByReagentVM struct {
	Item  LinkedEntity
	Count int64
}

// ItemCraftedByRecipeVM is one crafting recipe in the Crafted by section.
type ItemCraftedByRecipeVM struct {
	RecipeSpell          LinkedEntity
	RecipeSpellID        int64
	SkillLine            int64
	SkillLineName        string
	SkillLineLabel       string
	LearnableSkill       int64
	LearnableSkillSource string
	YellowSkill          int64
	GreySkill            int64
	SkillThresholdSource string
	TrainerNPCs          []LinkedEntity
	RecipeItems          []LinkedEntity
	Reagents             []ItemCraftedByReagentVM
}

// ItemCraftedByVM lists the crafting recipes from the additive
// annot:foreverfraddons item_source.crafted_by statement.
type ItemCraftedByVM struct {
	Recipes             []ItemCraftedByRecipeVM
	Total               int
	Layer               string
	Build               string
	Source              string
	Attribution         string
	SkillLineNameSource string
}

type SpellTrainerRowVM struct {
	TrainerLink LinkedEntity
	LevelText   string
	CostText    string
	RankText    string
	Layer       string
	Derivation  string
	EGPObserved bool
	Attribution string
	// ZoneName/ZoneHref/CoordsText are filled ONLY from held NPC location data
	// (zone name from the zone entity / world:questie verified zone-percent spawn
	// point). Empty means not held — never invented.
	ZoneName   string
	ZoneHref   string
	CoordsText string
}

// SpellLearnedFromVM is one client item→teach-spell source (tier-0
// ItemXItemEffect → ItemEffect TriggerType=6 on the pinned client build).
type SpellLearnedFromVM struct {
	ItemLink  LinkedEntity
	LevelText string
	IconID    int64
	Layer     string
	Build     string
	Source    string
}

// SpellRecipeBookVM is one held recipe-book item that teaches a spell (the
// reverse view of the client-corroborated annot:foreverfraddons
// item.recipe_teaches layer).
type SpellRecipeBookVM struct {
	ItemLink LinkedEntity
}

type SpellTrainersVM struct {
	Rows            []SpellTrainerRowVM
	Total           int
	LayerBuildsText string
	Build           string
	// Client item-taught learn sources (learned_from_items statement, layer client).
	LearnedFrom          []SpellLearnedFromVM
	LearnedFromTotal     int
	LearnedFromLayerText string
	LearnedFromSource    string
	// Held recipe-book item sources (reverse item.recipe_teaches index).
	RecipeBooks          []SpellRecipeBookVM
	RecipeBooksTotal     int
	RecipeBooksLayerText string
}

// ItemSourceMapVM plots up to 2 zone maps for positioned NPC item sources.
// Total plotted pins across the block stay <= 30 so the section never becomes
// a wall of overlapping dots and caption counts stay exact.
type ItemSourceMapVM struct {
	Maps            []RecordMapVM
	TotalSourceNPCs int
	PositionedNPCs  int
	DrawnNPCs       int
	Caption         string
	CaptionProv     string
	Build           string
}

// SpellTrainerMapVM plots up to 2 zone maps for positioned spell trainers.
type SpellTrainerMapVM struct {
	Maps            []RecordMapVM
	TotalTrainers   int
	PositionedCount int
	PlottedCount    int
	Caption         string
	Build           string
}

func pinCountPhrase(n int) string {
	if n == 1 {
		return "1 pin"
	}
	return fmt.Sprintf("%d pins", n)
}

// Raw statement payload shapes.

type spawnPointRaw struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Map int64   `json:"map"`
}

type itemSourceRaw struct {
	SourceID   int64    `json:"source_id"`
	SourceKind string   `json:"source_kind"`
	Chance     *float64 `json:"chance"`
}

type trainerServiceRaw struct {
	NPCID       int64          `json:"npc_id"`
	Level       any            `json:"level"`
	RankText    string         `json:"rank_text"`
	Costs       map[string]any `json:"costs"`
	CostCopper  any            `json:"cost_copper"`
	Derivation  string         `json:"derivation"`
	EGPObserved bool           `json:"eg_observed"`
	SourceLayer string         `json:"source_layer"`
	SourceBuild string         `json:"source_build"`
	Attribution string         `json:"attribution"`
	ClassName   string         `json:"class_name"`
}

type vendorStockRaw struct {
	ItemID         int64          `json:"item_id"`
	Name           string         `json:"name"`
	Stack          *int64         `json:"stack"`
	Limit          *int64         `json:"limit"`
	Costs          map[string]any `json:"costs"`
	ClientBuyPrice *int64         `json:"client_buy_price"`
}

type vendorPositionRaw struct {
	UIMap  int64   `json:"ui_map"`
	MapX   float64 `json:"map_x"`
	MapY   float64 `json:"map_y"`
	ZoneID int64   `json:"zone_id"`
}

func validZonePct(x, y float64) bool {
	return !math.IsNaN(x) && !math.IsNaN(y) && !math.IsInf(x, 0) && !math.IsInf(y, 0) &&
		x >= 0 && x <= 100 && y >= 0 && y <= 100
}

// verifiedSpawnPoints extracts ONLY layer='world:questie' points rows that are
// zone percentages (0..100, never -1). Reports whether world:polestar points rows
// were also present for the honest unplotted note.
func verifiedSpawnPoints(stmts []oracle2.StatementRow, entityID string) (pts []spawnPointRaw, totalPts int, hasPolestar bool) {
	for _, st := range stmts {
		if st.EntityID != entityID || st.Property != "points" {
			continue
		}
		if st.Layer == "world:polestar" {
			if arr, ok := decodeJSONArray[spawnPointRaw](st.ValueJSON); ok && len(arr) > 0 {
				hasPolestar = true
			}
			continue
		}
		if st.Layer != "world:questie" {
			continue
		}
		arr, ok := decodeJSONArray[spawnPointRaw](st.ValueJSON)
		if !ok {
			continue
		}
		for _, p := range arr {
			if !validZonePct(p.X, p.Y) || p.Map <= 0 {
				continue
			}
			pts = append(pts, p)
		}
	}
	return pts, len(pts), hasPolestar
}

func decodeJSONInt64(raw string) (int64, bool) {
	s, ok := oracle2.DecodeJSONString(strings.TrimSpace(raw))
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v, err == nil
}

type zoneInfo struct {
	AreaID  int64
	Name    string
	UIMapID int64
}

func loadZoneInfos(
	ctx context.Context,
	stmtSrc StatementQuerier,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	allNames map[oracle2.EntityRef]string,
	areaIDs []int64,
) map[int64]zoneInfo {
	uniq := map[int64]bool{}
	var refs []oracle2.EntityRef
	for _, id := range areaIDs {
		if id <= 0 || uniq[id] {
			continue
		}
		uniq[id] = true
		refs = append(refs, oracle2.EntityRef{Kind: "zone", ID: strconv.FormatInt(id, 10)})
	}
	if len(refs) > 0 && ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}
	out := make(map[int64]zoneInfo, len(areaIDs))
	for _, id := range areaIDs {
		zi := out[id]
		zi.AreaID = id
		zi.Name = allNames[oracle2.EntityRef{Kind: "zone", ID: strconv.FormatInt(id, 10)}]
		out[id] = zi
	}
	if stmtSrc == nil || len(areaIDs) == 0 {
		for id, zi := range out {
			if zi.Name == "" {
				zi.Name = fmt.Sprintf("Zone %d", id)
				out[id] = zi
			}
		}
		return out
	}
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r.ID)
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"zone"}, ids)
	if err == nil {
		for _, st := range stmts {
			if st.Kind != "zone" {
				continue
			}
			id, perr := strconv.ParseInt(st.EntityID, 10, 64)
			if perr != nil {
				continue
			}
			zi := out[id]
			zi.AreaID = id
			switch st.Property {
			case "uimap_id":
				if v, ok := decodeJSONInt64(st.ValueJSON); ok && v > 0 && zi.UIMapID == 0 {
					zi.UIMapID = v
				}
			case "name":
				if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && s != "" && zi.Name == "" {
					zi.Name = s
				}
			}
			out[id] = zi
		}
	}
	for id, zi := range out {
		if zi.Name == "" {
			zi.Name = fmt.Sprintf("Zone %d", id)
		}
		out[id] = zi
	}
	return out
}

func copyNames(src map[oracle2.EntityRef]string) map[oracle2.EntityRef]string {
	dst := make(map[oracle2.EntityRef]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func lookupEntityName(names map[oracle2.EntityRef]string, kind, id, fallbackKindLabel string) string {
	if n := names[oracle2.EntityRef{Kind: kind, ID: id}]; n != "" {
		return n
	}
	return fallbackKindLabel + " " + id
}

// spawnLayerBuild returns the target build stamped on the layer statements
// (e.g. world:questie npc_spawn rows), falling back to the passed build when
// no statement carries one. Layer builds differ from the site-wide statements
// build and must never be presented as the layer's build (dwight F3).
func spawnLayerBuild(stmts []oracle2.StatementRow, fallback string) string {
	out := ""
	for _, st := range stmts {
		if st.TargetBuild > out {
			out = st.TargetBuild
		}
	}
	if out == "" {
		return fallback
	}
	return out
}

// layerTargetBuild returns the target build stamped on the statements of one
// named layer, falling back when no matching statement carries one. Sections
// that name a single layer must not borrow another layer's build from the same
// query (world:questie spawn points are read alongside world:polestar yard
// points, and item sources mix world:eglink with world:polestar).
func layerTargetBuild(stmts []oracle2.StatementRow, layer, fallback string) string {
	out := ""
	for _, st := range stmts {
		if st.Layer != layer || st.TargetBuild == "" {
			continue
		}
		if st.TargetBuild > out {
			out = st.TargetBuild
		}
	}
	if out == "" {
		return fallback
	}
	return out
}

// layerBuildsText renders "layer · build X, layer2 · build Y" for sorted layers
// so a multi-layer section attributes each layer's own pin, never one build.
func layerBuildsText(stmts []oracle2.StatementRow, layers []string, fallback string) string {
	parts := make([]string, 0, len(layers))
	for _, l := range layers {
		if b := layerTargetBuild(stmts, l, fallback); b != "" {
			parts = append(parts, l+" · build "+b)
		} else {
			parts = append(parts, l)
		}
	}
	return strings.Join(parts, ", ")
}

func buildNPCOrObjectLocations(
	ctx context.Context,
	kind, id string,
	byProp map[string]oracle2.FieldRow,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
	build string,
) (*LocationsSectionVM, error) {
	if stmtSrc == nil {
		return &LocationsSectionVM{Kind: kind, Build: build}, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{kind + "_spawn"}, []string{id})
	if err != nil {
		return nil, err
	}
	pts, total, hasPolestar := verifiedSpawnPoints(stmts, id)
	// Locations rows carry the world:questie spawn layer's own build, not the
	// site-wide statements build (dwight F3: /npcs/66 labeled 71619 while the
	// npc_spawn layer is 69893). Fall back to the passed build when the layer
	// rows carry no target build.
	build = spawnLayerBuild(stmts, build)

	// Group verified zone-% points by AreaTable area ID.
	byArea := make(map[int64][]spawnPointRaw)
	for _, p := range pts {
		byArea[p.Map] = append(byArea[p.Map], p)
	}
	areaIDs := make([]int64, 0, len(byArea))
	for a := range byArea {
		areaIDs = append(areaIDs, a)
	}
	sort.Slice(areaIDs, func(i, j int) bool {
		// Primary zone first: most verified points, tie-break by area ID.
		if len(byArea[areaIDs[i]]) != len(byArea[areaIDs[j]]) {
			return len(byArea[areaIDs[i]]) > len(byArea[areaIDs[j]])
		}
		return areaIDs[i] < areaIDs[j]
	})
	zinfos := loadZoneInfos(ctx, stmtSrc, ensureNames, allNames, areaIDs)

	sec := &LocationsSectionVM{
		Kind:        kind,
		TotalPoints: total,
		HasPolestar: hasPolestar,
		Build:       build,
	}
	for i, a := range areaIDs {
		zi := zinfos[a]
		for _, p := range byArea[a] {
			if len(sec.Rows) >= locationTableCap {
				continue
			}
			sec.Rows = append(sec.Rows, LocationRowVM{
				ZoneHref: fmt.Sprintf("/zones/%d", a),
				ZoneName: zi.Name,
				XPct:     strconv.FormatFloat(p.X, 'f', -1, 64),
				YPct:     strconv.FormatFloat(p.Y, 'f', -1, 64),
				Layer:    "world:questie",
			})
		}
		if i == 0 {
			p := byArea[a][0]
			onePin := []MapPinVM{{
				XPct:  p.X,
				YPct:  p.Y,
				Color: "#5eb98a",
				Label: fmt.Sprintf("%s spawn marker at %.2f, %.2f", zi.Name, p.X, p.Y),
			}}
			m := newRecordMapVM(a, zi.Name, zi.UIMapID, build, onePin)
			pointWord := "points"
			if len(byArea[a]) == 1 {
				pointWord = "point"
			}
			m.Note = fmt.Sprintf("1 pin for %d verified zone %s here (%d total) · world:questie", len(byArea[a]), pointWord, total)
			sec.PrimaryMap = &m
		} else {
			sec.OtherZones = append(sec.OtherZones, LinkedEntity{Href: fmt.Sprintf("/zones/%d", a), Name: zi.Name})
		}
	}

	if kind == "npc" {
		vstmts, verr := stmtSrc.QueryStatementsByKinds(ctx, []string{"vendor"}, []string{id})
		if verr == nil {
			for _, st := range vstmts {
				if st.Kind == "vendor" && st.EntityID == id {
					nm := lookupEntityName(allNames, "npc", id, "NPC")
					sec.VendorLink = &LinkedEntity{Href: "/vendors/" + id, Name: nm}
					break
				}
			}
		}
	}
	return sec, nil
}

func questNPCRefs(byProp map[string]oracle2.FieldRow) (giverIDs, finisherIDs []int64) {
	seenG, seenF := map[int64]bool{}, map[int64]bool{}
	if r, ok := byProp["givers"]; ok {
		if arr, ok := decodeJSONArray[jsonEntityLink](r.ValueJSON); ok {
			for _, el := range arr {
				if el.Kind == "npc" && el.ID > 0 && !seenG[el.ID] {
					seenG[el.ID] = true
					giverIDs = append(giverIDs, el.ID)
				}
			}
		}
	}
	if r, ok := byProp["finishers"]; ok {
		if arr, ok := decodeJSONArray[jsonEntityLink](r.ValueJSON); ok {
			for _, el := range arr {
				if el.Kind == "npc" && el.ID > 0 && !seenF[el.ID] {
					seenF[el.ID] = true
					finisherIDs = append(finisherIDs, el.ID)
				}
			}
		}
	}
	return giverIDs, finisherIDs
}

func buildQuestLocations(
	ctx context.Context,
	byProp map[string]oracle2.FieldRow,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
	build string,
) (*QuestLocationsVM, error) {
	givers, finishers := questNPCRefs(byProp)
	var objectiveIDs []int64
	{
		seenObj := map[int64]bool{}
		if r, ok := byProp["typed_objectives"]; ok {
			arr, ok := decodeJSONArray[struct {
				Kind   string `json:"kind"`
				Target *int64 `json:"target"`
			}](r.ValueJSON)
			if ok {
				for _, el := range arr {
					if el.Kind == "kill" && el.Target != nil && *el.Target > 0 && !seenObj[*el.Target] {
						seenObj[*el.Target] = true
						objectiveIDs = append(objectiveIDs, *el.Target)
					}
				}
			}
		}
	}
	if len(givers) == 0 && len(finishers) == 0 && len(objectiveIDs) == 0 {
		return nil, nil
	}
	idsSet := map[string]bool{}
	var ids []string
	for _, nid := range append(append(append([]int64{}, givers...), finishers...), objectiveIDs...) {
		s := strconv.FormatInt(nid, 10)
		if !idsSet[s] {
			idsSet[s] = true
			ids = append(ids, s)
		}
	}
	refs := make([]oracle2.EntityRef, 0, len(ids))
	for _, s := range ids {
		refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: s})
	}
	if ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}

	var stmts []oracle2.StatementRow
	if stmtSrc != nil {
		var err error
		stmts, err = stmtSrc.QueryStatementsByKinds(ctx, []string{"npc_spawn"}, ids)
		if err != nil {
			return nil, err
		}
	}

	// Gather each NPC's verified zone-% points grouped by area ID.
	build = spawnLayerBuild(stmts, build)
	ptsByNPCArea := make(map[string]map[int64][]spawnPointRaw)
	areaSet := map[int64]bool{}
	for _, s := range ids {
		pts, _, _ := verifiedSpawnPoints(stmts, s)
		m := make(map[int64][]spawnPointRaw)
		for _, p := range pts {
			m[p.Map] = append(m[p.Map], p)
			areaSet[p.Map] = true
		}
		ptsByNPCArea[s] = m
	}
	var areaIDs []int64
	for a := range areaSet {
		areaIDs = append(areaIDs, a)
	}
	sort.Slice(areaIDs, func(i, j int) bool { return areaIDs[i] < areaIDs[j] })
	zinfos := loadZoneInfos(ctx, stmtSrc, ensureNames, allNames, areaIDs)

	type npcOnMap struct {
		npcID int64
		p     spawnPointRaw
		g, t  bool
	}
	type mapBucket struct {
		areaID int64
		byNPC  map[int64]*npcOnMap
		order  []int64
	}
	buckets := make(map[int64]*mapBucket)
	getBucket := func(areaID int64) *mapBucket {
		b, ok := buckets[areaID]
		if !ok {
			b = &mapBucket{areaID: areaID, byNPC: make(map[int64]*npcOnMap)}
			buckets[areaID] = b
		}
		return b
	}
	addRole := func(roleList []int64, isGiver bool) {
		for _, nid := range roleList {
			s := strconv.FormatInt(nid, 10)
			for _, a := range areaIDs {
				pts := ptsByNPCArea[s][a]
				if len(pts) == 0 {
					continue
				}
				b := getBucket(a)
				e, exists := b.byNPC[nid]
				if !exists {
					e = &npcOnMap{npcID: nid, p: pts[0]}
					b.byNPC[nid] = e
					b.order = append(b.order, nid)
				}
				if isGiver {
					e.g = true
				} else {
					e.t = true
				}
			}
		}
	}
	addRole(givers, true)
	addRole(finishers, false)
	// Pure kill-objective NPCs add map presence without setting G or T flags.
	for _, nid := range objectiveIDs {
		s := strconv.FormatInt(nid, 10)
		for _, a := range areaIDs {
			pts := ptsByNPCArea[s][a]
			if len(pts) == 0 {
				continue
			}
			b := getBucket(a)
			if _, exists := b.byNPC[nid]; !exists {
				b.byNPC[nid] = &npcOnMap{npcID: nid, p: pts[0]}
				b.order = append(b.order, nid)
			}
		}
	}

	out := &QuestLocationsVM{Build: build}
	for _, a := range areaIDs {
		b := buckets[a]
		if b == nil || len(b.order) == 0 {
			continue
		}
		if len(out.Maps) >= questMapCap {
			out.MoreZones++
			continue
		}
		zi := zinfos[a]
		m := newRecordMapVM(a, zi.Name, zi.UIMapID, build, nil)
		hasObjectivePin := false
		for _, nid := range b.order {
			e := b.byNPC[nid]
			ns := strconv.FormatInt(nid, 10)
			name := lookupEntityName(allNames, "npc", ns, "NPC")
			color := "#e8c15a"
			roleSuffix := " (G)"
			if e.g && e.t {
				color = "#c792ea"
				roleSuffix = " (G, T)"
			} else if e.t {
				color = "#5eb98a"
				roleSuffix = " (T)"
			} else if !e.g {
				color = "#8fb3e8"
				roleSuffix = " (O)"
				hasObjectivePin = true
			}
			m.Pins = append(m.Pins, MapPinVM{
				XPct:  e.p.X,
				YPct:  e.p.Y,
				Href:  "/npcs/" + ns,
				Color: color,
				Label: fmt.Sprintf("%s %s (%.2f, %.2f)", strings.TrimSpace(roleSuffix), name, e.p.X, e.p.Y),
			})
			m.PinLinks = append(m.PinLinks, LinkedEntity{Href: "/npcs/" + ns, Name: name, Suffix: roleSuffix})
		}
		m.Legend = "G pickup · T turn-in"
		if hasObjectivePin {
			m.Legend += " · O kill objective"
		}
		m.Note = fmt.Sprintf("%s · world:questie", pinCountPhrase(len(m.Pins)))
		out.Maps = append(out.Maps, m)
	}

	// Givers/finishers with zero verified zone-% coordinates anywhere.
	seenUnplotted := map[string]bool{}
	for _, nid := range append(append([]int64{}, givers...), finishers...) {
		ns := strconv.FormatInt(nid, 10)
		if seenUnplotted[ns] {
			continue
		}
		totalPts := 0
		for _, pm := range ptsByNPCArea[ns] {
			totalPts += len(pm)
		}
		if totalPts == 0 {
			seenUnplotted[ns] = true
			out.Unplotted = append(out.Unplotted, LinkedEntity{
				Href: "/npcs/" + ns,
				Name: lookupEntityName(allNames, "npc", ns, "NPC"),
			})
		}
	}
	return out, nil
}

func costCopperVal(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		v, err := n.Int64()
		return v, err == nil
	case string:
		v, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return v, err == nil
	}
	return 0, false
}

func numericCostKey(s string) (int64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v, err == nil
}

// formatTrainerCostMap mirrors oracle2.decodeCosts + layerindex.formatTrainerCosts:
// keys sorted numerically first, copper formatted via render.FormatMoney and
// labelled with its raw cost key so currency units are never invented.
func formatTrainerCostMap(costs map[string]any) string {
	if len(costs) == 0 {
		return "—"
	}
	keys := make([]string, 0, len(costs))
	for k := range costs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ai, aok := numericCostKey(keys[i])
		bi, bok := numericCostKey(keys[j])
		if aok && bok {
			return ai < bi
		}
		if aok != bok {
			return aok
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		copper, ok := costCopperVal(costs[k])
		if !ok {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s: %s", k, render.FormatMoney(copper)))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

func buildSpellTrainers(
	ctx context.Context,
	id string,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
	build string,
) (*SpellTrainersVM, error) {
	vm := &SpellTrainersVM{Build: build}
	if stmtSrc == nil {
		return vm, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"trainer_service"}, []string{id})
	if err != nil {
		return nil, err
	}
	// Client item-taught sources (tier-0): `learned_from_items` on the spell
	// entity (layer client, build 1.60.1.71619).
	spellStmts, _ := stmtSrc.QueryStatementsByKinds(ctx, []string{"spell"}, []string{id})
	var learnedRaw []SpellLearnedFromVM
	learnedLayers := map[string]bool{}
	for _, st := range spellStmts {
		if st.Kind != "spell" || st.EntityID != id || st.Property != "learned_from_items" {
			continue
		}
		items, ok := oracle2.DecodeLearnedFromItems(st.ValueJSON)
		if !ok {
			continue
		}
		for _, it := range items {
			if it.ItemID <= 0 {
				continue
			}
			lvl := ""
			if it.RequiredLevel > 0 {
				lvl = strconv.FormatInt(it.RequiredLevel, 10)
			}
			learnedRaw = append(learnedRaw, SpellLearnedFromVM{
				ItemLink: LinkedEntity{
					Href: "/items/" + strconv.FormatInt(it.ItemID, 10),
					Name: lookupEntityName(allNames, "item", strconv.FormatInt(it.ItemID, 10), "Item"),
				},
				LevelText: lvl,
				IconID:    it.IconID,
				Layer:     st.Layer,
				Build:     st.TargetBuild,
				Source:    st.Source,
			})
			if st.Layer != "" {
				learnedLayers[st.Layer] = true
			}
			if vm.LearnedFromSource == "" {
				vm.LearnedFromSource = st.Source
			}
		}
	}
	if len(learnedRaw) > 0 {
		if ensureNames != nil {
			refs := make([]oracle2.EntityRef, 0, len(learnedRaw))
			for _, li := range learnedRaw {
				refs = append(refs, oracle2.EntityRef{Kind: "item", ID: strings.TrimPrefix(li.ItemLink.Href, "/items/")})
			}
			_ = ensureNames(ctx, refs)
		}
		for i := range learnedRaw {
			idStr := strings.TrimPrefix(learnedRaw[i].ItemLink.Href, "/items/")
			learnedRaw[i].ItemLink.Name = lookupEntityName(allNames, "item", idStr, "Item")
		}
		vm.LearnedFrom = learnedRaw
		vm.LearnedFromTotal = len(learnedRaw)
		ll := make([]string, 0, len(learnedLayers))
		for l := range learnedLayers {
			ll = append(ll, l)
		}
		sort.Strings(ll)
		vm.LearnedFromLayerText = layerBuildsText(spellStmts, ll, build)
	}
	// Held recipe-book item sources (reverse item.recipe_teaches index): the
	// same books the spell API reports in fields.recipe_book_items and Ask
	// answers with for learn-source queries. Omitted when none exist.
	if sid, serr := strconv.ParseInt(strings.TrimSpace(id), 10, 64); serr == nil && sid > 0 {
		var ids []int64
		buildByItem := map[int64]string{}
		handled := false
		if bq, ok := stmtSrc.(ItemRecipeTeachBooksForSpellQuerier); ok {
			if ms, merr := bq.ItemRecipeBookMatchesForSpell(ctx, sid); merr == nil {
				handled = true
				for _, m := range ms {
					if m.ItemID > 0 {
						ids = append(ids, m.ItemID)
						buildByItem[m.ItemID] = m.TargetBuild
					}
				}
			}
		}
		if !handled {
			if rq, ok := stmtSrc.(ItemRecipeTeachesQuerier); ok {
				if byItem, rerr := rq.ItemRecipeTeachMap(ctx); rerr == nil && len(byItem) > 0 {
					ids = oracle2.RecipeTeachItemIDsForSpell(byItem, sid)
					for _, iid := range ids {
						if rt, ok2 := byItem[iid]; ok2 {
							buildByItem[iid] = rt.TargetBuild
						}
					}
				}
			}
		}
		if len(ids) > 0 {
			if ensureNames != nil {
				refs := make([]oracle2.EntityRef, 0, len(ids))
				for _, iid := range ids {
					refs = append(refs, oracle2.EntityRef{Kind: "item", ID: strconv.FormatInt(iid, 10)})
				}
				_ = ensureNames(ctx, refs)
			}
			raw := make([]SpellRecipeBookVM, 0, len(ids))
			buildSet := map[string]bool{}
			for _, iid := range ids {
				idStr := strconv.FormatInt(iid, 10)
				raw = append(raw, SpellRecipeBookVM{ItemLink: LinkedEntity{
					Href: "/items/" + idStr,
					Name: lookupEntityName(allNames, "item", idStr, "Item"),
				}})
				if tb := strings.TrimSpace(buildByItem[iid]); tb != "" {
					buildSet[tb] = true
				}
			}
			vm.RecipeBooks = raw
			vm.RecipeBooksTotal = len(raw)
			layerParts := []string{oracle2.RecipeBookLayer}
			if len(buildSet) > 0 {
				bs := make([]string, 0, len(buildSet))
				for b := range buildSet {
					bs = append(bs, b)
				}
				sort.Strings(bs)
				layerParts = append(layerParts, "build "+strings.Join(bs, ", "))
			}
			vm.RecipeBooksLayerText = strings.Join(layerParts, " · ")
		}
	}
	type parsedRow struct {
		raw   trainerServiceRaw
		layer string
	}
	var all []parsedRow
	var npcIDs []int64
	seenNPC := map[int64]bool{}
	for _, st := range stmts {
		if st.Kind != "trainer_service" || st.Property != "trainers" || st.EntityID != id {
			continue
		}
		arr, ok := decodeJSONArray[trainerServiceRaw](st.ValueJSON)
		if !ok {
			continue
		}
		for _, t := range arr {
			if t.NPCID <= 0 {
				continue
			}
			if seenNPC[t.NPCID] {
				// Dedupe (npc_id, spell_id): one row per NPC; first-seen layer
				// keeps the row provenance.
				continue
			}
			seenNPC[t.NPCID] = true
			npcIDs = append(npcIDs, t.NPCID)
			all = append(all, parsedRow{raw: t, layer: st.Layer})
		}
	}
	if ensureNames != nil && len(npcIDs) > 0 {
		refs := make([]oracle2.EntityRef, 0, len(npcIDs))
		for _, nid := range npcIDs {
			refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: strconv.FormatInt(nid, 10)})
		}
		_ = ensureNames(ctx, refs)
	}
	vm.Total = len(all)
	// Header carries each trainer_service layer's own target build (world:eglink
	// is 1.60.1.71542, not the site-wide statements build).
	layerSeen := map[string]bool{}
	for _, p := range all {
		if p.layer != "" {
			layerSeen[p.layer] = true
		}
	}
	layers := make([]string, 0, len(layerSeen))
	for l := range layerSeen {
		layers = append(layers, l)
	}
	sort.Strings(layers)
	vm.LayerBuildsText = layerBuildsText(stmts, layers, build)

	// Held location data per NPC: zone-percent spawn point (world:questie only,
	// via verifiedSpawnPoints) and/or npc 'zone' (area id). Zone names come from
	// the zone entity; unheld location stays empty (never invented).
	locZone := map[int64]int64{}
	locPoint := map[int64]spawnPointRaw{}
	if len(npcIDs) > 0 {
		npcStrs := make([]string, 0, len(npcIDs))
		for _, nid := range npcIDs {
			npcStrs = append(npcStrs, strconv.FormatInt(nid, 10))
		}
		if spawnStmts, qerr := stmtSrc.QueryStatementsByKinds(ctx, []string{"npc_spawn"}, npcStrs); qerr == nil {
			byArea, _, _ := groupNPCPointsByArea(spawnStmts, npcIDs)
			for area, perNPC := range byArea {
				for nid, pt := range perNPC {
					locPoint[nid] = pt
					locZone[nid] = area
				}
			}
		}
		if npcStmts, qerr := stmtSrc.QueryStatementsByKinds(ctx, []string{"npc"}, npcStrs); qerr == nil {
			for _, st := range npcStmts {
				if st.Kind != "npc" || st.Property != "zone" {
					continue
				}
				nid, perr := strconv.ParseInt(st.EntityID, 10, 64)
				if perr != nil {
					continue
				}
				if _, has := locZone[nid]; has {
					continue
				}
				if z, ok := decodeJSONInt64(st.ValueJSON); ok && z > 0 {
					locZone[nid] = z
				}
			}
		}
	}
	areaIDs := make([]int64, 0, len(locZone))
	areaSeen := map[int64]bool{}
	for _, z := range locZone {
		if z > 0 && !areaSeen[z] {
			areaSeen[z] = true
			areaIDs = append(areaIDs, z)
		}
	}
	zinfos := loadZoneInfos(ctx, stmtSrc, ensureNames, allNames, areaIDs)
	limit := len(all)
	if limit > trainerRowCap {
		limit = trainerRowCap
	}
	for i := 0; i < limit; i++ {
		t := all[i].raw
		ns := strconv.FormatInt(t.NPCID, 10)
		lvlTxt := "—"
		if lv, ok := anyToInt64(t.Level); ok && lv != 0 {
			lvlTxt = strconv.FormatInt(lv, 10)
		}
		rankTxt := t.RankText
		if strings.TrimSpace(rankTxt) == "" {
			rankTxt = "—"
		}
		// Cost key pref label ("6: ...") is only a fallback when the row has no
		// synthesized cost_copper — prefer the resolved copper value so trainer
		// rows format consistently (90 -> "90c", 100 -> "1s").
		costTxt := formatTrainerCostMap(t.Costs)
		if copper, ok := costCopperVal(t.CostCopper); ok {
			costTxt = render.FormatMoney(copper)
		}
		layerLbl := all[i].layer
		if strings.TrimSpace(t.SourceLayer) != "" {
			layerLbl = t.SourceLayer
		}
		row := SpellTrainerRowVM{
			TrainerLink: LinkedEntity{
				Href: "/npcs/" + ns,
				Name: lookupEntityName(allNames, "npc", ns, "NPC"),
			},
			LevelText:   lvlTxt,
			CostText:    costTxt,
			RankText:    rankTxt,
			Layer:       layerLbl,
			Derivation:  t.Derivation,
			EGPObserved: t.EGPObserved,
			Attribution: t.Attribution,
		}
		if zid, ok := locZone[t.NPCID]; ok && zid > 0 {
			zi := zinfos[zid]
			if zi.Name != "" && zi.Name != fmt.Sprintf("Zone %d", zid) {
				row.ZoneName = zi.Name
				row.ZoneHref = "/zones/" + strconv.FormatInt(zid, 10)
			}
			if pt, held := locPoint[t.NPCID]; held {
				row.CoordsText = fmt.Sprintf("%.1f%%, %.1f%%", pt.X, pt.Y)
			}
		}
		vm.Rows = append(vm.Rows, row)
	}
	return vm, nil
}

func anyToInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case string:
		v, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return v, err == nil
	}
	return 0, false
}

func buildItemSources(
	ctx context.Context,
	id string,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
	build string,
) (*ItemSourcesVM, error) {
	vm := &ItemSourcesVM{Build: build}
	if stmtSrc == nil {
		return vm, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"item_source"}, []string{id})
	if err != nil {
		return nil, err
	}
	byProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		if st.Kind == "item_source" && st.EntityID == id {
			switch st.Property {
			case "designed", "recorded", "chance":
				byProp[st.Property] = append(byProp[st.Property], st)
			}
		}
	}
	var canonEntries []itemSourceLedgerEntry
	addEntry := func(r itemSourceRaw, basis, layer string) {
		if r.SourceID <= 0 {
			return
		}
		canonEntries = append(canonEntries, itemSourceLedgerEntry{raw: r, basis: basis, layer: layer})
	}
	for _, prop := range []string{"designed", "recorded", "chance"} {
		for _, st := range byProp[prop] {
			if prop == "designed" || prop == "recorded" {
				if arr, ok := decodeJSONArray[itemSourceRaw](st.ValueJSON); ok {
					for _, r := range arr {
						addEntry(r, prop, st.Layer)
					}
				}
				continue
			}
			// chance is a single JSON object in held layers (tolerate arrays/double-encoding).
			if obj, ok := decodeSingleItemSource(st.ValueJSON); ok {
				addEntry(obj, "chance", st.Layer)
			} else if arr, ok := decodeJSONArray[itemSourceRaw](st.ValueJSON); ok {
				for _, r := range arr {
					addEntry(r, "chance", st.Layer)
				}
			}
		}
	}

	// Read-side Ledger merges (fail-open): NPC drop_rate rows and quest item_reward
	// sources. Canonical dropped_by stays in its dedicated ItemDroppedBy section.
	ledgerDrops := fetchLedgerDropsForItem(ctx, stmtSrc, id)
	entries, extraLayers := mergeItemSourceLedgerEntries(canonEntries, ledgerDrops)
	ledgerStmts := make([]oracle2.StatementRow, 0, len(extraLayers))
	for _, l := range extraLayers {
		for _, d := range ledgerDrops {
			if d.Layer == l && d.TargetBuild != "" {
				ledgerStmts = append(ledgerStmts, oracle2.StatementRow{Layer: d.Layer, TargetBuild: d.TargetBuild})
				break
			}
		}
	}

	ledgerQuestRewards := fetchLedgerItemRewardsForItem(ctx, stmtSrc, id)
	// Compute row cap first, then ensureNames on displayed NPC/object refs + quest
	// reward refs (never all 326+ Ledger NPCs and never N+1).
	displayRefs := make([]oracle2.EntityRef, 0, itemSourceRowCap+len(ledgerQuestRewards))
	seenDisplayRef := map[oracle2.EntityRef]bool{}
	addDisplayRef := func(kind, idStr string) {
		ref := oracle2.EntityRef{Kind: kind, ID: idStr}
		if !seenDisplayRef[ref] {
			seenDisplayRef[ref] = true
			displayRefs = append(displayRefs, ref)
		}
	}

	vm.Total = len(entries)
	limit := len(entries)
	if limit > itemSourceRowCap {
		limit = itemSourceRowCap
	}
	for i := 0; i < limit; i++ {
		r := entries[i].raw
		if r.SourceKind == "npc" || r.SourceKind == "object" {
			addDisplayRef(r.SourceKind, strconv.FormatInt(r.SourceID, 10))
		}
	}
	for _, qr := range ledgerQuestRewards {
		qid, qerr := strconv.ParseInt(qr.QuestID, 10, 64)
		if qerr == nil && qid > 0 {
			addDisplayRef("quest", strconv.FormatInt(qid, 10))
		}
	}
	if ensureNames != nil && len(displayRefs) > 0 {
		_ = ensureNames(ctx, displayRefs)
	}
	// Recompute quest links now that quest names have been ensured in allNames.
	questLinks, questLayers := itemSourceQuestRewardLinks(ledgerQuestRewards, allNames)
	vm.QuestRewards = questLinks
	layerSeen := map[string]bool{}
	for _, e := range entries {
		if e.raw.SourceKind == "npc" || e.raw.SourceKind == "object" {
			layerSeen[e.layer] = true
		}
	}
	for _, l := range extraLayers {
		layerSeen[l] = true
	}
	for _, l := range questLayers {
		layerSeen[l] = true
	}
	for i := 0; i < limit; i++ {
		e := entries[i]
		chanceTxt := "not recorded"
		if e.raw.Chance != nil && *e.raw.Chance > 0 {
			chanceTxt = strconv.FormatFloat(*e.raw.Chance, 'f', -1, 64) + "%"
		}
		sid := strconv.FormatInt(e.raw.SourceID, 10)
		row := ItemSourceRowVM{
			Basis:      e.basis,
			ChanceText: chanceTxt,
			Layer:      e.layer,
		}
		switch e.raw.SourceKind {
		case "npc":
			row.SourceHref = "/npcs/" + sid
			row.SourceName = lookupEntityName(allNames, "npc", sid, "NPC")
		case "object":
			row.SourceHref = "/objects/" + sid
			row.SourceName = lookupEntityName(allNames, "object", sid, "Object")
		default:
			row.SourceText = fmt.Sprintf("%s %s", e.raw.SourceKind, sid)
		}
		vm.Rows = append(vm.Rows, row)
	}
	layers := make([]string, 0, len(layerSeen))
	for l := range layerSeen {
		layers = append(layers, l)
	}
	sort.Strings(layers)
	vm.LayersText = strings.Join(layers, ", ")
	// Each item_source layer pins its own target build (world:eglink 71542,
	// world:polestar 71346); never stamp the section with the site build.
	allLayerStmts := append(append([]oracle2.StatementRow(nil), stmts...), ledgerStmts...)
	vm.LayerBuildsText = layerBuildsText(allLayerStmts, layers, build)
	return vm, nil
}

// buildItemSoldBy reads the union of the held vendor layers for an item —
// annot:foreverfraddons item_source.sold_by plus world:eglink vendor stock
// rows that stock the exact item id (oracle2.HeldVendorsFromStatements) — and
// resolves held NPC names for the Sold by section. Returns nil when no held
// vendor row exists.
func buildItemSoldBy(
	ctx context.Context,
	id string,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
) (*ItemSoldByVM, error) {
	if stmtSrc == nil {
		return nil, nil
	}
	itemID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return nil, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"item_source"}, []string{id})
	if err != nil {
		return nil, err
	}
	var vendorStmts []oracle2.StatementRow
	if vq, ok := stmtSrc.(VendorStockQuerier); ok {
		got, verr := vq.VendorStockStatementsForItem(ctx, itemID)
		if verr != nil {
			return nil, verr
		}
		vendorStmts = got
	}
	pre := oracle2.HeldVendorsFromStatements(itemID, stmts, vendorStmts, nil)
	if len(pre.Rows) == 0 {
		return nil, nil
	}
	refs := make([]oracle2.EntityRef, 0, len(pre.Rows))
	for _, r := range pre.Rows {
		refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: strconv.FormatInt(r.NPCID, 10)})
	}
	if ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}
	npcIDStrs := make([]string, 0, len(pre.Rows))
	for _, r := range pre.Rows {
		npcIDStrs = append(npcIDStrs, strconv.FormatInt(r.NPCID, 10))
	}
	// Optional per-row base stock / restock annotations from held
	// npc.limited_stock statements for these vendor NPCs.
	limited := map[int64]oracle2.HeldLimitedStockEntry{}
	if npcStmts, qerr := stmtSrc.QueryStatementsByKinds(ctx, []string{"npc"}, npcIDStrs); qerr == nil {
		limited = oracle2.LimitedStockForItemFromStatements(itemID, npcStmts)
	}
	names := make(map[int64]string, len(pre.Rows))
	for _, r := range pre.Rows {
		ns := strconv.FormatInt(r.NPCID, 10)
		names[r.NPCID] = lookupEntityName(allNames, "npc", ns, "NPC")
	}
	hv := oracle2.HeldVendorsFromStatementsWithLimitedStock(itemID, stmts, vendorStmts, limited, names)
	rows := make([]ItemSoldByRowVM, 0, len(hv.Rows))
	for _, r := range hv.Rows {
		ns := strconv.FormatInt(r.NPCID, 10)
		row := ItemSoldByRowVM{
			LinkedEntity: LinkedEntity{
				Href: "/npcs/" + ns,
				Name: r.Name,
			},
		}
		if r.StockMax != nil && r.RestockSeconds != nil {
			row.Note = oracle2.LimitedStockConfigLabel(*r.StockMax, *r.RestockSeconds)
		}
		rows = append(rows, row)
	}
	vm := &ItemSoldByVM{
		Rows:  rows,
		Total: len(rows),
	}
	if hv.HasSoldBy {
		vm.Layer = hv.SoldByLayer
		vm.Build = hv.SoldByBuild
		vm.Source = hv.SoldBySource
		vm.Attribution = hv.SoldByAttribution
		if vm.Attribution == "" {
			vm.Attribution = ForeverFraddonsAttribution
		}
	} else {
		vm.Layer = "world:eglink"
		vm.Build = hv.EGBuild
		vm.Source = hv.EGSource
		vm.Attribution = oracle2.EGLinkAttribution
	}
	return vm, nil
}

type droppedByValueRaw struct {
	NPCs []struct {
		NPCID          int64 `json:"npc_id"`
		ChancePer10000 int64 `json:"chance_per_10000"`
	} `json:"npcs"`
	Count        int    `json:"count"`
	Attribution  string `json:"attribution"`
	Source       string `json:"source"`
	TargetBuild  string `json:"target_build"`
	SliceBuild   string `json:"slice_build"`
	SourceCommit string `json:"source_commit"`
}

// foreverDropChanceText formats a per-10,000 drop chance as a percentage with
// at most two decimals (1250 -> "12.5%", 10000 -> "100%", 3333 -> "33.33%").
// Zero (or negative) chance means rate unknown, never "0%".
func foreverDropChanceText(chancePer10000 int64) string {
	return oracle2.DropChanceText(chancePer10000)
}

// buildItemDroppedBy reads the additive annot:foreverfraddons
// item_source.dropped_by statement for an item and resolves held NPC names and
// chance labels for the Dropped by section. Returns nil when the item holds no
// dropped_by statement.
func buildItemDroppedBy(
	ctx context.Context,
	id string,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
) (*ItemDroppedByVM, error) {
	if stmtSrc == nil {
		return nil, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"item_source"}, []string{id})
	if err != nil {
		return nil, err
	}
	for _, st := range stmts {
		if st.Kind != "item_source" || st.EntityID != id || st.Property != "dropped_by" {
			continue
		}
		var v droppedByValueRaw
		if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil || len(v.NPCs) == 0 {
			continue
		}
		type entry struct {
			npcID  int64
			chance int64
		}
		entries := make([]entry, 0, len(v.NPCs))
		seen := map[int64]bool{}
		for _, e := range v.NPCs {
			if e.NPCID <= 0 || seen[e.NPCID] {
				continue
			}
			seen[e.NPCID] = true
			entries = append(entries, entry{npcID: e.NPCID, chance: e.ChancePer10000})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].npcID < entries[j].npcID })
		refs := make([]oracle2.EntityRef, 0, len(entries))
		for _, e := range entries {
			refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: strconv.FormatInt(e.npcID, 10)})
		}
		if ensureNames != nil {
			_ = ensureNames(ctx, refs)
		}
		rows := make([]ItemDroppedByRowVM, 0, len(entries))
		for _, e := range entries {
			ns := strconv.FormatInt(e.npcID, 10)
			rows = append(rows, ItemDroppedByRowVM{
				NPC: LinkedEntity{
					Href: "/npcs/" + ns,
					Name: lookupEntityName(allNames, "npc", ns, "NPC"),
				},
				ChancePer10000: e.chance,
				ChanceText:     foreverDropChanceText(e.chance),
			})
		}
		attr := v.Attribution
		if attr == "" {
			attr = ForeverFraddonsAttribution
		}
		return &ItemDroppedByVM{
			Rows:        rows,
			Total:       len(rows),
			Layer:       st.Layer,
			Build:       st.TargetBuild,
			Source:      st.Source,
			Attribution: attr,
		}, nil
	}
	return nil, nil
}

// buildItemCraftedBy reads the additive annot:foreverfraddons
// item_source.crafted_by statement for an item and resolves held spell/NPC/item
// names for the Crafted by section. Returns nil when the item holds no
// crafted_by statement.
func buildItemCraftedBy(
	ctx context.Context,
	id string,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
) (*ItemCraftedByVM, error) {
	if stmtSrc == nil {
		return nil, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"item_source"}, []string{id})
	if err != nil {
		return nil, err
	}
	for _, st := range stmts {
		if st.Kind != "item_source" || st.EntityID != id || st.Property != "crafted_by" {
			continue
		}
		parsed, ok := oracle2.ParseCraftedByValue(st.ValueJSON)
		if !ok || len(parsed.Recipes) == 0 {
			continue
		}
		var refs []oracle2.EntityRef
		refSeen := map[oracle2.EntityRef]bool{}
		addRef := func(kind string, id int64) {
			r := oracle2.EntityRef{Kind: kind, ID: strconv.FormatInt(id, 10)}
			if id > 0 && !refSeen[r] {
				refSeen[r] = true
				refs = append(refs, r)
			}
		}
		for _, rec := range parsed.Recipes {
			addRef("spell", rec.RecipeSpellID)
			for _, nid := range rec.TrainerNPCIDs {
				addRef("npc", nid)
			}
			for _, iid := range rec.RecipeItemIDs {
				addRef("item", iid)
			}
			for _, rg := range rec.Reagents {
				addRef("item", rg.ItemID)
			}
		}
		if ensureNames != nil && len(refs) > 0 {
			_ = ensureNames(ctx, refs)
		}
		link := func(kind, hrefPrefix string, id int64, label string) LinkedEntity {
			is := strconv.FormatInt(id, 10)
			return LinkedEntity{
				Href: hrefPrefix + is,
				Name: lookupEntityName(allNames, kind, is, label),
			}
		}
		recipes := make([]ItemCraftedByRecipeVM, 0, len(parsed.Recipes))
		for _, rec := range parsed.Recipes {
			label := rec.SkillLineName
			if strings.TrimSpace(label) == "" {
				label = fmt.Sprintf("SkillLine #%d", rec.SkillLine)
			}
			rvm := ItemCraftedByRecipeVM{
				RecipeSpell:          link("spell", "/spells/", rec.RecipeSpellID, "Spell"),
				RecipeSpellID:        rec.RecipeSpellID,
				SkillLine:            rec.SkillLine,
				SkillLineName:        rec.SkillLineName,
				SkillLineLabel:       label,
				LearnableSkill:       rec.LearnableSkill,
				LearnableSkillSource: rec.LearnableSkillSource,
				YellowSkill:          rec.YellowSkill,
				GreySkill:            rec.GreySkill,
				SkillThresholdSource: rec.SkillThresholdSource,
				TrainerNPCs:          make([]LinkedEntity, 0, len(rec.TrainerNPCIDs)),
				RecipeItems:          make([]LinkedEntity, 0, len(rec.RecipeItemIDs)),
				Reagents:             make([]ItemCraftedByReagentVM, 0, len(rec.Reagents)),
			}
			for _, nid := range rec.TrainerNPCIDs {
				rvm.TrainerNPCs = append(rvm.TrainerNPCs, link("npc", "/npcs/", nid, "NPC"))
			}
			for _, iid := range rec.RecipeItemIDs {
				rvm.RecipeItems = append(rvm.RecipeItems, link("item", "/items/", iid, "Item"))
			}
			for _, rg := range rec.Reagents {
				rvm.Reagents = append(rvm.Reagents, ItemCraftedByReagentVM{
					Item:  link("item", "/items/", rg.ItemID, "Item"),
					Count: rg.Count,
				})
			}
			recipes = append(recipes, rvm)
		}
		attr := parsed.Attribution
		if attr == "" {
			attr = ForeverFraddonsAttribution
		}
		return &ItemCraftedByVM{
			Recipes:             recipes,
			Total:               len(recipes),
			Layer:               st.Layer,
			Build:               st.TargetBuild,
			Source:              st.Source,
			Attribution:         attr,
			SkillLineNameSource: parsed.SkillLineNameSource,
		}, nil
	}
	return nil, nil
}

// buildQuestStarterItems reads the quest.starter_items field row (mirroring the
// givers typed-link envelope) and resolves held item names for the Started by
// item section. Returns nil when the quest holds no starter_items statement.
func buildQuestStarterItems(
	ctx context.Context,
	byProp map[string]oracle2.FieldRow,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
) *QuestStarterItemsVM {
	r, ok := byProp["starter_items"]
	if !ok {
		return nil
	}
	arr, ok := decodeJSONArray[jsonEntityLink](r.ValueJSON)
	if !ok || len(arr) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(arr))
	seen := map[int64]bool{}
	for _, el := range arr {
		if el.ID <= 0 || seen[el.ID] {
			continue
		}
		seen[el.ID] = true
		ids = append(ids, el.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	refs := make([]oracle2.EntityRef, 0, len(ids))
	for _, iid := range ids {
		refs = append(refs, oracle2.EntityRef{Kind: "item", ID: strconv.FormatInt(iid, 10)})
	}
	if ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}
	rows := make([]LinkedEntity, 0, len(ids))
	for _, iid := range ids {
		is := strconv.FormatInt(iid, 10)
		rows = append(rows, LinkedEntity{
			Href: "/items/" + is,
			Name: lookupEntityName(allNames, "item", is, "Item"),
		})
	}
	return &QuestStarterItemsVM{
		Rows:        rows,
		Total:       len(rows),
		Layer:       r.Layer,
		Build:       r.TargetBuild,
		Source:      r.Source,
		Attribution: ForeverFraddonsAttribution,
	}
}

func decodeSingleItemSource(raw string) (itemSourceRaw, bool) {
	var out itemSourceRaw
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return out, false
	}
	if err := json.Unmarshal([]byte(trimmed), &out); err == nil {
		return out, true
	}
	var inner string
	if err := json.Unmarshal([]byte(trimmed), &inner); err == nil {
		if err := json.Unmarshal([]byte(inner), &out); err == nil {
			return out, true
		}
	}
	return itemSourceRaw{}, false
}

func buildVendorExtras(
	ctx context.Context,
	id string,
	byProp map[string]oracle2.FieldRow,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
	build string,
) (*VendorExtrasVM, error) {
	// Vendor stock/position rows carry the world:eglink layer's own build
	// (1.60.1.71542); do not label the section with the site-wide statements
	// build.
	for _, prop := range []string{"stock", "positions"} {
		if r, ok := byProp[prop]; ok && r.Layer == "world:eglink" && r.TargetBuild != "" {
			build = r.TargetBuild
			break
		}
	}
	vm := &VendorExtrasVM{Build: build}
	var itemRefs []oracle2.EntityRef
	var stockItemIDs []string
	var rawStock []vendorStockRaw
	if r, ok := byProp["stock"]; ok {
		rawStock, _ = decodeJSONArray[vendorStockRaw](r.ValueJSON)
	}
	seenStockItem := map[int64]bool{}
	for _, s := range rawStock {
		if s.ItemID > 0 {
			itemRefs = append(itemRefs, oracle2.EntityRef{Kind: "item", ID: strconv.FormatInt(s.ItemID, 10)})
			if !seenStockItem[s.ItemID] {
				seenStockItem[s.ItemID] = true
				stockItemIDs = append(stockItemIDs, strconv.FormatInt(s.ItemID, 10))
			}
		}
	}
	// Item icons and quality colors for stock rows, resolved in one batched
	// statements query shared with the NPC Loot/Sells tables.
	stockMeta := map[int64]itemRowMeta{}
	if stmtSrc != nil && len(stockItemIDs) > 0 {
		ids := make([]int64, 0, len(stockItemIDs))
		for _, sid := range stockItemIDs {
			if v, perr := strconv.ParseInt(sid, 10, 64); perr == nil && v > 0 {
				ids = append(ids, v)
			}
		}
		stockMeta = resolveItemRowMeta(ctx, stmtSrc, ids)
	}
	// NPC name for /npcs/<id> link on vendor detail.
	itemRefs = append(itemRefs, oracle2.EntityRef{Kind: "npc", ID: id})

	var rawPos []vendorPositionRaw
	if r, ok := byProp["positions"]; ok {
		rawPos, _ = decodeJSONArray[vendorPositionRaw](r.ValueJSON)
	}
	zoneIDs := make([]int64, 0, len(rawPos))
	for _, p := range rawPos {
		if p.ZoneID > 0 {
			zoneIDs = append(zoneIDs, p.ZoneID)
		}
	}
	zinfos := loadZoneInfos(ctx, stmtSrc, ensureNames, allNames, zoneIDs)
	if ensureNames != nil {
		_ = ensureNames(ctx, itemRefs)
	}

	vm.StockTotal = len(rawStock)
	for _, s := range rawStock {
		if s.ItemID <= 0 {
			continue
		}
		is := strconv.FormatInt(s.ItemID, 10)
		nm := allNames[oracle2.EntityRef{Kind: "item", ID: is}]
		if nm == "" {
			nm = s.Name
		}
		if nm == "" {
			nm = "Item " + is
		}
		var price int64
		if s.ClientBuyPrice != nil {
			price = *s.ClientBuyPrice
		} else if v, ok := s.Costs["5"]; ok {
			if c, ok := costCopperVal(v); ok {
				price = c
			}
		} else {
			// Fallback to lowest raw cost key for deterministic price display.
			keys := make([]string, 0, len(s.Costs))
			for k := range s.Costs {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if c, ok := costCopperVal(s.Costs[k]); ok {
					price = c
					break
				}
			}
		}
		stackTxt := "—"
		if s.Stack != nil {
			stackTxt = strconv.FormatInt(*s.Stack, 10)
		}
		meta := stockMeta[s.ItemID]
		row := VendorStockRowVM{
			ItemLink:    LinkedEntity{Href: "/items/" + is, Name: nm, Quality: meta.Quality},
			IconID:      meta.IconID,
			StackText:   stackTxt,
			PriceText:   render.FormatMoney(price),
			PriceCopper: price,
		}
		if s.Limit != nil {
			row.HasLimit = true
			row.LimitText = strconv.FormatInt(*s.Limit, 10)
			vm.HasLimitColumn = true
		}
		vm.Stock = append(vm.Stock, row)
	}

	vm.PositionsTotal = len(rawPos)
	var firstMapPos *vendorPositionRaw
	for i, p := range rawPos {
		if i >= locationTableCap {
			break
		}
		zoneName := zinfos[p.ZoneID].Name
		if zoneName == "" {
			zoneName = fmt.Sprintf("Zone %d", p.ZoneID)
		}
		zHref := fmt.Sprintf("/zones/%d", p.ZoneID)
		vm.Positions = append(vm.Positions, VendorPositionRowVM{
			ZoneLink: LinkedEntity{Href: zHref, Name: zoneName},
			Coords:   fmt.Sprintf("%.1f, %.1f", p.MapX*100, p.MapY*100),
		})
		if firstMapPos == nil && p.UIMap > 0 {
			pp := p
			firstMapPos = &pp
		}
	}
	if firstMapPos != nil {
		zName := zinfos[firstMapPos.ZoneID].Name
		if zName == "" {
			zName = fmt.Sprintf("Zone %d", firstMapPos.ZoneID)
		}
		pin := MapPinVM{
			XPct:  firstMapPos.MapX * 100,
			YPct:  firstMapPos.MapY * 100,
			Color: "#5eb98a",
			Label: fmt.Sprintf("Vendor position at %.2f, %.2f", firstMapPos.MapX*100, firstMapPos.MapY*100),
		}
		m := newRecordMapVM(firstMapPos.ZoneID, zName, firstMapPos.UIMap, "", []MapPinVM{pin})
		// Provenance (world:eglink · build) stays in the page provenance
		// <details> drawer; the visible map caption is just the pin count.
		m.Note = "1 position pin"
		vm.PositionMap = &m
	}

	npcName := allNames[oracle2.EntityRef{Kind: "npc", ID: id}]
	if npcName == "" {
		if r, ok := byProp["name"]; ok {
			if s, ok := oracle2.DecodeJSONString(r.ValueJSON); ok {
				npcName = s
			}
		}
	}
	if npcName != "" {
		vm.NPCPageLink = &LinkedEntity{Href: "/npcs/" + id, Name: npcName}
	}
	return vm, nil
}

// attachDetailExtras populates the additive section view models on vm. Custom
// Querier stubs without StatementQuerier simply get honest empty sections.
func attachDetailExtras(
	ctx context.Context,
	vm *DetailViewModel,
	fieldRows []oracle2.FieldRow,
	baseNames map[oracle2.EntityRef]string,
	build string,
	stmtSrc StatementQuerier,
	resolveNames func(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error),
) error {
	allNames := copyNames(baseNames)
	ensureNames := func(c context.Context, refs []oracle2.EntityRef) error {
		var missing []oracle2.EntityRef
		for _, r := range refs {
			if _, ok := allNames[r]; !ok {
				missing = append(missing, r)
			}
		}
		if len(missing) == 0 || resolveNames == nil {
			return nil
		}
		got, err := resolveNames(c, missing)
		if err != nil {
			return err
		}
		for k, v := range got {
			allNames[k] = v
		}
		return nil
	}
	byProp := make(map[string]oracle2.FieldRow, len(fieldRows))
	for _, fr := range fieldRows {
		byProp[fr.Property] = fr
	}
	if build == "" {
		build = vm.TargetBuild
	}

	switch vm.Meta.Kind {
	case "npc":
		_ = ensureNames(ctx, []oracle2.EntityRef{{Kind: "npc", ID: vm.ID}})
		locs, err := buildNPCOrObjectLocations(ctx, "npc", vm.ID, byProp, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.Locations = locs
	case "object":
		locs, err := buildNPCOrObjectLocations(ctx, "object", vm.ID, byProp, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.Locations = locs
		if oid, oerr := strconv.ParseInt(strings.TrimSpace(vm.ID), 10, 64); oerr == nil && oid > 0 {
			vm.ObjectStarterExtraQuests = buildObjectStarterExtraQuests(ctx, oid, stmtSrc, allNames, ensureNames)
		}
	case "quest":
		ql, err := buildQuestLocations(ctx, byProp, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.QuestLocations = ql
		vm.QuestStarterItems = buildQuestStarterItems(ctx, byProp, allNames, ensureNames)
		vm.QuestObjectStarters = buildQuestObjectStarters(ctx, byProp, allNames, ensureNames)
	case "vendor":
		vx, err := buildVendorExtras(ctx, vm.ID, byProp, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.Vendor = vx
	case "item":
		sources, err := buildItemSources(ctx, vm.ID, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.ItemSources = sources
		sm, err := buildItemSourceMap(ctx, vm.ID, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.ItemSourceMap = sm
		sb, err := buildItemSoldBy(ctx, vm.ID, allNames, ensureNames, stmtSrc)
		if err != nil {
			return err
		}
		vm.ItemSoldBy = sb
		db, err := buildItemDroppedBy(ctx, vm.ID, allNames, ensureNames, stmtSrc)
		if err != nil {
			return err
		}
		vm.ItemDroppedBy = db
		cb, err := buildItemCraftedBy(ctx, vm.ID, allNames, ensureNames, stmtSrc)
		if err != nil {
			return err
		}
		vm.ItemCraftedBy = cb
	case "spell":
		tr, err := buildSpellTrainers(ctx, vm.ID, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.Trainers = tr
		tm, err := buildSpellTrainerMap(ctx, vm.ID, allNames, ensureNames, stmtSrc, build)
		if err != nil {
			return err
		}
		vm.TrainerMap = tm
	}
	return nil
}

// groupNPCPointsByArea collapses verified world:questie points to at most one
// deterministic point per (NPC, area) pair so each NPC draws one pin per map.
func groupNPCPointsByArea(stmts []oracle2.StatementRow, npcIDs []int64) (map[int64]map[int64]spawnPointRaw, map[int64]bool, int) {
	byArea := map[int64]map[int64]spawnPointRaw{}
	positioned := map[int64]bool{}
	polestarOnly := 0
	sorted := append([]int64(nil), npcIDs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	for _, nid := range sorted {
		ns := strconv.FormatInt(nid, 10)
		pts, _, hasPolestar := verifiedSpawnPoints(stmts, ns)
		if len(pts) == 0 {
			if hasPolestar {
				polestarOnly++
			}
			continue
		}
		positioned[nid] = true
		perNPCArea := map[int64][]spawnPointRaw{}
		for _, p := range pts {
			perNPCArea[p.Map] = append(perNPCArea[p.Map], p)
		}
		for areaID, arr := range perNPCArea {
			chosen := arr[0]
			for _, p := range arr[1:] {
				if p.X < chosen.X || (p.X == chosen.X && p.Y < chosen.Y) {
					chosen = p
				}
			}
			if byArea[areaID] == nil {
				byArea[areaID] = map[int64]spawnPointRaw{}
			}
			byArea[areaID][nid] = chosen
		}
	}
	return byArea, positioned, polestarOnly
}

func rankedAreaIDs(byArea map[int64]map[int64]spawnPointRaw) []int64 {
	ids := make([]int64, 0, len(byArea))
	for a, m := range byArea {
		if len(m) > 0 {
			ids = append(ids, a)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if len(byArea[ids[i]]) != len(byArea[ids[j]]) {
			return len(byArea[ids[i]]) > len(byArea[ids[j]])
		}
		return ids[i] < ids[j]
	})
	return ids
}

func sortedNPCsOfArea(m map[int64]spawnPointRaw) []int64 {
	ids := make([]int64, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func buildSourceMapPins(m *RecordMapVM, areaNPCs map[int64]spawnPointRaw, npcIDs []int64, limit int, color string, allNames map[oracle2.EntityRef]string, drawnSet map[int64]bool) {
	for _, nid := range npcIDs {
		if len(m.Pins) >= limit {
			break
		}
		p := areaNPCs[nid]
		ns := strconv.FormatInt(nid, 10)
		name := lookupEntityName(allNames, "npc", ns, "NPC")
		m.Pins = append(m.Pins, MapPinVM{
			XPct: p.X, YPct: p.Y,
			Href: "/npcs/" + ns, Color: color,
			Label: fmt.Sprintf("%s (%.2f, %.2f)", name, p.X, p.Y),
		})
		m.PinLinks = append(m.PinLinks, LinkedEntity{Href: "/npcs/" + ns, Name: name})
		drawnSet[nid] = true
	}
}

func buildItemSourceMap(
	ctx context.Context,
	id string,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
	build string,
) (*ItemSourceMapVM, error) {
	vm := &ItemSourceMapVM{}
	if stmtSrc == nil {
		return vm, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"item_source"}, []string{id})
	if err != nil {
		return nil, err
	}
	npcSet := map[int64]bool{}
	layerSet := map[string]bool{}
	var npcIDs []int64
	addSrc := func(r itemSourceRaw, layer string) {
		if r.SourceKind != "npc" || r.SourceID <= 0 {
			return
		}
		if layer != "" {
			layerSet[layer] = true
		}
		if !npcSet[r.SourceID] {
			npcSet[r.SourceID] = true
			npcIDs = append(npcIDs, r.SourceID)
		}
	}
	for _, st := range stmts {
		if st.Kind != "item_source" || st.EntityID != id {
			continue
		}
		switch st.Property {
		case "designed", "recorded":
			if arr, ok := decodeJSONArray[itemSourceRaw](st.ValueJSON); ok {
				for _, r := range arr {
					addSrc(r, st.Layer)
				}
			}
		case "chance":
			if obj, ok := decodeSingleItemSource(st.ValueJSON); ok {
				addSrc(obj, st.Layer)
			} else if arr, ok := decodeJSONArray[itemSourceRaw](st.ValueJSON); ok {
				for _, r := range arr {
					addSrc(r, st.Layer)
				}
			}
		}
	}
	sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
	vm.TotalSourceNPCs = len(npcIDs)
	if len(npcIDs) == 0 {
		vm.Caption = "No verified world:questie source positions to map for this item; no NPC item-source rows recorded."
		return vm, nil
	}
	idStrs := make([]string, 0, len(npcIDs))
	refs := make([]oracle2.EntityRef, 0, len(npcIDs))
	for _, nid := range npcIDs {
		s := strconv.FormatInt(nid, 10)
		idStrs = append(idStrs, s)
		refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: s})
	}
	if ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}
	spawnStmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"npc_spawn"}, idStrs)
	if err != nil {
		return nil, err
	}
	// Source map positions are world:questie spawn rows; label them with that
	// layer's own build (1.60.1.69893), never the site build or a world:polestar
	// row's build read in the same query.
	build = layerTargetBuild(spawnStmts, "world:questie", "")
	vm.Build = build
	byArea, positionedSet, _ := groupNPCPointsByArea(spawnStmts, npcIDs)
	vm.PositionedNPCs = len(positionedSet)
	areaIDs := rankedAreaIDs(byArea)
	if len(areaIDs) == 0 {
		vm.Caption = "No verified world:questie source positions to map for this item; see Sources table below for item-source rows or data absence."
		return vm, nil
	}
	loadIDs := areaIDs
	if len(loadIDs) > 4 {
		loadIDs = loadIDs[:4]
	}
	zinfos := loadZoneInfos(ctx, stmtSrc, ensureNames, allNames, loadIDs)

	// Deterministic rule: map 1 is the area with most distinct positioned source
	// NPCs (up to 30 pins). Map 2 is added only when area 2 has >=5 distinct
	// positioned NPCs and new NPCs remain within the 30-pin block budget.
	const blockPinCap = 30
	drawnSet := map[int64]bool{}
	appendMapForArea := func(a int64, candidates []int64, cap int) {
		if cap <= 0 || len(candidates) == 0 {
			return
		}
		zi := zinfos[a]
		m := newRecordMapVM(a, zi.Name, zi.UIMapID, build, nil)
		buildSourceMapPins(&m, byArea[a], candidates, cap, "#e8c15a", allNames, drawnSet)
		m.Note = fmt.Sprintf("Showing %d of %d positioned source NPCs in this zone (%s) · world:questie", len(m.Pins), len(byArea[a]), pinCountPhrase(len(m.Pins)))
		vm.Maps = append(vm.Maps, m)
	}
	area1 := areaIDs[0]
	appendMapForArea(area1, sortedNPCsOfArea(byArea[area1]), blockPinCap)
	if len(areaIDs) > 1 && len(vm.Maps[0].Pins) < blockPinCap {
		rem := blockPinCap - len(vm.Maps[0].Pins)
		for _, a2 := range areaIDs[1:] {
			if len(byArea[a2]) < 5 {
				continue
			}
			var fresh []int64
			for _, nid := range sortedNPCsOfArea(byArea[a2]) {
				if !drawnSet[nid] {
					fresh = append(fresh, nid)
				}
			}
			if len(fresh) == 0 {
				continue
			}
			appendMapForArea(a2, fresh, minInt(rem, 30))
			break
		}
	}
	vm.DrawnNPCs = len(drawnSet)
	layers := make([]string, 0, len(layerSet))
	for l := range layerSet {
		layers = append(layers, l)
	}
	sort.Strings(layers)
	layersTxt := strings.Join(layers, ", ")
	if layersTxt == "" {
		layersTxt = "unlabeled item_source rows"
	}
	vm.Caption = fmt.Sprintf("Drawn %d of %d positioned source NPCs (%d not drawn on these maps; full list in Sources table).",
		vm.DrawnNPCs, vm.PositionedNPCs, vm.PositionedNPCs-vm.DrawnNPCs)
	vm.CaptionProv = fmt.Sprintf("NPC sources from community item_source layers (%s); positions are world:questie spawn points, not Forever-addon observed drop locations.", layersTxt)
	return vm, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func buildSpellTrainerMap(
	ctx context.Context,
	id string,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
	stmtSrc StatementQuerier,
	build string,
) (*SpellTrainerMapVM, error) {
	vm := &SpellTrainerMapVM{}
	if stmtSrc == nil {
		return vm, nil
	}
	stmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"trainer_service"}, []string{id})
	if err != nil {
		return nil, err
	}
	npcSet := map[int64]bool{}
	var npcIDs []int64
	for _, st := range stmts {
		if st.Kind != "trainer_service" || st.Property != "trainers" || st.EntityID != id {
			continue
		}
		arr, ok := decodeJSONArray[trainerServiceRaw](st.ValueJSON)
		if !ok {
			continue
		}
		for _, t := range arr {
			if t.NPCID > 0 && !npcSet[t.NPCID] {
				npcSet[t.NPCID] = true
				npcIDs = append(npcIDs, t.NPCID)
			}
		}
	}
	sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
	vm.TotalTrainers = len(npcIDs)
	if len(npcIDs) == 0 {
		vm.Caption = "No verified world:questie positions for this spell's recorded trainers (no trainer_service rows recorded)."
		return vm, nil
	}
	idStrs := make([]string, 0, len(npcIDs))
	refs := make([]oracle2.EntityRef, 0, len(npcIDs))
	for _, nid := range npcIDs {
		s := strconv.FormatInt(nid, 10)
		idStrs = append(idStrs, s)
		refs = append(refs, oracle2.EntityRef{Kind: "npc", ID: s})
	}
	if ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}
	spawnStmts, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"npc_spawn"}, idStrs)
	if err != nil {
		return nil, err
	}
	// Trainer map positions are world:questie spawn rows; label them with that
	// layer's own build (1.60.1.69893), never the site build or a world:polestar
	// row's build read in the same query.
	build = layerTargetBuild(spawnStmts, "world:questie", "")
	vm.Build = build
	byArea, positionedSet, _ := groupNPCPointsByArea(spawnStmts, npcIDs)
	vm.PositionedCount = len(positionedSet)
	areaIDs := rankedAreaIDs(byArea)
	if len(areaIDs) == 0 {
		vm.Caption = "No verified world:questie positions for this spell's recorded trainers"
		return vm, nil
	}
	loadIDs := areaIDs
	if len(loadIDs) > 2 {
		loadIDs = loadIDs[:2]
	}
	zinfos := loadZoneInfos(ctx, stmtSrc, ensureNames, allNames, loadIDs)
	drawnSet := map[int64]bool{}
	for i, a := range areaIDs {
		if i >= 2 {
			break
		}
		zi := zinfos[a]
		m := newRecordMapVM(a, zi.Name, zi.UIMapID, build, nil)
		// One pin per trainer on that zone (50 safety cap).
		buildSourceMapPins(&m, byArea[a], sortedNPCsOfArea(byArea[a]), 50, "#5eb98a", allNames, drawnSet)
		m.Note = fmt.Sprintf("%s · world:questie", pinCountPhrase(len(m.Pins)))
		vm.Maps = append(vm.Maps, m)
	}
	vm.PlottedCount = len(drawnSet)
	vm.Caption = fmt.Sprintf("%d mapped of %d trainers in world:questie", vm.PlottedCount, vm.TotalTrainers)
	if rem := vm.TotalTrainers - vm.PlottedCount; rem > 0 {
		vm.Caption += fmt.Sprintf("; %d trainer(s) lack verified zone-percent points on these maps (Polestar-only or off drawn zones) and are unplotted", rem)
	}
	return vm, nil
}
