// Command itemsetdiffgen computes the deterministic item-set comparison between
// a held live Forever client SQLite export and a Classic Era client SQLite
// export, and writes a text-free JSON artifact for embedding in the Go binary.
//
// Member comparison rule: the non-zero ItemID_* values of each ItemSet row are
// compared as a sorted multiset (slot order and zero/NULL padding slots are
// ignored, so re-slotting identical members is not a content change).
// Bonus comparison rule: sorted (Threshold, SpellID, ChrSpecID) triples per
// ItemSetID, ignoring row ID primary keys and TraitSubTreeID. On both pinned
// exports ChrSpecID is 0 on every row (so the triple comparison is identical to
// comparing (Threshold, SpellID) pairs); if nonzero ChrSpecID rows exist they
// participate in the comparison automatically. Name_lang is compared only to
// compute name_changed and is never written to the output JSON.
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

const (
	statusNewInForever   = "new_in_forever"
	statusChangedClassic = "changed_vs_classic"
	statusUnchanged      = "unchanged"
)

var itemIDColRe = regexp.MustCompile(`^ItemID_([0-9]+)$`)

type setEntry struct {
	ID              int64  `json:"id"`
	Status          string `json:"status"`
	NameChanged     bool   `json:"name_changed"`
	MembersChanged  bool   `json:"members_changed"`
	BonusIDsChanged bool   `json:"bonus_ids_changed"`
}

type counts struct {
	NewInForever     int `json:"new_in_forever"`
	ChangedVsClassic int `json:"changed_vs_classic"`
	Unchanged        int `json:"unchanged"`
	Total            int `json:"total"`
}

type artifact struct {
	SchemaVersion    int        `json:"schema_version"`
	LiveBuild        string     `json:"live_build"`
	EraBuild         string     `json:"era_build"`
	LiveSQLiteSHA256 string     `json:"live_sqlite_sha256"`
	EraSQLiteSHA256  string     `json:"era_sqlite_sha256"`
	Counts           counts     `json:"counts"`
	Sets             []setEntry `json:"sets"`
}

type bonusTriple struct {
	Threshold int64
	SpellID   int64
	ChrSpecID int64
}

type itemSetRow struct {
	Name    string
	Members []int64 // sorted non-zero item IDs (multiset)
}

func sha256File(path string) (string, error) {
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

func openReadOnlySQLite(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA query_only = ON"); err != nil {
		db.Close()
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func tableColumns(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func loadItemSets(db *sql.DB) (map[int64]itemSetRow, error) {
	cols, err := tableColumns(db, "ItemSet")
	if err != nil {
		return nil, err
	}
	type indexedCol struct {
		name string
		idx  int
	}
	var ic []indexedCol
	for _, c := range cols {
		if m := itemIDColRe.FindStringSubmatch(c); m != nil {
			n, _ := strconv.Atoi(m[1])
			ic = append(ic, indexedCol{name: c, idx: n})
		}
	}
	// Numeric suffix order (ItemID_2 before ItemID_10), never lexical string order.
	sort.Slice(ic, func(i, j int) bool { return ic[i].idx < ic[j].idx })
	if len(ic) == 0 {
		return nil, errors.New("ItemSet has no ItemID_<n> columns")
	}
	selCols := make([]string, 0, len(ic)+2)
	selCols = append(selCols, "ID", "Name_lang")
	for _, c := range ic {
		selCols = append(selCols, `"`+c.name+`"`)
	}
	rows, err := db.Query(`SELECT ` + strings.Join(selCols, ", ") + ` FROM ItemSet ORDER BY ID`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]itemSetRow)
	for rows.Next() {
		var id int64
		var name sql.NullString
		vals := make([]sql.NullInt64, len(ic))
		dest := make([]any, 0, len(vals)+2)
		dest = append(dest, &id, &name)
		for i := range vals {
			dest = append(dest, &vals[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		members := make([]int64, 0, len(vals))
		for _, v := range vals {
			if v.Valid && v.Int64 != 0 {
				members = append(members, v.Int64)
			}
		}
		slices.Sort(members) // multiset comparison: ignore slot order, keep duplicates
		out[id] = itemSetRow{Name: name.String, Members: members}
	}
	return out, rows.Err()
}

func loadItemSetSpells(db *sql.DB) (map[int64][]bonusTriple, int, error) {
	cols, err := tableColumns(db, "ItemSetSpell")
	if err != nil {
		return nil, 0, err
	}
	hasChrSpec := false
	for _, c := range cols {
		if c == "ChrSpecID" {
			hasChrSpec = true
			break
		}
	}
	chrExpr := "0"
	if hasChrSpec {
		chrExpr = "COALESCE(ChrSpecID, 0)"
	}
	rows, err := db.Query(`SELECT ItemSetID, Threshold, SpellID, ` + chrExpr + ` FROM ItemSetSpell`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make(map[int64][]bonusTriple)
	nonzeroChr := 0
	for rows.Next() {
		var setID int64
		var t bonusTriple
		if err := rows.Scan(&setID, &t.Threshold, &t.SpellID, &t.ChrSpecID); err != nil {
			return nil, 0, err
		}
		if t.ChrSpecID != 0 {
			nonzeroChr++
		}
		out[setID] = append(out[setID], t)
	}
	for id := range out {
		s := out[id]
		slices.SortFunc(s, func(a, b bonusTriple) int {
			if a.Threshold != b.Threshold {
				return cmpInt64(a.Threshold, b.Threshold)
			}
			if a.SpellID != b.SpellID {
				return cmpInt64(a.SpellID, b.SpellID)
			}
			return cmpInt64(a.ChrSpecID, b.ChrSpecID)
		})
		out[id] = s
	}
	return out, nonzeroChr, rows.Err()
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func buildArtifact(livePath, eraPath, liveBuild, eraBuild string) (artifact, int, int, error) {
	liveSHA, err := sha256File(livePath)
	if err != nil {
		return artifact{}, 0, 0, fmt.Errorf("hash live sqlite: %w", err)
	}
	eraSHA, err := sha256File(eraPath)
	if err != nil {
		return artifact{}, 0, 0, fmt.Errorf("hash era sqlite: %w", err)
	}
	liveDB, err := openReadOnlySQLite(livePath)
	if err != nil {
		return artifact{}, 0, 0, fmt.Errorf("open live sqlite: %w", err)
	}
	defer liveDB.Close()
	eraDB, err := openReadOnlySQLite(eraPath)
	if err != nil {
		return artifact{}, 0, 0, fmt.Errorf("open era sqlite: %w", err)
	}
	defer eraDB.Close()

	liveSets, err := loadItemSets(liveDB)
	if err != nil {
		return artifact{}, 0, 0, err
	}
	eraSets, err := loadItemSets(eraDB)
	if err != nil {
		return artifact{}, 0, 0, err
	}
	liveSpells, liveNZ, err := loadItemSetSpells(liveDB)
	if err != nil {
		return artifact{}, 0, 0, err
	}
	eraSpells, eraNZ, err := loadItemSetSpells(eraDB)
	if err != nil {
		return artifact{}, 0, 0, err
	}

	ids := make([]int64, 0, len(liveSets))
	for id := range liveSets {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	out := artifact{
		SchemaVersion:    1,
		LiveBuild:        liveBuild,
		EraBuild:         eraBuild,
		LiveSQLiteSHA256: liveSHA,
		EraSQLiteSHA256:  eraSHA,
		Sets:             make([]setEntry, 0, len(ids)),
	}
	for _, id := range ids {
		l := liveSets[id]
		e, inEra := eraSets[id]
		entry := setEntry{ID: id, Status: statusNewInForever}
		if inEra {
			entry.NameChanged = l.Name != e.Name
			entry.MembersChanged = !slices.Equal(l.Members, e.Members)
			entry.BonusIDsChanged = !slices.Equal(liveSpells[id], eraSpells[id])
			switch {
			case entry.NameChanged || entry.MembersChanged || entry.BonusIDsChanged:
				entry.Status = statusChangedClassic
				out.Counts.ChangedVsClassic++
			default:
				entry.Status = statusUnchanged
				out.Counts.Unchanged++
			}
		} else {
			out.Counts.NewInForever++
		}
		out.Sets = append(out.Sets, entry)
	}
	out.Counts.Total = len(out.Sets)
	onlyEra := 0
	for id := range eraSets {
		if _, ok := liveSets[id]; !ok {
			onlyEra++
		}
	}
	return out, onlyEra, liveNZ + eraNZ, nil
}

func run(livePath, eraPath, outPath, liveBuild, eraBuild string) error {
	if livePath == "" || eraPath == "" || outPath == "" {
		return errors.New("-live-sqlite, -era-sqlite and -out are all required")
	}
	art, onlyEra, nonzeroChr, err := buildArtifact(livePath, eraPath, liveBuild, eraBuild)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, b, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "itemsetdiffgen: total=%d new_in_forever=%d changed_vs_classic=%d unchanged=%d only_era=%d nonzero_chr_spec_rows=%d member_rule=multiset\n",
		art.Counts.Total, art.Counts.NewInForever, art.Counts.ChangedVsClassic, art.Counts.Unchanged, onlyEra, nonzeroChr)
	return nil
}

func main() {
	livePath := flag.String("live-sqlite", "", "path to held live Forever client SQLite export (opened read-only, required; no default)")
	eraPath := flag.String("era-sqlite", "", "path to held Classic Era client SQLite export (opened read-only, required; no default)")
	outPath := flag.String("out", "", "output path for deterministic embedded JSON artifact (required)")
	liveBuild := flag.String("live-build", "1.60.1.71619", "live Forever build pin label")
	eraBuild := flag.String("era-build", "1.15.9.71313", "Classic Era build pin label")
	flag.Parse()
	if err := run(*livePath, *eraPath, *outPath, *liveBuild, *eraBuild); err != nil {
		fmt.Fprintln(os.Stderr, "itemsetdiffgen:", err)
		os.Exit(1)
	}
}
