// Package camping serves /camping from the OneForAll camping tables
// (public.camping_objects and public.crafting_station_links), with canonical
// item and spell names/icons looked up in public.statements.
package camping

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const buildVersion = "1.60.1.71619"

// iconsDir gates <img src="/icons/<id>.png"> emission. Empty means every
// positive icon ID is treated as present (hermetic default, mirroring
// consumables); otherwise the PNG must exist as a regular file.
var iconsDir string

// SetIconDir sets the icon sidecar directory used for presence checks.
func SetIconDir(dir string) { iconsDir = dir }

func iconSidecarPresent(id int64) bool {
	if id <= 0 {
		return false
	}
	if iconsDir == "" {
		return true
	}
	info, err := os.Stat(filepath.Join(iconsDir, strconv.FormatInt(id, 10)+".png"))
	return err == nil && !info.IsDir()
}

// Reagent is one element of camping_objects.reagents.
type Reagent struct {
	ItemID *int64 `json:"item_id"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
}

// CampingObject is one row of public.camping_objects.
type CampingObject struct {
	ItemID        int64
	SpellID       *int64
	Profession    string
	SkillRequired *int64
	EffectText    string
	Reagents      []Reagent
	Source        string
	SourceCommit  string
	SourceLicense string
}

// StationLink is one row of public.crafting_station_links.
type StationLink struct {
	RecipeSpellID  int64
	StationName    string
	StationSpellID *int64
	Source         string
	SourceCommit   string
}

// ItemInfo is a canonical item name/icon lookup result.
type ItemInfo struct {
	Name   string
	IconID int64
}

// Querier is the data surface this package reads (stubbed in tests).
type Querier interface {
	TablesPresent(ctx context.Context) (objects bool, stations bool, err error)
	CampingObjects(ctx context.Context) ([]CampingObject, error)
	StationLinks(ctx context.Context) ([]StationLink, error)
	ItemNamesIcons(ctx context.Context, ids []string) (map[string]ItemInfo, error)
	SpellNames(ctx context.Context, ids []string) (map[string]string, error)
}

type querierContextKey struct{}

// WithQuerier attaches a Querier to ctx (for hermetic tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func resolveQuerier(ctx context.Context) Querier {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil
	}
	return poolQuerier{pool: pool}
}

// Routes exports the single /camping route. Wave 2 wiring adds
// camping.Routes() to main.go alongside the other surface groups.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/camping", Handler: handleCamping},
	}
}

// --- pure helpers ---

func normalizeProfession(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	for i, w := range fields {
		r := []rune(strings.ToLower(w))
		if len(r) == 0 {
			continue
		}
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		fields[i] = string(r)
	}
	return strings.Join(fields, " ")
}

func parseReagents(raw []byte) ([]Reagent, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var out []Reagent
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// isPlaceholderReagent reports whether a reagent name is upstream
// placeholder text (e.g. "Current beta profession recipe") rather than a
// real item/reagent name. Such entries are never rendered as item names.
func isPlaceholderReagent(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(n, "beta profession recipe") || strings.Contains(n, "placeholder")
}

func parseStatementText(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "\"") {
		var s string
		if err := json.Unmarshal([]byte(raw), &s); err == nil {
			return s
		}
	}
	return raw
}

func parseStatementInt(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "\"") {
		if s := parseStatementText(raw); s != raw {
			raw = s
		}
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	return v, err == nil
}

// --- view model ---

type ProfessionFilter struct {
	Name   string
	Href   string
	Active bool
}

type ReagentVM struct {
	Count   int
	Name    string
	HasItem bool
	ItemID  int64
}

type ObjectVM struct {
	ItemID        int64
	Name          string
	IconID        int64
	IconOK        bool
	HasSkill      bool
	SkillRequired int64
	EffectText    string
	Reagents      []ReagentVM
	Source        string
	SourceCommit  string
	SourceLicense string
}

type SectionVM struct {
	Profession string
	Objects    []ObjectVM
}

type StationVM struct {
	Name   string
	Count  int
	Href   string
	Active bool
}

type RecipeVM struct {
	SpellID int64
	Name    string
}

type StationProvVM struct {
	Source       string
	SourceCommit string
}

type PageVM struct {
	Loaded           bool
	ProfessionFilter string
	StationFilter    string
	HasStation       bool
	Professions      []ProfessionFilter
	Sections         []SectionVM
	Stations         []StationVM
	Recipes          []RecipeVM
	StationProvs     []StationProvVM
	StationCanon     string
}

// campingObjectCount counts the camping objects actually rendered across the
// page's profession sections so the header meta line reports the shown count.
func campingObjectCount(vm PageVM) int {
	n := 0
	for _, sec := range vm.Sections {
		n += len(sec.Objects)
	}
	return n
}

func professionHref(profession string) string {
	if profession == "" {
		return "/camping"
	}
	v := url.Values{}
	v.Set("profession", profession)
	return "/camping?" + v.Encode()
}

func stationHref(station string) string {
	v := url.Values{}
	v.Set("station", station)
	return "/camping?" + v.Encode()
}

func matchesProfession(objProf, filter string) bool {
	if filter == "" {
		return true
	}
	return strings.EqualFold(normalizeProfession(objProf), normalizeProfession(filter))
}

func matchesStation(station, filter string) bool {
	if filter == "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(station), strings.TrimSpace(filter))
}

func skillKey(o CampingObject) int64 {
	if o.SkillRequired == nil {
		return 0
	}
	return *o.SkillRequired
}

func buildVM(objects []CampingObject, links []StationLink, items map[string]ItemInfo, spells map[string]string, professionFilter, stationFilter string) PageVM {
	vm := PageVM{
		Loaded:           true,
		ProfessionFilter: strings.TrimSpace(professionFilter),
		StationFilter:    strings.TrimSpace(stationFilter),
		HasStation:       strings.TrimSpace(stationFilter) != "",
	}
	// Distinct professions (normalized), alphabetical.
	profSet := map[string]bool{}
	for _, o := range objects {
		p := normalizeProfession(o.Profession)
		if p != "" {
			profSet[p] = true
		}
	}
	profs := make([]string, 0, len(profSet))
	for p := range profSet {
		profs = append(profs, p)
	}
	sort.Strings(profs)
	vm.Professions = append(vm.Professions, ProfessionFilter{
		Name: "All professions", Href: "/camping", Active: vm.ProfessionFilter == "",
	})
	for _, p := range profs {
		vm.Professions = append(vm.Professions, ProfessionFilter{
			Name: p, Href: professionHref(p),
			Active: strings.EqualFold(p, vm.ProfessionFilter),
		})
	}

	// Object sections.
	byProf := map[string][]ObjectVM{}
	for _, o := range objects {
		p := normalizeProfession(o.Profession)
		if !matchesProfession(o.Profession, vm.ProfessionFilter) {
			continue
		}
		info, ok := items[strconv.FormatInt(o.ItemID, 10)]
		name := ""
		var iconID int64
		if ok {
			name = info.Name
			iconID = info.IconID
		}
		if name == "" {
			name = fmt.Sprintf("Item %d", o.ItemID)
		}
		ovm := ObjectVM{
			ItemID: o.ItemID, Name: name, IconID: iconID,
			IconOK:     iconSidecarPresent(iconID),
			EffectText: o.EffectText, Source: o.Source,
			SourceCommit: o.SourceCommit, SourceLicense: o.SourceLicense,
		}
		if o.SkillRequired != nil && *o.SkillRequired > 0 {
			ovm.HasSkill = true
			ovm.SkillRequired = *o.SkillRequired
		}
		for _, r := range o.Reagents {
			rvm := ReagentVM{Count: r.Count, Name: r.Name}
			if r.ItemID != nil {
				rvm.HasItem = true
				rvm.ItemID = *r.ItemID
				if rvm.Name == "" || isPlaceholderReagent(rvm.Name) {
					if ri, rok := items[strconv.FormatInt(*r.ItemID, 10)]; rok && ri.Name != "" && !isPlaceholderReagent(ri.Name) {
						rvm.Name = ri.Name
					} else if rvm.Name == "" {
						rvm.Name = fmt.Sprintf("Item %d", *r.ItemID)
					}
				}
			}
			// Placeholder upstream text (e.g. "Current beta profession
			// recipe") is never rendered outside a drawer; omit it
			// cleanly. A card left with no real reagents shows
			// "Reagents not yet recorded" in the template instead.
			if isPlaceholderReagent(rvm.Name) {
				continue
			}
			if rvm.Name == "" {
				rvm.Name = "Unknown reagent"
			}
			ovm.Reagents = append(ovm.Reagents, rvm)
		}
		// Sort key uses display name; stash via closure sort below on raw list.
		byProf[p] = append(byProf[p], ovm)
	}
	// Sort each section by skill asc, then name, then item_id.
	for p := range byProf {
		objs := byProf[p]
		sort.SliceStable(objs, func(i, j int) bool {
			if objs[i].SkillRequired != objs[j].SkillRequired {
				// HasSkill false sorts as 0.
				si, sj := objs[i].SkillRequired, objs[j].SkillRequired
				if !objs[i].HasSkill {
					si = 0
				}
				if !objs[j].HasSkill {
					sj = 0
				}
				if si != sj {
					return si < sj
				}
			}
			li, lj := strings.ToLower(objs[i].Name), strings.ToLower(objs[j].Name)
			if li != lj {
				return li < lj
			}
			return objs[i].ItemID < objs[j].ItemID
		})
	}
	for _, p := range profs {
		if objs, ok := byProf[p]; ok && len(objs) > 0 {
			vm.Sections = append(vm.Sections, SectionVM{Profession: p, Objects: objs})
		}
	}
	// Profession "" objects (should not happen) appended last.
	if objs, ok := byProf[""]; ok && len(objs) > 0 {
		vm.Sections = append(vm.Sections, SectionVM{Profession: "Other", Objects: objs})
	}

	// Station summaries.
	counts := map[string]int{}
	canonName := map[string]string{}
	for _, l := range links {
		counts[l.StationName]++
		canonName[strings.ToLower(strings.TrimSpace(l.StationName))] = l.StationName
	}
	names := make([]string, 0, len(counts))
	for n := range counts {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	for _, n := range names {
		vm.Stations = append(vm.Stations, StationVM{
			Name: n, Count: counts[n], Href: stationHref(n),
			Active: matchesStation(n, vm.StationFilter),
		})
	}

	// Recipes for the filtered station.
	if vm.HasStation {
		if c, ok := canonName[strings.ToLower(vm.StationFilter)]; ok {
			vm.StationCanon = c
		} else {
			vm.StationCanon = vm.StationFilter
		}
		seen := map[int64]bool{}
		type provKey struct{ s, c string }
		provSeen := map[provKey]bool{}
		for _, l := range links {
			if !matchesStation(l.StationName, vm.StationFilter) {
				continue
			}
			pk := provKey{l.Source, l.SourceCommit}
			if !provSeen[pk] {
				provSeen[pk] = true
				vm.StationProvs = append(vm.StationProvs, StationProvVM{Source: l.Source, SourceCommit: l.SourceCommit})
			}
			if seen[l.RecipeSpellID] {
				continue
			}
			seen[l.RecipeSpellID] = true
			name := strings.TrimSpace(spells[strconv.FormatInt(l.RecipeSpellID, 10)])
			if name == "" {
				continue
			}
			vm.Recipes = append(vm.Recipes, RecipeVM{SpellID: l.RecipeSpellID, Name: name})
		}
		sort.Slice(vm.Recipes, func(i, j int) bool {
			li, lj := strings.ToLower(vm.Recipes[i].Name), strings.ToLower(vm.Recipes[j].Name)
			if li != lj {
				return li < lj
			}
			return vm.Recipes[i].SpellID < vm.Recipes[j].SpellID
		})
		sort.Slice(vm.StationProvs, func(i, j int) bool {
			if vm.StationProvs[i].Source != vm.StationProvs[j].Source {
				return vm.StationProvs[i].Source < vm.StationProvs[j].Source
			}
			return vm.StationProvs[i].SourceCommit < vm.StationProvs[j].SourceCommit
		})
	}
	return vm
}

func collectItemIDs(objects []CampingObject) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id int64) {
		s := strconv.FormatInt(id, 10)
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, o := range objects {
		add(o.ItemID)
		for _, r := range o.Reagents {
			if r.ItemID != nil {
				add(*r.ItemID)
			}
		}
	}
	sort.Strings(out)
	return out
}

func collectSpellIDs(links []StationLink, stationFilter string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range links {
		if !matchesStation(l.StationName, stationFilter) {
			continue
		}
		s := strconv.FormatInt(l.RecipeSpellID, 10)
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func pageMeta() render.PageMeta {
	return render.PageMeta{
		Title:       "Camping",
		Description: "Camping objects and crafting stations in WoW Forever: which professions craft camp items, what they cost, and which recipes need which station.",
		Build:       buildVersion,
	}
}

func handleCamping(w http.ResponseWriter, r *http.Request) {
	profession := r.URL.Query().Get("profession")
	station := r.URL.Query().Get("station")
	vm := PageVM{ProfessionFilter: strings.TrimSpace(profession), StationFilter: strings.TrimSpace(station), HasStation: strings.TrimSpace(station) != ""}

	q := resolveQuerier(r.Context())
	if q != nil {
		ctx := r.Context()
		objOK, stOK, err := q.TablesPresent(ctx)
		if err != nil {
			log.Printf("camping: table check: %v", err)
		} else if objOK && stOK {
			objects, oerr := q.CampingObjects(ctx)
			links, lerr := q.StationLinks(ctx)
			if oerr != nil {
				log.Printf("camping: objects: %v", oerr)
			} else if lerr != nil {
				log.Printf("camping: station links: %v", lerr)
			} else {
				items := map[string]ItemInfo{}
				if ids := collectItemIDs(objects); len(ids) > 0 {
					if m, ierr := q.ItemNamesIcons(ctx, ids); ierr == nil && m != nil {
						items = m
					} else if ierr != nil {
						log.Printf("camping: item names: %v", ierr)
					}
				}
				spells := map[string]string{}
				if strings.TrimSpace(station) != "" {
					if ids := collectSpellIDs(links, station); len(ids) > 0 {
						if m, serr := q.SpellNames(ctx, ids); serr == nil && m != nil {
							spells = m
						} else if serr != nil {
							log.Printf("camping: spell names: %v", serr)
						}
					}
				}
				vm = buildVM(objects, links, items, spells, profession, station)
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := CampingPage(pageMeta(), vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// --- pool-backed querier ---

type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) TablesPresent(ctx context.Context) (bool, bool, error) {
	var a, b bool
	err := q.pool.QueryRow(ctx, `SELECT to_regclass('public.camping_objects') IS NOT NULL, to_regclass('public.crafting_station_links') IS NOT NULL`).Scan(&a, &b)
	return a, b, err
}

func (q poolQuerier) CampingObjects(ctx context.Context) ([]CampingObject, error) {
	rows, err := q.pool.Query(ctx, `SELECT item_id, spell_id, profession, skill_required, effect_text, reagents, source, source_commit, source_license FROM public.camping_objects ORDER BY profession, item_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CampingObject
	for rows.Next() {
		var o CampingObject
		var spell pgtype.Int8
		var skill pgtype.Int4
		var raw []byte
		if err := rows.Scan(&o.ItemID, &spell, &o.Profession, &skill, &o.EffectText, &raw, &o.Source, &o.SourceCommit, &o.SourceLicense); err != nil {
			return nil, err
		}
		if spell.Valid {
			v := spell.Int64
			o.SpellID = &v
		}
		if skill.Valid {
			v := skill.Int32
			sv := int64(v)
			o.SkillRequired = &sv
		}
		reagents, perr := parseReagents(raw)
		if perr != nil {
			return nil, perr
		}
		o.Reagents = reagents
		out = append(out, o)
	}
	return out, rows.Err()
}

func (q poolQuerier) StationLinks(ctx context.Context) ([]StationLink, error) {
	rows, err := q.pool.Query(ctx, `SELECT recipe_spell_id, station_name, station_spell_id, source, source_commit FROM public.crafting_station_links ORDER BY station_name, recipe_spell_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StationLink
	for rows.Next() {
		var l StationLink
		var sp pgtype.Int8
		if err := rows.Scan(&l.RecipeSpellID, &l.StationName, &sp, &l.Source, &l.SourceCommit); err != nil {
			return nil, err
		}
		if sp.Valid {
			v := sp.Int64
			l.StationSpellID = &v
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (q poolQuerier) ItemNamesIcons(ctx context.Context, ids []string) (map[string]ItemInfo, error) {
	out := map[string]ItemInfo{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.pool.Query(ctx, `SELECT entity_id, property, value_json #>> '{}' FROM public.statements WHERE kind = 'item' AND property IN ('name', 'icon_id') AND entity_id = ANY($1)`, ids)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var entity, prop, val string
		if err := rows.Scan(&entity, &prop, &val); err != nil {
			return out, err
		}
		info := out[entity]
		switch prop {
		case "name":
			info.Name = parseStatementText(val)
		case "icon_id":
			if v, ok := parseStatementInt(val); ok {
				info.IconID = v
			}
		}
		out[entity] = info
	}
	return out, rows.Err()
}

func (q poolQuerier) SpellNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.pool.Query(ctx, `SELECT entity_id, value_json #>> '{}' FROM public.statements WHERE kind = 'spell' AND property = 'name' AND entity_id = ANY($1)`, ids)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var entity, val string
		if err := rows.Scan(&entity, &val); err != nil {
			return out, err
		}
		out[entity] = parseStatementText(val)
	}
	return out, rows.Err()
}
