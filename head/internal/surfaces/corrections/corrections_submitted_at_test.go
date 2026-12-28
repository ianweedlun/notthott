package corrections

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestPublicLogSubmittedAtParsing(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"20261222T153711Z-4a1876b9", "2026-12-22T15:37:11Z"},
		{"abc-no-ts", ""},
		{"20261340T999999Z-bad-date", ""},
		{"20261222T153711Z", ""},
		{"prefix-20261222T153711Z-abc", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := publicLogSubmittedAt(tc.in); got != tc.want {
			t.Errorf("publicLogSubmittedAt(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPublicLogSubmittedAtHTMLJSONParityAndPrivacy(t *testing.T) {
	body := strings.Join([]string{
		`{"audit_id":"20261222T153711Z-4a1876b9","kind":"item","id":19019,"field":"name","current":"Old","proposed":"New","evidence":"src","status":"open","submitter":"SecretSubmitter99","notes":"PrivateNoteSecret"}`,
		`{"audit_id":"abc-no-ts","kind":"item","id":19020,"field":"name","current":"A","proposed":"B","evidence":"src2","status":"open","review_notes":"PrivateNoteSecret"}`,
		`{"audit_id":"20261222T153711Z-4a1876b9","review":{"status":"approved","reviewer":"ReviewerSecret42","note":"PrivateNoteSecret review_notes"}}`,
	}, "\n")
	path := publicLogWrite(t, body)
	h := publicLogHandler(t, path)

	rec := publicLogGet(h, "/corrections")
	if rec.Code != 200 {
		t.Fatalf("GET /corrections status = %d", rec.Code)
	}
	html := rec.Body.String()
	jrec := publicLogGet(h, "/corrections?format=json")
	if jrec.Code != 200 {
		t.Fatalf("GET /corrections?format=json status = %d", jrec.Code)
	}
	jbody := jrec.Body.String()

	for _, secret := range []string{"SecretSubmitter99", "ReviewerSecret42", "PrivateNoteSecret"} {
		if strings.Contains(html, secret) {
			t.Errorf("privacy leak in public HTML: %s", secret)
		}
		if strings.Contains(jbody, secret) {
			t.Errorf("privacy leak in public JSON: %s", secret)
		}
	}

	var jr struct {
		Returned  int `json:"returned"`
		Proposals []struct {
			AuditID     string `json:"audit_id"`
			SubmittedAt string `json:"submitted_at"`
			URL         string `json:"url"`
		} `json:"proposals"`
	}
	if err := json.Unmarshal(jrec.Body.Bytes(), &jr); err != nil {
		t.Fatalf("decode public JSON: %v", err)
	}
	if jr.Returned != 2 || len(jr.Proposals) != 2 {
		t.Fatalf("returned = %d, want 2", jr.Returned)
	}
	if jr.Proposals[0].SubmittedAt != "2026-12-22T15:37:11Z" {
		t.Errorf("proposals[0].submitted_at = %q, want 2026-12-22T15:37:11Z", jr.Proposals[0].SubmittedAt)
	}
	if jr.Proposals[1].SubmittedAt != "" {
		t.Errorf("proposals[1].submitted_at = %q, want empty string", jr.Proposals[1].SubmittedAt)
	}
	// Raw key check: ensure key is present even when empty string.
	var raw struct {
		Proposals []map[string]any `json:"proposals"`
	}
	_ = json.Unmarshal(jrec.Body.Bytes(), &raw)
	for i, m := range raw.Proposals {
		if _, ok := m["submitted_at"]; !ok {
			t.Errorf("proposals[%d] missing submitted_at key", i)
		}
		for _, k := range []string{"submitter", "reviewer", "notes", "review_notes", "reviewer_note"} {
			if _, ok := m[k]; ok {
				t.Errorf("proposals[%d] has forbidden privacy key %q", i, k)
			}
		}
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	section := doc.Find(`section[data-section="corrections-public-log"]`)
	var ths []string
	section.Find("thead th").Each(func(_ int, s *goquery.Selection) {
		if s.AttrOr("scope", "") != "col" {
			t.Errorf("header %q missing scope=\"col\"", s.Text())
		}
		ths = append(ths, strings.TrimSpace(s.Text()))
	})
	if len(ths) == 0 || ths[len(ths)-1] != "Submitted (UTC)" {
		t.Errorf("expected trailing header 'Submitted (UTC)', got %v", ths)
	}

	rows := section.Find("tr[data-public-proposal]")
	if rows.Length() != jr.Returned {
		t.Fatalf("HTML rows = %d, want returned = %d", rows.Length(), jr.Returned)
	}
	wantCells := []string{"2026-12-22 15:37 UTC", "—"}
	rows.Each(func(i int, row *goquery.Selection) {
		got := strings.TrimSpace(row.Find("td").Last().Text())
		if got != wantCells[i] {
			t.Errorf("row %d last cell = %q, want %q", i, got, wantCells[i])
		}
	})
}
