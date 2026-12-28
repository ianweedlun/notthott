package reputation

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

const (
	// StandingItemsClientBuild is the pinned client export build that supplies
	// ItemSparse.MinFactionID and ItemSparse.MinReputation.
	StandingItemsClientBuild = "1.60.1.71619"
	// StandingItemsLayer is the provenance layer for client ItemSparse rules.
	StandingItemsLayer = "client"

	// DefaultClientItemDB matches the pinned client export used by the pipeline
	// itemset/spell/faction loaders; NOTTHOTT_CLIENT_DB overrides it.
	defaultClientItemDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
)

// StandingRequirementItem is one client ItemSparse row carrying a minimum
// faction standing requirement. These are item requirement rules, not a claim
// that every item is sold by the faction's vendor.
type StandingRequirementItem struct {
	ItemID             int64   `json:"item_id"`
	Name               *string `json:"name"`
	MinReputation      int     `json:"min_reputation"`
	MinFactionID       int64   `json:"min_faction_id"`
	MinReputationLabel string  `json:"min_reputation_label"`
}

// StandingRequirementGroup holds items sharing one minimum standing tier.
type StandingRequirementGroup struct {
	MinReputation int
	Heading       string
	Items         []StandingRequirementItem
}

type standingItemRow struct {
	itemID        int64
	minFactionID  int64
	minReputation int
}

// standingTierLabel maps ItemSparse.MinReputation (0-based standing index) to
// client GlobalStrings.FACTION_STANDING_LABEL{minRep+1}:
// LABEL4=Neutral, LABEL5=Friendly, LABEL6=Honored, LABEL7=Revered, LABEL8=Exalted.
// Corroboration in repo:
//   - toolkit/notthott/vendors_surface.py (load_standing_map, LABEL1..8) and
//     toolkit/tests/test_held_vendors.py:35-42 (LABEL1=Hated, LABEL2=Hostile,
//     LABEL3=Unfriendly, LABEL4=Neutral, LABEL5=Friendly, LABEL6=Honored,
//     LABEL7=Revered, LABEL8=Exalted)
//   - docs/evidence/DEEP-SPIKE-CJBER-ADDON-DATA.md:263 (MinReputation+1 compared
//     to RecipeScoutPatterns standing; "MinReputation 5 → standing 6")
func standingTierLabel(minRep int) (string, bool) {
	switch minRep {
	case 3:
		return "Neutral", true
	case 4:
		return "Friendly", true
	case 5:
		return "Honored", true
	case 6:
		return "Revered", true
	case 7:
		return "Exalted", true
	default:
		return "", false
	}
}

// StandingMinReputationLabel returns the verified standing label for tiers 3–7,
// falling back to an explicit numeric tier label for any unmapped value.
func StandingMinReputationLabel(minRep int) string {
	if label, ok := standingTierLabel(minRep); ok {
		return label
	}
	return fmt.Sprintf("Minimum reputation tier %d", minRep)
}

func standingGroupHeading(minRep int) string {
	if label, ok := standingTierLabel(minRep); ok {
		return fmt.Sprintf("%s (%d)", label, minRep)
	}
	return fmt.Sprintf("Minimum reputation tier %d", minRep)
}

// StandingItemDBPath resolves the client export SQLite path using the same
// NOTTHOTT_CLIENT_DB override convention as the pipeline client loaders.
func StandingItemDBPath(override string) string {
	if p := strings.TrimSpace(override); p != "" {
		return p
	}
	if p := strings.TrimSpace(os.Getenv("NOTTHOTT_CLIENT_DB")); p != "" {
		return p
	}
	return defaultClientItemDB
}

func queryStandingItemRows(ctx context.Context, db *sql.DB, factionID int64) ([]standingItemRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT ID, MinFactionID, MinReputation
		FROM ItemSparse
		WHERE MinFactionID = ? AND MinFactionID > 0`, factionID)
	if err != nil {
		return nil, fmt.Errorf("query ItemSparse standing requirements: %w", err)
	}
	defer rows.Close()

	out := make([]standingItemRow, 0)
	for rows.Next() {
		var r standingItemRow
		if err := rows.Scan(&r.itemID, &r.minFactionID, &r.minReputation); err != nil {
			return nil, fmt.Errorf("scan ItemSparse standing requirement: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ItemSparse standing requirements: %w", err)
	}
	return out, nil
}

func buildStandingRequirementItems(rows []standingItemRow, names map[int64]string) []StandingRequirementItem {
	items := make([]StandingRequirementItem, 0, len(rows))
	for _, r := range rows {
		var namePtr *string
		if n, ok := names[r.itemID]; ok {
			n = strings.TrimSpace(n)
			if n != "" {
				namePtr = &n
			}
		}
		items = append(items, StandingRequirementItem{
			ItemID:             r.itemID,
			Name:               namePtr,
			MinReputation:      r.minReputation,
			MinFactionID:       r.minFactionID,
			MinReputationLabel: StandingMinReputationLabel(r.minReputation),
		})
	}
	sortStandingRequirementItems(items)
	return items
}

func sortStandingRequirementItems(items []StandingRequirementItem) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].MinReputation != items[j].MinReputation {
			return items[i].MinReputation > items[j].MinReputation
		}
		ni, nj := "", ""
		hasI, hasJ := items[i].Name != nil && *items[i].Name != "", items[j].Name != nil && *items[j].Name != ""
		if hasI != hasJ {
			return hasI // named items before unnamed
		}
		if hasI && hasJ {
			ni = strings.ToLower(*items[i].Name)
			nj = strings.ToLower(*items[j].Name)
			if ni != nj {
				return ni < nj
			}
			if *items[i].Name != *items[j].Name {
				return *items[i].Name < *items[j].Name
			}
		}
		return items[i].ItemID < items[j].ItemID
	})
}

// GroupStandingItems groups items by minimum required standing tier in the same
// deterministic order as the flat slice: tier descending, then name (case-insensitive)
// then item ID. The concatenation of group Items equals the sorted flat slice.
func GroupStandingItems(items []StandingRequirementItem) []StandingRequirementGroup {
	sorted := append([]StandingRequirementItem(nil), items...)
	sortStandingRequirementItems(sorted)
	groups := make([]StandingRequirementGroup, 0)
	for _, it := range sorted {
		if len(groups) == 0 || groups[len(groups)-1].MinReputation != it.MinReputation {
			groups = append(groups, StandingRequirementGroup{
				MinReputation: it.MinReputation,
				Heading:       standingGroupHeading(it.MinReputation),
				Items:         make([]StandingRequirementItem, 0),
			})
		}
		last := &groups[len(groups)-1]
		last.Items = append(last.Items, it)
	}
	return groups
}

func standingItemsSummary(items []StandingRequirementItem) string {
	if len(items) == 0 {
		return ""
	}
	tiers := make([]int, 0)
	seen := map[int]bool{}
	for _, it := range items {
		if !seen[it.MinReputation] {
			seen[it.MinReputation] = true
			tiers = append(tiers, it.MinReputation)
		}
	}
	sort.Ints(tiers)
	parts := make([]string, len(tiers))
	for i, t := range tiers {
		parts[i] = strconv.Itoa(t)
	}
	return fmt.Sprintf("%d items with client standing requirement across tiers %s", len(items), strings.Join(parts, ", "))
}

// LoadStandingRequirementItems reads one faction's ItemSparse MinFactionID /
// MinReputation rows read-only from client SQLite and batch-resolves item names
// from PostgreSQL in one indexed query. No cross-request cache is used.
// Returns a non-nil (possibly empty) slice on success.
func LoadStandingRequirementItems(ctx context.Context, pool *pgxpool.Pool, factionID int64, dbPathOverride string) ([]StandingRequirementItem, error) {
	abs, err := filepath.Abs(StandingItemDBPath(dbPathOverride))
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
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping client sqlite: %w", err)
	}

	raw, err := queryStandingItemRows(ctx, db, factionID)
	if err != nil {
		return nil, err
	}
	items := buildStandingRequirementItems(raw, nil)
	if len(raw) == 0 || pool == nil {
		// items is non-nil so JSON marshals [] for zero-requirement factions.
		return items, nil
	}

	idStrs := make([]string, 0, len(raw))
	for _, r := range raw {
		idStrs = append(idStrs, strconv.FormatInt(r.itemID, 10))
	}
	names := make(map[int64]string, len(raw))
	nrows, err := pool.Query(ctx, `
		SELECT entity_id, value_json #>> '{}'
		FROM public.field_provenance_mat
		WHERE kind = 'item' AND property = 'name' AND entity_id = ANY($1)`, idStrs)
	if err != nil {
		return nil, fmt.Errorf("batch resolve item names: %w", err)
	}
	defer nrows.Close()
	for nrows.Next() {
		var eid, name string
		if err := nrows.Scan(&eid, &name); err != nil {
			return nil, fmt.Errorf("scan item name: %w", err)
		}
		if id, perr := strconv.ParseInt(eid, 10, 64); perr == nil {
			names[id] = name
		}
	}
	if err := nrows.Err(); err != nil {
		return nil, fmt.Errorf("iterate item names: %w", err)
	}
	return buildStandingRequirementItems(raw, names), nil
}
