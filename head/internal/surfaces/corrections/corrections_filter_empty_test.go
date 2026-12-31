package corrections

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// Regression: when log_kind filters to zero but the log itself is non-empty,
// the page must not claim "No public correction proposals recorded yet."
func TestPublicLogFilterEmptyNote(t *testing.T) {
	body := `{"audit_id":"a1","kind":"item","id":19019,"field":"name","current":"Old","proposed":"New","evidence":"src","status":"open"}` + "\n"
	p := publicLogWrite(t, body)
	h := publicLogHandler(t, p)

	// 1. Filter matches zero while log is non-empty.
	rec := publicLogGet(h, "/corrections?log_kind=spell")
	if rec.Code != http.StatusOK {
		t.Fatalf("filter-zero status = %d", rec.Code)
	}
	html := rec.Body.String()
	if strings.Contains(html, publicLogEmptyMsg) {
		t.Errorf("filter-zero HTML still claims empty log: %q present", publicLogEmptyMsg)
	}
	wantFiltered := "No proposals of this kind match the current filter (1 total proposals in the public log)."
	if !strings.Contains(html, "empty-note") || !strings.Contains(html, wantFiltered) {
		t.Errorf("filter-zero HTML missing filtered empty note %q", wantFiltered)
	}
	vm := loadPublicLog(p, "spell", 1)
	if vm.TotalInLog != 1 || vm.Count != 0 || vm.emptyNote() != wantFiltered {
		t.Errorf("filter-zero VM: total=%d count=%d note=%q, want 1/0/%q", vm.TotalInLog, vm.Count, vm.emptyNote(), wantFiltered)
	}

	// 2. Unfiltered out-of-range page on a non-empty log.
	rec999 := publicLogGet(h, "/corrections?page=999")
	if rec999.Code != http.StatusOK {
		t.Fatalf("page=999 status = %d", rec999.Code)
	}
	if strings.Contains(rec999.Body.String(), publicLogEmptyMsg) {
		t.Errorf("page=999 HTML claims empty log")
	}
	if !strings.Contains(rec999.Body.String(), "Showing 0 of 1 proposals") {
		t.Errorf("page=999 HTML missing caption %q", "Showing 0 of 1 proposals")
	}

	// 4. Default unfiltered view still renders the proposal row.
	recAll := publicLogGet(h, "/corrections")
	if recAll.Code != http.StatusOK {
		t.Fatalf("default status = %d", recAll.Code)
	}
	if strings.Contains(recAll.Body.String(), publicLogEmptyMsg) || !strings.Contains(recAll.Body.String(), "Item #19019") {
		t.Errorf("default HTML missing proposal row or falsely claims empty log")
	}
	// Non-zero filter still renders the row.
	recItem := publicLogGet(h, "/corrections?log_kind=item")
	if recItem.Code != http.StatusOK || !strings.Contains(recItem.Body.String(), "Item #19019") {
		t.Errorf("log_kind=item HTML missing proposal row")
	}
}

func TestPublicLogMissingLogStillEmptyNote(t *testing.T) {
	// 3. Genuinely missing/empty log keeps the exact empty-log message,
	// including when a log_kind filter is selected.
	missing := filepath.Join(t.TempDir(), "missing.jsonl")
	h := publicLogHandler(t, missing)
	for _, target := range []string{"/corrections", "/corrections?log_kind=spell"} {
		rec := publicLogGet(h, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", target, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), publicLogEmptyMsg) {
			t.Errorf("%s on missing log missing exact empty note %q", target, publicLogEmptyMsg)
		}
	}
}
