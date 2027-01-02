package records

import (
	"context"
	"strings"
	"testing"
)

func TestCleanUIProvenanceRecordsCopy(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"$s1+$27648s1 damage $x1", "Client tooltip template (formula values not computed)"},
		{"$?s1>0[yes][no]", "Client tooltip template with conditional expressions (variable values not computed)"},
	} {
		res := ComputeSpellTokens(tc.in, nil, SpellTokenContext{})
		if res.Text != tc.want {
			t.Errorf("ComputeSpellTokens(%q).Text = %q, want %q", tc.in, res.Text, tc.want)
		}
		if strings.Contains(res.Text, "provenance") {
			t.Errorf("spell base Text leaked provenance chrome: %q", res.Text)
		}
	}
	vm := NPCVendorStockVM{
		Rows: []NPCVendorStockRowVM{{
			ItemID: 10, ItemLink: LinkedEntity{Href: "/items/10", Name: "Test Item"},
			SourceKey: "vend+eg", StackText: "1", CostText: "5s", LimitedStockNote: "base stock 1 · restock 2h",
		}},
		Total: 1,
	}
	var buf strings.Builder
	if err := NPCVendorStockSection(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCVendorStockSection: %v", err)
	}
	html := buf.String()
	if strings.Contains(html, "Stock source details") {
		t.Error("Stock source details drawer still rendered")
	}
	if !strings.Contains(html, `data-limited-stock-note="1"`) || !strings.Contains(html, "base stock 1 · restock 2h") {
		t.Error("limited stock game note missing after Stock source details removal")
	}
}
