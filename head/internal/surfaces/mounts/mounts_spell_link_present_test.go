package mounts

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// spellPresenceStub wraps the shared stubQuerier with the optional
// spell-presence extension, modeling spells absent from the spell model.
type spellPresenceStub struct {
	*stubQuerier
	absentSpells map[string]bool
}

func (s spellPresenceStub) SpellPresent(_ context.Context, spellID string) (bool, error) {
	return !s.absentSpells[spellID], nil
}

func TestMountIndexHasNoMountDataNotthott(t *testing.T) {
	setupIconDir(t)
	rec := doBrowse(t, "/mounts", newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if got := strings.Count(body, `data-notthott="mount:`); got == 0 {
		t.Errorf("index data-notthott=\"mount:\" count = %d, want mount: hooks on index", got)
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find("a[href='/mounts/6']").Length() != 1 {
		t.Error("mount 6 index link must remain after stripping the mount: hook")
	}
}

func TestDetailPresentSpellLinkRetained(t *testing.T) {
	setupIconDir(t)
	rec := doDetail(t, "/mounts/6", newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts/6 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	link := doc.Find("tr[data-field='source_spell_id'] a[href='/spells/458']")
	if link.Length() != 1 {
		t.Fatalf("present source spell link count = %d, want 1", link.Length())
	}
	if v, _ := link.Attr("data-notthott"); v != "spell:458" {
		t.Errorf("present spell link data-notthott = %q, want spell:458", v)
	}
	if doc.Find("a[href='/spells/458'][data-notthott='spell:458']").Length() != 2 {
		t.Error("present spell must render both header and field spell links")
	}
}

func TestDetailAbsentSpellLinkSuppressed(t *testing.T) {
	setupIconDir(t)
	q := spellPresenceStub{
		stubQuerier:  newTestStub(),
		absentSpells: map[string]bool{"1292482": true},
	}
	rec := doDetail(t, "/mounts/3112", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts/3112 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `href="/spells/1292482"`) {
		t.Error("absent source spell must not render a /spells/1292482 link anywhere")
	}
	if strings.Contains(body, `data-notthott="spell:1292482"`) {
		t.Error("absent source spell must not render a spell:1292482 hook")
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find("a[href='/spells/1292482']").Length() != 0 {
		t.Error("absent source spell link count must be 0")
	}
	row := doc.Find("tr[data-field='source_spell_id']")
	if row.Length() != 1 {
		t.Fatal("source_spell_id row missing on absent-spell detail")
	}
	if val := strings.TrimSpace(row.Find("td").Eq(1).Text()); !strings.Contains(val, "1292482") || !strings.Contains(val, "not in model") {
		t.Errorf("absent source spell plain text = %q, want spell ID with not-in-model note", val)
	}
	if row.Find("a").Length() != 0 {
		t.Error("absent source spell row must render plain text, not a link")
	}
}
