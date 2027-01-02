package records

import (
	"context"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func TestSpellTokenPGSidecar(t *testing.T) {
	dsn := os.Getenv("SPELL_BASE_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("SPELL_BASE_TEST_PG_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	prev := platform.DefaultPool()
	platform.SetDefaultPool(pool)
	t.Cleanup(func() { platform.SetDefaultPool(prev); pool.Close() })

	rows, err := pool.Query(ctx, `SELECT spell_id FROM public.pg_spell_effect_base WHERE origin_key = $1 GROUP BY spell_id ORDER BY spell_id LIMIT 50`, spellTokenOriginKey)
	if err != nil {
		t.Fatalf("list spell ids: %v", err)
	}
	var ids []int64
	for rows.Next() {
		var sid int64
		if err := rows.Scan(&sid); err != nil {
			rows.Close()
			t.Fatalf("scan spell id: %v", err)
		}
		ids = append(ids, sid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("list spell ids: %v", err)
	}
	seen := map[int64]bool{}
	var uniq []int64
	for _, sid := range ids {
		if !seen[sid] {
			seen[sid] = true
			uniq = append(uniq, sid)
		}
	}
	for _, sid := range []int64{116, 205} {
		if !seen[sid] {
			uniq = append(uniq, sid)
			seen[sid] = true
		}
	}
	if len(uniq) == 0 {
		t.Fatalf("no spell ids found in pg_spell_effect_base")
	}
	for _, sid := range uniq {
		idStr := strconv.FormatInt(sid, 10)
		in := SpellTokenInputForID(idStr)
		if len(in.Effects) == 0 {
			t.Fatalf("spell %d: SpellTokenInputForID returned no effects", sid)
		}
		erows, err := pool.Query(ctx, `SELECT effect_index, base_points, variance, scaling_class, effect_aura_period_ms FROM public.pg_spell_effect_base WHERE origin_key = $1 AND spell_id = $2 ORDER BY id`, spellTokenOriginKey, sid)
		if err != nil {
			t.Fatalf("spell %d: effects query: %v", sid, err)
		}
		type wantRow struct {
			idx      int64
			base     *float64
			variance *float64
			scaling  int64
			period   int64
		}
		var wants []wantRow
		for erows.Next() {
			var w wantRow
			if err := erows.Scan(&w.idx, &w.base, &w.variance, &w.scaling, &w.period); err != nil {
				erows.Close()
				t.Fatalf("spell %d: scan effect: %v", sid, err)
			}
			wants = append(wants, w)
		}
		erows.Close()
		if err := erows.Err(); err != nil {
			t.Fatalf("spell %d: effects rows: %v", sid, err)
		}
		if len(in.Effects) != len(wants) {
			t.Fatalf("spell %d: len(Effects)=%d want %d", sid, len(in.Effects), len(wants))
		}
		for i, w := range wants {
			got := in.Effects[i]
			if got.EffectIndex != int(w.idx) {
				t.Errorf("spell %d effect %d: EffectIndex=%d want %d", sid, i, got.EffectIndex, w.idx)
			}
			if got.ScalingClass != int(w.scaling) {
				t.Errorf("spell %d effect %d: ScalingClass=%d want %d", sid, i, got.ScalingClass, w.scaling)
			}
			wantBase, wantHas := 0.0, w.base != nil
			if w.base != nil {
				wantBase = *w.base
			}
			if got.BasePoints != wantBase || got.HasValue != wantHas {
				t.Errorf("spell %d effect %d: BasePoints=%v HasValue=%v want %v/%v", sid, i, got.BasePoints, got.HasValue, wantBase, wantHas)
			}
			wantVar, wantHasVar := 0.0, w.variance != nil
			if w.variance != nil {
				wantVar = *w.variance
			}
			if got.Variance != wantVar || got.HasVariance != wantHasVar {
				t.Errorf("spell %d effect %d: Variance=%v HasVariance=%v want %v/%v", sid, i, got.Variance, got.HasVariance, wantVar, wantHasVar)
			}
			if got.AuraPeriodMS != w.period {
				t.Errorf("spell %d effect %d: AuraPeriodMS=%d want %d", sid, i, got.AuraPeriodMS, w.period)
			}
		}
		viaPool := SpellTokenInputForPool(ctx, pool, idStr)
		if !reflect.DeepEqual(viaPool, in) {
			t.Errorf("spell %d: SpellTokenInputForPool != SpellTokenInputForID: %+v vs %+v", sid, viaPool, in)
		}
	}
}
