package apiv1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/mounts"
	"github.com/ianweedlun/notthott/head/internal/surfaces/pets"
	"github.com/ianweedlun/notthott/head/internal/surfaces/titles"
)

type stubMountQuerier struct {
	rows []mounts.MountRecord
	err  error
}

func (s stubMountQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 100}, nil
}
func (s stubMountQuerier) Mounts(ctx context.Context) ([]mounts.MountRecord, error) {
	return s.rows, s.err
}
func (s stubMountQuerier) Mount(ctx context.Context, id string) (*mounts.MountRecord, error) {
	return nil, nil
}
func (s stubMountQuerier) SpellIcons(ctx context.Context, spellIDs []string) (map[string]int64, error) {
	return map[string]int64{"123": 456}, nil
}
func (s stubMountQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return nil, nil
}
func (s stubMountQuerier) MountSpeeds(ctx context.Context) (map[string]mounts.MountSpeed, error) {
	return map[string]mounts.MountSpeed{"468": {Primary: 100}, "453": {Primary: 60}}, nil
}

type stubTitleQuerier struct {
	rows []titles.TitleRecord
	err  error
}

func (s stubTitleQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 100}, nil
}
func (s stubTitleQuerier) Titles(ctx context.Context) ([]titles.TitleRecord, error) {
	return s.rows, s.err
}
func (s stubTitleQuerier) Title(ctx context.Context, id string) (*titles.TitleRecord, error) {
	return nil, nil
}
func (s stubTitleQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

type stubFamilyQuerier struct {
	rows []pets.FamilyRecord
	err  error
}

func (s stubFamilyQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 100}, nil
}
func (s stubFamilyQuerier) Families(ctx context.Context) ([]pets.FamilyRecord, error) {
	return s.rows, s.err
}
func (s stubFamilyQuerier) Family(ctx context.Context, id string) (*pets.FamilyRecord, error) {
	return nil, nil
}
func (s stubFamilyQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func doCollReq(t *testing.T, target string, ctxMod func(context.Context) context.Context) (int, map[string]any) {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if ctxMod != nil {
		req = req.WithContext(ctxMod(req.Context()))
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("%s: decode JSON (%d) %q: %v", target, rec.Code, rec.Body.String(), err)
	}
	return rec.Code, m
}

func TestCollectionsMountsHermetic(t *testing.T) {
	prov := func(prop string) oracle2.FieldRow {
		return oracle2.FieldRow{Kind: "mount", Property: prop, Layer: "client", Source: "client:SpellName.Name_lang", TargetBuild: "1.60.1.71619"}
	}
	q := stubMountQuerier{rows: []mounts.MountRecord{
		{ID: "10", Name: "Purple Skeletal Warhorse", SourceSpellID: "123", MountTypeID: "468", SourceText: "", Fields: []oracle2.FieldRow{prov("name")}},
		{ID: "20", Name: "", SourceSpellID: "999", MountTypeID: "453", SourceText: "", Fields: []oracle2.FieldRow{prov("name")}},
	}}
	mod := func(c context.Context) context.Context { return mounts.WithQuerier(c, q) }

	code, body := doCollReq(t, "/api/v1/mounts", mod)
	if code != 200 {
		t.Fatalf("GET /api/v1/mounts = %d %v", code, body)
	}
	if body["total"] != float64(2) || body["count"] != float64(2) {
		t.Fatalf("total/count = %v/%v", body["total"], body["count"])
	}
	validateSchema(t, body, "MountListResponse")
	results := body["results"].([]any)
	r0 := results[0].(map[string]any)
	r1 := results[1].(map[string]any)
	if r0["name"] != "Purple Skeletal Warhorse" || r0["name_recorded"] != true || r0["speed"] != "+100%" || r0["speed_derived"] != true {
		t.Errorf("named mount row = %v", r0)
	}
	if r1["name"] != "" || r1["name_recorded"] != false {
		t.Errorf("nameless mount must report name:'' + name_recorded:false, got %v", r1)
	}
	if r0["source_text"] != "" || r0["layer"] != "client" || r0["build"] != "1.60.1.71619" {
		t.Errorf("provenance/source_text mismatch: %v", r0)
	}
	if strings.Contains(r0["speed_note"].(string), "stored statement") == false {
		t.Errorf("speed_note must disclose non-statement derivation: %v", r0["speed_note"])
	}

	code, body = doCollReq(t, "/api/v1/mounts?q=WARHORSE", mod)
	if code != 200 || body["total"] != float64(1) || body["count"] != float64(1) {
		t.Errorf("q filter = %d %v", code, body)
	}
	code, body = doCollReq(t, "/api/v1/mounts?limit=1", mod)
	if code != 200 || body["total"] != float64(2) || body["count"] != float64(1) {
		t.Errorf("limit window = %d total=%v count=%v", code, body["total"], body["count"])
	}
	for _, bad := range []string{"limit=0", "limit=abc", "limit=999", "offset=-1"} {
		code, _ = doCollReq(t, "/api/v1/mounts?"+bad, mod)
		if code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", bad, code)
		}
	}
	code, _ = doCollReq(t, "/api/v1/mounts", func(c context.Context) context.Context {
		return mounts.WithQuerier(c, stubMountQuerier{err: errors.New("boom")})
	})
	if code != http.StatusServiceUnavailable {
		t.Errorf("query failure status = %d, want 503", code)
	}
	code, _ = doCollReq(t, "/api/v1/mounts", nil)
	if code != http.StatusServiceUnavailable {
		t.Errorf("no pool/querier status = %d, want 503", code)
	}
}

func TestCollectionsTitlesHermetic(t *testing.T) {
	q := stubTitleQuerier{rows: []titles.TitleRecord{
		{ID: "100", Name: "Champion %s of the Dawn", Fields: []oracle2.FieldRow{{Property: "name", Layer: "client", Source: "client:CharTitles.Name_lang", TargetBuild: "1.60.1.71619"}}},
		{ID: "101", Name: "Overlord", Fields: []oracle2.FieldRow{{Property: "name", Layer: "client", Source: "client:CharTitles.Name_lang", TargetBuild: "1.60.1.71619"}}},
	}}
	mod := func(c context.Context) context.Context { return titles.WithQuerier(c, q) }
	code, body := doCollReq(t, "/api/v1/titles", mod)
	if code != 200 || body["total"] != float64(2) {
		t.Fatalf("titles = %d %v", code, body)
	}
	validateSchema(t, body, "TitleListResponse")
	r0 := body["results"].([]any)[0].(map[string]any)
	if r0["name"] != "Champion %s of the Dawn" || !strings.Contains(r0["name_template_note"].(string), "%s") || r0["how_to_earn_recorded"] != false {
		t.Errorf("title placeholder/how-to-earn handling = %v", r0)
	}
	code, body = doCollReq(t, "/api/v1/titles?q=overlord", mod)
	if code != 200 || body["total"] != float64(1) {
		t.Errorf("titles q filter = %d %v", code, body)
	}
}

func TestCollectionsPetFamiliesHermetic(t *testing.T) {
	q := stubFamilyQuerier{rows: []pets.FamilyRecord{
		{ID: "1", Name: "Wolf", PetFoodMask: 17, HasIcon: true, IconFDID: 123, Fields: []oracle2.FieldRow{{Property: "name", Layer: "client", Source: "client:CreatureFamily.Name_lang", TargetBuild: "1.60.1.71619"}}},
		{ID: "2", Name: "Crab", PetFoodMask: 0, Fields: []oracle2.FieldRow{{Property: "name", Layer: "client", Source: "client:CreatureFamily.Name_lang", TargetBuild: "1.60.1.71619"}}},
	}}
	mod := func(c context.Context) context.Context { return pets.WithQuerier(c, q) }
	code, body := doCollReq(t, "/api/v1/pet-families", mod)
	if code != 200 || body["total"] != float64(2) {
		t.Fatalf("pet-families = %d %v", code, body)
	}
	validateSchema(t, body, "PetFamilyListResponse")
	r0 := body["results"].([]any)[0].(map[string]any)
	r1 := body["results"].([]any)[1].(map[string]any)
	if r0["diet_mask"] != float64(17) || r0["food_labels_recorded"] != false || r1["diet_mask"] != float64(0) {
		t.Errorf("diet_mask/food_labels_recorded = %v / %v", r0, r1)
	}
}

func TestCollectionsAPILivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG collections API test")
	}
	pool, err := platform.OpenPool(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()
	router := platform.NewRouter(pool, Routes())
	get := func(path string) (int, map[string]any, time.Duration) {
		start := time.Now()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		dur := time.Since(start)
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return rec.Code, m, dur
	}

	code, m, _ := get("/api/v1/mounts")
	if code != 200 || m["total"] != float64(144) || m["count"] != float64(144) {
		t.Fatalf("mounts total/count = %d %v/%v", code, m["total"], m["count"])
	}
	validateSchema(t, m, "MountListResponse")
	emptyNames, derivedSpeed := 0, 0
	for _, it := range m["results"].([]any) {
		r := it.(map[string]any)
		if r["name"] == "" {
			emptyNames++
			if r["name_recorded"] != false {
				t.Errorf("empty name missing name_recorded=false: %v", r)
			}
		}
		if r["speed_derived"] == true {
			derivedSpeed++
		}
		if r["source_text"] != "" {
			t.Errorf("unexpected fabricated source_text: %v", r["source_text"])
		}
	}
	if emptyNames != 5 || derivedSpeed != 144 {
		t.Errorf("mounts emptyNames=%d derivedSpeed=%d, want 5/144", emptyNames, derivedSpeed)
	}

	code, m, _ = get("/api/v1/titles")
	if code != 200 || m["total"] != float64(41) || m["count"] != float64(41) {
		t.Fatalf("titles total/count = %d %v/%v", code, m["total"], m["count"])
	}
	validateSchema(t, m, "TitleListResponse")
	hasPctS := false
	for _, it := range m["results"].([]any) {
		name := it.(map[string]any)["name"].(string)
		if strings.Contains(name, "%s") {
			hasPctS = true
		}
	}
	if !hasPctS {
		t.Errorf("expected at least one verbatim %%s title name")
	}

	code, m, _ = get("/api/v1/pet-families")
	if code != 200 || m["total"] != float64(27) || m["count"] != float64(27) {
		t.Fatalf("pet-families total/count = %d %v/%v", code, m["total"], m["count"])
	}
	validateSchema(t, m, "PetFamilyListResponse")
	for _, it := range m["results"].([]any) {
		r := it.(map[string]any)
		if r["food_labels_recorded"] != false {
			t.Errorf("food_labels_recorded not false: %v", r)
		}
		if _, ok := r["diet_mask"].(float64); !ok {
			t.Errorf("diet_mask not numeric: %v", r["diet_mask"])
		}
	}

	p95s := map[string]time.Duration{}
	for _, path := range []string{"/api/v1/mounts", "/api/v1/titles", "/api/v1/pet-families"} {
		durs := make([]time.Duration, 0, 35)
		for i := 0; i < 35; i++ {
			code, _, d := get(path)
			if code != 200 {
				t.Fatalf("%s returned %d", path, code)
			}
			durs = append(durs, d)
		}
		sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
		p95 := durs[int(float64(len(durs))*0.95)]
		p95s[path] = p95
		if p95 >= 100*time.Millisecond {
			t.Errorf("%s p95 = %v >= 100ms", path, p95)
		}
	}
	t.Logf("live p95: %v", p95s)
}
