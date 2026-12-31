// Package races serves the /races browse surface and /races/{id} detail pages
// over F1's canonical `race` statement kind (client build 1.60.1.71619).
//
// Held facts used here (measured at F1 promote DB oracle_v3_f1_b777b9da):
//   - 58 race entities (all ChrRaces.ID rows), raw `alliance` codes 0 (18 rows),
//     1 (16 rows), 2 (24 neutral/NPC rows);
//   - `classes` is the CharBaseInfo race-class availability array, present on 10
//     races (IDs 1-8, 95, 96; 56 pairs total) and absent on the other 48 (missing
//     statements, never treated as an empty array). SkillRaceClassInfo is a
//     skill-line table and is never used here.
//   - `racial_spells` (10 statements, 50 spell links) resolve names and icon_id
//     via `spell` statements and link to /spells/{id}; `racial_abilities`
//     (10 statements, 40 client rows) carry raw name/description/icon_fdid;
//   - `create_screen_fdid` / `select_screen_fdid` (36 rows each) are numbers only:
//     a crest image is emitted only when the PNG exists in the icon sidecar, else
//     an honest placeholder tile is rendered (crest extraction is a separate card).
package races

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	kindRace          = "race"
	DefaultIconDir    = "/home/ian/notthott-icons"
	notAvailableLabel = "(name not available)"
)

var iconDir = defaultIconDir()

func defaultIconDir() string {
	if v := strings.TrimSpace(os.Getenv("NOTTHOTT_ICONS_DIR")); v != "" {
		return v
	}
	return DefaultIconDir
}

// SetIconDir sets the icon sidecar directory used for presence checks (wired
// from the server's --icons-dir flag in main).
func SetIconDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		iconDir = defaultIconDir()
		return
	}
	iconDir = dir
}

func iconSidecarPresent(id int64) bool {
	if id <= 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(iconDir, fmt.Sprintf("%d.png", id)))
	return err == nil && !info.IsDir()
}

// classInfo holds the 9 Forever classes measured in ChrClasses / talent_tab.
var defaultClasses = []ClassCol{
	{ID: 1, Name: "Warrior"},
	{ID: 2, Name: "Paladin"},
	{ID: 3, Name: "Hunter"},
	{ID: 4, Name: "Rogue"},
	{ID: 5, Name: "Priest"},
	{ID: 7, Name: "Shaman"},
	{ID: 8, Name: "Mage"},
	{ID: 9, Name: "Warlock"},
	{ID: 11, Name: "Druid"},
}

var classMaskByID = map[int]int64{1: 1, 2: 2, 3: 4, 4: 8, 5: 16, 7: 64, 8: 128, 9: 256, 11: 1024}

// ClassCol is one matrix column / class chip label.
type ClassCol struct {
	ID   int
	Name string
}

// RacialAbility is one ChrRaceRacialAbility client row on race.racial_abilities.
type RacialAbility struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	ShortDescription string `json:"short_description"`
	IconFDID         int64  `json:"icon_fdid"`
	Order            int    `json:"order"`
}

// Title returns the short client display segment after the last " - "
// separator (e.g. "Human - Active - Will to Survive" -> "Will to Survive"),
// falling back to the full name when no separator is present.
func (a RacialAbility) Title() string {
	s := a.Name
	if idx := strings.LastIndex(s, " - "); idx >= 0 && idx+3 < len(s) {
		return strings.TrimSpace(s[idx+3:])
	}
	return s
}

// RaceRecord is one race entity with parsed held statement values.
type RaceRecord struct {
	ID                 string
	Name               string
	ShortName          string
	LoreName           string
	LoreDescription    string
	Flags              int64
	FactionID          int64
	Alliance           int64
	CreatureType       int64
	CreatureTypeName   string
	UIDisplayOrder     int64
	PlayableRaceBit    int64
	BaseLanguage       int64
	DefaultClassID     int64
	CreateScreenFDID   int64
	HasCreateScreenFD  bool
	SelectScreenFDID   int64
	HasSelectScreenFD  bool
	Classes            []int
	HasClasses         bool
	RacialSpells       []int64
	HasRacialSpells    bool
	RacialAbilities    []RacialAbility
	HasRacialAbilities bool
	Fields             []oracle2.FieldRow
}

// SpellMeta is the resolved display name + icon_id for a spell entity.
type SpellMeta struct {
	Name   string
	IconID int64
}

// Querier is the statement-model surface this package reads. Production wires a
// pool-backed implementation; tests inject a stub.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Races(ctx context.Context) ([]RaceRecord, error)
	Race(ctx context.Context, id string) (*RaceRecord, error)
	ClassNames(ctx context.Context) (map[int]string, error)
	SpellMeta(ctx context.Context, ids []string) (map[string]SpellMeta, error)
	Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error)
}

type storeKey struct{}

// WithQuerier attaches a Querier to ctx (for hermetic tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, storeKey{}, q)
}

func resolve(ctx context.Context) (Querier, error) {
	if q, ok := ctx.Value(storeKey{}).(Querier); ok && q != nil {
		return q, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, fmt.Errorf("database pool not configured")
	}
	return poolQuerier{pool: pool}, nil
}

// Routes exports the /races browse and /races/{id} detail routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/races", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/races/{id}", Handler: handleDetail},
	}
}

type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

const fieldRowSelect = `
SELECT kind,
       entity_id,
       property,
       value_json::text,
       rank,
       layer,
       COALESCE(source, ''),
       COALESCE(target_build, ''),
       statement_count,
       COALESCE(all_statements, '')
  FROM public.v_field_provenance`

func (q poolQuerier) queryFieldRows(ctx context.Context, where string, args ...any) ([]oracle2.FieldRow, error) {
	rows, err := q.pool.Query(ctx, fieldRowSelect+" "+where, args...)
	if err != nil {
		return nil, fmt.Errorf("query v_field_provenance: %w", err)
	}
	defer rows.Close()
	var out []oracle2.FieldRow
	for rows.Next() {
		var r oracle2.FieldRow
		if err := rows.Scan(
			&r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild,
			&r.StatementCount, &r.AllStatements,
		); err != nil {
			return nil, fmt.Errorf("scan v_field_provenance: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (q poolQuerier) Races(ctx context.Context) ([]RaceRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'race' ORDER BY entity_id, property`)
	if err != nil {
		return nil, err
	}
	byID := map[string][]oracle2.FieldRow{}
	for _, r := range rows {
		byID[r.EntityID] = append(byID[r.EntityID], r)
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(i, j int) bool { return numericIDLess(ids[i], ids[j]) })
	out := make([]RaceRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, buildRaceRecord(id, byID[id]))
	}
	return out, nil
}

func (q poolQuerier) Race(ctx context.Context, id string) (*RaceRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'race' AND entity_id = $1 ORDER BY property`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := buildRaceRecord(id, rows)
	return &rec, nil
}

// ClassNames resolves ChrClasses IDs -> class names using talent_tab's
// class_name and class_mask statements (the house class_name convention),
// falling back to the measured ChrClasses.Name_lang table for any gap.
func (q poolQuerier) ClassNames(ctx context.Context) (map[int]string, error) {
	out := map[int]string{}
	for _, c := range defaultClasses {
		out[c.ID] = c.Name
	}
	rows, err := q.pool.Query(ctx, `
SELECT entity_id, property, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = 'talent_tab' AND property IN ('class_name', 'class_mask')`)
	if err != nil {
		return out, nil // fallback names are already populated from measured client data
	}
	defer rows.Close()
	type pair struct {
		name    string
		mask    int64
		hasMask bool
	}
	byTab := map[string]*pair{}
	for rows.Next() {
		var id, prop, val string
		if err := rows.Scan(&id, &prop, &val); err != nil {
			return out, rows.Err()
		}
		p := byTab[id]
		if p == nil {
			p = &pair{}
			byTab[id] = p
		}
		if prop == "class_name" {
			p.name = strings.TrimSpace(val)
		} else if prop == "class_mask" {
			if n, err := strconv.ParseInt(val, 10, 64); err == nil {
				p.mask = n
				p.hasMask = true
			}
		}
	}
	for _, p := range byTab {
		if p.name == "" || !p.hasMask {
			continue
		}
		for cid, mask := range classMaskByID {
			if p.mask == mask {
				out[cid] = p.name
			}
		}
	}
	return out, nil
}

func (q poolQuerier) SpellMeta(ctx context.Context, ids []string) (map[string]SpellMeta, error) {
	out := map[string]SpellMeta{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.pool.Query(ctx, `
SELECT entity_id, property, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'spell' AND entity_id = ANY($1) AND property IN ('name', 'icon_id')`, ids)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, prop, raw string
		if err := rows.Scan(&id, &prop, &raw); err != nil {
			return out, err
		}
		m := out[id]
		if prop == "name" {
			m.Name = jsonString(raw)
		} else if prop == "icon_id" {
			if v, ok := jsonInt(raw); ok {
				m.IconID = v
			}
		}
		out[id] = m
	}
	return out, rows.Err()
}

func (q poolQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, q.pool, kindRace, id)
}

func jsonString(raw string) string {
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return ""
	}
	return s
}

func jsonInt(raw string) (int64, bool) {
	var v int64
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return 0, false
	}
	return v, true
}

func jsonInts(raw string) []int {
	var out []int
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	sort.Ints(out)
	return out
}

func jsonInt64s(raw string) []int64 {
	var out []int64
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func buildRaceRecord(id string, rows []oracle2.FieldRow) RaceRecord {
	rec := RaceRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "name":
			rec.Name = jsonString(r.ValueJSON)
		case "short_name":
			rec.ShortName = jsonString(r.ValueJSON)
		case "lore_name":
			rec.LoreName = jsonString(r.ValueJSON)
		case "lore_description":
			rec.LoreDescription = jsonString(r.ValueJSON)
		case "flags":
			rec.Flags, _ = jsonInt(r.ValueJSON)
		case "faction_id":
			rec.FactionID, _ = jsonInt(r.ValueJSON)
		case "alliance":
			rec.Alliance, _ = jsonInt(r.ValueJSON)
		case "creature_type":
			rec.CreatureType, _ = jsonInt(r.ValueJSON)
		case "creature_type_name":
			rec.CreatureTypeName = jsonString(r.ValueJSON)
		case "ui_display_order":
			rec.UIDisplayOrder, _ = jsonInt(r.ValueJSON)
		case "playable_race_bit":
			rec.PlayableRaceBit, _ = jsonInt(r.ValueJSON)
		case "base_language":
			rec.BaseLanguage, _ = jsonInt(r.ValueJSON)
		case "default_class_id":
			rec.DefaultClassID, _ = jsonInt(r.ValueJSON)
		case "create_screen_fdid":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.CreateScreenFDID = v
				rec.HasCreateScreenFD = true
			}
		case "select_screen_fdid":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.SelectScreenFDID = v
				rec.HasSelectScreenFD = true
			}
		case "classes":
			rec.Classes = jsonInts(r.ValueJSON)
			rec.HasClasses = true
		case "racial_spells":
			rec.RacialSpells = jsonInt64s(r.ValueJSON)
			rec.HasRacialSpells = true
		case "racial_abilities":
			var ab []RacialAbility
			if err := json.Unmarshal([]byte(r.ValueJSON), &ab); err == nil {
				rec.RacialAbilities = ab
			}
			rec.HasRacialAbilities = true
		}
	}
	return rec
}

func numericIDLess(a, b string) bool {
	ai, aerr := strconv.ParseInt(a, 10, 64)
	bi, berr := strconv.ParseInt(b, 10, 64)
	if aerr == nil && berr == nil {
		return ai < bi
	}
	return a < b
}

func displayName(name string) string {
	if strings.TrimSpace(name) == "" {
		return notAvailableLabel
	}
	return name
}

// AllianceInfo returns the faction group key and human label for a raw
// ChrRaces.Alliance code (0 Alliance, 1 Horde, 2 neutral/NPC).
func AllianceInfo(alliance int64) (groupKey, label string) {
	switch alliance {
	case 0:
		return "alliance", "Alliance"
	case 1:
		return "horde", "Horde"
	case 2:
		return "neutral", "Neutral / NPC"
	default:
		return "other", fmt.Sprintf("Unmapped side code %d", alliance)
	}
}

func crestAvailable(rec RaceRecord) (int64, bool) {
	if rec.HasCreateScreenFD && iconSidecarPresent(rec.CreateScreenFDID) {
		return rec.CreateScreenFDID, true
	}
	if rec.HasSelectScreenFD && iconSidecarPresent(rec.SelectScreenFDID) {
		return rec.SelectScreenFDID, true
	}
	return 0, false
}

// FieldVM is one human-labelled statement row with its provenance drawer.
type FieldVM struct {
	Property  string
	Label     string
	ValueText string
	Status    string
	ProvRow   oracle2.FieldRow
	Stmts     []oracle2.StatementRow
}

// CrestVM describes the crest art slot (image or honest placeholder).
type CrestVM struct {
	FDID       int64
	ImageID    int64
	ImageAvail bool
	Initials   string
}

// RacialCardItem is one racial ability chip on a browse card.
type RacialCardItem struct {
	Title  string
	IconID int64
	IconOK bool
}

// RaceCardVM is one race card on /races.
type RaceCardVM struct {
	ID           string
	Href         string
	DisplayName  string
	RawName      string
	FactionLabel string
	FactionGroup string
	LoreText     string
	LoreEmpty    bool
	HasClasses   bool
	ClassCount   int
	ClassTotal   int
	Crest        CrestVM
	Racials      []RacialCardItem
	LoreProv     oracle2.FieldRow
	HasLoreProv  bool
}

type FactionGroupVM struct {
	Key   string
	Label string
	Count int
	Cards []RaceCardVM
}

type MatrixCellVM struct {
	Available bool
}

type MatrixRowVM struct {
	RaceID string
	Name   string
	Href   string
	Cells  []MatrixCellVM
}

type MatrixVM struct {
	Classes []ClassCol
	Rows    []MatrixRowVM
	Mobile  []RaceMobileRow
	Pairs   int
	Cells   int
}

// SelectOption is one option in a bfilters select control.
type SelectOption struct {
	Value string
	Label string
}

// BrowseViewModel is the /races index view model.
type BrowseViewModel struct {
	Query           string
	Faction         string
	ClassesFilter   string
	All             bool
	HasFilters      bool
	Groups          []FactionGroupVM
	ShownCount      int
	TotalAll        int
	AllianceAll     int
	HordeAll        int
	NeutralAll      int
	OtherAll        int
	WithClassesAll  int
	WithRacialAll   int
	WithCrestArtAll int
	CrestFDIDHeld   int
	Matrix          MatrixVM
	FactionOptions  []SelectOption
	ClassesOptions  []SelectOption
	ToggleLabel     string
	ToggleHref      string
	Empty           bool
}

type BrowseFilter struct {
	Query   string
	Faction string
	Classes string
	All     bool
}

func parseBrowseFilter(r *http.Request) (BrowseFilter, error) {
	q := r.URL.Query()
	f := BrowseFilter{
		Query:   strings.TrimSpace(q.Get("q")),
		Faction: strings.TrimSpace(q.Get("faction")),
		Classes: strings.TrimSpace(q.Get("classes")),
	}
	switch f.Faction {
	case "", "alliance", "horde", "neutral":
	default:
		return f, fmt.Errorf("invalid faction %q", f.Faction)
	}
	switch f.Classes {
	case "", "held", "none":
	default:
		return f, fmt.Errorf("invalid classes filter %q", f.Classes)
	}
	switch raw := strings.TrimSpace(q.Get("all")); raw {
	case "", "0":
		f.All = false
	case "1":
		f.All = true
	default:
		return f, fmt.Errorf("invalid all %q", raw)
	}
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		if n, err := strconv.Atoi(raw); err != nil || n < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
	}
	return f, nil
}

func factionOptions() []SelectOption {
	return []SelectOption{
		{Value: "", Label: "All factions"},
		{Value: "alliance", Label: "Alliance"},
		{Value: "horde", Label: "Horde"},
		{Value: "neutral", Label: "Neutral / NPC"},
	}
}

func classesOptions(withClasses, withoutClasses int) []SelectOption {
	return []SelectOption{
		{Value: "", Label: "Any class availability"},
		{Value: "held", Label: fmt.Sprintf("Has class data (%d)", withClasses)},
		{Value: "none", Label: fmt.Sprintf("No class data (%d)", withoutClasses)},
	}
}

// toggleHref builds the playable/all toggle link, preserving the other browse
// params (q, faction, classes) so the toggle never drops an active filter.
func toggleHref(f BrowseFilter, all bool) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Faction != "" {
		v.Set("faction", f.Faction)
	}
	if f.Classes != "" {
		v.Set("classes", f.Classes)
	}
	if all {
		v.Set("all", "1")
	}
	if len(v) == 0 {
		return "/races"
	}
	return "/races?" + v.Encode()
}

func monogram(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return "?"
	}
	if len(fields) == 1 {
		r := []rune(fields[0])
		if len(r) >= 2 {
			return strings.ToUpper(string(r[:2]))
		}
		return strings.ToUpper(string(r))
	}
	r1 := []rune(fields[0])
	r2 := []rune(fields[len(fields)-1])
	return strings.ToUpper(string(r1[0]) + string(r2[0]))
}

func fieldRowByProp(rows []oracle2.FieldRow, prop string) (oracle2.FieldRow, bool) {
	for _, r := range rows {
		if r.Property == prop {
			return r, true
		}
	}
	return oracle2.FieldRow{}, false
}

func classNamesFor(ids []int, names map[int]string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if n, ok := names[id]; ok && n != "" {
			out = append(out, n)
		} else {
			out = append(out, fmt.Sprintf("Class %d", id))
		}
	}
	return out
}

func orderedClasses(names map[int]string) []ClassCol {
	out := make([]ClassCol, 0, len(defaultClasses))
	for _, dc := range defaultClasses {
		name := dc.Name
		if names != nil && strings.TrimSpace(names[dc.ID]) != "" {
			name = names[dc.ID]
		}
		out = append(out, ClassCol{ID: dc.ID, Name: name})
	}
	return out
}

func buildMatrix(recs []RaceRecord, names map[int]string) MatrixVM {
	cols := orderedClasses(names)
	vm := MatrixVM{Classes: cols}
	for _, rec := range recs {
		if !rec.HasClasses {
			continue
		}
		has := map[int]bool{}
		for _, cid := range rec.Classes {
			has[cid] = true
		}
		row := MatrixRowVM{RaceID: rec.ID, Name: displayName(rec.Name), Href: "/races/" + rec.ID}
		for _, c := range cols {
			avail := has[c.ID]
			row.Cells = append(row.Cells, MatrixCellVM{Available: avail})
			if avail {
				vm.Pairs++
			}
			vm.Cells++
		}
		vm.Rows = append(vm.Rows, row)
	}
	vm.Mobile = buildRaceMobileRows(cols, vm.Rows)
	return vm
}

// raceFilterDescription describes the active browse filters for the caption.
// It names the fields the player actually filtered on so the clause stays
// honest on any filtered view (?all=1&q=orc is "filtered by name, short name
// or lore "orc"", not the default-view copy).
func raceFilterDescription(vm BrowseViewModel) string {
	var parts []string
	if q := strings.TrimSpace(vm.Query); q != "" {
		parts = append(parts, fmt.Sprintf("name, short name or lore %q", q))
	}
	switch vm.Faction {
	case "alliance":
		parts = append(parts, "the Alliance faction")
	case "horde":
		parts = append(parts, "the Horde faction")
	case "neutral":
		parts = append(parts, "Neutral / NPC races")
	}
	switch vm.ClassesFilter {
	case "held":
		parts = append(parts, "races with class data")
	case "none":
		parts = append(parts, "races without class data")
	}
	return strings.Join(parts, " and ")
}

// raceCaptionClause returns the explanatory clause after the counts in the
// /races browse caption. It describes the view actually being rendered — the
// unfiltered playable default, the all-client view (?all=1), or a filtered
// view — so the copy never claims the default when the page is not. The
// counts themselves stay dynamic (vm.ShownCount / vm.TotalAll).
func raceCaptionClause(vm BrowseViewModel) string {
	if vm.HasFilters {
		return "filtered by " + raceFilterDescription(vm)
	}
	if vm.All {
		return fmt.Sprintf("all races, including the %d without class data", vm.TotalAll-vm.WithClassesAll)
	}
	return "the default view lists the playable races with class data"
}

func buildBrowseVM(recs []RaceRecord, names map[int]string, f BrowseFilter) BrowseViewModel {
	vm := BrowseViewModel{
		Query:          f.Query,
		Faction:        f.Faction,
		ClassesFilter:  f.Classes,
		All:            f.All,
		HasFilters:     f.Query != "" || f.Faction != "" || f.Classes != "",
		TotalAll:       len(recs),
		FactionOptions: factionOptions(),
		ToggleLabel:    "Show all client races",
		ToggleHref:     toggleHref(f, true),
	}
	if f.All {
		vm.ToggleLabel = "Playable races only"
		vm.ToggleHref = toggleHref(f, false)
	}
	qLower := strings.ToLower(f.Query)
	groupOrder := []string{"alliance", "horde", "neutral", "other"}
	groupLabels := map[string]string{
		"alliance": "Alliance",
		"horde":    "Horde",
		"neutral":  "Neutral / NPC",
		"other":    "Other side codes",
	}
	grouped := map[string][]RaceCardVM{}
	for _, rec := range recs {
		gk, fl := AllianceInfo(rec.Alliance)
		switch gk {
		case "alliance":
			vm.AllianceAll++
		case "horde":
			vm.HordeAll++
		case "neutral":
			vm.NeutralAll++
		default:
			vm.OtherAll++
		}
		if rec.HasClasses {
			vm.WithClassesAll++
		}
		if rec.HasRacialAbilities && len(rec.RacialAbilities) > 0 {
			vm.WithRacialAll++
		}
		crestID, crestOK := crestAvailable(rec)
		if crestOK {
			vm.WithCrestArtAll++
		}
		if rec.HasCreateScreenFD || rec.HasSelectScreenFD {
			vm.CrestFDIDHeld++
		}

		if qLower != "" {
			hay := strings.ToLower(rec.Name + " " + rec.ShortName + " " + rec.LoreName)
			if !strings.Contains(hay, qLower) {
				continue
			}
		}
		if f.Faction != "" && f.Faction != gk {
			continue
		}
		if f.Classes == "held" && !rec.HasClasses {
			continue
		}
		if f.Classes == "none" && rec.HasClasses {
			continue
		}
		// R12 playable default: without ?all=1 the browse view shows only the
		// races with held character-creation class rows (the playable races);
		// all client races stay reachable via the toggle link (?all=1).
		// Owner ruling (2026-12-31): an explicit classes=none filter opts
		// into the classless rows themselves, so the playable default must
		// not intersect it to an empty view.
		if !f.All && !rec.HasClasses && f.Classes != "none" {
			continue
		}

		card := RaceCardVM{
			ID:           rec.ID,
			Href:         "/races/" + rec.ID,
			DisplayName:  displayName(rec.Name),
			RawName:      rec.Name,
			FactionLabel: fl,
			FactionGroup: gk,
			LoreText:     rec.LoreDescription,
			LoreEmpty:    rec.LoreDescription == "",
			HasClasses:   rec.HasClasses,
			ClassTotal:   len(defaultClasses),
			Crest: CrestVM{
				FDID:       rec.CreateScreenFDID,
				ImageID:    crestID,
				ImageAvail: crestOK,
				Initials:   monogram(displayName(rec.Name)),
			},
		}
		if !rec.HasCreateScreenFD {
			card.Crest.FDID = rec.SelectScreenFDID
		}
		// Presentation summary: count held classes against the same 9 canonical
		// class columns the matrix renders (single source of truth with avail).
		hasClass := map[int]bool{}
		for _, cid := range rec.Classes {
			hasClass[cid] = true
		}
		for _, dc := range defaultClasses {
			if hasClass[dc.ID] {
				card.ClassCount++
			}
		}
		for _, a := range rec.RacialAbilities {
			card.Racials = append(card.Racials, RacialCardItem{
				Title:  a.Title(),
				IconID: a.IconFDID,
				IconOK: iconSidecarPresent(a.IconFDID),
			})
		}
		if lp, ok := fieldRowByProp(rec.Fields, "lore_description"); ok {
			card.LoreProv = lp
			card.HasLoreProv = true
		}
		grouped[gk] = append(grouped[gk], card)
		vm.ShownCount++
	}
	vm.ClassesOptions = classesOptions(vm.WithClassesAll, vm.TotalAll-vm.WithClassesAll)
	for _, gk := range groupOrder {
		cards := grouped[gk]
		if len(cards) == 0 {
			continue
		}
		vm.Groups = append(vm.Groups, FactionGroupVM{Key: gk, Label: groupLabels[gk], Count: len(cards), Cards: cards})
	}
	vm.Empty = vm.ShownCount == 0
	vm.Matrix = buildMatrix(recs, names)
	return vm
}

type DetailFieldVM = FieldVM

type AbilityDetailVM struct {
	Title       string
	RawName     string
	Description string
	IconID      int64
	IconOK      bool
}

type SpellLinkVM struct {
	ID     string
	Name   string
	Href   string
	IconID int64
	IconOK bool
}

// DetailViewModel is the /races/{id} view model.
type DetailViewModel struct {
	ID               string
	DisplayName      string
	RawName          string
	ShortName        string
	LoreName         string
	LoreDescription  string
	CreatureTypeName string
	AllianceLabel    string
	FactionID        int64
	Crest            CrestVM
	ClassNames       []string
	HasClasses       bool
	Abilities        []AbilityDetailVM
	Spells           []SpellLinkVM
	Fields           []FieldVM
	TargetBuild      string
	JSONHref         string
}

func fieldLabel(prop string) string {
	switch prop {
	case "name":
		return "Name"
	case "short_name":
		return "Short name"
	case "lore_name":
		return "Lore name"
	case "lore_description":
		return "Lore description"
	case "flags":
		return "Race flags"
	case "faction_id":
		return "Faction ID"
	case "alliance":
		return "Faction side code"
	case "creature_type":
		return "Creature type ID"
	case "creature_type_name":
		return "Creature type"
	case "ui_display_order":
		return "Interface display order"
	case "playable_race_bit":
		return "Playable race bit"
	case "base_language":
		return "Base language ID"
	case "default_class_id":
		return "Default class ID"
	case "create_screen_fdid":
		return "Creation crest image ID"
	case "select_screen_fdid":
		return "Selection crest image ID"
	case "classes":
		return "Available classes"
	case "racial_spells":
		return "Racial spells"
	case "racial_abilities":
		return "Racial abilities"
	}
	s := strings.TrimSpace(strings.ReplaceAll(prop, "_", " "))
	if s == "" {
		return "Property"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func plainValue(r oracle2.FieldRow, rec *RaceRecord, names map[int]string, spellNames map[string]SpellMeta) (string, string) {
	switch r.Property {
	case "short_name":
		if rec.ShortName == "" {
			return "Explicit empty string in client (no short name text)", "empty"
		}
	case "lore_description":
		if rec.LoreDescription == "" {
			return "Explicit empty string in client (no lore text held for this race)", "empty"
		}
	case "alliance":
		_, lbl := AllianceInfo(rec.Alliance)
		return fmt.Sprintf("%s (raw code %d)", lbl, rec.Alliance), "present"
	case "classes":
		if !rec.HasClasses || len(rec.Classes) == 0 {
			return "No class availability rows held", "missing"
		}
		return strings.Join(classNamesFor(rec.Classes, names), ", "), "present"
	case "racial_spells":
		if len(rec.RacialSpells) == 0 {
			return "No racial spell links held", "missing"
		}
		return fmt.Sprintf("%d racial spell links (linked above)", len(rec.RacialSpells)), "present"
	case "racial_abilities":
		if len(rec.RacialAbilities) == 0 {
			return "No client racial ability rows held", "missing"
		}
		return fmt.Sprintf("%d client racial ability rows", len(rec.RacialAbilities)), "present"
	}
	if strings.TrimSpace(r.ValueJSON) == "" || r.ValueJSON == "null" {
		return "Missing value", "missing"
	}
	if s, ok := oracle2.DecodeJSONString(r.ValueJSON); ok {
		if s == "" {
			return "Explicit empty string", "empty"
		}
		return s, "present"
	}
	return r.ValueJSON, "present"
}

func buildDetailVM(rec *RaceRecord, meta oracle2.BuildMeta, stmts []oracle2.StatementRow, names map[int]string, spellMeta map[string]SpellMeta) DetailViewModel {
	_, fl := AllianceInfo(rec.Alliance)
	crestID, crestOK := crestAvailable(*rec)
	c := CrestVM{
		FDID:       rec.CreateScreenFDID,
		ImageID:    crestID,
		ImageAvail: crestOK,
		Initials:   monogram(displayName(rec.Name)),
	}
	if !rec.HasCreateScreenFD {
		c.FDID = rec.SelectScreenFDID
	}
	vm := DetailViewModel{
		ID:               rec.ID,
		DisplayName:      displayName(rec.Name),
		RawName:          rec.Name,
		ShortName:        rec.ShortName,
		LoreName:         rec.LoreName,
		LoreDescription:  rec.LoreDescription,
		CreatureTypeName: rec.CreatureTypeName,
		AllianceLabel:    fl,
		FactionID:        rec.FactionID,
		Crest:            c,
		HasClasses:       rec.HasClasses,
		ClassNames:       classNamesFor(rec.Classes, names),
		TargetBuild:      meta.TargetBuild,
		JSONHref:         "/races/" + rec.ID + "?format=json",
	}
	for _, a := range rec.RacialAbilities {
		vm.Abilities = append(vm.Abilities, AbilityDetailVM{
			Title:       a.Title(),
			RawName:     a.Name,
			Description: a.Description,
			IconID:      a.IconFDID,
			IconOK:      iconSidecarPresent(a.IconFDID),
		})
	}
	for _, sid := range rec.RacialSpells {
		key := strconv.FormatInt(sid, 10)
		m := spellMeta[key]
		sname := m.Name
		if sname == "" {
			sname = "Spell (name not available)"
		}
		vm.Spells = append(vm.Spells, SpellLinkVM{
			ID:     key,
			Name:   sname,
			Href:   "/spells/" + key,
			IconID: m.IconID,
			IconOK: iconSidecarPresent(m.IconID),
		})
	}
	stmtsByProp := map[string][]oracle2.StatementRow{}
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	for _, r := range rec.Fields {
		vtext, status := plainValue(r, rec, names, spellMeta)
		vm.Fields = append(vm.Fields, FieldVM{
			Property:  r.Property,
			Label:     fieldLabel(r.Property),
			ValueText: vtext,
			Status:    status,
			ProvRow:   r,
			Stmts:     stmtsByProp[r.Property],
		})
	}
	return vm
}

type fieldJSON struct {
	Property       string          `json:"property"`
	Label          string          `json:"label"`
	Value          json.RawMessage `json:"value"`
	Rank           string          `json:"rank"`
	Layer          string          `json:"layer"`
	Source         string          `json:"source"`
	TargetBuild    string          `json:"target_build"`
	StatementCount int64           `json:"statement_count"`
}

type raceDetailJSON struct {
	Kind         string      `json:"kind"`
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	FactionGroup string      `json:"faction_group"`
	Alliance     int64       `json:"alliance"`
	Classes      []string    `json:"classes"`
	Fields       []fieldJSON `json:"fields"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func pageMetaFor(title string, meta oracle2.BuildMeta) render.PageMeta {
	return render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	f, err := parseBrowseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	q, err := resolve(r.Context())
	if err != nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	meta, err := q.BuildMeta(r.Context())
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	recs, err := q.Races(r.Context())
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	names, _ := q.ClassNames(r.Context())
	vm := buildBrowseVM(recs, names, f)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(pageMetaFor("Races", meta), vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	wantJSON := r.URL.Query().Get("format") == "json"
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil || idVal <= 0 {
		if wantJSON {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_id", "detail": "Invalid race ID."})
			return
		}
		http.Error(w, "Invalid race ID.", http.StatusBadRequest)
		return
	}
	id := strconv.FormatInt(idVal, 10)
	q, err := resolve(r.Context())
	if err != nil {
		if wantJSON {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "unavailable", "detail": "database pool not configured"})
			return
		}
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	meta, err := q.BuildMeta(r.Context())
	if err != nil {
		if wantJSON {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "database_error", "detail": "database error: " + err.Error()})
			return
		}
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	rec, err := q.Race(r.Context(), id)
	if err != nil {
		if wantJSON {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "database_error", "detail": "database error: " + err.Error()})
			return
		}
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if rec == nil {
		if wantJSON {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found", "detail": "Race not available"})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = NotFoundPage(pageMetaFor("Race not available", meta), id).Render(r.Context(), w)
		return
	}
	names, _ := q.ClassNames(r.Context())
	stmts, err := q.Statements(r.Context(), id)
	if err != nil {
		if wantJSON {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "database_error", "detail": "database error: " + err.Error()})
			return
		}
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	spellIDs := make([]string, 0, len(rec.RacialSpells))
	for _, sid := range rec.RacialSpells {
		spellIDs = append(spellIDs, strconv.FormatInt(sid, 10))
	}
	spellMeta, _ := q.SpellMeta(r.Context(), spellIDs)
	vm := buildDetailVM(rec, meta, stmts, names, spellMeta)
	if r.URL.Query().Get("format") == "json" {
		gk, _ := AllianceInfo(rec.Alliance)
		cls := classNamesFor(rec.Classes, names)
		if !rec.HasClasses {
			cls = nil
		}
		resp := raceDetailJSON{
			Kind:         kindRace,
			ID:           rec.ID,
			Name:         rec.Name,
			FactionGroup: gk,
			Alliance:     rec.Alliance,
			Classes:      cls,
			Fields:       make([]fieldJSON, 0, len(rec.Fields)),
		}
		for _, f := range vm.Fields {
			resp.Fields = append(resp.Fields, fieldJSON{
				Property:       f.Property,
				Label:          f.Label,
				Value:          json.RawMessage(f.ProvRow.ValueJSON),
				Rank:           f.ProvRow.Rank,
				Layer:          f.ProvRow.Layer,
				Source:         f.ProvRow.Source,
				TargetBuild:    f.ProvRow.TargetBuild,
				StatementCount: f.ProvRow.StatementCount,
			})
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMetaFor(vm.DisplayName, meta), vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
