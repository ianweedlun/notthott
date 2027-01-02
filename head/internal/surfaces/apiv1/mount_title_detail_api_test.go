package apiv1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/mounts"
	"github.com/ianweedlun/notthott/head/internal/surfaces/titles"
)

func mtDetailRouterReq(method, target string, ctxMod func(context.Context) context.Context) (*httptest.ResponseRecorder, map[string]any) {
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(method, target, nil)
	if ctxMod != nil {
		req = req.WithContext(ctxMod(req.Context()))
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec, m
}

func TestMountRecordDetailHermetic(t *testing.T) {
	prov := func(prop string) oracle2.FieldRow {
		return oracle2.FieldRow{Kind: "mount", Property: prop, Layer: "client", Source: "client:SpellName.Name_lang", TargetBuild: "1.60.1.71619"}
	}
	q := stubMountQuerier{rows: []mounts.MountRecord{
		{ID: "10", Name: "Purple Skeletal Warhorse", SourceSpellID: "123", MountTypeID: "468", SourceText: "", Fields: []oracle2.FieldRow{prov("name")}},
		{ID: "20", Name: "", SourceSpellID: "999", MountTypeID: "453", SourceText: "", Fields: []oracle2.FieldRow{prov("name")}},
	}}
	mod := func(c context.Context) context.Context { return mounts.WithQuerier(c, q) }

	rec, body := mtDetailRouterReq(http.MethodGet, "/api/v1/mounts/10?provenance=1", mod)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/mounts/10 = %d %v", rec.Code, body)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("CORS header = %q, want *", rec.Header().Get("Access-Control-Allow-Origin"))
	}
	validateSchema(t, body, "MountRecord")
	if body["kind"] != "mount" || body["id"] != float64(10) || body["availability"] != "available" {
		t.Errorf("envelope identity = %v", body)
	}
	f := body["fields"].(map[string]any)
	if f["name"] != "Purple Skeletal Warhorse" || f["name_recorded"] != true {
		t.Errorf("fields.name/name_recorded = %v/%v", f["name"], f["name_recorded"])
	}
	if f["icon_id"] != float64(456) {
		t.Errorf("fields.icon_id = %v, want 456", f["icon_id"])
	}
	if f["speed_derived"] != true || f["speed"] != "+100%" || f["speed_percent"] != float64(100) || f["speed_alt_percent"] != nil {
		t.Errorf("derived speed fields = %v", f)
	}
	if note, _ := f["speed_note"].(string); !strings.Contains(note, "NOT a stored statement") {
		t.Errorf("speed_note must disclose non-statement derivation: %v", f["speed_note"])
	}
	if f["mount_type_id"] != "468" || f["source_text"] != "" || f["layer"] != "client" {
		t.Errorf("mount_type_id/source_text/layer = %v", f)
	}
	provMap := body["provenance"].(map[string]any)["name"].(map[string]any)
	if provMap["layer"] != "client" || provMap["build"] != "1.60.1.71619" || provMap["status"] != "available" {
		t.Errorf("provenance.name = %v", provMap)
	}

	_, unrec := mtDetailRouterReq(http.MethodGet, "/api/v1/mounts/20", mod)
	validateSchema(t, unrec, "MountRecord")
	uf := unrec["fields"].(map[string]any)
	if uf["name"] != "" || uf["name_recorded"] != false {
		t.Errorf("unrecorded mount name must stay '' with name_recorded:false, got %v", uf)
	}

	rec, nf := mtDetailRouterReq(http.MethodGet, "/api/v1/mounts/99999", mod)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing mount status = %d, want 404 (%v)", rec.Code, nf)
	}
	validateSchema(t, nf, "MountRecord")
	if nf["availability"] != "not_available" {
		t.Errorf("404 availability = %v, want not_available", nf["availability"])
	}
	gaps := nf["gaps"].([]any)
	if len(gaps) == 0 || gaps[0] != "mount_not_found" {
		t.Errorf("404 gaps = %v, want [mount_not_found]", gaps)
	}

	for _, bad := range []string{"/api/v1/mounts/notanint", "/api/v1/mounts/0", "/api/v1/mounts/-3"} {
		rec, eb := mtDetailRouterReq(http.MethodGet, bad, mod)
		if rec.Code != http.StatusBadRequest || eb["error"] != "invalid_id" {
			t.Errorf("%s = %d %v, want 400 invalid_id", bad, rec.Code, eb)
		}
		validateSchema(t, eb, "Error")
	}

	rec, _ = mtDetailRouterReq(http.MethodGet, "/api/v1/mounts/10", func(c context.Context) context.Context {
		return mounts.WithQuerier(c, stubMountQuerier{err: errors.New("boom")})
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("mount query failure = %d, want 503", rec.Code)
	}
	rec, _ = mtDetailRouterReq(http.MethodGet, "/api/v1/mounts/10", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("mount without querier/pool = %d, want 503", rec.Code)
	}
}

func TestTitleRecordDetailHermetic(t *testing.T) {
	q := stubTitleQuerier{rows: []titles.TitleRecord{
		{ID: "100", Name: "Champion %s of the Dawn", Fields: []oracle2.FieldRow{{Property: "name", Layer: "client", Source: "client:CharTitles.Name_lang", TargetBuild: "1.60.1.71619"}}},
		{ID: "101", Name: "Overlord & <Boss>", Fields: []oracle2.FieldRow{{Property: "name", Layer: "client", Source: "client:CharTitles.Name_lang", TargetBuild: "1.60.1.71619"}}},
	}}
	mod := func(c context.Context) context.Context { return titles.WithQuerier(c, q) }

	rec, body := mtDetailRouterReq(http.MethodGet, "/api/v1/titles/100", mod)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/titles/100 = %d %v", rec.Code, body)
	}
	validateSchema(t, body, "TitleRecord")
	if body["kind"] != "title" || body["id"] != float64(100) || body["availability"] != "available" {
		t.Errorf("title envelope = %v", body)
	}
	f := body["fields"].(map[string]any)
	if f["name"] != "Champion %s of the Dawn" {
		t.Errorf("title fields.name = %q, want verbatim %%s template", f["name"])
	}
	if f["how_to_earn_recorded"] != false {
		t.Errorf("title how_to_earn_recorded = %v, want false", f["how_to_earn_recorded"])
	}

	// SetEscapeHTML(false) check: & and < must not be \u-escaped in raw JSON.
	rec, body = mtDetailRouterReq(http.MethodGet, "/api/v1/titles/101", mod)
	if !strings.Contains(rec.Body.String(), `"name":"Overlord & <Boss>"`) {
		t.Errorf("raw JSON must not HTML-escape title name: %s", rec.Body.String())
	}
	if body["fields"].(map[string]any)["name"] != "Overlord & <Boss>" {
		t.Errorf("title 101 name = %v", body["fields"])
	}

	rec, nf := mtDetailRouterReq(http.MethodGet, "/api/v1/titles/99999", mod)
	if rec.Code != http.StatusNotFound || nf["availability"] != "not_available" {
		t.Fatalf("missing title = %d %v, want 404 not_available", rec.Code, nf)
	}
	validateSchema(t, nf, "TitleRecord")

	for _, bad := range []string{"/api/v1/titles/abc", "/api/v1/titles/0"} {
		rec, eb := mtDetailRouterReq(http.MethodGet, bad, mod)
		if rec.Code != http.StatusBadRequest || eb["error"] != "invalid_id" {
			t.Errorf("%s = %d %v, want 400 invalid_id", bad, rec.Code, eb)
		}
		validateSchema(t, eb, "Error")
	}
}

func TestMountTitleDetailOpenAPIAndListNonRemoval(t *testing.T) {
	spec := loadSpecDoc()
	paths := spec["paths"].(map[string]any)
	for _, p := range []string{"/api/v1/mounts/{mountId}", "/api/v1/titles/{titleId}", "/api/v1/mounts", "/api/v1/titles"} {
		entry, ok := paths[p].(map[string]any)
		if !ok {
			t.Fatalf("OpenAPI path %s missing", p)
		}
		get, ok := entry["get"].(map[string]any)
		if !ok {
			t.Fatalf("OpenAPI path %s GET missing", p)
		}
		if strings.Contains(p, "{") {
			resp := get["responses"].(map[string]any)
			for _, code := range []string{"200", "400", "404"} {
				if _, ok := resp[code]; !ok {
					t.Errorf("%s missing response %s", p, code)
				}
			}
		}
	}

	// List endpoints still serve 200 with their list schemas.
	mq := stubMountQuerier{rows: []mounts.MountRecord{{ID: "10", Name: "Purple Skeletal Warhorse", SourceSpellID: "123", MountTypeID: "468"}}}
	_, mList := mtDetailRouterReq(http.MethodGet, "/api/v1/mounts", func(c context.Context) context.Context {
		return mounts.WithQuerier(c, mq)
	})
	validateSchema(t, mList, "MountListResponse")
	tq := stubTitleQuerier{rows: []titles.TitleRecord{{ID: "100", Name: "Champion %s"}}}
	_, tList := mtDetailRouterReq(http.MethodGet, "/api/v1/titles", func(c context.Context) context.Context {
		return titles.WithQuerier(c, tq)
	})
	validateSchema(t, tList, "TitleListResponse")
}

func TestMountTitleRecordDetailLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG mount/title detail test")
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

	code, list, _ := get("/api/v1/mounts")
	if code != 200 {
		t.Fatalf("GET /api/v1/mounts = %d", code)
	}
	mountRows := list["results"].([]any)
	first := mountRows[0].(map[string]any)
	mid := int(first["id"].(float64))
	code, rec, dur := get("/api/v1/mounts/" + strconv.Itoa(mid))
	if code != 200 {
		t.Fatalf("GET /api/v1/mounts/%d = %d %v", mid, code, rec)
	}
	validateSchema(t, rec, "MountRecord")
	f := rec["fields"].(map[string]any)
	if f["name"] != first["name"] || f["speed_derived"] != true {
		t.Errorf("live mount detail fields mismatch: %v", f)
	}
	if first["icon_id"] != nil && f["icon_id"] != first["icon_id"] {
		t.Errorf("live mount icon_id = %v, want %v", f["icon_id"], first["icon_id"])
	}
	t.Logf("live GET /api/v1/mounts/%d took %v", mid, dur)

	// Check an unrecorded-name mount stays honest on live data.
	for _, raw := range mountRows {
		r := raw.(map[string]any)
		if r["name_recorded"] == false {
			id := int(r["id"].(float64))
			code, ur, _ := get("/api/v1/mounts/" + strconv.Itoa(id))
			uf := ur["fields"].(map[string]any)
			if code != 200 || uf["name"] != "" || uf["name_recorded"] != false {
				t.Errorf("live unrecorded mount %d = %d %v", id, code, uf)
			}
			break
		}
	}

	code, tlist, _ := get("/api/v1/titles")
	if code != 200 {
		t.Fatalf("GET /api/v1/titles = %d", code)
	}
	checkedPctS := false
	for _, raw := range tlist["results"].([]any) {
		r := raw.(map[string]any)
		name := r["name"].(string)
		if !strings.Contains(name, "%s") {
			continue
		}
		checkedPctS = true
		tid := int(r["id"].(float64))
		code, tr, tdur := get("/api/v1/titles/" + strconv.Itoa(tid))
		if code != 200 {
			t.Fatalf("GET /api/v1/titles/%d = %d", tid, code)
		}
		validateSchema(t, tr, "TitleRecord")
		if tr["fields"].(map[string]any)["name"] != name {
			t.Errorf("live title %d name = %q, want verbatim %q", tid, tr["fields"].(map[string]any)["name"], name)
		}
		t.Logf("live GET /api/v1/titles/%d took %v", tid, tdur)
		break
	}
	if !checkedPctS {
		t.Error("expected a live title with a literal percent-s placeholder")
	}

	if code, _, _ := get("/api/v1/mounts/999999999"); code != http.StatusNotFound {
		t.Errorf("live unknown mount status = %d, want 404", code)
	}
	if code, _, _ := get("/api/v1/titles/999999999"); code != http.StatusNotFound {
		t.Errorf("live unknown title status = %d, want 404", code)
	}
	if code, _, _ := get("/api/v1/titles/notanint"); code != http.StatusBadRequest {
		t.Errorf("live non-numeric title status = %d, want 400", code)
	}
}
