package reputation

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Querier abstracts reputation statement-model lookups for unit tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	QueryReputationOverview(ctx context.Context, f oracle2.ReputationOverviewFilter) (oracle2.ReputationOverview, error)
	QueryFactionDetail(ctx context.Context, id string) (*oracle2.FactionDetail, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (for unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func getQuerier(ctx context.Context) (Querier, bool) {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q, true
	}
	return nil, false
}

// Routes exports the reputation surface routes (overview + per-faction page).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/reputation", Handler: handleOverview},
		{Method: http.MethodGet, Pattern: "/factions/{id}", Handler: handleFaction},
	}
}

type FilterControl struct {
	Param   string
	Label   string
	Type    string
	Value   string
	Options []oracle2.SelectOption
}

type FactionItemVM struct {
	ID               string
	Name             string
	Href             string
	QuestsText       string
	ConflictsText    string
	InternalTemplate bool
	Expansion        string
}

type OverviewViewModel struct {
	Controls       []FilterControl
	HasFilters     bool
	Items          []FactionItemVM
	Total          int64
	ViewTotal      int64
	TotalRepQuests int64
	Page           int
	PageSize       int
	Start          int
	End            int
	PrevHref       string
	NextHref       string
	ShowAll        bool
	ShowAllHref    string
	PlayableHref   string
}

type FieldVM struct {
	Property   string
	Label      string
	Text       string
	Status     string
	ClientText bool
	HasProv    bool
	ProvRow    oracle2.FieldRow
	Statements []oracle2.StatementRow
}

type QuestVM struct {
	Href      string
	Title     string
	LevelTxt  string
	ZoneTxt   string
	AmountTxt string
	InClient  bool
	Conflict  bool
}

type RelationVM struct {
	Text string
	Href string
	Name string
	Tail string
}

type FactionViewModel struct {
	ID               string
	Name             string
	Title            string
	InternalTemplate bool
	TargetBuild      string
	SummaryLine      string
	Fields           []FieldVM
	Quests           []QuestVM
	QuestEmpty       bool
	ParentHref       string
	ParentName       string
	Groups           []RelationVM
	GroupNote        string
	Items            []RelationVM
	ItemEmpty        bool
	StandingGroups   []StandingRequirementGroup
	StandingSummary  string
	StandingUnavail  bool
	StandingBuild    string
	JSONHref         string
	QuestJSONHref    string
}

func parseOverviewFilter(r *http.Request) (oracle2.ReputationOverviewFilter, error) {
	q := r.URL.Query()
	f := oracle2.ReputationOverviewFilter{
		Query:     strings.TrimSpace(q.Get("q")),
		Expansion: strings.TrimSpace(q.Get("expansion")),
		Page:      1,
		PageSize:  50,
	}
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
		f.Page = v
	}
	if raw := strings.TrimSpace(q.Get("page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			return f, fmt.Errorf("invalid page_size %q", raw)
		}
		f.PageSize = v
	}
	if f.Expansion != "" {
		if _, err := strconv.Atoi(f.Expansion); err != nil {
			return f, fmt.Errorf("invalid expansion %q", f.Expansion)
		}
	}
	return f, nil
}

func buildControls(opts oracle2.ReputationOverview, f oracle2.ReputationOverviewFilter) ([]FilterControl, bool) {
	controls := []FilterControl{{Param: "q", Label: "Name", Type: "text", Value: f.Query}}
	if len(opts.ExpansionOptions) > 0 {
		var sel []oracle2.SelectOption
		for _, ex := range opts.ExpansionOptions {
			lbl := "Expansion " + strconv.FormatInt(ex, 10)
			if ex == 0 {
				lbl = "Expansion 0 (classic)"
			}
			sel = append(sel, oracle2.SelectOption{Value: strconv.FormatInt(ex, 10), Label: lbl})
		}
		controls = append(controls, FilterControl{Param: "expansion", Label: "Expansion", Type: "select", Value: f.Expansion, Options: sel})
	}
	hasFilters := f.Query != "" || f.Expansion != ""
	return controls, hasFilters
}

// reputationLastPage is the number of the last page for a total/page-size
// pair. An empty index still has a valid page 1 (matching the API last_page
// rule).
func reputationLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func overviewShowAll(r *http.Request) bool {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("all"))) {
	case "1", "true":
		return true
	}
	return false
}

func overviewHref(f oracle2.ReputationOverviewFilter, page int, showAll bool) string {
	v := url.Values{}
	if showAll {
		v.Set("all", "1")
	}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Expansion != "" {
		v.Set("expansion", f.Expansion)
	}
	v.Set("page", strconv.Itoa(page))
	if f.PageSize != 50 {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return "/reputation?" + v.Encode()
}

// overviewViewHref builds the view-toggle link (default curated view vs the
// full raw Show-all view), keeping the active name/expansion filters and
// omitting the page parameter on page 1 so the plain toggle stays
// /reputation?all=1.
func overviewViewHref(f oracle2.ReputationOverviewFilter, showAll bool) string {
	v := url.Values{}
	if showAll {
		v.Set("all", "1")
	}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Expansion != "" {
		v.Set("expansion", f.Expansion)
	}
	if len(v) == 0 {
		return "/reputation"
	}
	return "/reputation?" + v.Encode()
}

func handleOverview(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOverviewFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	showAll := overviewShowAll(r)
	requestedPage := filter.Page
	queryFilter := filter
	if platform.PageOffsetOverflows(requestedPage, filter.PageSize) {
		queryFilter.Page = 1
	}
	var (
		meta      oracle2.BuildMeta
		res       oracle2.ReputationOverview
		viewTotal int64
	)
	if q, ok := getQuerier(r.Context()); ok {
		meta, err = q.QueryBuildMeta(r.Context())
		if err == nil {
			if cq, ok := q.(curatedOverviewQuerier); ok && !showAll {
				res, viewTotal, err = cq.QueryCuratedReputationOverview(r.Context(), queryFilter)
			} else {
				res, err = q.QueryReputationOverview(r.Context(), queryFilter)
				viewTotal = res.TotalFactions
			}
		}
	} else {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		meta, err = oracle2.QueryBuildMeta(r.Context(), pool)
		if err == nil {
			if showAll {
				res, err = oracle2.QueryReputationOverview(r.Context(), pool, queryFilter)
				viewTotal = res.TotalFactions
			} else {
				res, viewTotal, err = queryCuratedReputationOverview(r.Context(), pool, queryFilter)
			}
		}
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	// Out-of-range pages get the honest 404 out-of-range state instead of the
	// ordinary zero-results empty state (which would falsely claim the export
	// holds no factions). The last page follows the active view: the curated
	// default list by default, the full raw list under ?all=1.
	lastPage := reputationLastPage(viewTotal, res.PageSize)
	if requestedPage > lastPage {
		hasFilters := filter.Query != "" || filter.Expansion != ""
		validHref := overviewHref(filter, lastPage, showAll)
		pageMeta := render.PageMeta{Title: "Reputation", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		if r.Header.Get("HX-Request") == "true" {
			_ = OutOfRangeResults(requestedPage, lastPage, validHref, viewTotal > 0, hasFilters).Render(r.Context(), w)
			return
		}
		_ = OutOfRangePage(pageMeta, requestedPage, lastPage, validHref, viewTotal > 0, hasFilters).Render(r.Context(), w)
		return
	}
	controls, hasFilters := buildControls(res, filter)
	items := make([]FactionItemVM, 0, len(res.Factions))
	for _, f := range res.Factions {
		id := strconv.FormatInt(f.ID, 10)
		// Columnar cells: the reputation-quest count and conflict count each
		// get their own numeric column instead of repeating "N rep quests" /
		// "N conflicts" prose per row.
		conflictsText := render.FormatInt(f.ConflictQuestCount)
		ex := ""
		if f.Expansion != nil {
			ex = strconv.FormatInt(*f.Expansion, 10)
		}
		items = append(items, FactionItemVM{
			ID:               id,
			Name:             f.Name,
			Href:             "/factions/" + id,
			QuestsText:       render.FormatInt(f.RepQuestCount),
			ConflictsText:    conflictsText,
			InternalTemplate: f.InternalTemplate,
			Expansion:        ex,
		})
	}
	start, end := 0, 0
	if len(items) > 0 {
		start = (res.Page-1)*res.PageSize + 1
		end = start + len(items) - 1
	}
	var prevHref, nextHref string
	if res.Page > 1 {
		prevHref = overviewHref(filter, res.Page-1, showAll)
	}
	if int64(res.Page*res.PageSize) < viewTotal {
		nextHref = overviewHref(filter, res.Page+1, showAll)
	}
	vm := OverviewViewModel{
		Controls: controls, HasFilters: hasFilters, Items: items,
		Total: res.TotalFactions, ViewTotal: viewTotal, TotalRepQuests: res.TotalRepQuests,
		Page: res.Page, PageSize: res.PageSize, Start: start, End: end,
		PrevHref: prevHref, NextHref: nextHref,
		ShowAll:      showAll,
		ShowAllHref:  overviewViewHref(filter, true),
		PlayableHref: overviewViewHref(filter, false),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Header.Get("HX-Request") == "true" {
		if err := OverviewResultsFragment(vm).Render(r.Context(), w); err != nil {
			http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
		}
		return
	}
	pageMeta := render.PageMeta{Title: "Reputation", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	if err := OverviewPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleFaction(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil || idVal < 0 {
		http.Error(w, "Invalid faction ID.", http.StatusBadRequest)
		return
	}
	var (
		meta oracle2.BuildMeta
		det  *oracle2.FactionDetail
	)
	if q, ok := getQuerier(r.Context()); ok {
		meta, err = q.QueryBuildMeta(r.Context())
		if err == nil {
			det, err = q.QueryFactionDetail(r.Context(), rawID)
		}
	} else {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		meta, err = oracle2.QueryBuildMeta(r.Context(), pool)
		if err == nil {
			det, err = oracle2.QueryFactionDetail(r.Context(), pool, rawID)
		}
	}
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if det == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		pageMeta := render.PageMeta{Title: fmt.Sprintf("faction %s not available", rawID), Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		_ = FactionNotFoundPage(pageMeta, rawID).Render(r.Context(), w)
		return
	}
	vm := buildFactionVM(det, meta)
	vm.StandingBuild = StandingItemsClientBuild
	pool := platform.PoolFromContext(r.Context())
	if pool == nil {
		vm.StandingUnavail = true
	} else if items, serr := LoadStandingRequirementItems(r.Context(), pool, idVal, ""); serr != nil {
		vm.StandingUnavail = true
	} else {
		vm.StandingGroups = GroupStandingItems(items)
		vm.StandingSummary = standingItemsSummary(items)
	}
	title := vm.Name
	if title == "" {
		title = "Faction " + rawID
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := FactionPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func propertyLabel(prop string) string {
	switch prop {
	case "name":
		return "Name"
	case "description":
		return "Description"
	case "description_state":
		return "Description state"
	case "reputation_index":
		return "Reputation index"
	case "parent_id":
		return "Parent faction ID"
	case "parent_name":
		return "Parent faction"
	case "expansion":
		return "Expansion"
	case "friendship_rep_id":
		return "Friendship rep ID"
	case "renown_faction_id":
		return "Renown faction ID"
	case "paragon_faction_id":
		return "Paragon faction ID"
	case "template_rows":
		return "Template rows"
	case "item_link_rows":
		return "Item links"
	case "rep_quest_count":
		return "Reputation-reward quests"
	case "rep_pair_count":
		return "Faction–quest pairs"
	case "conflict_quest_count":
		return "Conflict-marked quests"
	case "internal_template":
		return "Internal template"
	case "template_groups":
		return "FactionTemplate groups"
	case "item_links":
		return "Linked items"
	}
	return prop
}

var preferredOrder = []string{
	"name", "description", "reputation_index", "parent_id", "parent_name",
	"expansion", "friendship_rep_id", "renown_faction_id", "paragon_faction_id",
	"template_rows", "item_link_rows", "rep_quest_count", "rep_pair_count",
	"conflict_quest_count", "internal_template", "description_state",
	"template_groups", "item_links",
}

func buildFactionVM(det *oracle2.FactionDetail, meta oracle2.BuildMeta) FactionViewModel {
	vm := FactionViewModel{
		ID:               strconv.FormatInt(det.ID, 10),
		Name:             det.Name,
		InternalTemplate: det.InternalTemplate,
		TargetBuild:      meta.TargetBuild,
		JSONHref:         "/api/v1/factions/" + strconv.FormatInt(det.ID, 10),
		QuestJSONHref:    "/api/v1/factions/" + strconv.FormatInt(det.ID, 10) + "/quests",
	}
	vm.Title = vm.Name
	if vm.Title == "" {
		vm.Title = "Faction " + vm.ID + " (name not available)"
	}
	vm.SummaryLine = fmt.Sprintf(
		"Faction ID %d · %d distinct quests reward this faction (%d faction–quest pairs); %d of them carry a ledger conflict marker.",
		det.ID, det.RepQuestCount, det.RepPairCount, det.ConflictQuestCount)

	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range det.Statements {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	byProp := make(map[string]oracle2.FieldRow, len(det.Fields))
	for _, r := range det.Fields {
		byProp[r.Property] = r
	}
	rendered := make(map[string]bool, len(det.Fields))
	vm.Fields = append(vm.Fields, FieldVM{Property: "id", Label: "ID", Status: "present", Text: vm.ID})

	emit := func(prop string) {
		r, ok := byProp[prop]
		if !ok {
			switch prop {
			case "description":
				vm.Fields = append(vm.Fields, FieldVM{Property: prop, Label: propertyLabel(prop), Status: "missing"})
				rendered[prop] = true
			case "parent_name":
				vm.Fields = append(vm.Fields, FieldVM{Property: prop, Label: propertyLabel(prop), Status: "present", Text: "—"})
				rendered[prop] = true
			}
			return
		}
		rendered[prop] = true
		f := FieldVM{Property: prop, Label: propertyLabel(prop), HasProv: true, ProvRow: r, Statements: stmtsByProp[prop]}
		switch prop {
		case "description":
			s, ok := oracle2.DecodeJSONString(r.ValueJSON)
			switch {
			case !ok:
				f.Status = "missing"
			case s == "":
				f.Status = "empty"
			default:
				f.Status = "present"
				f.Text = s
				f.ClientText = true
			}
		case "parent_name":
			parentID := strconv.FormatInt(det.ParentID, 10)
			name := det.ParentName
			if name == "" {
				f.Status = "present"
				f.Text = "Faction " + parentID + " (name not available)"
			} else if det.ParentExists {
				f.Status = "links"
				f.Text = "[Name]"
				f.ClientText = false
				// link rendered from structured fields below
			} else {
				f.Status = "present"
				f.Text = name + " (ID " + parentID + ")"
			}
		case "description_state":
			if s, ok := oracle2.DecodeJSONString(r.ValueJSON); ok {
				f.Status = "present"
				f.Text = s
			} else {
				f.Status = "missing"
			}
		case "template_groups":
			f.Status = "present"
			f.Text = fmt.Sprintf("%d FactionTemplate row(s)", len(det.TemplateGroups))
		case "item_links":
			f.Status = "present"
			f.Text = fmt.Sprintf("%d item link(s)", len(det.ItemLinks))
		default:
			s, ok := oracle2.DecodeJSONString(r.ValueJSON)
			if !ok {
				f.Status = "missing"
			} else if s == "" {
				f.Status = "empty"
			} else {
				f.Status = "present"
				f.Text = s
			}
		}
		vm.Fields = append(vm.Fields, f)
	}
	for _, prop := range preferredOrder {
		emit(prop)
	}
	// Generic loop: every remaining v_field_provenance row is rendered.
	for _, r := range det.Fields {
		if !rendered[r.Property] {
			emit(r.Property)
		}
	}

	// Quests table.
	vm.QuestEmpty = len(det.Quests) == 0
	for _, q := range det.Quests {
		title := q.Title
		if title == "" {
			title = "Quest " + strconv.FormatInt(q.ID, 10) + " (name not resolved)"
		}
		lv := "—"
		if q.Level != nil {
			lv = strconv.FormatInt(*q.Level, 10)
		}
		zoneTxt := "—"
		if q.ZoneID != nil {
			if q.ZoneName != "" {
				zoneTxt = fmt.Sprintf("%s (ID %d)", q.ZoneName, *q.ZoneID)
			} else {
				zoneTxt = fmt.Sprintf("Zone %d", *q.ZoneID)
			}
		}
		vm.Quests = append(vm.Quests, QuestVM{
			Href:      "/quests/" + strconv.FormatInt(q.ID, 10),
			Title:     title,
			LevelTxt:  lv,
			ZoneTxt:   zoneTxt,
			AmountTxt: formatAmount(q.Amount),
			InClient:  q.InClient,
			Conflict:  q.Conflict,
		})
	}

	// Relations.
	if det.ParentID != 0 && det.ParentExists && det.ParentName != "" {
		vm.ParentHref = "/factions/" + strconv.FormatInt(det.ParentID, 10)
		vm.ParentName = det.ParentName
	}
	if len(det.TemplateGroups) == 0 {
		vm.GroupNote = "none recorded"
	} else {
		resolved := 0
		for _, g := range det.TemplateGroups {
			if g.Resolved {
				resolved++
				name := "(name not available)"
				if g.GroupName != nil && *g.GroupName != "" {
					name = *g.GroupName
				}
				vm.Groups = append(vm.Groups, RelationVM{
					Text: fmt.Sprintf("FactionGroup %d — %s", g.FactionGroup, name),
				})
			} else {
				vm.Groups = append(vm.Groups, RelationVM{
					Text: fmt.Sprintf("FactionGroup %d — unmapped", g.FactionGroup),
				})
			}
		}
		vm.GroupNote = fmt.Sprintf("%d resolved, %d unmapped FactionTemplate row(s) for this faction.", resolved, len(det.TemplateGroups)-resolved)
	}
	vm.ItemEmpty = len(det.ItemLinks) == 0
	for _, it := range det.ItemLinks {
		iid := strconv.FormatInt(it.ID, 10)
		name := ""
		if it.Name != nil {
			name = *it.Name
		}
		if name != "" {
			vm.Items = append(vm.Items, RelationVM{Href: "/items/" + iid, Name: name, Tail: "(ID " + iid + ")"})
		} else {
			vm.Items = append(vm.Items, RelationVM{Text: iid + " (name not available)"})
		}
	}
	return vm
}

func formatAmount(amt float64) string {
	s := strconv.FormatFloat(amt, 'f', -1, 64)
	if amt >= 0 {
		return "+" + s
	}
	return s
}

func tooltipSpecFromHref(href string) string {
	prefixes := []struct {
		prefix string
		kind   string
	}{
		{"/quests/", "quest"},
		{"/items/", "item"},
		{"/npcs/", "npc"},
		{"/spells/", "spell"},
		{"/objects/", "object"},
	}
	for _, p := range prefixes {
		if id, ok := strings.CutPrefix(href, p.prefix); ok && id != "" && strings.Trim(id, "0123456789") == "" {
			return p.kind + ":" + id
		}
	}
	return ""
}
