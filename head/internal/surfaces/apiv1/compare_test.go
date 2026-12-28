package apiv1

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type compareStubStore struct {
	Store
	build  BuildInfo
	exists map[string]bool
	rows   map[string][]oracle2.FieldRow
}

func (s *compareStubStore) BuildInfo(context.Context) (BuildInfo, error) { return s.build, nil }
func (s *compareStubStore) EntityExists(_ context.Context, kind, id string) (bool, error) {
	return s.exists[kind+"|"+id], nil
}
func (s *compareStubStore) FieldProvenance(_ context.Context, kind, id string) ([]oracle2.FieldRow, error) {
	return s.rows[kind+"|"+id], nil
}
func (s *compareStubStore) EntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func compareFieldRows(kind, id string, kv ...string) []oracle2.FieldRow {
	out := make([]oracle2.FieldRow, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, oracle2.FieldRow{
			Kind:        kind,
			EntityID:    id,
			Property:    kv[i],
			ValueJSON:   kv[i+1],
			Layer:       "client",
			Source:      "test:" + kv[i],
			TargetBuild: "1.60.1.71619",
		})
	}
	return out
}

func newCompareStubStore() *compareStubStore {
	s := &compareStubStore{
		build:  BuildInfo{Version: "1.60.1.71619", Locale: "enUS", Source: "statement-model"},
		exists: map[string]bool{},
		rows:   map[string][]oracle2.FieldRow{},
	}
	add := func(kind, id string, kv ...string) {
		s.exists[kind+"|"+id] = true
		s.rows[kind+"|"+id] = compareFieldRows(kind, id, kv...)
	}
	add("quest", "5", "title", `"Alpha"`, "level", "10", "min_level", "0", "side", "1", "type", "0")
	add("quest", "6", "title", `"Beta"`, "level", "12", "side", "0", "type", "0", "zone_name", `"Westfall"`)
	add("item_set", "1", "name", `"Set A"`, "members", `[{"id":1},{"id":2}]`, "required_skill", "0", "required_skill_rank", "0")
	add("item_set", "2", "name", `"Set B"`, "members", `[{"id":1}]`, "required_skill", "5")
	add("item", "25", "name", `"Sword"`, "item_level", "2", "required_level", "1", "quality", "1", "inventory_type", "21")
	add("item", "44", "name", `"Shield"`, "item_level", "5", "inventory_type", "14")
	return s
}

func doCompareReq(t *testing.T, st Store, target string) (int, map[string]any) {
	t.Helper()
	code, body, _ := doRequest(t, newTestRouter(st, Config{}), st, Config{}, "GET", target)
	return code, body
}

func compareRowsByField(t *testing.T, body map[string]any) map[string]map[string]any {
	t.Helper()
	raw, ok := body["rows"].([]any)
	if !ok {
		t.Fatalf("rows missing or wrong type: %T", body["rows"])
	}
	out := make(map[string]map[string]any, len(raw))
	for _, r := range raw {
		m := r.(map[string]any)
		out[m["field"].(string)] = m
	}
	return out
}

func TestCompareGeneralizedHermetic(t *testing.T) {
	st := newCompareStubStore()

	t.Run("quest symmetric rows per-side missing and real zero preserved", func(t *testing.T) {
		code, body := doCompareReq(t, st, "/api/v1/compare?kind=quest&a=5&b=6")
		if code != 200 {
			t.Fatalf("status = %d, want 200 (%v)", code, body)
		}
		validateSchema(t, body, "CompareResult")
		if body["kind"] != "quest" || body["status"] != "partial" {
			t.Fatalf("kind/status = %v/%v, want quest/partial", body["kind"], body["status"])
		}
		byField := compareRowsByField(t, body)
		if len(byField) != 6 || len(body["rows"].([]any)) != 6 {
			t.Fatalf("expected 6 symmetric quest rows, got %d", len(body["rows"].([]any)))
		}
		// min_level: 0 on left is a real recorded zero, missing on right is null.
		ml := byField["min_level"]
		if ml["left"] != float64(0) || ml["missing_left"] != false || ml["left_provenance"] == nil {
			t.Fatalf("recorded zero treated as missing: %v", ml)
		}
		if ml["right"] != nil || ml["missing_right"] != true || ml["right_text"] != "not recorded" || ml["right_provenance"] != nil {
			t.Fatalf("missing right numeric must be null + missing flag, never 0: %v", ml)
		}
		// zone_name: missing on left, present on right.
		zn := byField["zone_name"]
		if zn["left"] != nil || zn["missing_left"] != true || zn["right"] != "Westfall" || zn["missing_right"] != false {
			t.Fatalf("zone_name missing flags wrong: %v", zn)
		}
		miss := body["missing"].(map[string]any)
		if !reflect.DeepEqual(miss["left"], []any{"zone_name"}) || !reflect.DeepEqual(miss["right"], []any{"min_level"}) {
			t.Fatalf("top-level per-side missing wrong: %v", miss)
		}
		left := body["left"].(map[string]any)
		right := body["right"].(map[string]any)
		if !reflect.DeepEqual(left["missing"], []any{"zone_name"}) || !reflect.DeepEqual(right["missing"], []any{"min_level"}) {
			t.Fatalf("side missing lists wrong: %v / %v", left["missing"], right["missing"])
		}
		// Same label and order across two calls (determinism).
		_, body2 := doCompareReq(t, st, "/api/v1/compare?kind=quest&b=6&a=5")
		r1 := body["rows"].([]any)
		r2 := body2["rows"].([]any)
		for i := range r1 {
			a, b := r1[i].(map[string]any), r2[i].(map[string]any)
			if a["field"] != b["field"] || a["label"] != b["label"] {
				t.Fatalf("field order/labels not symmetric: %v vs %v", a, b)
			}
		}
	})

	t.Run("nonexistent side returns 404 with explicit per-side found and missing", func(t *testing.T) {
		code, body := doCompareReq(t, st, "/api/v1/compare?kind=quest&a=5&b=999999")
		if code != 404 {
			t.Fatalf("status = %d, want 404", code)
		}
		validateSchema(t, body, "CompareResult")
		if body["status"] != "not_found" || body["error"] != "record_not_found" {
			t.Fatalf("unexpected 404 status body: %v", body)
		}
		left, right := body["left"].(map[string]any), body["right"].(map[string]any)
		if left["found"] != true || right["found"] != false {
			t.Fatalf("found flags wrong: %v %v", left["found"], right["found"])
		}
		if len(right["missing"].([]any)) != len(body["rows"].([]any)) || len(left["missing"].([]any)) != 1 {
			t.Fatalf("404 missing lists not per-side exhaustive on absent side: %v", body["missing"])
		}
		for _, r := range body["rows"].([]any) {
			m := r.(map[string]any)
			if m["right"] != nil || m["missing_right"] != true {
				t.Fatalf("absent record fabricated right value: %v", m)
			}
		}
	})

	t.Run("kind validation and aliases", func(t *testing.T) {
		for _, target := range []string{
			"/api/v1/compare?kind=bogus&a=5&b=6",
			"/api/v1/compare?kind=&a=5&b=6",
			"/api/v1/compare?a=5&b=6",
		} {
			code, body := doCompareReq(t, st, target)
			if code != 400 || body["error"] != "invalid_kind" {
				t.Fatalf("%s: got %d %v, want 400 invalid_kind", target, code, body)
			}
		}
		for _, target := range []string{
			"/api/v1/compare?kind=quest&a=abc&b=6",
			"/api/v1/compare?kind=quest&a=0&b=6",
			"/api/v1/compare?kind=quest&a=5&b=-1",
			"/api/v1/compare?kind=quest&a=5",
		} {
			code, body := doCompareReq(t, st, target)
			if code != 400 || body["error"] != "invalid_id" {
				t.Fatalf("%s: got %d %v, want 400 invalid_id", target, code, body)
			}
		}
		for _, k := range []string{"item-set", "set", "item_set"} {
			code, body := doCompareReq(t, st, "/api/v1/compare?kind="+k+"&a=1&b=2")
			if code != 200 || body["kind"] != "item_set" || body["requested_kind"] != k {
				t.Fatalf("alias %s failed: %d %v", k, code, body)
			}
			rows := compareRowsByField(t, body)
			if rows["piece_count"]["left"] != float64(2) || rows["piece_count"]["right"] != float64(1) {
				t.Fatalf("piece_count wrong: %v", rows["piece_count"])
			}
			// Set 1 required_skill=0 is present; set 2 required_skill_rank missing.
			if rows["required_skill"]["missing_left"] != false || rows["required_skill_rank"]["missing_right"] != true {
				t.Fatalf("set missing flags wrong: %v", rows)
			}
		}
	})

	t.Run("items compare compatibility route and item record route coexist", func(t *testing.T) {
		code, body := doCompareReq(t, st, "/api/v1/items/compare?a=25&b=44")
		if code != 200 || body["kind"] != "item" {
			t.Fatalf("/api/v1/items/compare failed: %d %v", code, body)
		}
		rows := compareRowsByField(t, body)
		q := rows["quality_id"]
		if q["right"] != nil || q["missing_right"] != true {
			t.Fatalf("quality provenance fallback failed on missing: %v", q)
		}
		if q["left_provenance"] == nil {
			t.Fatalf("quality_id must carry provenance from quality property: %v", q)
		}
		// Numeric item route still resolves (item 25 exists in stub).
		code, rec := doCompareReq(t, st, "/api/v1/items/25")
		if code != 200 || rec["id"] != float64(25) {
			t.Fatalf("/api/v1/items/25 broken: %d %v", code, rec)
		}
	})
}

func TestCompareOpenAPIContract(t *testing.T) {
	spec := loadSpecDoc()
	paths := spec["paths"].(map[string]any)
	get, ok := paths["/api/v1/compare"].(map[string]any)["get"].(map[string]any)
	if !ok {
		t.Fatal("/api/v1/compare GET missing from OpenAPI")
	}
	var kindParam map[string]any
	paramNames := map[string]bool{}
	for _, p := range get["parameters"].([]any) {
		pm := p.(map[string]any)
		name := pm["name"].(string)
		paramNames[name] = true
		if name == "kind" {
			kindParam = pm
		}
		if (name == "a" || name == "b") && pm["required"] != true {
			t.Errorf("%s must be required in OpenAPI", name)
		}
	}
	for _, want := range []string{"kind", "a", "b"} {
		if !paramNames[want] {
			t.Errorf("missing parameter %q", want)
		}
	}
	enumVals := stringList(kindParam["schema"].(map[string]any)["enum"])
	wantEnum := []string{"item", "spell", "quest", "npc", "object", "zone", "item-set", "set", "item_set"}
	if !reflect.DeepEqual(enumVals, wantEnum) {
		t.Errorf("kind enum = %v, want %v", enumVals, wantEnum)
	}
	codes := get["responses"].(map[string]any)
	for _, c := range []string{"200", "400", "404", "503"} {
		if _, ok := codes[c]; !ok {
			t.Errorf("missing response code %s", c)
		}
	}
	if _, ok := paths["/api/v1/items/compare"]; !ok {
		t.Error("missing /api/v1/items/compare path in OpenAPI")
	}
}

func readCompareEvalCSV(t *testing.T) [][]string {
	t.Helper()
	p := filepath.Join("..", "..", "..", "..", "toolkit", "validation", "compare-api-eval-01.csv")
	f, err := os.Open(p)
	if err != nil {
		t.Fatalf("open compare eval CSV: %v", err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read compare eval CSV: %v", err)
	}
	if len(recs) < 2 {
		t.Fatal("compare eval CSV has no data rows")
	}
	return recs
}

func TestCompareEvalCSVCoversAllKinds(t *testing.T) {
	recs := readCompareEvalCSV(t)
	wantCols := []string{"case_id", "path", "kind", "a", "b", "expected_http", "expected_status", "expected_kind", "check", "notes"}
	if !reflect.DeepEqual(recs[0], wantCols) {
		t.Fatalf("CSV header = %v, want %v", recs[0], wantCols)
	}
	seen := map[string]bool{}
	seenCase := map[string]bool{}
	for _, r := range recs[1:] {
		if len(r) != len(wantCols) {
			t.Fatalf("row width %d: %v", len(r), r)
		}
		if seenCase[r[0]] {
			t.Fatalf("duplicate case_id %s", r[0])
		}
		seenCase[r[0]] = true
		seen[strings.ToLower(r[2])] = true
		for _, col := range []int{5, 4, 3} {
			if col == 5 || col == 3 {
				if _, err := strconv.Atoi(r[col]); err != nil {
					t.Fatalf("non-integer column %d in %v", col, r)
				}
			}
		}
	}
	for _, k := range []string{"quest", "npc", "object", "zone", "item-set", "item", "spell"} {
		if !seen[k] {
			t.Errorf("eval CSV missing kind coverage for %s", k)
		}
	}
}
