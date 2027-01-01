package oracle2_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pgsidecaritemteach"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestItemTeachQueriesNilPool(t *testing.T) {
	ctx := context.Background()
	if got, err := oracle2.ItemLearnEdgesForItemPG(ctx, nil, 5); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("edges nil pool = %v %v", got, err)
	}
	if got, err := oracle2.ItemRecipeTeachForItemPG(ctx, nil, 5); err != nil || got != nil {
		t.Fatalf("recipe nil pool = %v %v", got, err)
	}
	if got, err := oracle2.ItemTeachSpellIDsForItemPG(ctx, nil, 5); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("spellids nil pool = %v %v", got, err)
	}
	if _, err := oracle2.RecipeBooksBySpell(ctx, nil, []int64{5}); err != nil {
		t.Fatal(err)
	}
	if oracle2.ItemTeachSidecarsAvailable(ctx, nil) {
		t.Fatal("nil pool must be unavailable")
	}
}

const itemTeachSeed = `
DELETE FROM public.statements WHERE guid LIKE 'itemteach-test:%';
INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build) VALUES
 ('itemteach-test:recipe-a','item','999101','recipe_teaches','{"spell_ids":[300,888100,888100],"count":2,"attribution":"attr","source":"srcA","target_build":"tbA","slice_build":"sl","client_corroboration":"cc"}','normal','annot:foreverfraddons','s','tbA'),
 ('itemteach-test:recipe-b','item','999101','recipe_teaches','{"spell_ids":[888200],"count":1,"attribution":"attr2","source":"srcB","target_build":"tbB","slice_build":"sl2","client_corroboration":"cc2"}','normal','annot:foreverfraddons','s','tbB'),
 ('itemteach-test:recipe-c','item','999102','recipe_teaches','{"spell_ids":[888100],"count":1,"attribution":"attr","source":"srcC","target_build":"tbC","slice_build":"sl","client_corroboration":"cc"}','normal','annot:foreverfraddons','s','tbC'),
 ('itemteach-test:learn-100','spell','888100','learned_from_items','[{"item_id":999101,"required_level":5,"icon_id":11,"item_effect_id":21},{"item_id":999103,"required_level":0,"icon_id":0,"item_effect_id":22}]','normal','client','lsrc','lb'),
 ('itemteach-test:learn-200','spell','888200','learned_from_items','[{"item_id":999101,"required_level":7,"icon_id":12,"item_effect_id":23}]','normal','client','lsrc','lb');
`

func TestItemTeachQueriesPG(t *testing.T) {
	dsn := os.Getenv("ITEM_TEACH_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("ITEM_TEACH_TEST_PG_DSN unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// Serialize PG item-teach tests across packages: Rebuild is global, so
	// parallel package runs against one DB would race each other's sidecars.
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
	if _, err := pool.Exec(ctx, itemTeachSeed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	defer pool.Exec(ctx, `DELETE FROM public.statements WHERE guid LIKE 'itemteach-test:%'`)
	if err := pgsidecaritemteach.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pgsidecaritemteach.Rebuild(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if !oracle2.ItemTeachSidecarsAvailable(ctx, pool) {
		t.Fatal("sidecars should exist")
	}
	rt, err := oracle2.ItemRecipeTeachForItemPG(ctx, pool, 999101)
	if err != nil || rt == nil {
		t.Fatalf("recipe 999101 = %v %v", rt, err)
	}
	if !reflect.DeepEqual(rt.SpellIDs, []int64{888200}) || rt.Source != "srcB" || rt.ItemID != 999101 || rt.Layer != "annot:foreverfraddons" {
		t.Fatalf("recipe 999101 = %+v", rt)
	}
	edges, err := oracle2.ItemLearnEdgesForItemPG(ctx, pool, 999101)
	if err != nil || len(edges) != 2 {
		t.Fatalf("edges 999101 = %v %v", edges, err)
	}
	if edges[0].SpellID != 888100 || edges[0].RequiredLevel != 5 || edges[1].SpellID != 888200 {
		t.Fatalf("edges order = %+v", edges)
	}
	spellIDs, err := oracle2.ItemTeachSpellIDsForItemPG(ctx, pool, 999101)
	if err != nil || !reflect.DeepEqual(spellIDs, []int64{888100, 888200}) {
		t.Fatalf("spellIDs union = %v %v", spellIDs, err)
	}
	itemIDs, err := oracle2.ItemTeachItemIDsForSpellPG(ctx, pool, 888100)
	if err != nil {
		t.Fatal(err)
	}
	found := map[int64]bool{}
	for _, id := range itemIDs {
		found[id] = true
	}
	if !found[999101] || !found[999102] || !found[999103] {
		t.Fatalf("itemIDs for spell 888100 = %v", itemIDs)
	}
	matches, err := oracle2.RecipeBookMatchesForSpellsPG(ctx, pool, []int64{888200, 424242})
	if err != nil {
		t.Fatal(err)
	}
	if len(matches[888200]) != 1 || matches[888200][0].ItemID != 999101 || matches[888200][0].TargetBuild != "tbB" {
		t.Fatalf("matches 888200 = %v", matches[888200])
	}
	if ms, ok := matches[424242]; !ok || ms == nil || len(ms) != 0 {
		t.Fatalf("matches empty spell = %v %v", ms, ok)
	}
	books, err := oracle2.RecipeBooksForSpell(ctx, pool, 888200)
	if err != nil {
		t.Fatal(err)
	}
	has := false
	for _, b := range books {
		if b.ItemID == 999101 && b.Href == "/items/999101" {
			has = true
		}
	}
	if !has {
		t.Fatalf("RecipeBooksForSpell 888200 = %v", books)
	}
}
