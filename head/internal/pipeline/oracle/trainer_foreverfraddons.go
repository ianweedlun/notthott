package oracle

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

// Independent per-NPC trainer-service layer, rules v1.6.1.
//
// Source: foreverfraddons/forever-db pinned commit
// 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381 (slice_build 2026-12-29,
// target_client_build 1.60.1.71542 — never claim 71619 for this layer).
//
// The sqlite kv table stores `trainer` rows whose "s" map keys are
// TRAINER-SPELL ids, NOT learned spell ids (upstream README rule). Decode each
// s key through `tspell[<s_key>].learn` to the learned spell id; tuple
// `[cost_copper, needed_skill, needed_skill_value, needed_level]`.
const (
	DefaultForeverFraddonsDB = "/home/ian/notthott-data/foreverfraddons-4d1999f.sqlite"

	ForeverFraddonsSHA256 = "03146a90c9259b1ea8988f79e495963dd3d54538bfc51bc0df2fc24d09b909dd"

	trainerExactLayer              = "annot:foreverfraddons"
	trainerExactBuild              = "1.60.1.71542"
	trainerExactSliceBuild         = "2026-12-29"
	trainerExactSourceCommit       = "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"
	trainerExactManifestDataHash   = "6917e7d13e4248ed"
	trainerExactProvenanceTemplate = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29"
)

// foreverTrainerRefRow is one per-NPC row in the foreverfraddons trainer layer.
type foreverTrainerRefRow struct {
	NPCID      int64
	CostCopper *int64
	Level      *int64
	SrcBadge   string
}

// foreverTrainerDoc is the decoded foreverfraddons trainer layer keyed by the
// learned spell id (NOT the raw trainer-spell key).
type foreverTrainerDoc struct {
	Spells              map[int64][]foreverTrainerRefRow
	SkippedLearnTargets int
	TotalTrainerRows    int
	TotalSpells         int
	SourceBuild         string
	SliceBuild          string
	Attribution         string
}

type foreverTrainerRowJSON struct {
	S        map[string][]int64 `json:"s"`
	SrcBadge string             `json:"src_badge"`
}

type foreverTrainerSpellJSON struct {
	Learn    int64  `json:"learn"`
	SrcBadge string `json:"src_badge"`
}

func fileSHA256Hex(path string) (string, error) {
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

func loadHeldSpellNameIDs(clientDBPath string) (map[int64]bool, error) {
	if clientDBPath == "" {
		clientDBPath = client.DefaultClientDB
	}
	db, err := sql.Open("sqlite", "file:"+clientDBPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db %s: %w", clientDBPath, err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT ID FROM SpellName`)
	if err != nil {
		return nil, fmt.Errorf("query client SpellName: %w", err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if id > 0 {
			out[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// openPinnedForeverFraddons verifies the pinned slice sqlite (sha256 + in-file
// import_meta commit/manifest hash) and returns a read-only handle. Every
// foreverfraddons layer (trainers, vend, start) reads through this single
// verified handle so no unpinned second sqlite path can be opened.
func openPinnedForeverFraddons(dbPath string) (*sql.DB, error) {
	if dbPath == "" {
		dbPath = DefaultForeverFraddonsDB
	}
	info, err := os.Stat(dbPath)
	if err != nil {
		return nil, fmt.Errorf("foreverfraddons trainer db %s: %w", dbPath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("foreverfraddons trainer db %s is a directory", dbPath)
	}
	sha, err := fileSHA256Hex(dbPath)
	if err != nil {
		return nil, fmt.Errorf("hash foreverfraddons trainer db %s: %w", dbPath, err)
	}
	if sha != ForeverFraddonsSHA256 {
		return nil, fmt.Errorf("foreverfraddons trainer db %s sha256 = %s, want pinned %s", dbPath, sha, ForeverFraddonsSHA256)
	}

	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open foreverfraddons trainer db %s: %w", dbPath, err)
	}

	// Cross-check the in-file provenance against the pinned commit/manifest so
	// a different file with a colliding hash can never slip through silently.
	meta := map[string]string{}
	mrows, err := db.Query(`SELECT key, value FROM import_meta`)
	if err == nil {
		for mrows.Next() {
			var k, v sql.NullString
			if serr := mrows.Scan(&k, &v); serr == nil && k.Valid {
				meta[k.String] = strings.TrimSpace(v.String)
			}
		}
		_ = mrows.Close()
	}
	if meta["pinned_commit"] != "" && meta["pinned_commit"] != trainerExactSourceCommit {
		_ = db.Close()
		return nil, fmt.Errorf("foreverfraddons trainer db pinned_commit = %q, want %q", meta["pinned_commit"], trainerExactSourceCommit)
	}
	if meta["manifest_data_hash"] != "" && meta["manifest_data_hash"] != trainerExactManifestDataHash {
		_ = db.Close()
		return nil, fmt.Errorf("foreverfraddons trainer db manifest_data_hash = %q, want %q", meta["manifest_data_hash"], trainerExactManifestDataHash)
	}
	return db, nil
}

func loadForeverFraddonsTrainers(dbPath, clientDBPath string) (*foreverTrainerDoc, error) {
	db, err := openPinnedForeverFraddons(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return decodeForeverFraddonsTrainers(db, clientDBPath)
}

func decodeForeverFraddonsTrainers(db *sql.DB, clientDBPath string) (*foreverTrainerDoc, error) {
	heldSpells, err := loadHeldSpellNameIDs(clientDBPath)
	if err != nil {
		return nil, err
	}

	// 1) tspell: trainer-spell id -> learned spell id (+ optional src_badge).
	tspell := map[string]foreverTrainerSpellJSON{}
	srows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'tspell'`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons tspell: %w", err)
	}
	for srows.Next() {
		var key, raw string
		if err := srows.Scan(&key, &raw); err != nil {
			srows.Close()
			return nil, err
		}
		var ts foreverTrainerSpellJSON
		if err := json.Unmarshal([]byte(raw), &ts); err != nil {
			srows.Close()
			return nil, fmt.Errorf("decode tspell %s: %w", key, err)
		}
		tspell[strings.TrimSpace(key)] = ts
	}
	if err := srows.Err(); err != nil {
		srows.Close()
		return nil, err
	}
	srows.Close()

	// 2) trainer rows: decode s keys via tspell.learn.
	doc := &foreverTrainerDoc{
		Spells:      map[int64][]foreverTrainerRefRow{},
		SourceBuild: trainerExactBuild,
		SliceBuild:  trainerExactSliceBuild,
	}
	skippedTargets := map[int64]bool{}
	type spNPC struct {
		spell int64
		npc   int64
	}
	seenPair := map[spNPC]bool{}
	trows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'trainer' ORDER BY CAST(entity_key AS INTEGER)`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons trainer: %w", err)
	}
	for trows.Next() {
		var key, raw string
		if err := trows.Scan(&key, &raw); err != nil {
			trows.Close()
			return nil, err
		}
		npcID, err := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if err != nil || npcID <= 0 {
			continue
		}
		doc.TotalTrainerRows++
		var row foreverTrainerRowJSON
		if err := json.Unmarshal([]byte(raw), &row); err != nil {
			trows.Close()
			return nil, fmt.Errorf("decode trainer %s: %w", key, err)
		}
		// Deterministic s-key order (numeric when parseable, else lexical).
		sKeys := make([]string, 0, len(row.S))
		for sk := range row.S {
			sKeys = append(sKeys, sk)
		}
		sort.Slice(sKeys, func(i, j int) bool {
			ai, aerr := strconv.ParseInt(sKeys[i], 10, 64)
			aj, aerr2 := strconv.ParseInt(sKeys[j], 10, 64)
			if aerr == nil && aerr2 == nil {
				if ai != aj {
					return ai < aj
				}
			}
			return sKeys[i] < sKeys[j]
		})
		for _, sk := range sKeys {
			ts, ok := tspell[sk]
			if !ok || ts.Learn <= 0 {
				continue
			}
			learnID := ts.Learn
			if !heldSpells[learnID] {
				skippedTargets[learnID] = true
				continue
			}
			pair := spNPC{spell: learnID, npc: npcID}
			if seenPair[pair] {
				continue
			}
			seenPair[pair] = true
			entry := foreverTrainerRefRow{NPCID: npcID, SrcBadge: row.SrcBadge}
			if entry.SrcBadge == "" {
				entry.SrcBadge = ts.SrcBadge
			}
			tuple := row.S[sk]
			if len(tuple) >= 1 {
				v := tuple[0]
				entry.CostCopper = &v
			}
			if len(tuple) >= 4 {
				v := tuple[3]
				entry.Level = &v
			}
			doc.Spells[learnID] = append(doc.Spells[learnID], entry)
		}
	}
	if err := trows.Err(); err != nil {
		trows.Close()
		return nil, err
	}
	trows.Close()

	for sp := range doc.Spells {
		rows := doc.Spells[sp]
		sort.Slice(rows, func(i, j int) bool { return rows[i].NPCID < rows[j].NPCID })
		doc.Spells[sp] = rows
	}
	doc.SkippedLearnTargets = len(skippedTargets)
	doc.TotalSpells = len(doc.Spells)
	fmt.Fprintf(os.Stderr, "foreverfraddons trainer layer: %d spell targets (%d trainer rows) emitted from %d trainer rows; skipped %d learn targets not held in client SpellName\n",
		doc.TotalSpells, len(seenPair), doc.TotalTrainerRows, doc.SkippedLearnTargets)
	return doc, nil
}
