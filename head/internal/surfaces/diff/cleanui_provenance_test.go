package diff

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestCleanUIProvenanceDiffDrawersRemoved(t *testing.T) {
	vm := designTestVM()
	vm.ProvRows = []ProvRow{{Label: "Tool", Value: "diff-v0-1 (diff_exports.py)"}}
	body := renderDiffPageForTest(t, vm)
	doc := semtest.ParseHTML(t, body)
	if strings.Contains(doc.Find(".drawers-all").Text(), "Where this came from") {
		t.Error("Where this came from drawer still rendered")
	}
	if strings.Contains(body, "diff_exports.py") {
		t.Error("provenance tool pin leaked into diff HTML")
	}
	if got := doc.Find(".drawers-all > details").Length(); got != 3 {
		t.Errorf("drawers-all details count = %d, want 3", got)
	}
}
