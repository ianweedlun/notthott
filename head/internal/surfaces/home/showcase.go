package home

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Home showcase (owner-locked S1 Variant C, 2026-12-30): the featured preview
// module beside the hero renders ONE real item (Thunderfury, #19019), ONE real
// spell (Frostbolt, #116) and ONE real Ask answer (who sells coarse thread?) —
// every value is read server-side from the held statement store / pinned client
// export at request time. Nothing here is hardcoded display data; the JS only
// toggles panel visibility.

// ShowcaseVendor is one held vendor row with a recorded client buy price.
type ShowcaseVendor struct {
	Name      string
	Href      string
	PriceText string
}

// ShowcaseItem is the item tooltip card data.
type ShowcaseItem struct {
	ID            int64
	Name          string
	IconID        int64
	ItemLevel     int64
	RequiredLevel int64
	QualityColor  string
	Href          string
}

// ShowcaseSpell is the spell tooltip card data.
type ShowcaseSpell struct {
	ID            int64
	Name          string
	IconID        int64
	PowerCost     string
	RequiredLevel int64
	ClassName     string
	Description   string
	Href          string
}

// ShowcaseAsk is the non-boxed Ask summary block data.
type ShowcaseAsk struct {
	Main    string
	Vendors []ShowcaseVendor
}

// HomeShowcase carries the three featured records for the home hero preview.
type HomeShowcase struct {
	Item  ShowcaseItem
	Spell ShowcaseSpell
	Ask   ShowcaseAsk
}

// Ready reports whether all three panels have live held data to render.
func (s HomeShowcase) Ready() bool {
	return strings.TrimSpace(s.Item.Name) != "" &&
		strings.TrimSpace(s.Spell.Name) != "" &&
		strings.TrimSpace(s.Ask.Main) != ""
}

// showcaseHeroClass returns the hero grid class: two columns when the
// showcase preview module renders, a single stack when it does not.
func showcaseHeroClass(ready bool) string {
	if ready {
		return "s1-hero"
	}
	return "s1-hero s1-hero-solo"
}

// ShowcaseQuerier is the optional extension of Querier that supplies the home
// showcase data. Hermetic stubs that do not implement it simply render the
// hero without the preview module.
type ShowcaseQuerier interface {
	QueryHomeShowcase(ctx context.Context) (HomeShowcase, error)
}

func (q poolQuerier) QueryHomeShowcase(ctx context.Context) (HomeShowcase, error) {
	return QueryHomeShowcase(ctx, q.pool)
}

var _ ShowcaseQuerier = poolQuerier{}

// Showcase constants: the featured records and the bounded vendor row cap.
const (
	showcaseItemID      int64 = 19019 // Thunderfury, Blessed Blade of the Windseeker
	showcaseSpellID     int64 = 116   // Frostbolt (rank 1)
	showcaseAskItemID   int64 = 2320  // Coarse Thread
	showcaseVendorLimit       = 6
)

func decodeShowcaseString(raw string) string {
	if s, ok := oracle2.DecodeJSONString(raw); ok {
		return strings.TrimSpace(s)
	}
	var s string
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

func decodeShowcaseInt(raw string) int64 {
	trimmed := strings.TrimSpace(raw)
	var n int64
	if json.Unmarshal([]byte(trimmed), &n) == nil {
		return n
	}
	if s := decodeShowcaseString(trimmed); s != "" {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			return v
		}
	}
	return 0
}

// FormatShowcasePrice formats copper as the compact c/s price shown in the
// vendor preview (exact whole-silver values render with "s", otherwise "c").
// Never returns a placeholder dash.
func FormatShowcasePrice(copper int64) string {
	if copper >= 100 && copper%100 == 0 {
		return fmt.Sprintf("%ds", copper/100)
	}
	return fmt.Sprintf("%dc", copper)
}

// QueryHomeShowcase reads the three featured records from the held statement
// store (SELECT-only via the existing oracle2 query interfaces) plus the pinned
// client SpellLevels/SpellClassOptions rows for Frostbolt's level and class.
// Every section is best-effort: a section with no held data is left empty so
// the page renders the hero without a fake or partial preview module.
func QueryHomeShowcase(ctx context.Context, pool *pgxpool.Pool) (HomeShowcase, error) {
	var out HomeShowcase
	if pool == nil {
		return out, nil
	}

	if rows, err := oracle2.QueryFieldProvenance(ctx, pool, "item", strconv.FormatInt(showcaseItemID, 10)); err != nil {
		return out, err
	} else {
		out.Item.ID = showcaseItemID
		out.Item.Href = "/items/19019"
		var quality int64
		for _, r := range rows {
			switch r.Property {
			case "name":
				out.Item.Name = decodeShowcaseString(r.ValueJSON)
			case "icon_id":
				out.Item.IconID = decodeShowcaseInt(r.ValueJSON)
			case "item_level":
				out.Item.ItemLevel = decodeShowcaseInt(r.ValueJSON)
			case "required_level":
				out.Item.RequiredLevel = decodeShowcaseInt(r.ValueJSON)
			case "quality":
				quality = decodeShowcaseInt(r.ValueJSON)
			}
		}
		if out.Item.Name != "" {
			out.Item.QualityColor = render.QualityColor(int(quality))
		}
	}

	if rows, err := oracle2.QueryFieldProvenance(ctx, pool, "spell", strconv.FormatInt(showcaseSpellID, 10)); err != nil {
		return out, err
	} else {
		out.Spell.ID = showcaseSpellID
		out.Spell.Href = "/spells/116"
		var rawDesc string
		for _, r := range rows {
			switch r.Property {
			case "name":
				out.Spell.Name = decodeShowcaseString(r.ValueJSON)
			case "icon_id":
				out.Spell.IconID = decodeShowcaseInt(r.ValueJSON)
			case "power_cost":
				out.Spell.PowerCost = decodeShowcaseString(r.ValueJSON)
			case "description":
				rawDesc = decodeShowcaseString(r.ValueJSON)
			}
		}
		// Same shipped token pipeline the /spells/116 record page uses: resolve
		// damage/duration/percent tokens from the pinned client SpellEffect rows
		// and keep the raw formula template out of the visible description.
		if rawDesc != "" {
			out.Spell.Description = strings.TrimSpace(records.ComputeSpellDescriptionForDetail(ctx, strconv.FormatInt(showcaseSpellID, 10), rawDesc).Text)
		}
		if extra := records.LookupSpellClientExtra(ctx, strconv.FormatInt(showcaseSpellID, 10)); extra.Available {
			if extra.Levels != nil {
				out.Spell.RequiredLevel = int64(extra.Levels.BaseLevel)
			}
			if extra.Class != nil {
				out.Spell.ClassName = records.SpellClassSetDisplay(extra.Class.ClassSet)
			}
		}
	}

	var askItemName string
	if rows, err := oracle2.QueryFieldProvenance(ctx, pool, "item", strconv.FormatInt(showcaseAskItemID, 10)); err != nil {
		return out, err
	} else {
		for _, r := range rows {
			if r.Property == "name" {
				askItemName = decodeShowcaseString(r.ValueJSON)
				break
			}
		}
	}
	if askItemName != "" {
		held, err := oracle2.QueryHeldVendorsForItem(ctx, pool, showcaseAskItemID)
		if err != nil {
			return out, err
		}
		if held != nil {
			total := held.InSoldByTotal
			if total == 0 {
				total = held.SoldByDeclaredCount
			}
			if total == 0 {
				total = len(held.Rows)
			}
			if total > 0 {
				out.Ask.Main = fmt.Sprintf("%s vendors sell %s", render.FormatInt(int64(total)), askItemName)
				for _, r := range held.Rows {
					if r.ClientBuyPrice == nil {
						continue
					}
					out.Ask.Vendors = append(out.Ask.Vendors, ShowcaseVendor{
						Name:      r.Name,
						Href:      fmt.Sprintf("/vendors/%d", r.NPCID),
						PriceText: FormatShowcasePrice(*r.ClientBuyPrice),
					})
					if len(out.Ask.Vendors) >= showcaseVendorLimit {
						break
					}
				}
			}
		}
	}

	return out, nil
}
