package apiv1

import (
	"net/http"
	"strings"
)

// includeProvenance reports whether the caller explicitly requested provenance
// via ?provenance=1. Default record responses omit provenance maps.
func includeProvenance(r *http.Request) bool {
	return r != nil && r.URL != nil && r.URL.Query().Get("provenance") == "1"
}

// applyDefaultProvenanceVisibility removes the top-level "provenance" map and
// any *_provenance (or "provenance") keys inside "fields" from a record envelope
// unless include is true. Non-record maps and nested field values are untouched.
func applyDefaultProvenanceVisibility(v any, include bool) {
	if include {
		return
	}
	rec, ok := v.(map[string]any)
	if !ok || rec == nil {
		return
	}
	fields, ok := rec["fields"].(map[string]any)
	if !ok {
		return
	}
	delete(rec, "provenance")
	for key := range fields {
		if key == "provenance" || strings.HasSuffix(key, "_provenance") {
			delete(fields, key)
		}
	}
}

// writeRecordJSON serializes a record envelope with default provenance omission
// (opt-in via ?provenance=1) applied.
func writeRecordJSON(w http.ResponseWriter, r *http.Request, status int, rec map[string]any) {
	applyDefaultProvenanceVisibility(rec, includeProvenance(r))
	writeJSON(w, status, rec)
}
