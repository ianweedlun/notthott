package oracle2

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const expectedProvViewCols = "kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements"

// legacyWindowViewSQL is the pre-D1 window-function view body (schema.sql on base
// 482d2e2), used by tests to prove the materialized table and swapped view are
// row-for-row and type-for-type equivalent.
const legacyWindowViewSQL = `
SELECT kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements
FROM (
  SELECT s.kind, s.entity_id, s.property, s.value_json, s.rank, s.layer, s.source, s.target_build,
         count(*) OVER (PARTITION BY s.kind, s.entity_id, s.property) AS statement_count,
         string_agg(s.rank || ':' || s.layer || '=' || s.value_json::text, ' | ')
           OVER (PARTITION BY s.kind, s.entity_id, s.property) AS all_statements,
         row_number() OVER (PARTITION BY s.kind, s.entity_id, s.property ORDER BY s.rank DESC, s.guid ASC) AS rn
  FROM public.statements s
) r
WHERE rn = 1`

func normalizeSQLSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func TestFieldProvenanceMigrationInvariants(t *testing.T) {
	raw := strings.TrimSpace(fieldProvenanceMigrationSQL)
	if strings.Count(raw, "BEGIN;") != 1 || strings.Count(raw, "COMMIT;") != 1 {
		t.Fatalf("migration must contain exactly one BEGIN; and one COMMIT;")
	}
	if !strings.Contains(raw, "BEGIN;\n") || !strings.HasSuffix(raw, "COMMIT;") {
		t.Fatalf("migration must wrap its body in BEGIN; ... COMMIT;")
	}
	body, err := materializeFieldProvenanceBody()
	if err != nil {
		t.Fatalf("materializeFieldProvenanceBody: %v", err)
	}
	lowerBody := strings.ToLower(body)
	for _, forbidden := range []string{"alter system", "insert into public.statements", "insert into statements", "update statements", "update public.statements", "delete from statements", "truncate statements", "create extension"} {
		if strings.Contains(lowerBody, forbidden) {
			t.Fatalf("migration body contains forbidden operation %q", forbidden)
		}
	}

	mustContainBody := []string{
		"field_provenance_mat_pkey PRIMARY KEY (kind, entity_id, property)",
		"idx_field_provenance_mat_prop_kind ON public.field_provenance_mat (property, kind)",
		"entity_positions_pkey PRIMARY KEY (kind, entity_id, pos_idx)",
		"idx_entity_positions_uimap_kind_ent ON public.entity_positions (ui_map, kind, entity_id)",
		"CREATE VIEW public.v_field_provenance AS SELECT " + expectedProvViewCols + " FROM public.field_provenance_mat;",
		"DROP VIEW IF EXISTS public.v_field_provenance;",
	}
	normBody := normalizeSQLSpaces(body)
	for _, want := range mustContainBody {
		if !strings.Contains(normBody, want) {
			t.Errorf("migration body missing %q", want)
		}
	}
	// Bulk insert must precede PK/index creation inside the migration body.
	if strings.Index(body, "INSERT INTO public.field_provenance_mat") > strings.Index(body, "field_provenance_mat_pkey PRIMARY KEY") {
		t.Errorf("field_provenance_mat PK must be created after bulk insert")
	}
	if strings.Index(body, "INSERT INTO public.entity_positions") > strings.Index(body, "idx_entity_positions_uimap_kind_ent") {
		t.Errorf("entity_positions index must be created after bulk insert")
	}

	// Canonical schema.sql must declare the same final tables/indexes and the
	// table-backed view, and drop the old view before dropping statements.
	for _, want := range mustContainBody[0:4] {
		if !strings.Contains(normalizeSQLSpaces(SchemaSQL), want) {
			t.Errorf("SchemaSQL missing %q", want)
		}
	}
	normSchema := normalizeSQLSpaces(SchemaSQL)
	if !strings.Contains(normSchema, "CREATE VIEW v_field_provenance AS SELECT "+expectedProvViewCols+" FROM public.field_provenance_mat;") {
		t.Errorf("SchemaSQL v_field_provenance does not select the exact 10 columns from field_provenance_mat")
	}
	dropViewIdx := strings.Index(SchemaSQL, "DROP VIEW IF EXISTS v_field_provenance;")
	dropStmtIdx := strings.Index(SchemaSQL, "DROP TABLE IF EXISTS statements")
	if dropViewIdx < 0 || dropStmtIdx < 0 || dropViewIdx > dropStmtIdx {
		t.Errorf("SchemaSQL must drop v_field_provenance before dropping statements")
	}
}

func TestLoadersMaterializeBeforeCommit(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "loader.go", nil, 0)
	if err != nil {
		t.Fatalf("parse loader.go: %v", err)
	}
	wantFuncs := map[string]bool{
		"LoadStatements":        false,
		"UpsertLayerStatements": false,
		"LoadFromSQLiteRows":    false,
	}
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		if _, tracked := wantFuncs[fd.Name.Name]; !tracked {
			continue
		}
		matPos, commitPos := token.NoPos, token.NoPos
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				if fun.Name == "materializeFieldProvenance" {
					matPos = call.Pos()
				}
			case *ast.SelectorExpr:
				if fun.Sel.Name == "Commit" {
					commitPos = call.Pos()
				}
			}
			return true
		})
		if matPos == token.NoPos || commitPos == token.NoPos || matPos > commitPos {
			t.Errorf("%s must call materializeFieldProvenance before tx.Commit (mat=%v commit=%v)", fd.Name.Name, matPos, commitPos)
		}
		wantFuncs[fd.Name.Name] = true
	}
	for name, seen := range wantFuncs {
		if !seen {
			t.Errorf("function %s not found in loader.go", name)
		}
	}
}

func TestFieldProvenanceMaterializationLivePG(t *testing.T) {
	adminDSN := os.Getenv("NOTTHOTT_MAT_TEST_DSN")
	if adminDSN == "" {
		t.Skip("NOTTHOTT_MAT_TEST_DSN not set; skipping live PG materialization fixture test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	adminCfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatalf("parse admin DSN: %v", err)
	}
	dbName := fmt.Sprintf("mat_prov_fixture_%d", time.Now().UnixNano())
	adminCfg.ConnConfig.Database = "postgres"
	adminPool, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		t.Fatalf("connect maintenance db: %v", err)
	}
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE "`+dbName+`"`); err != nil {
		adminPool.Close()
		t.Fatalf("create fixture db: %v", err)
	}
	defer func() {
		_, _ = adminPool.Exec(context.Background(), `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
		adminPool.Close()
	}()

	fixCfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatalf("parse fixture DSN: %v", err)
	}
	fixCfg.ConnConfig.Database = dbName
	pool, err := pgxpool.NewWithConfig(ctx, fixCfg)
	if err != nil {
		t.Fatalf("connect fixture db: %v", err)
	}
	defer pool.Close()

	fixtureStmts := []StatementInput{
		{GUID: "npc:100:name:1", Kind: "npc", EntityID: "100", Property: "name", ValueJSON: `"Base Name"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1"},
		{GUID: "npc:100:name:2", Kind: "npc", EntityID: "100", Property: "name", ValueJSON: `"Layer Name"`, Rank: "preferred", Layer: "world:polestar", Source: nil, TargetBuild: "1.60.1"},
		{GUID: "npc:100:zone:1", Kind: "npc", EntityID: "100", Property: "zone", ValueJSON: `12`, Rank: "normal", Layer: "client", Source: nil, TargetBuild: "1.60.1"},
		{GUID: "vendor:200:positions:1", Kind: "vendor", EntityID: "200", Property: "positions", ValueJSON: `[{"ui_map":1429,"map_x":0.5,"map_y":0.25},{"ui_map":1422,"map_x":"0.1","map_y":0.2},{"ui_map":"bad","x":"oops"}]`, Rank: "normal", Layer: "client", Source: nil, TargetBuild: "1.60.1"},
		{GUID: "vendor:201:positions:1", Kind: "vendor", EntityID: "201", Property: "positions", ValueJSON: `"[{\"ui_map\":1429,\"map_x\":0.2,\"map_y\":0.3}]"`, Rank: "normal", Layer: "client", Source: nil, TargetBuild: "1.60.1"},
	}
	stats, err := LoadStatements(ctx, pool, fixtureStmts, nil, "1.60.1")
	if err != nil {
		t.Fatalf("LoadStatements: %v", err)
	}
	if stats.Statements != int64(len(fixtureStmts)) {
		t.Fatalf("statements loaded = %d, want %d", stats.Statements, len(fixtureStmts))
	}
	assertProvenanceEquivalent(t, ctx, pool)

	// Winning row must be preferred rank (npc:100:name:2).
	var winName string
	if err := pool.QueryRow(ctx, `SELECT value_json #>> '{}' FROM public.v_field_provenance WHERE kind='npc' AND entity_id='100' AND property='name'`).Scan(&winName); err != nil || winName != "Layer Name" {
		t.Fatalf("winning name = %q, err=%v", winName, err)
	}

	// UpsertLayerStatements must refresh materialized provenance too.
	if _, err := UpsertLayerStatements(ctx, pool, "world:extra", []StatementInput{
		{GUID: "npc:101:name:1", Kind: "npc", EntityID: "101", Property: "name", ValueJSON: `"Upserted NPC"`, Rank: "normal", Layer: "world:extra", TargetBuild: "1.60.1"},
	}); err != nil {
		t.Fatalf("UpsertLayerStatements: %v", err)
	}
	assertProvenanceEquivalent(t, ctx, pool)

	// Restore legacy pre-D1 view and drop mat tables to exercise standalone migration twice.
	if _, err := pool.Exec(ctx, `DROP VIEW public.v_field_provenance; CREATE VIEW public.v_field_provenance AS `+legacyWindowViewSQL+`; DROP TABLE public.field_provenance_mat, public.entity_positions;`); err != nil {
		t.Fatalf("restore legacy view: %v", err)
	}
	beforeRH, err := ComputeReproHash(ctx, pool)
	if err != nil {
		t.Fatalf("reprohash before migration: %v", err)
	}
	for run := 1; run <= 2; run++ {
		if _, err := pool.Exec(ctx, fieldProvenanceMigrationSQL); err != nil {
			t.Fatalf("migration run %d failed: %v", run, err)
		}
		assertProvenanceEquivalent(t, ctx, pool)
		afterRH, err := ComputeReproHash(ctx, pool)
		if err != nil {
			t.Fatalf("reprohash after migration %d: %v", run, err)
		}
		if afterRH.ReproHash != beforeRH.ReproHash || afterRH.Statements != beforeRH.Statements {
			t.Fatalf("statements/reprohash changed on migration run %d: before=%+v after=%+v", run, beforeRH, afterRH)
		}
	}

	// View column names/order/types must be exact.
	rows, err := pool.Query(ctx, `SELECT column_name, data_type FROM information_schema.columns WHERE table_schema='public' AND table_name='v_field_provenance' ORDER BY ordinal_position`)
	if err != nil {
		t.Fatalf("information_schema query: %v", err)
	}
	defer rows.Close()
	var gotCols []string
	for rows.Next() {
		var c, dt string
		if err := rows.Scan(&c, &dt); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		gotCols = append(gotCols, c+":"+dt)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate columns: %v", err)
	}
	wantCols := []string{"kind:text", "entity_id:text", "property:text", "value_json:jsonb", "rank:text", "layer:text", "source:text", "target_build:text", "statement_count:bigint", "all_statements:text"}
	if strings.Join(gotCols, ",") != strings.Join(wantCols, ",") {
		t.Fatalf("v_field_provenance columns = %v, want %v", gotCols, wantCols)
	}

	// Plan must use the mat PK (with seqscan disabled for tiny fixture) and no WindowAgg.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatalf("set enable_seqscan: %v", err)
	}
	var plan string
	planRows, err := tx.Query(ctx, `EXPLAIN (COSTS OFF) SELECT * FROM public.v_field_provenance WHERE kind='npc' AND entity_id='100' AND property='name'`)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	for planRows.Next() {
		var line string
		if err := planRows.Scan(&line); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		plan += line + "\n"
	}
	planRows.Close()
	if err := planRows.Err(); err != nil {
		t.Fatalf("plan rows err: %v", err)
	}
	if !strings.Contains(plan, "Index Scan") || !strings.Contains(plan, "field_provenance_mat") || strings.Contains(plan, "WindowAgg") || strings.Contains(plan, "Seq Scan") {
		t.Fatalf("point lookup plan must use mat index scan without WindowAgg or Seq Scan:\n%s", plan)
	}
}

func assertProvenanceEquivalent(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var matOnly, legacyOnly, matN, legacyN int64
	err := pool.QueryRow(ctx, `
WITH legacy AS (`+legacyWindowViewSQL+`),
mat AS (SELECT `+expectedProvViewCols+` FROM public.field_provenance_mat)
SELECT
  (SELECT count(*) FROM ((SELECT * FROM mat EXCEPT SELECT * FROM legacy)) a),
  (SELECT count(*) FROM ((SELECT * FROM legacy EXCEPT SELECT * FROM mat)) b),
  (SELECT count(*) FROM mat),
  (SELECT count(*) FROM legacy)`).Scan(&matOnly, &legacyOnly, &matN, &legacyN)
	if err != nil {
		t.Fatalf("equivalence query: %v", err)
	}
	if matOnly != 0 || legacyOnly != 0 || matN != legacyN {
		t.Fatalf("mat vs legacy mismatch: mat_only=%d legacy_only=%d mat_n=%d legacy_n=%d", matOnly, legacyOnly, matN, legacyN)
	}

	// View itself must equal legacy window query too.
	var viewOnly, legOnly int64
	err = pool.QueryRow(ctx, `
WITH legacy AS (`+legacyWindowViewSQL+`),
vw AS (SELECT `+expectedProvViewCols+` FROM public.v_field_provenance)
SELECT
  (SELECT count(*) FROM ((SELECT * FROM vw EXCEPT SELECT * FROM legacy)) a),
  (SELECT count(*) FROM ((SELECT * FROM legacy EXCEPT SELECT * FROM vw)) b)`).Scan(&viewOnly, &legOnly)
	if err != nil || viewOnly != 0 || legOnly != 0 {
		t.Fatalf("view vs legacy mismatch: view_only=%d leg_only=%d err=%v", viewOnly, legOnly, err)
	}
}
