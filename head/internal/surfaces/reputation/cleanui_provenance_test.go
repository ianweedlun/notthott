package reputation

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestCleanUIProvenanceReputationCopy(t *testing.T) {
	q := &stubRepQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 10},
		total: 1,
	}
	rec := repRun(q, "/reputation", false)
	body := rec.Body.String()
	text := semtest.ParseHTML(t, body).Find("main").Text()
	if !strings.Contains(text, "Conflicting rows = quest reward rows where recorded values disagree.") {
		t.Errorf("clean conflicting rows subtitle missing: %q", text)
	}
	if strings.Contains(text, "provenance") || strings.Contains(text, "layer details") {
		t.Errorf("provenance copy still rendered on reputation overview: %q", text)
	}
}
