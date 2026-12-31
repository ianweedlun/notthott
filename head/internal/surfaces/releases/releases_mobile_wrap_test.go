package releases

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// fixtureDetailMobile mirrors a real /data-releases/<id> record: a 40-hex
// layer commit pin, 32-hex build keys and 64-hex sha256 pins that overflowed
// the detail pin tables on 390px/360px viewports.
const fixtureDetailMobile = `{
  "schema_version": 1,
  "releases": [
    {
      "id": "v2026.12.25",
      "created_at": "2026-12-25T00:00:00Z",
      "build": {
        "product": "wowf",
        "version": "1.60.1.71619",
        "build_key": "2544a6cbf19971cf97258bcc87b3285c",
        "locale": "enUS",
        "hotfix": {"status": "applied", "dbcache_sha256": "0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11"}
      },
      "layers": [
        {
          "artifact": "world-questie-5a68449a377a-v2.sqlite",
          "layer": "world",
          "source_type": "questiedb",
          "commit": "5a68449a377a079b5266ded5ce8bcc132586de17",
          "namespace": "world:questiedb",
          "target_build": "1.60.1.69893",
          "retrieved_at": "2026-12-22T19:22:47Z",
          "sha256": "83b2e2972a6b231718542bae6362798f1c469d9825b068b60a2b2eabfc2a52ed"
        }
      ],
      "diff": {
        "id": "diff-forever-1601-71619-vs-era-1159",
        "schema_version": "1",
        "live": {"product": "wowf", "version": "1.60.1.71619", "build_key": "2544a6cbf19971cf97258bcc87b3285c"},
        "era": {"product": "wow_classic_era", "version": "1.15.9.71313", "build_key": "e9ece7b81caa1e36953fda756d341de7"},
        "sha256": "7d53ae4b232cc9a618a70383c94dbceacb98bd481ee17495010a1942c38cb220",
        "policy": "live_vs_era"
      },
      "repin_trigger": "build-pin-change",
      "policy": {"diff_publish": "live_vs_era"}
    }
  ]
}`

func TestReleaseDetailMobileHashWrap(t *testing.T) {
	indexPath := writeIndex(t, fixtureDetailMobile)
	h := newReleasesRouter(t, indexPath, "", "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588},
	})
	rec := get(t, h, http.MethodGet, "/data-releases/v2026.12.25")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/v2026.12.25 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// The detail page must ship its own scoped <style> (app.css stays 0-byte).
	var styleText string
	doc.Find("style").Each(func(_ int, s *goquery.Selection) {
		styleText += s.Text() + "\n"
	})
	for _, want := range []string{
		".rel-pin-hash",
		"overflow-wrap: anywhere",
		".rel-pin-table",
		"@media (max-width: 767px)",
		"table-layout: fixed",
	} {
		if !strings.Contains(styleText, want) {
			t.Errorf("detail page <style> missing %q", want)
		}
	}

	tables := doc.Find("table.rel-pin-table")
	if tables.Length() != 3 {
		t.Errorf("detail page rendered %d rel-pin-table tables, want 3 (build, layer, diff)", tables.Length())
	}

	// Hash cells keep the full verbatim hex text and carry the wrap class.
	for _, hash := range []string{
		"5a68449a377a079b5266ded5ce8bcc132586de17",
		"2544a6cbf19971cf97258bcc87b3285c",
		"83b2e2972a6b231718542bae6362798f1c469d9825b068b60a2b2eabfc2a52ed",
		"7d53ae4b232cc9a618a70383c94dbceacb98bd481ee17495010a1942c38cb220",
		"0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11",
	} {
		found := false
		doc.Find("td.rel-pin-hash").Each(func(_ int, td *goquery.Selection) {
			if strings.Contains(td.Text(), hash) {
				found = true
			}
		})
		if !found {
			t.Errorf("no td.rel-pin-hash cell contains full hex %q", hash)
		}
	}

	// The commit cell text itself is unchanged (exact hash, no inserted breaks).
	commitCell := ""
	doc.Find("tbody tr").Each(func(_ int, row *goquery.Selection) {
		if strings.Contains(row.Text(), "Commit / release") {
			commitCell = strings.TrimSpace(row.Find("td").Text())
		}
	})
	if commitCell != "5a68449a377a079b5266ded5ce8bcc132586de17" {
		t.Errorf("Commit / release cell text = %q, want the unbroken 40-hex commit", commitCell)
	}

	// Ordinary artifact names keep normal wrapping (no rel-pin-hash class).
	artifactTd := doc.Find("tbody tr").FilterFunction(func(_ int, row *goquery.Selection) bool {
		return strings.Contains(row.Text(), "world-questie-5a68449a377a-v2.sqlite")
	}).Find("td").FilterFunction(func(_ int, td *goquery.Selection) bool {
		return strings.Contains(td.Text(), "world-questie-5a68449a377a-v2.sqlite")
	}).First()
	if artifactTd.Length() == 0 {
		t.Fatal("artifact cell not found on detail page")
	}
	if cls, _ := artifactTd.Attr("class"); strings.Contains(cls, "rel-pin-hash") {
		t.Errorf("artifact cell class %q must not carry rel-pin-hash (ordinary names keep normal wrapping)", cls)
	}
}

func TestDetailRowIsHashValue(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{"5a68449a377a079b5266ded5ce8bcc132586de17", true}, // 40-hex commit
		{"2544a6cbf19971cf97258bcc87b3285c", true},         // 32-hex build key
		{"83b2e2972a6b231718542bae6362798f1c469d9825b068b60a2b2eabfc2a52ed", true},
		{"wowf 1.60.1.71619 (2544a6cbf19971cf97258bcc87b3285c)", true},
		{"world-questie-5a68449a377a-v2.sqlite", false}, // short hex fragment in a filename
		{"v2026.12.25", false},
		{"1.60.1.71619", false},
		{"2026-12-22T19:22:47Z", false},
		{"world:questiedb", false},
		{"polestar-2026.12.1", false},
		{"Not recorded", false},
	}
	for _, tc := range cases {
		if got := (DetailRow{Value: tc.value}).IsHashValue(); got != tc.want {
			t.Errorf("DetailRow(%q).IsHashValue() = %v, want %v", tc.value, got, tc.want)
		}
	}
	if (DetailRow{Label: "Matches served", Served: &ServedCell{IsMatch: true}}).IsHashValue() {
		t.Errorf("served cell row must not report a hash value")
	}
}
