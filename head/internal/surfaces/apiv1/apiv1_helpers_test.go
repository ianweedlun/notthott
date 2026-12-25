package apiv1

// Test helpers: stand up the real platform router with Routes() and the
// fixture store/config, load the authored OpenAPI document for schema
// validation, and share the exact assertions from the Python contract tests.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

var (
	specOnce    sync.Once
	specDoc     map[string]any
	schemaVal   *schemaValidator
	specLoadErr error
)

func loadSpecDoc() map[string]any {
	specOnce.Do(func() {
		if err := json.Unmarshal(openapiSpecJSON, &specDoc); err != nil {
			specLoadErr = err
			return
		}
		schemaVal, specLoadErr = newSchemaValidator(specDoc)
	})
	if specLoadErr != nil {
		panic(specLoadErr)
	}
	return specDoc
}

func schemaFor(name string) any {
	spec := loadSpecDoc()
	components, ok := spec["components"].(map[string]any)
	if !ok {
		panic("openapi components missing")
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok {
		panic("openapi schemas missing")
	}
	schema, ok := schemas[name]
	if !ok {
		panic("openapi schema " + name + " missing")
	}
	return schema
}

// schemaProperties merges properties across allOf branches so composed
// records (ZoneRecord, QuestRecord, ...) expose their full field set.
func schemaProperties(name string) map[string]any {
	var walk func(node any, depth int)
	out := map[string]any{}
	walk = func(node any, depth int) {
		if depth > 20 {
			return
		}
		m, ok := node.(map[string]any)
		if !ok {
			return
		}
		if all, ok := m["allOf"].([]any); ok {
			for _, sub := range all {
				walk(sub, depth+1)
			}
		}
		if props, ok := m["properties"].(map[string]any); ok {
			for k, v := range props {
				if _, exists := out[k]; !exists {
					out[k] = v
				}
			}
		}
	}
	walk(schemaFor(name), 0)
	return out
}

func validateSchema(t *testing.T, data any, name string) {
	t.Helper()
	spec := loadSpecDoc()
	components := spec["components"].(map[string]any)
	schemas := components["schemas"].(map[string]any)
	if err := schemaVal.validate(data, schemas[name]); err != nil {
		t.Fatalf("%s does not match the authored schema: %v", name, err)
	}
}

func newTestRouter(store Store, cfg Config) http.Handler {
	return platform.NewRouter(nil, Routes())
}

// doRequest injects the fixture store/config and performs one request.
func doRequest(t *testing.T, h http.Handler, store Store, cfg Config, method, path string) (int, map[string]any, http.Header) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	ctx := req.Context()
	if store != nil {
		ctx = WithStore(ctx, store)
	}
	if cfg.Limiter != nil || cfg.SearchRateLimit != 0 || cfg.AskRateLimit != 0 ||
		cfg.ReleaseIndexPath != "" || cfg.ArtifactPaths != nil || cfg.CodeSHA != "" ||
		cfg.BuildKey != "" || cfg.DiffPath != "" {
		ctx = WithConfig(ctx, cfg)
	}
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s %s: %v (body %q)", method, path, err, rec.Body.String())
		}
	}
	return rec.Code, body, rec.Result().Header
}

func doRouter(t *testing.T, store Store, cfg Config, path string) (int, map[string]any, http.Header) {
	t.Helper()
	if strings.HasPrefix(path, "/api/v1/ask?") {
		// Ask queries are free text; encode the query component so spaces
		// and punctuation do not break the test request URL.
		raw := strings.TrimPrefix(path, "/api/v1/ask?")
		raw = strings.TrimPrefix(raw, "q=")
		path = "/api/v1/ask?q=" + url.QueryEscape(raw)
	}
	h := newTestRouter(store, cfg)
	return doRequest(t, h, store, cfg, http.MethodGet, path)
}

func requireStatus(t *testing.T, got, want int, path string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: status %d, want %d", path, got, want)
	}
}

func requireString(t *testing.T, m map[string]any, key, want string) {
	t.Helper()
	got, ok := m[key].(string)
	if !ok || got != want {
		t.Fatalf("%s: %q = %#v, want %q", "body", key, m[key], want)
	}
}
