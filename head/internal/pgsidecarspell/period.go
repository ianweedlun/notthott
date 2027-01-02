package pgsidecarspell

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

// PeriodOptions controls PopulateEffectAuraPeriod.
type PeriodOptions struct {
	ClientPath string // pinned client SQLite path (default DefaultClientSQLite)
	Apply      bool   // false = read-only dry-run; true = additive column + backfill tx
}

// PeriodResult is the JSON-able summary of a period dry-run or apply run.
type PeriodResult struct {
	Applied           bool  `json:"applied"`
	SidecarRows       int64 `json:"sidecar_rows"`
	MatchedRows       int64 `json:"matched_rows"`
	UnmatchedRows     int64 `json:"unmatched_rows"`
	NonzeroPeriodRows int64 `json:"nonzero_period_rows"`
	UpdatedRows       int64 `json:"updated_rows"`
}

type periodPair struct {
	spellID     int64
	effectIndex int64
}

type periodRow struct {
	spellID     int64
	effectIndex int64
	periodMS    int64
}

// periodMapFromRows builds (SpellID, EffectIndex) -> EffectAuraPeriod for
// DifficultyID=0 rows. Identical duplicate pairs dedupe to one entry; any
// conflicting period for the same pair fails closed with an error (never
// guesses).
func periodMapFromRows(rows []periodRow) (map[periodPair]int64, error) {
	out := make(map[periodPair]int64, len(rows))
	for _, r := range rows {
		k := periodPair{spellID: r.spellID, effectIndex: r.effectIndex}
		if prev, ok := out[k]; ok && prev != r.periodMS {
			return nil, fmt.Errorf("conflicting EffectAuraPeriod for SpellID=%d EffectIndex=%d (%d vs %d)",
				r.spellID, r.effectIndex, prev, r.periodMS)
		}
		out[k] = r.periodMS
	}
	return out, nil
}

// summarizePeriodMatches counts sidecar (spell_id, effect_index) pairs that
// match a client period entry and how many matched rows carry a nonzero period.
// Pure function: no DB access or writes.
func summarizePeriodMatches(periods map[periodPair]int64, sidecar []periodPair) (matched, unmatched, nonzero int64) {
	for _, k := range sidecar {
		p, ok := periods[k]
		if !ok {
			unmatched++
			continue
		}
		matched++
		if p != 0 {
			nonzero++
		}
	}
	return matched, unmatched, nonzero
}

func readClientEffectAuraPeriods(ctx context.Context, clientPath string) (map[periodPair]int64, error) {
	db, err := sql.Open("sqlite", "file:"+clientPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client sqlite read-only: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	rows, err := db.QueryContext(ctx, `SELECT SpellID, EffectIndex, EffectAuraPeriod FROM SpellEffect WHERE DifficultyID = 0`)
	if err != nil {
		return nil, fmt.Errorf("query SpellEffect EffectAuraPeriod: %w", err)
	}
	var raw []periodRow
	for rows.Next() {
		var r periodRow
		if err := rows.Scan(&r.spellID, &r.effectIndex, &r.periodMS); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan SpellEffect EffectAuraPeriod: %w", err)
		}
		raw = append(raw, r)
	}
	iterErr := rows.Err()
	rows.Close()
	if iterErr != nil {
		return nil, fmt.Errorf("iterate SpellEffect EffectAuraPeriod: %w", iterErr)
	}
	periods, err := periodMapFromRows(raw)
	if err != nil {
		return nil, err
	}
	return periods, nil
}

type periodPairQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// readSidecarPeriodPairs deliberately selects only (spell_id, effect_index) so
// dry-run works before effect_aura_period_ms exists on the target database.
func readSidecarPeriodPairs(ctx context.Context, q periodPairQuerier) ([]periodPair, error) {
	rows, err := q.Query(ctx, `SELECT spell_id, effect_index FROM public.pg_spell_effect_base WHERE origin_key = $1`, OriginKey)
	if err != nil {
		return nil, fmt.Errorf("query pg_spell_effect_base pairs: %w", err)
	}
	defer rows.Close()
	var out []periodPair
	for rows.Next() {
		var p periodPair
		if err := rows.Scan(&p.spellID, &p.effectIndex); err != nil {
			return nil, fmt.Errorf("scan pg_spell_effect_base pair: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pg_spell_effect_base pairs: %w", err)
	}
	return out, nil
}

const periodUpdateBatchSize = 1000

// PopulateEffectAuraPeriod populates public.pg_spell_effect_base.effect_aura_period_ms
// from pinned client SQLite SpellEffect.EffectAuraPeriod (DifficultyID=0),
// keyed by (spell_id, effect_index) where spell_id = SpellID and effect_index =
// EffectIndex.
//
// It never writes to Vault raw rows or any canonical core tables. Without
// Apply it runs a single read-only SELECT on (spell_id, effect_index) and
// performs zero PG writes (safe before the column exists). With Apply it runs
// inside ONE transaction: ALTER TABLE ... ADD COLUMN IF NOT EXISTS (DEFAULT 0),
// batched UPDATEs of every matched sidecar row, and commits ONLY when
// unmatched_rows == 0 and updated_rows == sidecar_rows — otherwise it rolls
// back completely. Conflicting duplicate client periods fail before touching PG.
func PopulateEffectAuraPeriod(ctx context.Context, pool *pgxpool.Pool, opts PeriodOptions) (PeriodResult, error) {
	clientPath := opts.ClientPath
	if clientPath == "" {
		clientPath = DefaultClientSQLite
	}
	periods, err := readClientEffectAuraPeriods(ctx, clientPath)
	if err != nil {
		return PeriodResult{}, fmt.Errorf("client EffectAuraPeriod: %w", err)
	}
	if pool == nil {
		return PeriodResult{}, fmt.Errorf("period populate requires a PG pool")
	}

	if !opts.Apply {
		sidecar, err := readSidecarPeriodPairs(ctx, pool)
		if err != nil {
			return PeriodResult{}, err
		}
		matched, unmatched, nonzero := summarizePeriodMatches(periods, sidecar)
		return PeriodResult{
			Applied:           false,
			SidecarRows:       int64(len(sidecar)),
			MatchedRows:       matched,
			UnmatchedRows:     unmatched,
			NonzeroPeriodRows: nonzero,
		}, nil
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return PeriodResult{}, fmt.Errorf("begin period tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `ALTER TABLE public.pg_spell_effect_base ADD COLUMN IF NOT EXISTS effect_aura_period_ms BIGINT NOT NULL DEFAULT 0`); err != nil {
		return PeriodResult{}, fmt.Errorf("ensure effect_aura_period_ms column: %w", err)
	}
	sidecar, err := readSidecarPeriodPairs(ctx, tx)
	if err != nil {
		return PeriodResult{}, err
	}
	matched, unmatched, nonzero := summarizePeriodMatches(periods, sidecar)
	res := PeriodResult{
		Applied:           false,
		SidecarRows:       int64(len(sidecar)),
		MatchedRows:       matched,
		UnmatchedRows:     unmatched,
		NonzeroPeriodRows: nonzero,
	}

	for start := 0; start < len(sidecar); start += periodUpdateBatchSize {
		end := start + periodUpdateBatchSize
		if end > len(sidecar) {
			end = len(sidecar)
		}
		batch := &pgx.Batch{}
		queued := 0
		for _, sp := range sidecar[start:end] {
			p, ok := periods[periodPair{spellID: sp.spellID, effectIndex: sp.effectIndex}]
			if !ok {
				continue
			}
			batch.Queue(`UPDATE public.pg_spell_effect_base SET effect_aura_period_ms = $1 WHERE origin_key = $2 AND spell_id = $3 AND effect_index = $4`,
				p, OriginKey, sp.spellID, sp.effectIndex)
			queued++
		}
		if queued == 0 {
			continue
		}
		br := tx.SendBatch(ctx, batch)
		for i := 0; i < queued; i++ {
			tag, err := br.Exec()
			if err != nil {
				_ = br.Close()
				return res, fmt.Errorf("batch update effect_aura_period_ms: %w", err)
			}
			res.UpdatedRows += tag.RowsAffected()
		}
		if err := br.Close(); err != nil {
			return res, fmt.Errorf("close period batch: %w", err)
		}
	}

	if unmatched != 0 || res.UpdatedRows != res.SidecarRows {
		_ = tx.Rollback(ctx)
		return res, fmt.Errorf("period backfill row mismatch (rolled back): updated_rows=%d sidecar_rows=%d unmatched_rows=%d",
			res.UpdatedRows, res.SidecarRows, unmatched)
	}
	if err := tx.Commit(ctx); err != nil {
		return res, fmt.Errorf("commit period backfill: %w", err)
	}
	res.Applied = true
	return res, nil
}
