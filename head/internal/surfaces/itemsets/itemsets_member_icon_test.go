package itemsets

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type memberIconStubQuerier struct {
	*stubQuerier
	icons map[int64]int64
}

func (m *memberIconStubQuerier) MemberIcons(_ context.Context, _ []int64) (map[int64]int64, error) {
	return m.icons, nil
}

func TestDetailMemberIconsAndHoverTooltips(t *testing.T) {
	icon := int64(132519)
	rec := &oracle2.ItemSetRecord{
		ID:     "201",
		Name:   "Arcanist Regalia",
		IconID: &icon,
		Members: []oracle2.ItemSetMember{
			{ID: 16802, Name: strPtr("Arcanist Belt")},
			{ID: 211506, Name: nil},
			{ID: 100, Name: strPtr("Test")},
		},
	}
	q := &memberIconStubQuerier{
		stubQuerier: &stubQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
			rec:  rec,
		},
		icons: map[int64]int64{
			16802: 132519,
			100:   132724,
		},
	}

	res := newDetailReq(t, "/item-sets/201", q)
	if res.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", res.Code, res.Body.String())
	}
	body := res.Body.String()
	doc := semtest.ParseHTML(t, body)

	if strings.Contains(body, "/icons/0.png") {
		t.Error("rendered HTML must not emit /icons/0.png")
	}

	imgs := doc.Find("img.member-item-icon")
	if imgs.Length() != 2 {
		t.Fatalf("member-item-icon count = %d, want 2", imgs.Length())
	}
	if doc.Find(`img.member-item-icon[src="/icons/132519.png"]`).Length() != 1 {
		t.Error("missing member-item-icon for item 16802 (/icons/132519.png)")
	}
	if doc.Find(`img.member-item-icon[src="/icons/132724.png"]`).Length() != 1 {
		t.Error("missing member-item-icon for item 100 (/icons/132724.png)")
	}

	for _, want := range []struct {
		id   string
		text string
	}{
		{id: "16802", text: "[Arcanist Belt]"},
		{id: "211506", text: "[(name not available)]"},
		{id: "100", text: "[Test]"},
	} {
		sel := doc.Find(`a[href="/items/` + want.id + `"]`)
		if sel.Length() != 1 {
			t.Fatalf("member link /items/%s count = %d, want 1", want.id, sel.Length())
		}
		if dn, ok := sel.Attr("data-notthott"); !ok || dn != "item:"+want.id {
			t.Errorf("member link /items/%s data-notthott = %q (ok=%v), want %q", want.id, dn, ok, "item:"+want.id)
		}
		if _, hasTitle := sel.Attr("title"); hasTitle {
			t.Errorf("member link /items/%s must not carry title attribute", want.id)
		}
		if got := strings.TrimSpace(sel.Text()); got != want.text {
			t.Errorf("member link /items/%s text = %q, want %q", want.id, got, want.text)
		}
	}

	if n := strings.Count(body, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Errorf("tooltips.js script tag count = %d, want 1", n)
	}
	if doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length() != 1 {
		t.Error("expected exactly 1 <script src=\"/embed/tooltips.js\" defer> element")
	}
}

func TestDetailWithoutItemIconQuerierDegradesCleanly(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		rec:  newTestRec(),
	}
	res := newDetailReq(t, "/item-sets/1001", q)
	if res.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200", res.Code)
	}
	doc := semtest.ParseHTML(t, res.Body.String())
	if doc.Find("img.member-item-icon").Length() != 0 {
		t.Error("expected 0 member-item-icon imgs when querier does not implement itemIconQuerier")
	}
	if doc.Find(`a[href="/items/10057"][data-notthott="item:10057"]`).Length() != 1 {
		t.Error("expected data-notthott=\"item:10057\" on member link")
	}
}
