package records

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMergeLedgerStatements(t *testing.T) {
	existing := []oracle2.StatementRow{
		{Property: "level", ValueJSON: "35", Layer: "world:eglink"},
		{Property: "level", ValueJSON: "45", Layer: "world:questie"},
		{Property: "level", ValueJSON: `"Chair"`, Layer: "world:polestar"},
		{Property: "loot", ValueJSON: `[51,50]`, Layer: "world:questie"},
		{Property: "min_level", ValueJSON: "32", Layer: "world:eglink"},
	}
	origExisting := append([]oracle2.StatementRow(nil), existing...)

	ledger := []oracle2.StatementRow{
		// Same layer + same value as canonical -> skipped.
		{Property: "level", ValueJSON: "45", Layer: "world:questie", Source: "questiedb"},
		// Same value 45 on distinct layer -> kept (ForeverDB claim on quest 349).
		{Property: "level", ValueJSON: "45", Layer: "community:foreverdb", Source: "foreverdb-core"},
		// Whitespace-insensitive array equivalence -> skipped.
		{Property: "loot", ValueJSON: `[51, 50]`, Layer: "world:questie", Source: "questiedb"},
		// Same string on distinct layer -> kept.
		{Property: "level", ValueJSON: `"Chair"`, Layer: "community:foreverdb", Source: "foreverdb-core"},
		// Duplicate within ledger itself (same layer+value) -> keep first only.
		{Property: "level", ValueJSON: "45", Layer: "community:foreverdb", Source: "duplicate-should-not-win"},
		// Same (layer, value) on a DIFFERENT property must not collide cross-property.
		{Property: "min_level", ValueJSON: "32", Layer: "world:eglink"},
		{Property: "min_level", ValueJSON: "32", Layer: "community:foreverdb", Source: "foreverdb-core"},
	}
	origLedger := append([]oracle2.StatementRow(nil), ledger...)

	merged := mergeLedgerStatements(existing, ledger)
	if !reflect.DeepEqual(existing, origExisting) {
		t.Fatalf("existing slice mutated: %+v", existing)
	}
	if !reflect.DeepEqual(ledger, origLedger) {
		t.Fatalf("ledger slice mutated: %+v", ledger)
	}
	// Expected additions: (level, community:foreverdb, 45), (level, community:foreverdb, "Chair"),
	// (min_level, community:foreverdb, 32) = 3 additions; world:eglink min_level 32 already in canonical.
	wantLen := len(existing) + 3
	if len(merged) != wantLen {
		t.Fatalf("merged len = %d, want %d: %+v", len(merged), wantLen, merged)
	}
	for i := range existing {
		if !reflect.DeepEqual(merged[i], existing[i]) {
			t.Fatalf("canonical row %d changed: %+v vs %+v", i, merged[i], existing[i])
		}
	}
	if merged[len(existing)].Layer != "community:foreverdb" || merged[len(existing)].Source != "foreverdb-core" {
		t.Errorf("first appended row = %+v, want community:foreverdb foreverdb-core", merged[len(existing)])
	}
	for _, st := range merged {
		if st.Source == "duplicate-should-not-win" {
			t.Errorf("duplicate ledger row was appended: %+v", st)
		}
	}

	// Empty ledger is a no-op copy (and does not alias/mutate existing).
	emptyMerged := mergeLedgerStatements(existing, nil)
	if !reflect.DeepEqual(emptyMerged, existing) {
		t.Errorf("empty ledger merge changed rows: %+v", emptyMerged)
	}
	// Deterministic output on repeated calls.
	if again := mergeLedgerStatements(existing, ledger); !reflect.DeepEqual(again, merged) {
		t.Errorf("merge output not deterministic")
	}
	// Numeric formatting equivalence via UseNumber normalization: "45" vs "45" and whitespace.
	if normalizeLedgerValue(" 45 ") != normalizeLedgerValue("45") {
		t.Errorf("numeric 45 normalization mismatch")
	}
}

type ledgerDrawerBaseQuerier struct {
	fieldRows []oracle2.FieldRow
	stmts     []oracle2.StatementRow
	exists    bool
}

func (q *ledgerDrawerBaseQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 900000}, nil
}
func (q *ledgerDrawerBaseQuerier) QueryBrowseOptions(context.Context, string) (oracle2.BrowseOptions, error) {
	return oracle2.BrowseOptions{}, nil
}
func (q *ledgerDrawerBaseQuerier) QueryBrowseRecords(context.Context, string, oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.BrowseResult{}, nil
}
func (q *ledgerDrawerBaseQuerier) QueryEntityExists(context.Context, string, string) (bool, error) {
	return q.exists, nil
}
func (q *ledgerDrawerBaseQuerier) QueryFieldProvenance(context.Context, string, string) ([]oracle2.FieldRow, error) {
	return append([]oracle2.FieldRow(nil), q.fieldRows...), nil
}
func (q *ledgerDrawerBaseQuerier) QueryEntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return append([]oracle2.StatementRow(nil), q.stmts...), nil
}
func (q *ledgerDrawerBaseQuerier) ResolveEntityNames(_ context.Context, refs []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return map[oracle2.EntityRef]string{}, nil
}

type ledgerDrawerExtendedQuerier struct {
	*ledgerDrawerBaseQuerier
	ledger     []oracle2.StatementRow
	ledgerErr  error
	ledgerCall *int
}

func (q ledgerDrawerExtendedQuerier) QueryLedgerStatements(_ context.Context, kind, id string) ([]oracle2.StatementRow, error) {
	if q.ledgerCall != nil {
		*q.ledgerCall++
	}
	return append([]oracle2.StatementRow(nil), q.ledger...), q.ledgerErr
}

func quest349FixtureBase() *ledgerDrawerBaseQuerier {
	return &ledgerDrawerBaseQuerier{
		exists: true,
		fieldRows: []oracle2.FieldRow{
			{Kind: "quest", EntityID: "349", Property: "title", ValueJSON: `"Stranglethorn Fever"`, Rank: "normal", Layer: "world:eglink", Source: "world:eglink", TargetBuild: "1.60.1.71542", StatementCount: 1},
			{Kind: "quest", EntityID: "349", Property: "level", ValueJSON: "35", Rank: "normal", Layer: "world:eglink", Source: "world:eglink", TargetBuild: "1.60.1.71542", StatementCount: 3, AllStatements: "normal:world:eglink=35 | normal:world:questie=45 | normal:world:polestar=45"},
		},
		stmts: []oracle2.StatementRow{
			{GUID: "quest:349:title:1", Kind: "quest", EntityID: "349", Property: "title", ValueJSON: `"Stranglethorn Fever"`, Rank: "normal", Layer: "world:eglink"},
			{GUID: "quest:349:level:1", Kind: "quest", EntityID: "349", Property: "level", ValueJSON: "35", Rank: "normal", Layer: "world:eglink"},
			{GUID: "quest:349:level:c1", Kind: "quest", EntityID: "349", Property: "level", ValueJSON: "45", Rank: "normal", Layer: "world:questie", ConflictValue: `"world:eglink"`},
			{GUID: "quest:349:level:c2", Kind: "quest", EntityID: "349", Property: "level", ValueJSON: "45", Rank: "normal", Layer: "world:polestar", ConflictValue: `"world:eglink"`},
		},
	}
}

func renderLedgerQuestPage(t *testing.T, q Querier) (int, string) {
	t.Helper()
	inner := platform.NewRouter(nil, Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
	})
	req := httptest.NewRequest(http.MethodGet, "/quests/349", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func levelFieldCellText(t *testing.T, html string) string {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return strings.TrimSpace(doc.Find(`tr[data-field="level"] td`).First().Text())
}

func TestLedgerDrawerHandlerOptionalQuerier(t *testing.T) {
	// 1. Fake Querier WITHOUT LedgerStatementQuerier -> unchanged canonical rendering.
	codeBase, htmlBase := renderLedgerQuestPage(t, quest349FixtureBase())
	if codeBase != http.StatusOK {
		t.Fatalf("base status = %d, want 200", codeBase)
	}
	if strings.Contains(htmlBase, "community:foreverdb") {
		t.Fatalf("base page unexpectedly contains community:foreverdb")
	}
	baseLevelCell := levelFieldCellText(t, htmlBase)
	if baseLevelCell != "35" {
		t.Fatalf("base level cell = %q, want 35", baseLevelCell)
	}
	// Primary field texts from buildDetailViewModel before merge.
	fBase := quest349FixtureBase()
	vmBase := buildDetailViewModel("quest", "349", fBase.fieldRows, fBase.stmts, nil)

	// 2. Fake WITH LedgerStatementQuerier adding ForeverDB 45 (questie 45 duplicate skipped).
	foreverRows := []oracle2.StatementRow{
		{Kind: "quest", EntityID: "349", Property: "level", ValueJSON: "45", Rank: "preferred", Layer: "community:foreverdb", Source: "foreverdb-core", TargetBuild: "1.60.1.71619"},
		{Kind: "quest", EntityID: "349", Property: "level", ValueJSON: "45", Rank: "preferred", Layer: "world:questie", Source: "questiedb", TargetBuild: "1.60.1.69893"},
	}
	codeExt, htmlExt := renderLedgerQuestPage(t, ledgerDrawerExtendedQuerier{
		ledgerDrawerBaseQuerier: quest349FixtureBase(),
		ledger:                  foreverRows,
	})
	if codeExt != http.StatusOK {
		t.Fatalf("extended status = %d, want 200", codeExt)
	}
	if got := levelFieldCellText(t, htmlExt); got != baseLevelCell {
		t.Fatalf("primary level cell changed with Ledger rows: got %q want %q", got, baseLevelCell)
	}
	for _, needle := range []string{"layer=community:foreverdb", "source=foreverdb-core"} {
		if !strings.Contains(htmlExt, needle) {
			t.Errorf("extended HTML missing %q", needle)
		}
	}
	// Extract and report the rendered drawer line snippet for the summary.
	re := regexp.MustCompile(`<span>\[preferred\]</span> <span>layer=community:foreverdb</span>.*?</div>`)
	snippet := re.FindString(htmlExt)
	if snippet == "" {
		idx := strings.Index(htmlExt, "layer=community:foreverdb")
		lo := idx - 200
		if lo < 0 {
			lo = 0
		}
		hi := idx + 500
		if hi > len(htmlExt) {
			hi = len(htmlExt)
		}
		t.Errorf("snippet missing; context: %s", htmlExt[lo:hi])
	} else {
		t.Logf("rendered drawer snippet: %s", snippet)
	}
	// questie 45 from Ledger was deduped (only canonical questie row remains).
	if strings.Count(htmlExt, "layer=world:questie") != strings.Count(htmlBase, "layer=world:questie") {
		t.Errorf("canonical duplicate questie 45 was not deduplicated")
	}
	// conflict (3) badge from canonical field_provenance_mat stays 3.
	if !strings.Contains(htmlExt, "conflict (3)</span>") {
		t.Errorf("expected canonical conflict (3) badge retained")
	}
	// VM primary DetailField texts identical with/without merged stmts.
	fExt := quest349FixtureBase()
	mergedStmts := mergeLedgerStatements(fExt.stmts, foreverRows)
	vmExt := buildDetailViewModel("quest", "349", fExt.fieldRows, mergedStmts, nil)
	if vmExt.SummaryLine != vmBase.SummaryLine || vmExt.Name != vmBase.Name {
		t.Errorf("hero fields changed: %q vs %q", vmExt.SummaryLine, vmBase.SummaryLine)
	}
	texts := func(vm DetailViewModel) map[string]string {
		m := map[string]string{}
		for _, f := range vm.Fields {
			m[f.Property] = f.Text
		}
		return m
	}
	if !reflect.DeepEqual(texts(vmExt), texts(vmBase)) {
		t.Errorf("DetailField primary texts changed:\n before=%v\n after=%v", texts(vmBase), texts(vmExt))
	}

	// 3. Fail-open on Ledger query error: HTTP 200 and identical body to canonical page.
	errCode, errHTML := renderLedgerQuestPage(t, ledgerDrawerExtendedQuerier{
		ledgerDrawerBaseQuerier: quest349FixtureBase(),
		ledgerErr:               errors.New("simulated ledger timeout (no secrets)"),
	})
	if errCode != http.StatusOK || errHTML != htmlBase {
		t.Errorf("ledger error fail-open mismatch: status=%d identicalHTML=%v", errCode, errHTML == htmlBase)
	}

	// 4. Enrichment skipped when record does not exist.
	calls := 0
	notFoundBase := quest349FixtureBase()
	notFoundBase.exists = false
	notFoundBase.fieldRows = nil
	nfCode, _ := renderLedgerQuestPage(t, ledgerDrawerExtendedQuerier{
		ledgerDrawerBaseQuerier: notFoundBase,
		ledger:                  foreverRows,
		ledgerCall:              &calls,
	})
	if nfCode != http.StatusNotFound || calls != 0 {
		t.Errorf("missing entity: status=%d ledgerCalls=%d, want 404 and 0 calls", nfCode, calls)
	}
}

func TestLedgerDrawerLiveRO(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live RO ledger drawer test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect RO pool: %v", err)
	}
	defer pool.Close()

	for _, tc := range []struct{ id, wantVal string }{{"349", "45"}, {"421", "11"}} {
		start := time.Now()
		rows, err := oracle2.QueryLedgerStatements(ctx, pool, "quest", tc.id)
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("QueryLedgerStatements(%s): %v", tc.id, err)
		}
		found := false
		for _, r := range rows {
			if r.Source == "foreverdb-core" && r.Property == "level" && r.ValueJSON == tc.wantVal {
				found = true
				if r.Layer != "community:foreverdb" {
					t.Errorf("entity %s layer = %q, want community:foreverdb", tc.id, r.Layer)
				}
			}
		}
		if !found {
			t.Errorf("entity %s missing foreverdb-core level %s in %d ledger rows", tc.id, tc.wantVal, len(rows))
		}
		// EXPLAIN ANALYZE for index usage and execution timing.
		exRows, err := pool.Query(ctx, `EXPLAIN (ANALYZE, COSTS OFF) SELECT sa.origin_key, sa.layer, sa.value_json::text, sa.rank, sa.kind, sa.entity_id, sa.property, sa.assertion_id, COALESCE(sa.source_commit, ''), COALESCE(sa.target_build, '') FROM public.statement_assertions sa WHERE sa.kind = 'quest' AND sa.entity_id = '`+tc.id+`' AND sa.rank = 'preferred' ORDER BY sa.origin_key, sa.assertion_id`)
		if err != nil {
			t.Fatalf("EXPLAIN query: %v", err)
		}
		var planLines []string
		for exRows.Next() {
			var line string
			if err := exRows.Scan(&line); err != nil {
				t.Fatalf("scan plan: %v", err)
			}
			planLines = append(planLines, line)
		}
		exRows.Close()
		plan := strings.Join(planLines, "\n")
		if !strings.Contains(plan, "Index Scan") && !strings.Contains(plan, "Bitmap Index Scan") {
			t.Errorf("entity %s plan lacks index scan:\n%s", tc.id, plan)
		}
		t.Logf("entity %s query wall=%s plan=%s", tc.id, elapsed, plan)
	}

	// Full /quests/349 handler with pool (RO).
	inner := platform.NewRouter(nil, Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner.ServeHTTP(w, r.WithContext(platform.WithPool(r.Context(), pool)))
	})
	req := httptest.NewRequest(http.MethodGet, "/quests/349", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/quests/349 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "community:foreverdb") || !strings.Contains(body, "foreverdb-core") {
		t.Errorf("/quests/349 drawer missing community:foreverdb / foreverdb-core")
	}
	if got := levelFieldCellText(t, body); got != "35" {
		t.Errorf("/quests/349 level primary cell = %q, want 35", got)
	}
	if !strings.Contains(body, "Level 35 quest") {
		t.Errorf("/quests/349 hero summary missing 'Level 35 quest'")
	}
	t.Logf("live /quests/349 level drawer verified (level=%s)", levelFieldCellText(t, body))
}
