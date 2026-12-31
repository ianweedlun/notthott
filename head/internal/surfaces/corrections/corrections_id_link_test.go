package corrections

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func TestParseRecordRef(t *testing.T) {
	valid := []struct {
		raw      string
		wantID   string
		wantKind string
	}{
		{"19019", "19019", ""},
		{"  19019  ", "19019", ""},
		{"/items/19019", "19019", "item"},
		{"/items/19019/", "19019", "item"},
		{"/items/19019?foo=bar", "19019", "item"},
		{"/items/19019#frag", "19019", "item"},
		{"https://notthott.bot/items/19019?foo=bar#x", "19019", "item"},
		{"http://127.0.0.1:8123/items/19019", "19019", "item"},
		{"/spells/1236676", "1236676", "spell"},
		{"https://notthott.bot/spells/116/", "116", "spell"},
	}
	for _, tc := range valid {
		id, kind, err := parseRecordRef(tc.raw)
		if err != nil {
			t.Errorf("parseRecordRef(%q) err = %v, want nil", tc.raw, err)
			continue
		}
		if id != tc.wantID || kind != tc.wantKind {
			t.Errorf("parseRecordRef(%q) = (%q, %q), want (%q, %q)", tc.raw, id, kind, tc.wantID, tc.wantKind)
		}
	}

	invalid := []string{
		"abc",
		"",
		"   ",
		"-5",
		"0",
		"+5",
		"12foo",
		"/items/abc",
		"/items/12foo",
		"/items/123/extra",
		"/items/",
		"/items",
		"/quests/123",
		"/npcs/123",
		"javascript:alert(1)",
		"99999999999999999999",
		"/items/99999999999999999999",
		"items/19019",
		"https://notthott.bot/items/abc",
		"https://notthott.bot/",
	}
	for _, raw := range invalid {
		if id, kind, err := parseRecordRef(raw); err == nil {
			t.Errorf("parseRecordRef(%q) = (%q, %q, nil), want error", raw, id, kind)
		}
	}
}

func TestCorrectionsPostAcceptsPastedRecordLink(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "audit.jsonl")
	t.Setenv("NOTTHOTT_AUDIT_LOG", auditPath)
	h := platform.NewRouterWithPinger(nil, nil, Routes())

	// Full URL pasted into the ID field; the URL kind (item) wins over the
	// kind select (spell), and the stored entry carries the extracted ID.
	rec := hardeningPost(t, h, url.Values{
		"kind":     {"spell"},
		"id":       {"https://notthott.bot/items/19019"},
		"field":    {"name"},
		"proposed": {"Corrected title"},
		"evidence": {"https://example.test/source"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("pasted URL POST status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("audit lines = %d, want 1", len(lines))
	}
	var entry AuditEntry
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("decode audit line: %v", err)
	}
	if entry.ID != 19019 {
		t.Errorf("stored id = %d, want 19019", entry.ID)
	}
	if entry.Kind != "item" {
		t.Errorf("stored kind = %q, want item (URL kind wins)", entry.Kind)
	}

	// A path-only spell link likewise overrides the kind select.
	rec = hardeningPost(t, h, url.Values{
		"kind":     {"item"},
		"id":       {"/spells/116"},
		"field":    {"name"},
		"proposed": {"Corrected spell"},
		"evidence": {"https://example.test/source"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("pasted spell path POST status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	raw, err = os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	lines = strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("audit lines = %d, want 2", len(lines))
	}
	if err := json.Unmarshal([]byte(lines[1]), &entry); err != nil {
		t.Fatalf("decode audit line 2: %v", err)
	}
	if entry.ID != 116 || entry.Kind != "spell" {
		t.Errorf("stored spell entry = (%d, %q), want (116, spell)", entry.ID, entry.Kind)
	}

	// Invalid references keep the existing 400 behaviour and append nothing.
	before := hardeningAuditLineCount(t, auditPath)
	rec = hardeningPost(t, h, url.Values{
		"kind":     {"item"},
		"id":       {"abc"},
		"field":    {"name"},
		"proposed": {"Corrected title"},
		"evidence": {"https://example.test/source"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id POST status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Record ID must be an integer.") {
		t.Errorf("invalid id response missing integer message; body=%s", rec.Body.String())
	}
	if got := hardeningAuditLineCount(t, auditPath); got != before {
		t.Errorf("audit log lines after invalid POST = %d, want %d", got, before)
	}
}
