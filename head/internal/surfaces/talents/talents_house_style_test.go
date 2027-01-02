package talents

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestTalentHouseStyleContracts(t *testing.T) {
	q := newTestStub()

	browse := doBrowse(t, q)
	if browse.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200", browse.Code)
	}
	bdoc := semtest.ParseHTML(t, browse.Body.String())
	if bdoc.Find(".talent-house").Length() != 1 {
		t.Errorf("browse .talent-house count = %d, want 1", bdoc.Find(".talent-house").Length())
	}
	if bdoc.Find("details.prov-drawer").Length() != 0 {
		t.Errorf("browse prov-drawer count = %d, want 0", bdoc.Find("details.prov-drawer").Length())
	}
	if bdoc.Find(`script[src="/static/talents.js"]`).Length() != 0 {
		t.Error("browse must not load calculator script")
	}
	if !strings.Contains(browse.Body.String(), "<title>Talents — Notthott</title>") {
		t.Error("browse title changed")
	}

	tree := doTree(t, "/talents/41", q)
	if tree.Code != http.StatusOK {
		t.Fatalf("tree status = %d, want 200", tree.Code)
	}
	tdoc := semtest.ParseHTML(t, tree.Body.String())
	if tdoc.Find(".talent-house table.talent-tree-table.grid").Length() != 1 {
		t.Errorf("tree house table count = %d, want 1", tdoc.Find(".talent-house table.talent-tree-table.grid").Length())
	}
	if tdoc.Find(`script[src="/static/talents.js"][defer]`).Length() != 1 {
		t.Error("tree page must load calculator script once deferred")
	}
	if tdoc.Find("details.prov-drawer").Length() != 0 {
		t.Errorf("tree prov-drawer count = %d, want 0", tdoc.Find("details.prov-drawer").Length())
	}

	class := doSlug(t, "/talents/mage", newPlannerStub())
	if class.Code != http.StatusOK {
		t.Fatalf("class status = %d, want 200", class.Code)
	}
	cbody := class.Body.String()
	cdoc := semtest.ParseHTML(t, cbody)
	if cdoc.Find(".talent-house .trees-3col").Length() != 1 {
		t.Errorf("class house trees wrapper missing")
	}
	for _, needle := range []string{"prov-drawer", "world:", "client:", "annot:", "layer:", "data-prov-source"} {
		if strings.Contains(cbody, needle) {
			t.Errorf("class page HTML contains forbidden token %q", needle)
		}
	}
}
