package itemsets

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestCleanUIProvenanceItemSetCardClean(t *testing.T) {
	restore := seedClassicDiffTestData(t)
	defer restore()
	recCopy := *newTestRec()
	recCopy.ID = "1968"
	dq := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 10}, rec: &recCopy}
	drec := newDetailReq(t, "/item-sets/1968", dq)
	card := semtest.ParseHTML(t, drec.Body.String()).Find(".classic-diff-card")
	if card.Length() != 1 {
		t.Fatalf(".classic-diff-card count = %d, want 1", card.Length())
	}
	ct := card.Text()
	for _, banned := range []string{"Comparison build details", "sha256", "SQLite"} {
		if strings.Contains(ct, banned) {
			t.Errorf("classic diff card leaked %q: %q", banned, ct)
		}
	}
}
