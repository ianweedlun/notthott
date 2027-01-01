package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/pgsidecar"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/urfave/cli/v3"
)

type wave2Origin struct {
	OriginKey   string
	Name        string
	ClientBuild string
	FilePath    string
	FileSHA     string
	Records     []vaultRecord
	Counts      map[string]int
}

// nullable helpers for ingest payloads (nil becomes JSON null).
func nzInt(v sql.NullInt64) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}
func nzFloat(v sql.NullFloat64) any {
	if !v.Valid {
		return nil
	}
	return v.Float64
}
func intOr0(v sql.NullInt64) int64 {
	if !v.Valid {
		return 0
	}
	return v.Int64
}

func readWave2Forever(db *sql.DB) ([]wave2Origin, error) {
	read := func(query string, scan func(rows *sql.Rows) (vaultRecord, error)) ([]vaultRecord, error) {
		rows, err := db.Query(query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []vaultRecord
		for rows.Next() {
			rec, err := scan(rows)
			if err != nil {
				return nil, err
			}
			out = append(out, rec)
		}
		return out, rows.Err()
	}
	var err error
	_ = err
	sco, err := read(`SELECT ID, SpellID, SpellClassSet, SpellClassMask_0, SpellClassMask_1, SpellClassMask_2, SpellClassMask_3 FROM SpellClassOptions ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id, spellID, set, m0, m1, m2, m3 sql.NullInt64
		if err := rows.Scan(&id, &spellID, &set, &m0, &m1, &m2, &m3); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_spell_class_options", Key: strconv.FormatInt(intOr0(id), 10),
			Payload: map[string]any{"id": intOr0(id), "spell_id": intOr0(spellID), "spell_class_set": intOr0(set), "mask_0": intOr0(m0), "mask_1": intOr0(m1), "mask_2": intOr0(m2), "mask_3": intOr0(m3)}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read SpellClassOptions: %w", err)
	}
	levels, err := read(`SELECT ID, SpellID, SpellLevel, BaseLevel, MaxLevel, DifficultyID FROM SpellLevels ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id, spellID, lvl, base, maxl, diff sql.NullInt64
		if err := rows.Scan(&id, &spellID, &lvl, &base, &maxl, &diff); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_spell_level", Key: strconv.FormatInt(intOr0(id), 10),
			Payload: map[string]any{"id": intOr0(id), "spell_id": intOr0(spellID), "spell_level": intOr0(lvl), "base_level": intOr0(base), "max_level": intOr0(maxl), "difficulty_id": intOr0(diff)}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read SpellLevels: %w", err)
	}
	faction, err := read(`SELECT ID, MinFactionID, MinReputation FROM ItemSparse WHERE MinFactionID > 0 ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id, mf, mr sql.NullInt64
		if err := rows.Scan(&id, &mf, &mr); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_item_sparse_faction", Key: strconv.FormatInt(intOr0(id), 10),
			Payload: map[string]any{"id": intOr0(id), "min_faction_id": intOr0(mf), "min_reputation": intOr0(mr)}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read ItemSparse faction: %w", err)
	}
	rankBase, err := readRankBase(db)
	if err != nil {
		return nil, err
	}
	rankEff, err := read(`SELECT ID, SpellID, EffectIndex, Effect, EffectBasePointsF, Variance, EffectBonusCoefficient FROM SpellEffect WHERE DifficultyID = 0 AND Effect = 2 ORDER BY SpellID, EffectIndex, ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id, spellID, idx, eff sql.NullInt64
		var base, variance, coef sql.NullFloat64
		if err := rows.Scan(&id, &spellID, &idx, &eff, &base, &variance, &coef); err != nil {
			return vaultRecord{}, err
		}
		key := fmt.Sprintf("%d:%d:%d", intOr0(spellID), intOr0(idx), intOr0(id))
		return vaultRecord{Kind: "db2_spell_rank_effect", Key: key,
			Payload: map[string]any{"spell_id": intOr0(spellID), "effect": intOr0(eff), "effect_index": intOr0(idx), "row_id": intOr0(id), "base_val": nzFloat(base), "second_val": nzFloat(variance), "die_sides": nil, "coef": nzFloat(coef)}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read SpellEffect forever: %w", err)
	}
	mk := func(originKey, name string, groups ...[]vaultRecord) wave2Origin {
		o := wave2Origin{OriginKey: originKey, Name: name, ClientBuild: pgsidecar.ClientBuildForever, Counts: map[string]int{}}
		for _, g := range groups {
			for _, r := range g {
				o.Records = append(o.Records, r)
				o.Counts[r.Kind]++
			}
		}
		return o
	}
	return []wave2Origin{
		mk(pgsidecar.OriginSpellClassOptions, "Client DB2 SpellClassOptions sidecar", sco),
		mk(pgsidecar.OriginSpellLevels, "Client DB2 SpellLevels sidecar", levels),
		mk(pgsidecar.OriginItemSparseFaction, "Client DB2 ItemSparse faction sidecar", faction),
		mk(pgsidecar.OriginSpellRankForever, "Client DB2 spell rank (forever) sidecar", rankBase, rankEff),
	}, nil
}

func readRankBase(db *sql.DB) ([]vaultRecord, error) {
	rows, err := db.Query(`SELECT s.ID, COALESCE(n.Name_lang, ''), COALESCE(s.NameSubtext_lang,''), COALESCE(l.SpellLevel, 0) FROM Spell s JOIN SpellName n ON n.ID = s.ID LEFT JOIN SpellLevels l ON l.ID = (SELECT l2.ID FROM SpellLevels l2 WHERE l2.SpellID = s.ID AND l2.DifficultyID = 0 ORDER BY l2.ID LIMIT 1) WHERE s.NameSubtext_lang LIKE 'Rank %' AND EXISTS (SELECT 1 FROM SpellLevels sl WHERE sl.SpellID = s.ID) ORDER BY s.ID`)
	if err != nil {
		return nil, fmt.Errorf("read spell rank base: %w", err)
	}
	defer rows.Close()
	var out []vaultRecord
	for rows.Next() {
		var id, lvl sql.NullInt64
		var name, sub sql.NullString
		if err := rows.Scan(&id, &name, &sub, &lvl); err != nil {
			return nil, err
		}
		out = append(out, vaultRecord{Kind: "db2_spell_rank_base", Key: strconv.FormatInt(intOr0(id), 10),
			Payload: map[string]any{"spell_id": intOr0(id), "name": nullStr(name), "subtext": nullStr(sub), "spell_level": intOr0(lvl)}})
	}
	return out, rows.Err()
}

func readWave2Classic(db *sql.DB) (wave2Origin, error) {
	rankBase, err := readRankBase(db)
	if err != nil {
		return wave2Origin{}, err
	}
	rows, err := db.Query(`SELECT ID, SpellID, EffectIndex, Effect, EffectBasePoints, EffectDieSides, EffectBonusCoefficient FROM SpellEffect WHERE DifficultyID = 0 AND Effect = 2 ORDER BY SpellID, EffectIndex, ID`)
	if err != nil {
		return wave2Origin{}, fmt.Errorf("read SpellEffect classic: %w", err)
	}
	defer rows.Close()
	var eff []vaultRecord
	for rows.Next() {
		var id, spellID, idx, effect, basePts, die sql.NullInt64
		var coef sql.NullFloat64
		if err := rows.Scan(&id, &spellID, &idx, &effect, &basePts, &die, &coef); err != nil {
			return wave2Origin{}, err
		}
		var baseVal any
		if basePts.Valid {
			baseVal = float64(basePts.Int64)
		}
		key := fmt.Sprintf("%d:%d:%d", intOr0(spellID), intOr0(idx), intOr0(id))
		eff = append(eff, vaultRecord{Kind: "db2_spell_rank_effect", Key: key,
			Payload: map[string]any{"spell_id": intOr0(spellID), "effect": intOr0(effect), "effect_index": intOr0(idx), "row_id": intOr0(id), "base_val": baseVal, "second_val": nil, "die_sides": nzInt(die), "coef": nzFloat(coef)}})
	}
	if err := rows.Err(); err != nil {
		return wave2Origin{}, err
	}
	o := wave2Origin{OriginKey: pgsidecar.OriginSpellRankClassic, Name: "Client DB2 spell rank (classic) sidecar", ClientBuild: pgsidecar.ClientBuildClassic, Counts: map[string]int{}}
	for _, r := range append(append([]vaultRecord{}, rankBase...), eff...) {
		o.Records = append(o.Records, r)
		o.Counts[r.Kind]++
	}
	return o, nil
}

func ingestWave2Origin(ctx context.Context, pool *pgxpool.Pool, o wave2Origin) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var snapshotID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count)
		VALUES ($1, '', $2, $3, $4, $5, $6)
		ON CONFLICT (origin_key, file_path, file_sha256) DO UPDATE SET row_count = EXCLUDED.row_count
		RETURNING snapshot_id`,
		o.OriginKey, o.ClientBuild, o.FilePath, o.FileSHA, pgsidecar.ParserVersionWave2, int64(len(o.Records))).Scan(&snapshotID)
	if err != nil {
		return 0, fmt.Errorf("upsert snapshot %s: %w", o.OriginKey, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id = $1`, snapshotID); err != nil {
		return 0, err
	}
	if len(o.Records) > 0 {
		rowsData := make([][]any, 0, len(o.Records))
		for _, rec := range o.Records {
			raw, err := json.Marshal(rec.Payload)
			if err != nil {
				return 0, err
			}
			sum := sha256.Sum256(raw)
			rowsData = append(rowsData, []any{snapshotID, rec.Kind, rec.Key, string(raw), hex.EncodeToString(sum[:])})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "source_records"}, []string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"}, pgx.CopyFromRows(rowsData)); err != nil {
			return 0, fmt.Errorf("copy source_records %s: %w", o.OriginKey, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return snapshotID, nil
}

func wave2IngestCommand() *cli.Command {
	return &cli.Command{
		Name:  "wave2-ingest",
		Usage: "Snapshot Wave 2 DB2 dictionaries into Vault source_records (dry-run unless --apply)",
		Flags: []cli.Flag{
			dsnFlag(),
			&cli.StringFlag{Name: "client-sqlite", Value: "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite", Usage: "Pinned forever client DB2 extraction SQLite (read-only)"},
			&cli.StringFlag{Name: "classic-sqlite", Value: "/home/ian/notthott-data/classicera-1.15.9.71313.sqlite", Usage: "Pinned classic client DB2 extraction SQLite (read-only)"},
			&cli.BoolFlag{Name: "apply", Usage: "Write Vault rows to PostgreSQL (without --apply, only reads and reports)"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			clientPath := cmd.String("client-sqlite")
			classicPath := cmd.String("classic-sqlite")
			clientSHA, err := fileSHA256(clientPath)
			if err != nil {
				return fmt.Errorf("hash client sqlite: %w", err)
			}
			classicSHA, err := fileSHA256(classicPath)
			if err != nil {
				return fmt.Errorf("hash classic sqlite: %w", err)
			}
			dbF, err := sql.Open("sqlite", "file:"+clientPath+"?mode=ro")
			if err != nil {
				return err
			}
			defer dbF.Close()
			forever, err := readWave2Forever(dbF)
			if err != nil {
				return err
			}
			for i := range forever {
				forever[i].FilePath = clientPath
				forever[i].FileSHA = clientSHA
			}
			dbC, err := sql.Open("sqlite", "file:"+classicPath+"?mode=ro")
			if err != nil {
				return err
			}
			defer dbC.Close()
			classic, err := readWave2Classic(dbC)
			if err != nil {
				return err
			}
			classic.FilePath = classicPath
			classic.FileSHA = classicSHA
			origins := append(append([]wave2Origin{}, forever...), classic)

			type originSummary struct {
				OriginKey  string         `json:"origin_key"`
				SnapshotID int64          `json:"snapshot_id,omitempty"`
				RowCount   int            `json:"row_count"`
				FileSHA256 string         `json:"file_sha256"`
				Counts     map[string]int `json:"record_counts"`
			}
			if !cmd.Bool("apply") {
				out := make([]originSummary, 0, len(origins))
				for _, o := range origins {
					out = append(out, originSummary{OriginKey: o.OriginKey, RowCount: len(o.Records), FileSHA256: o.FileSHA, Counts: o.Counts})
				}
				return dumpJSON(map[string]any{"applied": false, "origins": out})
			}
			pool, err := openPool(ctx, cmd.String("dsn"))
			if err != nil {
				return err
			}
			defer pool.Close()
			if err := pgsidecar.EnsureWave2Registry(ctx, pool); err != nil {
				return fmt.Errorf("ensure wave2 registry: %w", err)
			}
			out := make([]originSummary, 0, len(origins))
			for _, o := range origins {
				sid, err := ingestWave2Origin(ctx, pool, o)
				if err != nil {
					return fmt.Errorf("ingest %s: %w", o.OriginKey, err)
				}
				out = append(out, originSummary{OriginKey: o.OriginKey, SnapshotID: sid, RowCount: len(o.Records), FileSHA256: o.FileSHA, Counts: o.Counts})
			}
			return dumpJSON(map[string]any{"applied": true, "origins": out})
		},
	}
}
