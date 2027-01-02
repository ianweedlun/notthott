package apiv1

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

func TestQuestClassOpenAPIDocAndAttachHermetic(t *testing.T) {
	spec := loadSpecDoc()
	qget := spec["paths"].(map[string]any)["/api/v1/quests"].(map[string]any)["get"].(map[string]any)
	params := map[string]bool{}
	for _, raw := range qget["parameters"].([]any) {
		params[raw.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"class", "class_bit"} {
		if !params[want] {
			t.Errorf("/api/v1/quests OpenAPI missing query param %q", want)
		}
	}
	schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
	qProps := schemas["QuestRecord"].(map[string]any)["allOf"].([]any)[1].(map[string]any)["properties"].(map[string]any)
	if _, ok := qProps["class_restriction"]; !ok {
		t.Errorf("QuestRecord OpenAPI missing top-level class_restriction")
	}

	rec := map[string]any{
		"provenance": map[string]any{"classes": map[string]any{"layer": "world:polestar", "source": "world:polestar", "build": "1.60.1.71346"}},
	}
	records.AttachQuestClassRestriction(rec, []oracle2.FieldRow{{Property: "classes", ValueJSON: "0"}})
	if rec["class_restriction"] != "All classes" {
		t.Errorf("classes=0 class_restriction = %#v, want All classes", rec["class_restriction"])
	}
	records.AttachQuestClassRestriction(rec, []oracle2.FieldRow{{Property: "classes", ValueJSON: "3"}})
	if rec["class_restriction"] != "Warrior, Paladin" {
		t.Errorf("classes=3 class_restriction = %#v, want Warrior, Paladin", rec["class_restriction"])
	}
}

func TestQuestClassFilterLiveAPIGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	base := gatekit.StartServer(t)
	ctx := t.Context()

	type listResp struct {
		Total   int64          `json:"total"`
		Filters map[string]any `json:"filters"`
		Results []struct {
			ID int64 `json:"id"`
		} `json:"results"`
	}

	var unfiltered listResp
	gatekit.GetJSON(t, base, "/api/v1/quests", &unfiltered)
	if unfiltered.Total != 6362 {
		t.Fatalf("unfiltered /api/v1/quests total = %d, want 6362", unfiltered.Total)
	}

	sqlTotal := func(bit int) int64 {
		var n int64
		err := pool.QueryRow(ctx, `
SELECT COUNT(DISTINCT entity_id)::bigint
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'classes'
   AND (value_json #>> '{}') ~ '^-?[0-9]+$'
   AND (value_json #>> '{}')::int <> 0
   AND ((value_json #>> '{}')::int & $1) <> 0`, bit).Scan(&n)
		if err != nil {
			t.Fatalf("SQL count bit=%d: %v", bit, err)
		}
		return n
	}

	classes := []struct {
		name string
		bit  int
	}{{"Mage", 128}, {"Warrior", 1}, {"Shaman", 64}, {"Warlock", 256}, {"Paladin", 2}}
	for _, cls := range classes {
		wantSQL := sqlTotal(cls.bit)
		var byName, byLower, byBit listResp
		gatekit.GetJSON(t, base, "/api/v1/quests?class="+cls.name, &byName)
		gatekit.GetJSON(t, base, "/api/v1/quests?class="+strings.ToLower(cls.name), &byLower)
		gatekit.GetJSON(t, base, "/api/v1/quests?class_bit="+strconv.Itoa(cls.bit), &byBit)
		if byName.Total != wantSQL || byLower.Total != wantSQL || byBit.Total != wantSQL {
			t.Errorf("class=%s API totals name=%d lower=%d bit=%d, want SQL %d", cls.name, byName.Total, byLower.Total, byBit.Total, wantSQL)
		}
		if byName.Filters["class"] != cls.name {
			t.Errorf("class=%s filters[class] = %#v, want %q", cls.name, byName.Filters["class"], cls.name)
		}
		if byBit.Filters["class_bit"] != float64(cls.bit) {
			t.Errorf("class_bit=%d filters[class_bit] = %#v", cls.bit, byBit.Filters["class_bit"])
		}
		htmlTotal := qcfAPIToHTMLTotal(t, base, "/quests?class="+cls.name)
		if htmlTotal != wantSQL {
			t.Errorf("HTML /quests?class=%s total = %d, want SQL %d (API %d)", cls.name, htmlTotal, wantSQL, byName.Total)
		}

		// 100% row check on a full 100-row page: every returned quest must have
		// classes != 0 and bit overlap, never classes=0.
		ids := make([]string, 0, len(byName.Results))
		for _, r := range byName.Results {
			ids = append(ids, strconv.FormatInt(r.ID, 10))
		}
		if len(ids) == 0 {
			t.Fatalf("class=%s returned 0 rows", cls.name)
		}
		var bad int
		if err := pool.QueryRow(ctx, `
SELECT count(*)::int
  FROM unnest($1::text[]) AS u(id)
  LEFT JOIN public.field_provenance_mat m ON m.kind='quest' AND m.entity_id=u.id AND m.property='classes'
 WHERE m.entity_id IS NULL
    OR (m.value_json #>> '{}')::int = 0
    OR ((m.value_json #>> '{}')::int & $2) = 0`, ids, cls.bit).Scan(&bad); err != nil {
			t.Fatalf("page row check: %v", err)
		}
		if bad != 0 {
			t.Errorf("class=%s page 1: %d/%d IDs violate class-specific predicate", cls.name, bad, len(ids))
		}
	}

	// Combined filter narrows and matches SQL; invalid params return 400 invalid_filters.
	var combo listResp
	gatekit.GetJSON(t, base, "/api/v1/quests?class=Warrior&side=2", &combo)
	var comboSQL int64
	if err := pool.QueryRow(ctx, `
SELECT COUNT(DISTINCT v.entity_id)::bigint
  FROM public.v_field_provenance v
  JOIN public.v_field_provenance sd ON sd.kind='quest' AND sd.entity_id=v.entity_id AND sd.property='side' AND (sd.value_json #>> '{}') = '2'
 WHERE v.kind='quest' AND v.property='classes'
   AND (v.value_json #>> '{}')::int <> 0 AND ((v.value_json #>> '{}')::int & 1) <> 0`).Scan(&comboSQL); err != nil {
		t.Fatal(err)
	}
	if combo.Total != comboSQL {
		t.Errorf("class=Warrior&side=2 total = %d, want SQL %d", combo.Total, comboSQL)
	}

	for _, badPath := range []string{
		"/api/v1/quests?class=banana",
		"/api/v1/quests?class_bit=999999",
		"/api/v1/quests?class_bit=32",
		"/api/v1/quests?class=Mage&class_bit=1",
	} {
		st, body := gatekit.GetJSONStatus(t, base, badPath)
		if st != 400 || body["error"] != "invalid_filters" {
			t.Errorf("GET %s -> status=%d error=%#v, want 400 invalid_filters", badPath, st, body["error"])
		}
	}

	// Detail parity: 5 quests (2 single-class, 1 multi-bit=3, 1 classes=0, 1 absent).
	pickExact := func(mask string) string {
		var id string
		if err := pool.QueryRow(ctx, `SELECT entity_id FROM v_field_provenance WHERE kind='quest' AND property='classes' AND (value_json #>> '{}') = $1 ORDER BY entity_id LIMIT 1`, mask).Scan(&id); err != nil {
			t.Fatalf("pick classes=%s: %v", mask, err)
		}
		return id
	}
	multiID := pickExact("3")
	var noClassID string
	if err := pool.QueryRow(ctx, `
SELECT e.id FROM public.entities e
 WHERE e.kind='quest'
   AND EXISTS (SELECT 1 FROM v_field_provenance v WHERE v.kind='quest' AND v.entity_id=e.id AND v.property='title')
   AND NOT EXISTS (SELECT 1 FROM v_field_provenance c WHERE c.kind='quest' AND c.entity_id=e.id AND c.property='classes')
 ORDER BY (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) LIMIT 1`).Scan(&noClassID); err != nil {
		t.Fatalf("pick no-classes quest: %v", err)
	}

	detailCases := []struct {
		id       string
		want     string
		contains []string
		omitted  bool
	}{
		{id: pickExact("128"), want: "Mage"},
		{id: pickExact("1"), want: "Warrior"},
		{id: multiID, contains: []string{"Warrior", "Paladin"}},
		{id: pickExact("0"), want: "All classes"},
		{id: noClassID, omitted: true},
	}
	for _, dc := range detailCases {
		st, body := gatekit.GetJSONStatus(t, base, "/api/v1/quests/"+dc.id+"?provenance=1")
		if st != 200 {
			t.Fatalf("GET /api/v1/quests/%s status = %d", dc.id, st)
		}
		val, present := body["class_restriction"]
		if dc.omitted {
			if present {
				t.Errorf("quest %s without classes row returned class_restriction=%v", dc.id, val)
			}
		} else {
			if !present {
				t.Errorf("quest %s missing class_restriction", dc.id)
				continue
			}
			s, _ := val.(string)
			if dc.want != "" && s != dc.want {
				t.Errorf("quest %s API class_restriction = %q, want %q", dc.id, s, dc.want)
			}
			for _, sub := range dc.contains {
				if !strings.Contains(s, sub) {
					t.Errorf("quest %s class_restriction %q missing %q", dc.id, s, sub)
				}
			}
			prov, _ := body["provenance"].(map[string]any)
			crProv, _ := prov["class_restriction"].(map[string]any)
			clProv, _ := prov["classes"].(map[string]any)
			if crProv == nil || clProv == nil || crProv["source"] != clProv["source"] || crProv["build"] != clProv["build"] {
				t.Errorf("quest %s provenance.class_restriction %#v != provenance.classes %#v", dc.id, crProv, clProv)
			}
		}

		// HTML row and API field agree 100%.
		hdoc := gatekit.GetHTML(t, base, "/quests/"+dc.id)
		hrows := hdoc.Find(`tr[data-field="class_restriction"]`)
		if dc.omitted {
			if hrows.Length() != 0 {
				t.Errorf("quest %s HTML rendered class_restriction for omitted API field", dc.id)
			}
			continue
		}
		if hrows.Length() != 1 {
			t.Errorf("quest %s HTML class_restriction row count = %d", dc.id, hrows.Length())
			continue
		}
		htxt := strings.TrimSpace(hrows.Find("td").First().Text())
		if s, _ := val.(string); htxt != s {
			t.Errorf("quest %s HTML class_restriction %q != API %q", dc.id, htxt, s)
		}
	}
}

var qcfAPIReTotal = regexp.MustCompile(`of ([0-9,]+) results`)

func qcfAPIToHTMLTotal(t *testing.T, base, path string) int64 {
	t.Helper()
	doc := gatekit.GetHTML(t, base, path)
	rmeta := ""
	doc.Find("p.rmeta").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := strings.Join(strings.Fields(s.Text()), " ")
		if strings.Contains(txt, "results") {
			rmeta = txt
			return false
		}
		return true
	})
	m := qcfAPIReTotal.FindStringSubmatch(rmeta)
	if m == nil {
		t.Fatalf("could not parse HTML total from rmeta %q (%s)", rmeta, path)
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
