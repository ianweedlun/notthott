// Package pets serves the /pets browse surface and /pets/{id} detail pages over
// F1's canonical `creature_family` statement kind (client build 1.60.1.71619).
//
// Held facts used here (measured at F1 promote DB oracle_v3_f1_b777b9da):
//   - 27 creature_family entities (all CreatureFamily rows imported unfiltered:
//     hunter families, warlock minion families and Remote Control);
//   - `icon_fdid` on 25 families (all 25 PNGs present in the icon sidecar; absent
//     on 28 Remote Control and 310 Felguard -> honest placeholder, never broken img);
//   - `pet_food_mask` on all 27 (diet bitmask; 0 on 8 rows, non-zero on 19; food
//     bit labels come from the client ItemPetFood table — bit (ID-1) — read
//     from the Assertion Ledger (see PetFoodLabels); the numeric mask itself
//     stays in provenance drawers);
//   - `npc` statements carry ONLY name, level, zone, subname — no family property —
//     so a creature-by-family join is NOT held in the served statement model and
//     creature links are honestly omitted with the reason stated on page.
package pets

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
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
	kindFamily     = "creature_family"
	DefaultIconDir = "/home/ian/notthott-icons"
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

// FamilyRecord is one creature_family entity with parsed statement values.
type FamilyRecord struct {
	ID             string
	Name           string
	PetFoodMask    int64
	PetTalentType  int64
	SkillLine0     int64
	SkillLine1     int64
	HasSkillLine1  bool
	IconFDID       int64
	HasIcon        bool
	Fields         []oracle2.FieldRow
}

// Querier is the statement-model surface this package reads.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Families(ctx context.Context) ([]FamilyRecord, error)
	Family(ctx context.Context, id string) (*FamilyRecord, error)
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

// Routes exports the /pets browse and /pets/{id} detail routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/pets", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/pets/{id}", Handler: handleDetail},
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

func (q poolQuerier) Families(ctx context.Context) ([]FamilyRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'creature_family' ORDER BY entity_id, property`)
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
	out := make([]FamilyRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, buildFamilyRecord(id, byID[id]))
	}
	return out, nil
}

func (q poolQuerier) Family(ctx context.Context, id string) (*FamilyRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'creature_family' AND entity_id = $1 ORDER BY property`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := buildFamilyRecord(id, rows)
	return &rec, nil
}

func (q poolQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, q.pool, kindFamily, id)
}

// petFoodLabelQuerier is an optional extension a Querier may implement to
// supply ItemPetFood labels (indexed by bit, ID-1) from the Assertion Ledger.
type petFoodLabelQuerier interface {
	PetFoodLabels(ctx context.Context) ([]string, error)
}

func resolveFoodLabels(ctx context.Context, q Querier) ([]string, error) {
	if lq, ok := q.(petFoodLabelQuerier); ok {
		return lq.PetFoodLabels(ctx)
	}
	return nil, fmt.Errorf("pet food labels: querier does not provide ledger labels")
}

// PetFoodLabels reads the 8 ItemPetFood labels from the PostgreSQL Assertion
// Ledger, indexed by bit (entity_id - 1). It errors unless all 8 bits have a
// non-empty label, so partial/missing data never renders half-labels.
func (q poolQuerier) PetFoodLabels(ctx context.Context) ([]string, error) {
	if q.pool == nil {
		return nil, fmt.Errorf("pet food labels: database pool not configured")
	}
	rows, err := q.pool.Query(ctx, `SELECT entity_id, value_json #>> '{}' FROM public.statement_assertions WHERE kind = 'item_pet_food' AND property = 'name' AND origin_key = 'client-db2-item-pet-food' AND rank = 'preferred' AND layer = 'client'`)
	if err != nil {
		return nil, fmt.Errorf("query pet food labels: %w", err)
	}
	defer rows.Close()
	labels := make([]string, 8)
	for rows.Next() {
		var entityID string
		var value *string
		if err := rows.Scan(&entityID, &value); err != nil {
			return nil, fmt.Errorf("scan pet food labels: %w", err)
		}
		id, err := strconv.Atoi(strings.TrimSpace(entityID))
		if err != nil || id < 1 || id > 8 || value == nil {
			continue
		}
		labels[id-1] = *value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query pet food labels: %w", err)
	}
	n := 0
	for _, l := range labels {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	if n != 8 {
		return nil, fmt.Errorf("pet food labels incomplete from ledger (%d/8 present)", n)
	}
	return labels, nil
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

func buildFamilyRecord(id string, rows []oracle2.FieldRow) FamilyRecord {
	rec := FamilyRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "name":
			rec.Name = jsonString(r.ValueJSON)
		case "pet_food_mask":
			rec.PetFoodMask, _ = jsonInt(r.ValueJSON)
		case "pet_talent_type":
			rec.PetTalentType, _ = jsonInt(r.ValueJSON)
		case "skill_line_0":
			rec.SkillLine0, _ = jsonInt(r.ValueJSON)
		case "skill_line_1":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.SkillLine1 = v
				rec.HasSkillLine1 = true
			}
		case "icon_fdid":
			if v, ok := jsonInt(r.ValueJSON); ok && v > 0 {
				rec.IconFDID = v
				rec.HasIcon = true
			}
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

// FoodMaskLabel renders the raw diet bitmask honestly. It is kept for the
// provenance drawers, where the numeric mask stays verbatim.
func FoodMaskLabel(mask int64) string {
	if mask == 0 {
		return "Food mask 0 (no diet bits set)"
	}
	return fmt.Sprintf("Food mask %d", mask)
}

// foodLabelsForMask returns the labels for set bits in ascending bit order,
// skipping empty/missing labels. labels is indexed by bit (ItemPetFood ID-1).
func foodLabelsForMask(labels []string, mask int) []string {
	if mask <= 0 {
		return nil
	}
	out := make([]string, 0, len(labels))
	for bit, label := range labels {
		if mask&(1<<uint(bit)) != 0 && strings.TrimSpace(label) != "" {
			out = append(out, label)
		}
	}
	return out
}

// formatPetFoodMaskLabels converts a pet-food diet bitmask to its clean label
// list, ordered by ascending bit. Mask 0 yields "" so callers render no diet
// line at all. Nil/partial labels are skipped without stray commas.
func formatPetFoodMaskLabels(labels []string, mask int) string {
	return strings.Join(foodLabelsForMask(labels, mask), ", ")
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

// FamilyCardVM is one family card on /pets.
type FamilyCardVM struct {
	ID            string
	Href          string
	Name          string
	Monogram      string
	IconID        int64
	IconOK        bool
	FoodMask      int64
	FoodLabel     string
	DietText      string
	TalentType    int64
	SkillLine0    int64
	SkillLine1    int64
	HasSkillLine1 bool
	NameProv      oracle2.FieldRow
	HasNameProv   bool
	FoodProv      oracle2.FieldRow
	HasFoodProv   bool
}

// SelectOption is one option in a bfilters select control.
type SelectOption struct {
	Value string
	Label string
}

// BrowseViewModel is the /pets index view model.
type BrowseViewModel struct {
	Query          string
	FoodFilter     string
	HasFilters     bool
	Cards          []FamilyCardVM
	ShownCount     int
	TotalAll       int
	IconCountAll   int
	FoodNonzeroAll int
	FoodZeroAll    int
	FoodOptions    []SelectOption
	Empty          bool
}

type BrowseFilter struct {
	Query      string
	FoodFilter string
}

func parseBrowseFilter(r *http.Request) (BrowseFilter, error) {
	q := r.URL.Query()
	f := BrowseFilter{
		Query:      strings.TrimSpace(q.Get("q")),
		FoodFilter: strings.TrimSpace(q.Get("food")),
	}
	switch f.FoodFilter {
	case "", "nonzero", "zero":
	default:
		return f, fmt.Errorf("invalid food filter %q", f.FoodFilter)
	}
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		if n, err := strconv.Atoi(raw); err != nil || n < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
	}
	return f, nil
}

func foodOptions(nonzero, zero int) []SelectOption {
	return []SelectOption{
		{Value: "", Label: "Any food mask"},
		{Value: "nonzero", Label: fmt.Sprintf("Food preference recorded (%d)", nonzero)},
		{Value: "zero", Label: fmt.Sprintf("No food preference recorded (%d)", zero)},
	}
}

// monogramInitial returns the rune-safe uppercase first letter of a family name
// for the clean monogram tile shown when no client icon is held. Never slices a
// multi-byte rune, and never fabricates a letter for an empty name.
func monogramInitial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "?"
}

func buildBrowseVM(recs []FamilyRecord, f BrowseFilter, labels []string) BrowseViewModel {
	nonzero, zero, iconCount := 0, 0, 0
	for _, rec := range recs {
		if rec.PetFoodMask == 0 {
			zero++
		} else {
			nonzero++
		}
		if iconSidecarPresent(rec.IconFDID) {
			iconCount++
		}
	}
	vm := BrowseViewModel{
		Query:          f.Query,
		FoodFilter:     f.FoodFilter,
		HasFilters:     f.Query != "" || f.FoodFilter != "",
		TotalAll:       len(recs),
		IconCountAll:   iconCount,
		FoodNonzeroAll: nonzero,
		FoodZeroAll:    zero,
		FoodOptions:    foodOptions(nonzero, zero),
	}
	qLower := strings.ToLower(f.Query)
	for _, rec := range recs {
		if qLower != "" && !strings.Contains(strings.ToLower(rec.Name), qLower) {
			continue
		}
		if f.FoodFilter == "nonzero" && rec.PetFoodMask == 0 {
			continue
		}
		if f.FoodFilter == "zero" && rec.PetFoodMask != 0 {
			continue
		}
		card := FamilyCardVM{
			ID:            rec.ID,
			Href:          "/pets/" + rec.ID,
			Name:          rec.Name,
			Monogram:      monogramInitial(rec.Name),
			IconID:        rec.IconFDID,
			IconOK:        iconSidecarPresent(rec.IconFDID),
			FoodMask:      rec.PetFoodMask,
			FoodLabel:     FoodMaskLabel(rec.PetFoodMask),
			DietText:      formatPetFoodMaskLabels(labels, int(rec.PetFoodMask)),
			TalentType:    rec.PetTalentType,
			SkillLine0:    rec.SkillLine0,
			SkillLine1:    rec.SkillLine1,
			HasSkillLine1: rec.HasSkillLine1,
		}
		for _, fr := range rec.Fields {
			if fr.Property == "name" {
				card.NameProv = fr
				card.HasNameProv = true
			} else if fr.Property == "pet_food_mask" {
				card.FoodProv = fr
				card.HasFoodProv = true
			}
		}
		vm.Cards = append(vm.Cards, card)
	}
	vm.ShownCount = len(vm.Cards)
	vm.Empty = vm.ShownCount == 0
	return vm
}

func fieldLabel(prop string) string {
	switch prop {
	case "name":
		return "Family name"
	case "pet_food_mask":
		return "Diet food mask"
	case "pet_talent_type":
		return "Pet talent type code"
	case "skill_line_0":
		return "Primary skill line ID"
	case "skill_line_1":
		return "Secondary skill line ID"
	case "icon_fdid":
		return "Family icon image ID"
	}
	s := strings.TrimSpace(strings.ReplaceAll(prop, "_", " "))
	if s == "" {
		return "Property"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func plainValue(r oracle2.FieldRow, labels []string) (string, string) {
	if strings.TrimSpace(r.ValueJSON) == "" || r.ValueJSON == "null" {
		return "Missing value", "missing"
	}
	if s, ok := oracle2.DecodeJSONString(r.ValueJSON); ok {
		if s == "" {
			return "Explicit empty string", "empty"
		}
		return s, "present"
	}
	switch r.Property {
	case "pet_food_mask":
		v, _ := jsonInt(r.ValueJSON)
		if diet := formatPetFoodMaskLabels(labels, int(v)); diet != "" {
			return diet + fmt.Sprintf(" — %s", FoodMaskLabel(v)), "present"
		}
		return FoodMaskLabel(v), "present"
	case "pet_talent_type":
		v, _ := jsonInt(r.ValueJSON)
		if v == 0 {
			return "0 (no special pet talent category code)", "present"
		}
		return fmt.Sprintf("%d (non-zero client talent category code; label table not held)", v), "present"
	}
	return r.ValueJSON, "present"
}

// DetailViewModel is the /pets/{id} view model.
type DetailViewModel struct {
	ID            string
	Name          string
	IconID        int64
	IconOK        bool
	HasIconStmt   bool
	FoodLabel     string
	DietText      string
	Fields        []FieldVM
	TargetBuild   string
	JSONHref      string
}

func buildDetailVM(rec *FamilyRecord, meta oracle2.BuildMeta, stmts []oracle2.StatementRow, labels []string) DetailViewModel {
	vm := DetailViewModel{
		ID:          rec.ID,
		Name:        rec.Name,
		IconID:      rec.IconFDID,
		IconOK:      iconSidecarPresent(rec.IconFDID),
		HasIconStmt: rec.HasIcon,
		FoodLabel:   FoodMaskLabel(rec.PetFoodMask),
		DietText:    formatPetFoodMaskLabels(labels, int(rec.PetFoodMask)),
		TargetBuild: meta.TargetBuild,
		JSONHref:    "/pets/" + rec.ID + "?format=json",
	}
	stmtsByProp := map[string][]oracle2.StatementRow{}
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	for _, r := range rec.Fields {
		vtext, status := plainValue(r, labels)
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

type familyDetailJSON struct {
	Kind       string      `json:"kind"`
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	FoodMask   int64       `json:"food_mask"`
	Fields     []fieldJSON `json:"fields"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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
	recs, err := q.Families(r.Context())
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	labels, err := resolveFoodLabels(r.Context(), q)
	if err != nil {
		log.Printf("pets: pet food labels unavailable: %v", err)
		labels = nil
	}
	vm := buildBrowseVM(recs, f, labels)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(pageMetaFor("Hunter pet families", meta), vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	wantJSON := r.URL.Query().Get("format") == "json"
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil || idVal <= 0 {
		if wantJSON {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_id", "detail": "Invalid family ID."})
			return
		}
		http.Error(w, "Invalid family ID.", http.StatusBadRequest)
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
	rec, err := q.Family(r.Context(), id)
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
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found", "detail": "Pet family not available"})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = NotFoundPage(pageMetaFor("Family not available", meta), id).Render(r.Context(), w)
		return
	}
	stmts, err := q.Statements(r.Context(), id)
	if err != nil {
		if wantJSON {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "database_error", "detail": "database error: " + err.Error()})
			return
		}
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	labels, err := resolveFoodLabels(r.Context(), q)
	if err != nil {
		log.Printf("pets: pet food labels unavailable: %v", err)
		labels = nil
	}
	vm := buildDetailVM(rec, meta, stmts, labels)
	if r.URL.Query().Get("format") == "json" {
		resp := familyDetailJSON{
			Kind:     kindFamily,
			ID:       rec.ID,
			Name:     rec.Name,
			FoodMask: rec.PetFoodMask,
			Fields:   make([]fieldJSON, 0, len(rec.Fields)),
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
	if err := DetailPage(pageMetaFor(vm.Name, meta), vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
