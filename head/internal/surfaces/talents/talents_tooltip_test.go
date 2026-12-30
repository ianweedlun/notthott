package talents

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// TestTalentTooltipDescriptionHermeticStub verifies a talent cell carries a
// readable description (not the old "Formula values..." fallback) while
// hermetic stub renders never read host client data.
func TestTalentTooltipDescriptionHermeticStub(t *testing.T) {
	q := newPlannerStub()
	tals := q.talents["41"]
	// tals[0] is talent 26 in plannerFireTalents.
	raw := "Increases your spell damage by $s1% and your critical strike chance by $s2%."
	tals[0].Description = raw
	tals[0].SpellID = "11078"
	tals[1].Description = "Increases your Fireball damage by 5%."
	q.talents["41"] = tals

	rec := doSlug(t, "/talents/mage", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	cell26 := doc.Find(`article.talent-cell[data-talent-id="26"]`)
	if cell26.Length() != 1 {
		t.Fatal("talent cell 26 missing")
	}
	got := cell26.AttrOr("data-description", "")
	want := strings.TrimSpace(records.FormatSpellDescriptionDisplay(raw))
	if got == "" || got != want {
		t.Errorf("cell 26 data-description = %q, want %q", got, want)
	}
	if strings.Contains(got, "$") {
		t.Errorf("cell 26 description still carries raw formula syntax: %q", got)
	}
	if strings.Contains(got, "Formula values are shown on the spell page.") {
		t.Errorf("cell 26 description fell back to the formula note: %q", got)
	}

	cell30 := doc.Find(`article.talent-cell[data-talent-id="30"]`)
	if got := cell30.AttrOr("data-description", ""); got != "Increases your Fireball damage by 5%." {
		t.Errorf("formula-free description changed: %q", got)
	}

	// A talent with no stored description stays empty so the browser tooltip
	// can show its explicit not-available state instead of a fabricated text.
	empty := doc.Find(`article.talent-cell[data-talent-id="27"]`)
	if got := empty.AttrOr("data-description", ""); got != "" {
		t.Errorf("talent 27 with no description = %q, want empty", got)
	}
}

// TestTalentTooltipDescriptionLivePG checks the production resolver path (the
// same shared pipeline /spells/{id} and /api/v1/spells/{id} use) against the
// live read-only oracle pool.
func TestTalentTooltipDescriptionLivePG(t *testing.T) {
	rawDSN := os.Getenv("NOTTHOTT_DSN")
	if rawDSN == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG talent tooltip description test")
	}
	roDSN, err := gatekit.BuildReadOnlyServerDSN(rawDSN)
	if err != nil {
		t.Fatalf("read-only DSN: %v", err)
	}
	pool, err := platform.OpenPool(context.Background(), roDSN)
	if err != nil {
		t.Fatalf("open read-only pool: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, Routes(), apiv1.Routes())
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}

	code, body := get("/talents/mage")
	if code != http.StatusOK {
		t.Fatalf("/talents/mage status = %d, want 200", code)
	}
	doc := semtest.ParseHTML(t, body)

	// Improved Fire Blast (talent 105797, base spell 11078) carries a formula
	// description in client data; the tooltip text must be the resolved
	// description served by the spell page/API, never the formula fallback.
	for _, tc := range []struct {
		talentID string
		spellID  string
	}{
		{"105797", "11078"},
		{"105796", "18459"},
		{"105813", ""},
	} {
		cell := doc.Find(`article.talent-cell[data-talent-id="` + tc.talentID + `"]`)
		if cell.Length() != 1 {
			t.Errorf("talent cell %s missing from /talents/mage", tc.talentID)
			continue
		}
		got := strings.TrimSpace(cell.AttrOr("data-description", ""))
		if got == "" {
			t.Errorf("talent %s tooltip description is empty", tc.talentID)
		}
		if strings.Contains(got, "Formula values are shown on the spell page.") {
			t.Errorf("talent %s tooltip description fell back to the formula note", tc.talentID)
		}
		if strings.Contains(got, "$") {
			t.Errorf("talent %s tooltip description still carries raw formula syntax: %q", tc.talentID, got)
		}
		if tc.spellID != "" {
			acode, abody := get("/api/v1/spells/" + tc.spellID)
			if acode != http.StatusOK {
				t.Errorf("API spell %s status = %d", tc.spellID, acode)
				continue
			}
			var payload struct {
				Fields map[string]any `json:"fields"`
			}
			if err := json.Unmarshal([]byte(abody), &payload); err != nil {
				t.Errorf("decode API spell %s: %v", tc.spellID, err)
				continue
			}
			apiDesc, _ := payload.Fields["description"].(string)
			if strings.TrimSpace(apiDesc) == "" {
				t.Errorf("API spell %s has no description to cross-check", tc.spellID)
				continue
			}
			if got != strings.TrimSpace(apiDesc) {
				t.Errorf("talent %s description = %q, want spell API description %q", tc.talentID, got, strings.TrimSpace(apiDesc))
			}
		}
	}

	// The raw statement value stays available inside the footer provenance drawer.
	drawer := doc.Find("footer details.prov-drawer")
	if drawer.Length() != 1 {
		t.Fatalf("footer provenance drawer count = %d, want 1", drawer.Length())
	}
	if !strings.Contains(drawer.Text(), "$s1") && !strings.Contains(drawer.Text(), "Ignite") {
		// The drawer holds raw statement values; just ensure it still renders code blocks.
		if drawer.Find("code").Length() == 0 {
			t.Error("footer provenance drawer lost its raw statement code blocks")
		}
	}
}
