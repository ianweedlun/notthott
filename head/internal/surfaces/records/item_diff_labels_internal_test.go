package records

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestDiffFieldLabelHumanReadable(t *testing.T) {
	cases := map[string]string{
		"damage_range":            "damage range",
		"spell_power_coefficient": "spell power scaling",
		"item_level":              "item level",
		"required_level":          "required level",
		"inventory_type":          "inventory type",
		"buy_price":               "buy price",
		"sell_price":              "sell price",
		"spell_level":             "spell level",
		"base_level":              "base level",
		"subclass":                "item type",
		"rank":                    "spell tier",
		"unique_bit_flag":         "unique flag",
		"class":                   "class",
		"quality":                 "quality",
		"name":                    "name",
		"some_unknown_diff_field": "some unknown diff field",
	}
	snake := regexp.MustCompile(`[a-z]+_[a-z]+`)
	for raw, want := range cases {
		got := diffFieldLabel(raw)
		if got != want {
			t.Errorf("diffFieldLabel(%q) = %q, want %q", raw, got, want)
		}
		if snake.MatchString(got) {
			t.Errorf("diffFieldLabel(%q) = %q still contains a snake_case token", raw, got)
		}
	}
	rawTokens := []string{"subclass", "rank", "damage_range", "spell_power_coefficient"}
	summary := humanFieldsText([]string{"subclass", "rank", "damage_range", "spell_power_coefficient"})
	for _, raw := range rawTokens {
		if strings.Contains(summary, raw) {
			t.Errorf("humanFieldsText summary %q leaks raw token %q", summary, raw)
		}
	}
	if summary != "item type, spell tier, damage range +1 more" {
		t.Errorf("humanFieldsText summary = %q, want human labels capped at 3 +1 more", summary)
	}
}

func TestDiffBadgeFieldsTextCleanJoin(t *testing.T) {
	b := &ItemDiffBadgeVM{Differs: true, DetailLabel: "Differs from Classic", FieldsSummary: "quality, item type"}
	if got := diffBadgeFieldsText(b); got != ": quality, item type" {
		t.Errorf("diffBadgeFieldsText = %q, want ': quality, item type'", got)
	}
	if got := detailDiffBadgeLabel(b); got != "Differs from Classic" {
		t.Errorf("detailDiffBadgeLabel = %q, want 'Differs from Classic'", got)
	}
}

func TestVendorStockTableCompactNowrapMarkup(t *testing.T) {
	q3 := 3
	vm := VendorExtrasVM{
		StockTotal: 1,
		Build:      "1.60.1.71619",
		Stock: []VendorStockRowVM{{
			ItemLink:    LinkedEntity{Href: "/items/2592", Name: "Test Cloth", Quality: &q3},
			IconID:      1234,
			StackText:   "1",
			PriceText:   "1s 24c",
			PriceCopper: 124,
		}},
	}
	var buf strings.Builder
	if err := VendorExtrasSections(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render VendorExtrasSections: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`class="vendor-stock-table stock-table table table-sm"`,
		`.vendor-stock-table th,.vendor-stock-table td{padding-inline:.25rem}`,
		`.vendor-stock-table td:not(:first-child){white-space:nowrap}`,
		`class="rec-row-ic"`,
		`width="22" height="22"`,
		`<div class="ic-cell">`,
		`class="num-c price-c tabular-nums">1s 24c</td>`,
		`href="/items/2592"`,
		`data-notthott="item:2592"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("vendor stock HTML missing %q", want)
		}
	}
	if strings.Contains(html, "w-6 h-6") {
		t.Errorf("vendor stock HTML still uses 24px IconTile sizing: price cells must stay single-line")
	}
}
