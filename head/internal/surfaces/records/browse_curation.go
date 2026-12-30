package records

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

// Curated default browse for /spells and /objects (owner approval 2026-12-30).
//
// The default HTML browse view hides internal/dev/template rows and collapses
// duplicate display names (same lowercased name keeps the lowest numeric ID),
// across ALL pages, in SQL (WHERE + DISTINCT ON). The raw unfiltered listing is
// unchanged behind ?all=1 (alias ?show_all=1). The displayed "of N results"
// figure on the default view stays the raw matching entity count (the same raw
// figure the home curated cards and the existing live browse gate disclose);
// a secondary line adds the curated name count and the Show-all toggle.
// API responses, search, detail pages, and entity rows are untouched.

const (
	// BrowseShowAllParam is the canonical query parameter that opts into the
	// unfiltered raw listing (?all=1); browseShowAllAlias is accepted too.
	BrowseShowAllParam = "all"
	browseShowAllAlias = "show_all"
)

// browseShowAllEnabled reports whether the request asked for the raw
// unfiltered listing.
func browseShowAllEnabled(q url.Values) bool {
	return q.Get(BrowseShowAllParam) == "1" || q.Get(browseShowAllAlias) == "1"
}

// browseCuratedKind reports which browse kinds have a curated default view.
func browseCuratedKind(kind string) bool {
	return kind == "spell" || kind == "object"
}

// browseToggleHref builds the Show-all / Back-to-curated toggle link from the
// current request query: page is reset, the all/show_all params are
// normalized, and every active filter param is preserved.
func browseToggleHref(plural string, q url.Values, all bool) string {
	v := url.Values{}
	for k, vals := range q {
		switch k {
		case "page", BrowseShowAllParam, browseShowAllAlias:
			continue
		}
		for _, val := range vals {
			v.Add(k, val)
		}
	}
	if all {
		v.Set(BrowseShowAllParam, "1")
	}
	if len(v) == 0 {
		return "/" + plural
	}
	return "/" + plural + "?" + v.Encode()
}

// browseCuratedKeepSQL returns the SQL boolean predicate (over the `nm`
// trimmed display-name column and `ln` lowercased trimmed-name column of the
// curated query's base CTE) that is TRUE for rows kept in the default
// player-facing view. Kinds without a curated view return FALSE.
//
// The predicate is written with cheap built-ins (LIKE ALL, ascii/left, a
// shape regex, and guarded regexes only on digit- or hyphen-led names) so
// filtering ~33k spells stays under the browse latency budget.
//
// Spell keep rules (measured against the pinned oracle DB, 2026-12-30):
//   - shape: starts with an ASCII letter and carries >=2 alphanumeric chars
//     (drops empty, <=1-char, punctuation-led, digit-only and stat tokens);
//   - no test/placeholder markers anywhere (case-insensitive via ln):
//     test, placeholder, [ph, dnt, unused, deprecated, do not translate,
//     on map dungeon, and the version-prefixed dev rows 1.60.0 / 1.50 Sound;
//   - no internal prefixes: "ab " / "ab_" / "about to" (AB Effect 000/001,
//     ABOUT TO SPAWN), QA test spells (qa…), Dummy/Debug test spells;
//   - no digit-led version or dice-formula names (^N.N…, ^NdN, e.g. 1d6) and
//     no hyphen-led negative percentage modifier strings (^-N.N…%, e.g.
//     "-25% Movement Speed").
//
// Object keep rules:
//   - same shape rule (letter start, >=2 alphanumerics; drops empty,
//     <=1-char, all-digit and punctuation-only rows);
//   - no test/placeholder markers anywhere, plus the (DND)/[DND] internal
//     markers;
//   - no internal identifiers containing an underscore (Doodad_*, G_*,
//     C60FX_*), no "collision" markers;
//   - no dungeon room placeholders ("… eye portal …", e.g. Abom Wing Eye
//     Portal Boss/Ramp), the "Abandon hope, all ye who enter here." dev
//     object, Ahn'Qiraj war-effort placeholder rows (AQWar - …, AQDOORSOUND,
//     AQROOT, AQRUNE), or TEMP… placeholder objects.
//
// Real game objects (Mailbox, Anvil, herbs, veins, chests, quest objects)
// match none of the exclusion patterns and stay in the default view.
func browseCuratedKeepSQL(kind string) string {
	switch kind {
	case "spell":
		return `(nm ~ '^[A-Za-z][^A-Za-z0-9]*[A-Za-z0-9]'
  AND ln NOT LIKE ALL (ARRAY['%test%','%placeholder%','%[ph%','%dnt%','%unused%','%deprecated%','%do not translate%','%on map dungeon%','%1.60.0%','%1.50 sound%','ab %','ab\_%','about to%','qa%','dummy','dummy %','debug %'])
  AND NOT (ascii(left(ln,1)) BETWEEN 48 AND 57 AND ln ~ '^([0-9]+\.[0-9]|[0-9]+d[0-9]+)')
  AND NOT (left(ln,1) = '-' AND ln ~ '^-[0-9.]+%'))`
	case "object":
		return `(nm ~ '^[A-Za-z][^A-Za-z0-9]*[A-Za-z0-9]'
  AND ln NOT LIKE ALL (ARRAY['%collision%','%(dnd)%','%[dnd]%','%test%','%placeholder%','%[ph%','%dnt%','%unused%','%deprecated%','%do not translate%','%on map dungeon%','%\_%','%eye portal%','aqdoorsound','aqroot','aqrune','doodad%','abandon hope%','aqwar - %','temp %']))`
	}
	return "FALSE"
}

// queryCuratedBrowseRecords returns one curated page for spell/object in a
// single SQL round-trip: rows whose names satisfy browseCuratedKeepSQL,
// deduped by lowercased trimmed name (lowest numeric ID wins), ordered
// alphabetically, with all active browse filters applied. res.Total is the
// curated name total (drives pagination); rawTotal is the raw matching entity
// count shown in "of N results". Empty pages (filtered-zero or out-of-range)
// fall back to a cheap counts-only query so both totals stay accurate.
func queryCuratedBrowseRecords(ctx context.Context, pool *pgxpool.Pool, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 50
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}
	if !browseCuratedKind(kind) {
		return oracle2.BrowseResult{}, 0, fmt.Errorf("unsupported curated browse kind %q", kind)
	}

	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	joinSQL := "LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'"
	var where []string
	where = append(where, fmt.Sprintf("e.kind = %s", addArg(kind)))
	if f.Query != "" {
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE %s", addArg("%"+f.Query+"%")))
	}

	switch kind {
	case "spell":
		if f.Power != "" {
			where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat fpc WHERE fpc.kind = 'spell' AND fpc.entity_id = e.id AND fpc.property = 'power_cost' AND substring(fpc.value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = "+addArg(f.Power)+")")
		}
		if f.Rank != "" {
			where = append(where, "EXISTS (SELECT 1 FROM public.field_provenance_mat fpc WHERE fpc.kind = 'spell' AND fpc.entity_id = e.id AND fpc.property = 'subtext' AND (fpc.value_json #>> '{}') = "+addArg("Rank "+f.Rank)+")")
		}
		if f.ClassSet != "" {
			csIDs, err := browseSpellIDsForClassSet(ctx, f.ClassSet)
			if err != nil {
				return oracle2.BrowseResult{}, 0, err
			}
			where = append(where, "e.id = ANY("+addArg(csIDs)+"::text[])")
		}
	case "object":
		if f.Zone != "" {
			joinSQL += " LEFT JOIN public.v_field_provenance zn ON zn.kind = e.kind AND zn.entity_id = e.id AND zn.property = 'zone'"
			if f.Zone == "unknown" {
				where = append(where, "zn.value_json IS NULL")
			} else {
				where = append(where, fmt.Sprintf("(zn.value_json #>> '{}') = %s", addArg(f.Zone)))
			}
		}
	}

	baseCTE := "base AS (SELECT e.id, btrim(COALESCE(n.value_json #>> '{}', '')) AS nm, lower(btrim(COALESCE(n.value_json #>> '{}', ''))) AS ln FROM public.entities e " +
		joinSQL + " WHERE " + strings.Join(where, " AND ") + ")"
	keepSQL := browseCuratedKeepSQL(kind)
	idOrder := func(alias string) string {
		return "(CASE WHEN " + alias + ".id ~ '^[0-9]+$' THEN " + alias + ".id::bigint ELSE 0 END) ASC, " + alias + ".id ASC"
	}
	dedupedCTE := "deduped AS (SELECT DISTINCT ON (ln) id, nm AS name, ln FROM base WHERE " + keepSQL +
		" ORDER BY ln ASC, (CASE WHEN id ~ '^[0-9]+$' THEN id::bigint ELSE 0 END) ASC, id ASC)"

	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	iconSelect, iconJoin := "", ""
	if kind == "spell" {
		iconSelect = ", ic.value_json #>> '{}' AS icon_id"
		iconJoin = " LEFT JOIN public.v_field_provenance ic ON ic.kind = 'spell' AND ic.entity_id = p.id AND ic.property = 'icon_id'"
	}
	pageSQL := "WITH " + baseCTE + ", " + dedupedCTE + " " +
		"SELECT p.id, p.name" + iconSelect + ", p.raw_total, p.curated_total FROM (" +
		"SELECT d.id, d.name, d.ln, (SELECT count(*)::bigint FROM base) AS raw_total, count(*) OVER () AS curated_total " +
		"FROM deduped d ORDER BY d.ln ASC, " + idOrder("d") + " LIMIT " + limitPH + " OFFSET " + offsetPH + ") p" +
		iconJoin + " ORDER BY p.ln ASC, " + idOrder("p")

	rows, err := pool.Query(ctx, pageSQL, args...)
	if err != nil {
		return oracle2.BrowseResult{}, 0, fmt.Errorf("query curated browse records (%s): %w", kind, err)
	}
	defer rows.Close()

	out := []oracle2.BrowseRow{}
	var rawTotal, curatedTotal int64
	for rows.Next() {
		var id, name string
		var iconStr *string
		if kind == "spell" {
			if err := rows.Scan(&id, &name, &iconStr, &rawTotal, &curatedTotal); err != nil {
				return oracle2.BrowseResult{}, 0, fmt.Errorf("scan curated browse row: %w", err)
			}
		} else {
			if err := rows.Scan(&id, &name, &rawTotal, &curatedTotal); err != nil {
				return oracle2.BrowseResult{}, 0, fmt.Errorf("scan curated browse row: %w", err)
			}
		}
		var iconID int64
		if iconStr != nil && *iconStr != "" {
			if v, err := strconv.Atoi(*iconStr); err == nil && v > 0 {
				iconID = int64(v)
			}
		}
		out = append(out, oracle2.BrowseRow{ID: id, Name: name, IconID: iconID})
	}
	if err := rows.Err(); err != nil {
		return oracle2.BrowseResult{}, 0, fmt.Errorf("iterate curated browse rows: %w", err)
	}

	if len(out) == 0 {
		// Empty page: read both totals without transferring page rows.
		countSQL := "WITH " + baseCTE + ", " + dedupedCTE +
			" SELECT (SELECT count(*)::bigint FROM base), (SELECT count(*)::bigint FROM deduped)"
		if err := pool.QueryRow(ctx, countSQL, args[:len(args)-2]...).Scan(&rawTotal, &curatedTotal); err != nil {
			return oracle2.BrowseResult{}, 0, fmt.Errorf("count curated browse records (%s): %w", kind, err)
		}
	}

	res := oracle2.BrowseResult{
		Rows:     out,
		Total:    curatedTotal,
		Page:     f.Page,
		PageSize: f.PageSize,
	}
	return res, rawTotal, nil
}

// browseSpellIDsForClassSet reads distinct SpellIDs for one SpellClassSet from
// the pinned client export read-only (same source/ordering as
// oracle2.QueryBrowseRecords's class_set filter).
func browseSpellIDsForClassSet(ctx context.Context, classSetStr string) ([]string, error) {
	cs, err := strconv.Atoi(classSetStr)
	if err != nil || cs <= 0 {
		return nil, fmt.Errorf("invalid spell class_set %q", classSetStr)
	}
	abs, err := filepath.Abs(oracle2.ClientSpellDBPath())
	if err != nil {
		return nil, fmt.Errorf("resolve client sqlite path: %w", err)
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client sqlite: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := db.QueryContext(qctx, `SELECT DISTINCT SpellID FROM SpellClassOptions WHERE SpellClassSet = ? ORDER BY SpellID`, cs)
	if err != nil {
		return nil, fmt.Errorf("query SpellClassOptions class_set: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan SpellClassOptions SpellID: %w", err)
		}
		out = append(out, strconv.FormatInt(id, 10))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate SpellClassOptions SpellIDs: %w", err)
	}
	return out, nil
}

// RmetaTotal is the count shown in the "of N results" line: the raw matching
// entity count on the curated default view, otherwise the result total.
func (vm BrowseViewModel) RmetaTotal() int64 {
	if vm.RawTotal > 0 {
		return vm.RawTotal
	}
	return vm.Total
}

// CuratedNameCountLabel is the plain player-facing count of unique names in
// the curated default index (for the secondary mode line).
func (vm BrowseViewModel) CuratedNameCountLabel() string {
	if vm.CuratedTotal == 1 {
		return "1 unique name"
	}
	return render.FormatInt(vm.CuratedTotal) + " unique names"
}
