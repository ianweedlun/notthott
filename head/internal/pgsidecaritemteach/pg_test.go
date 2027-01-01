package pgsidecaritemteach

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRebuildPGIdempotent(t *testing.T) {
	dsn := os.Getenv("ITEM_TEACH_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("ITEM_TEACH_TEST_PG_DSN unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	lockF, _ := os.OpenFile(filepath.Join(os.TempDir(), "notthott-itemteach-pgtest.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if lockF != nil {
		_ = syscall.Flock(int(lockF.Fd()), syscall.LOCK_EX)
		defer func() {
			_ = syscall.Flock(int(lockF.Fd()), syscall.LOCK_UN)
			lockF.Close()
		}()
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `
DELETE FROM public.statements WHERE guid LIKE 'itemteach-test2:%';
INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build) VALUES
 ('itemteach-test2:a','item','888001','recipe_teaches','{"spell_ids":[5,5,9],"count":2,"attribution":"a","source":"s","target_build":"tb","slice_build":"sl","client_corroboration":"cc"}','normal','annot:foreverfraddons','s','tb'),
 ('itemteach-test2:learn','spell','9','learned_from_items','[{"item_id":888001,"required_level":3,"icon_id":1,"item_effect_id":2}]','normal','client','ls','lb'),
 ('itemteach-test2:bad','item','888002','recipe_teaches','{"spell_ids":[],"count":0}','normal','annot:foreverfraddons','s','tb')
`); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM public.statements WHERE guid LIKE 'itemteach-test2:%'`)
	if err := EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	c1, err := Rebuild(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := Rebuild(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if c1["pg_item_recipe_teach_item"] != c2["pg_item_recipe_teach_item"] || c1["pg_item_recipe_teach_link"] != c2["pg_item_recipe_teach_link"] || c1["pg_spell_learn_edge"] != c2["pg_spell_learn_edge"] {
		t.Fatalf("not idempotent: %v vs %v", c1, c2)
	}
	counts, err := Counts(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range c1 {
		if counts[k] != v {
			t.Fatalf("Counts[%s]=%d rebuild=%d", k, counts[k], v)
		}
	}
	// bad row (0 valid spell ids) must be skipped; deduped spell_ids [5,9]
	var spellIDs []int64
	if err := pool.QueryRow(ctx, `SELECT spell_ids FROM public.pg_item_recipe_teach_item WHERE item_id=888001`).Scan(&spellIDs); err != nil {
		t.Fatal(err)
	}
	if len(spellIDs) != 2 || spellIDs[0] != 5 || spellIDs[1] != 9 {
		t.Fatalf("spell_ids = %v", spellIDs)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_item_recipe_teach_item WHERE item_id=888002`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("bad item present n=%d err=%v", n, err)
	}
}
