package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/urfave/cli/v3"
	_ "modernc.org/sqlite"
)

// Pinned client SQLite for build 1.60.1.71619.
const pinnedClientSQLiteSHA256 = "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad"

const clientDB2License = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"

// This file is the ONLY file in cmd/notthott allowed to open the client
// SQLite export. It is the offline snapshot step: it copies pinned DB2
// dictionary rows into Vault source_records in PG. Cookbook recipes
// (internal/cookbook) never touch this file; they run pure PG-to-PG.

type vaultRecord struct {
	Kind    string
	Key     string
	Payload map[string]any
}

type dictOrigin struct {
	OriginKey     string
	Name          string
	TableDesc     string
	Records       []vaultRecord
	RecordCounts  map[string]int
	Total         int
	AlreadyExists bool
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func nullStr(s sql.NullString) string {
	if !s.Valid {
		return ""
	}
	return s.String
}

func readClientDicts(db *sql.DB) ([]dictOrigin, error) {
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

	petFood, err := read(`SELECT ID, Name_lang FROM ItemPetFood ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_item_pet_food", Key: strconv.FormatInt(id, 10),
			Payload: map[string]any{"id": id, "name": nullStr(name)}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read ItemPetFood: %w", err)
	}
	maps, err := read(`SELECT ID, MapName_lang FROM Map ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_map", Key: strconv.FormatInt(id, 10),
			Payload: map[string]any{"id": id, "name": nullStr(name)}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read Map: %w", err)
	}
	skillLines, err := read(`SELECT ID, DisplayName_lang FROM SkillLine ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_skill_line", Key: strconv.FormatInt(id, 10),
			Payload: map[string]any{"id": id, "name": nullStr(name)}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read SkillLine: %w", err)
	}
	mountTypes, err := read(`SELECT ID, Capability_0, Capability_1 FROM MountType ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id, c0, c1 int64
		if err := rows.Scan(&id, &c0, &c1); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_mount_type", Key: strconv.FormatInt(id, 10),
			Payload: map[string]any{"id": id, "cap0": c0, "cap1": c1}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read MountType: %w", err)
	}
	caps, err := read(`SELECT ID, ModSpellAuraID, ReqSpellAuraID FROM MountCapability ORDER BY ID`, func(rows *sql.Rows) (vaultRecord, error) {
		var id, mod, req int64
		if err := rows.Scan(&id, &mod, &req); err != nil {
			return vaultRecord{}, err
		}
		return vaultRecord{Kind: "db2_mount_capability", Key: strconv.FormatInt(id, 10),
			Payload: map[string]any{"id": id, "mod_spell_aura_id": mod, "req_spell_aura_id": req}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read MountCapability: %w", err)
	}
	effects, err := read(`SELECT SpellID, EffectIndex, EffectBasePointsF FROM SpellEffect
		WHERE Effect = 6 AND EffectAura = 32 AND SpellID IN (
			SELECT ModSpellAuraID FROM MountCapability WHERE ModSpellAuraID > 0
			UNION SELECT ReqSpellAuraID FROM MountCapability WHERE ReqSpellAuraID > 0)
		ORDER BY SpellID, EffectIndex`, func(rows *sql.Rows) (vaultRecord, error) {
		var spellID, idx int64
		var pts sql.NullFloat64
		if err := rows.Scan(&spellID, &idx, &pts); err != nil {
			return vaultRecord{}, err
		}
		points := 0.0
		if pts.Valid {
			points = pts.Float64
		}
		return vaultRecord{Kind: "db2_mount_speed_spell_effect",
			Key:     strconv.FormatInt(spellID, 10) + ":" + strconv.FormatInt(idx, 10),
			Payload: map[string]any{"spell_id": spellID, "effect_index": idx, "effect_aura": int64(32), "effect_base_points_f": points}}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read SpellEffect: %w", err)
	}

	mk := func(originKey, name, tableDesc string, recs ...[]vaultRecord) dictOrigin {
		o := dictOrigin{OriginKey: originKey, Name: name, TableDesc: tableDesc, RecordCounts: map[string]int{}}
		for _, group := range recs {
			for _, r := range group {
				o.Records = append(o.Records, r)
				o.RecordCounts[r.Kind]++
				o.Total++
			}
		}
		return o
	}
	return []dictOrigin{
		mk("client-db2-item-pet-food", "Client DB2 ItemPetFood", "ItemPetFood", petFood),
		mk("client-db2-map", "Client DB2 Map names", "Map", maps),
		mk("client-db2-skill-line", "Client DB2 SkillLine names", "SkillLine", skillLines),
		mk("client-db2-mount-speed", "Client DB2 MountType speeds", "MountType + MountCapability + SpellEffect", mountTypes, caps, effects),
	}, nil
}

// registerOrigin registers a missing source_registry origin by copying the
// client_verified license/attribution basis from the existing
// client-db2-item-trigger row. On a fresh database with no trigger row it
// falls back to the same literal Blizzard client-data license text that
// trigger row carries, so the offline snapshot step also works standalone.
func registerOrigin(ctx context.Context, tx pgx.Tx, o dictOrigin) error {
	attribution := fmt.Sprintf("In-house extracted client DB2 rows (%s), pinned to client build 1.60.1.71619.", o.TableDesc)
	tag, err := tx.Exec(ctx, `
		INSERT INTO public.source_registry
			(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
		SELECT $1, origin_family, $2, license_spdx, $3, repo_url, trust_tier, notes
		  FROM public.source_registry
		 WHERE origin_key = 'client-db2-item-trigger'
		ON CONFLICT (origin_key) DO NOTHING`, o.OriginKey, o.Name, attribution)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.source_registry WHERE origin_key = $1)`, o.OriginKey).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO public.source_registry
			(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
		VALUES ($1, 'client-db2', $2, $3, $4, '', 'client_verified', '')
		ON CONFLICT (origin_key) DO NOTHING`,
		o.OriginKey, o.Name, clientDB2License, attribution)
	return err
}

func ingestOrigin(ctx context.Context, pool *pgxpool.Pool, o dictOrigin, filePath, fileSHA, targetBuild string) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if err := registerOrigin(ctx, tx, o); err != nil {
		return 0, fmt.Errorf("register origin %s: %w", o.OriginKey, err)
	}
	var snapshotID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO public.source_snapshots
			(origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count)
		VALUES ($1, '', $2, $3, $4, 'dict-v1', $5)
		ON CONFLICT (origin_key, file_path, file_sha256)
		DO UPDATE SET row_count = EXCLUDED.row_count
		RETURNING snapshot_id`,
		o.OriginKey, targetBuild, filePath, fileSHA, int64(o.Total)).Scan(&snapshotID)
	if err != nil {
		return 0, fmt.Errorf("upsert snapshot %s: %w", o.OriginKey, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id = $1`, snapshotID); err != nil {
		return 0, fmt.Errorf("clear source_records snapshot %d: %w", snapshotID, err)
	}
	for _, rec := range o.Records {
		raw, err := json.Marshal(rec.Payload)
		if err != nil {
			return 0, err
		}
		sum := sha256.Sum256(raw)
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256)
			VALUES ($1, $2, $3, $4::jsonb, $5)`,
			snapshotID, rec.Kind, rec.Key, string(raw), hex.EncodeToString(sum[:])); err != nil {
			return 0, fmt.Errorf("insert record %s/%s: %w", rec.Kind, rec.Key, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return snapshotID, nil
}

func cookbookIngestCommand() *cli.Command {
	return &cli.Command{
		Name:  "ingest-client-dicts",
		Usage: "Snapshot pinned client DB2 dictionaries into Vault source_records (dry-run unless --apply)",
		Flags: []cli.Flag{
			dsnFlag(),
			&cli.StringFlag{Name: "client-sqlite", Value: "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite", Usage: "Pinned client DB2 extraction SQLite (read-only)"},
			&cli.StringFlag{Name: "target-build", Value: "1.60.1.71619", Usage: "Client build recorded on snapshots"},
			&cli.BoolFlag{Name: "apply", Usage: "Write Vault rows to PostgreSQL (without --apply, only reads and reports)"},
			&cli.BoolFlag{Name: "allow-unpinned", Usage: "Allow a client SQLite whose SHA-256 is not the pinned prod value (small test fixtures only)"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			path := cmd.String("client-sqlite")
			sha, err := fileSHA256(path)
			if err != nil {
				return fmt.Errorf("hash client sqlite: %w", err)
			}
			if !cmd.Bool("allow-unpinned") && !strings.EqualFold(sha, pinnedClientSQLiteSHA256) {
				return fmt.Errorf("client sqlite sha256 %s does not match pinned %s (use --allow-unpinned only for test fixtures)", sha, pinnedClientSQLiteSHA256)
			}
			db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
			if err != nil {
				return err
			}
			defer db.Close()
			origins, err := readClientDicts(db)
			if err != nil {
				return err
			}
			type originSummary struct {
				OriginKey    string         `json:"origin_key"`
				SnapshotID   int64          `json:"snapshot_id,omitempty"`
				Total        int            `json:"total"`
				RecordCounts map[string]int `json:"record_counts"`
			}
			summary := map[string]any{
				"client_sqlite": path,
				"file_sha256":   sha,
				"target_build":  cmd.String("target-build"),
				"applied":       cmd.Bool("apply"),
				"origins":       []originSummary{},
			}
			if !cmd.Bool("apply") {
				out := make([]originSummary, 0, len(origins))
				for _, o := range origins {
					out = append(out, originSummary{OriginKey: o.OriginKey, Total: o.Total, RecordCounts: o.RecordCounts})
				}
				summary["origins"] = out
				return dumpJSON(summary)
			}
			pool, err := openPool(ctx, cmd.String("dsn"))
			if err != nil {
				return err
			}
			defer pool.Close()
			out := make([]originSummary, 0, len(origins))
			for _, o := range origins {
				snapshotID, err := ingestOrigin(ctx, pool, o, path, sha, cmd.String("target-build"))
				if err != nil {
					return fmt.Errorf("ingest %s: %w", o.OriginKey, err)
				}
				out = append(out, originSummary{OriginKey: o.OriginKey, SnapshotID: snapshotID, Total: o.Total, RecordCounts: o.RecordCounts})
			}
			summary["origins"] = out
			return dumpJSON(summary)
		},
	}
}
