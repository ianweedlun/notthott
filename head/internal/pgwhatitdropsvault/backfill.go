package pgwhatitdropsvault

import (
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BackfillStats reports the outcome of an applied backfill.
type BackfillStats struct {
	SnapshotIDs map[string]int64 `json:"snapshot_ids"`
	Inserted    map[string]int64 `json:"inserted"`
	Existing    map[string]int64 `json:"existing_already_present"`
	Total       map[string]int64 `json:"total_source_records"`
	RawRecords  int              `json:"raw_records"`
	FileSHA256  string           `json:"file_sha256"`
}

// PlanStats reports a dry-run: what an apply would insert.
type PlanStats struct {
	SnapshotIDs map[string]int64 `json:"snapshot_ids"`
	WouldInsert map[string]int64 `json:"would_insert"`
	Existing    map[string]int64 `json:"existing_already_present"`
	RawRecords  int              `json:"raw_records"`
	FileSHA256  string           `json:"file_sha256"`
}

type snapshotRow struct {
	id           int64
	origin       string
	sourceCommit string
	fileSHA256   string
	filePath     string
}

// querier is satisfied by both *pgxpool.Pool and pgx.Tx.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func fetchSnapshots(ctx context.Context, q querier, forShare bool) ([]snapshotRow, error) {
	sql := `SELECT snapshot_id, origin_key, source_commit, file_sha256, file_path
		FROM public.source_snapshots WHERE origin_key = ANY($1::text[])
		ORDER BY snapshot_id`
	if forShare {
		sql += " FOR SHARE"
	}
	rows, err := q.Query(ctx, sql, AllOrigins)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []snapshotRow
	for rows.Next() {
		var r snapshotRow
		if err := rows.Scan(&r.id, &r.origin, &r.sourceCommit, &r.fileSHA256, &r.filePath); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// validateSnapshots asserts exactly one row per origin, all sharing one
// pin, equal to expectedHead / digest / joined file path.
func validateSnapshots(rows []snapshotRow, expectedHead, digest string) (map[string]int64, error) {
	if len(rows) != 3 {
		return nil, fmt.Errorf("%w: want exactly 3 source_snapshots rows (one per origin), got %d", ErrSourcePinMismatch, len(rows))
	}
	byOrigin := map[string]int64{}
	for _, r := range rows {
		if _, dup := byOrigin[r.origin]; dup {
			return nil, fmt.Errorf("%w: duplicate snapshot for origin %q", ErrSourcePinMismatch, r.origin)
		}
		byOrigin[r.origin] = r.id
	}
	for _, o := range AllOrigins {
		if _, ok := byOrigin[o]; !ok {
			return nil, fmt.Errorf("%w: missing snapshot for origin %q", ErrSourcePinMismatch, o)
		}
	}
	first := rows[0]
	for _, r := range rows[1:] {
		if r.sourceCommit != first.sourceCommit || r.fileSHA256 != first.fileSHA256 || r.filePath != first.filePath {
			return nil, fmt.Errorf("%w: snapshots disagree on pin (origin %q differs from %q)", ErrSourcePinMismatch, r.origin, first.origin)
		}
	}
	if expectedHead == "" {
		return nil, fmt.Errorf("%w: empty expected repo head", ErrSourcePinMismatch)
	}
	if first.sourceCommit != expectedHead {
		return nil, fmt.Errorf("%w: DB source_commit=%q repo head=%q", ErrSourcePinMismatch, first.sourceCommit, expectedHead)
	}
	if first.fileSHA256 != digest {
		return nil, fmt.Errorf("%w: DB file_sha256=%q computed=%q", ErrSourcePinMismatch, first.fileSHA256, digest)
	}
	if first.filePath != JoinedFilePath() {
		return nil, fmt.Errorf("%w: DB file_path=%q want %q", ErrSourcePinMismatch, first.filePath, JoinedFilePath())
	}
	return byOrigin, nil
}

// ValidateTargetSnapshots is a read-only check that the three snapshots
// share one pin. It writes nothing.
func ValidateTargetSnapshots(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	rows, err := fetchSnapshots(ctx, pool, false)
	if err != nil {
		return nil, err
	}
	if len(rows) != 3 {
		return nil, fmt.Errorf("%w: want exactly 3 source_snapshots rows, got %d", ErrSourcePinMismatch, len(rows))
	}
	byOrigin := map[string]int64{}
	first := rows[0]
	for _, r := range rows {
		if _, dup := byOrigin[r.origin]; dup {
			return nil, fmt.Errorf("%w: duplicate snapshot for origin %q", ErrSourcePinMismatch, r.origin)
		}
		byOrigin[r.origin] = r.id
		if r.sourceCommit != first.sourceCommit || r.fileSHA256 != first.fileSHA256 || r.filePath != first.filePath {
			return nil, fmt.Errorf("%w: snapshots disagree on pin", ErrSourcePinMismatch)
		}
	}
	for _, o := range AllOrigins {
		if _, ok := byOrigin[o]; !ok {
			return nil, fmt.Errorf("%w: missing snapshot for origin %q", ErrSourcePinMismatch, o)
		}
	}
	return byOrigin, nil
}

type encodedRecord struct {
	kind, key, payload, sha string
}

func encodeRecords(recs []RawRecord) []encodedRecord {
	out := make([]encodedRecord, 0, len(recs))
	for _, r := range recs {
		p, s := EncodeRecordPayload(r.Payload)
		out = append(out, encodedRecord{r.Kind, r.Key, p, s})
	}
	return out
}

// checkExisting verifies every pre-existing row for snapshotID is
// byte-identical (payload::text and sha256) to the expected row. Any row
// outside the expected set, or with different content, is an error.
func checkExisting(ctx context.Context, tx pgx.Tx, snapshotID int64, expected map[string]encodedRecord) (int64, error) {
	rows, err := tx.Query(ctx, `SELECT record_kind, record_key, payload::text, sha256
		FROM public.source_records WHERE snapshot_id = $1`, snapshotID)
	if err != nil {
		return 0, err
	}
	type existing struct{ kind, key, payload, sha string }
	var found []existing
	for rows.Next() {
		var e existing
		if err := rows.Scan(&e.kind, &e.key, &e.payload, &e.sha); err != nil {
			rows.Close()
			return 0, err
		}
		found = append(found, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	for _, e := range found {
		exp, ok := expected[e.key]
		if !ok || exp.kind != e.kind {
			return 0, fmt.Errorf("%w: snapshot %d has unexpected existing record %s/%s", ErrConflict, snapshotID, e.kind, e.key)
		}
		if e.sha != exp.sha {
			return 0, fmt.Errorf("%w: snapshot %d record %s sha256 differs", ErrConflict, snapshotID, e.key)
		}
		var norm string
		if err := tx.QueryRow(ctx, `SELECT ($1::jsonb)::text`, exp.payload).Scan(&norm); err != nil {
			return 0, err
		}
		if norm != e.payload {
			return 0, fmt.Errorf("%w: snapshot %d record %s payload differs", ErrConflict, snapshotID, e.key)
		}
	}
	return int64(len(found)), nil
}

func insertMissing(ctx context.Context, tx pgx.Tx, snapshotID int64, enc []encodedRecord) (int64, error) {
	if len(enc) == 0 {
		return 0, nil
	}
	ids := make([]int64, len(enc))
	kinds := make([]string, len(enc))
	keys := make([]string, len(enc))
	payloads := make([]string, len(enc))
	shas := make([]string, len(enc))
	for i, e := range enc {
		ids[i] = snapshotID
		kinds[i] = e.kind
		keys[i] = e.key
		payloads[i] = e.payload
		shas[i] = e.sha
	}
	tag, err := tx.Exec(ctx, `INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256)
		SELECT s, k, key, p::jsonb, h FROM unnest($1::bigint[], $2::text[], $3::text[], $4::text[], $5::text[]) AS t(s, k, key, p, h)
		ON CONFLICT (snapshot_id, record_kind, record_key) DO NOTHING`,
		ids, kinds, keys, payloads, shas)
	if err != nil {
		return 0, fmt.Errorf("insert source_records snapshot %d: %w", snapshotID, err)
	}
	return tag.RowsAffected(), nil
}

// sortedTargets returns target origins ordered by snapshot_id ascending,
// matching the lock order, so concurrent runs cannot deadlock.
func sortedTargets(byOrigin map[string]int64) []string {
	out := append([]string(nil), TargetOrigins...)
	sort.Slice(out, func(i, j int) bool { return byOrigin[out[i]] < byOrigin[out[j]] })
	return out
}

// Plan validates pins inside a FOR SHARE transaction, checks pre-existing
// rows, and reports what an apply would insert. It writes nothing: the
// transaction is always rolled back.
func Plan(ctx context.Context, pool *pgxpool.Pool, files map[string][]byte, expectedRepoHead string) (PlanStats, error) {
	recs, err := ParseRawDropRecords(files)
	if err != nil {
		return PlanStats{}, err
	}
	digest := ComputeFileDigest(files)
	enc := encodeRecords(recs)
	expected := map[string]encodedRecord{}
	for _, e := range enc {
		expected[e.key] = e
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return PlanStats{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // read-only plan; rollback is the point.
	rows, err := fetchSnapshots(ctx, tx, true)
	if err != nil {
		return PlanStats{}, err
	}
	byOrigin, err := validateSnapshots(rows, expectedRepoHead, digest)
	if err != nil {
		return PlanStats{}, err
	}
	stats := PlanStats{
		SnapshotIDs: byOrigin,
		WouldInsert: map[string]int64{},
		Existing:    map[string]int64{},
		RawRecords:  len(recs),
		FileSHA256:  digest,
	}
	for _, origin := range sortedTargets(byOrigin) {
		n, err := checkExisting(ctx, tx, byOrigin[origin], expected)
		if err != nil {
			return PlanStats{}, err
		}
		stats.Existing[origin] = n
		stats.WouldInsert[origin] = int64(len(enc)) - n
	}
	return stats, nil
}

// Backfill appends the raw records to the whatitdrops-drop-tables and
// whatitdrops-early snapshots in one transaction. Validation runs inside
// the transaction under FOR SHARE locks on the three snapshot rows (in
// snapshot_id order). Pre-existing rows must be identical or the whole
// transaction rolls back. The whatitdrops-cmangos snapshot is never
// written. ANALYZE source_records runs after commit (planner stats only).
func Backfill(ctx context.Context, pool *pgxpool.Pool, files map[string][]byte, expectedRepoHead string) (BackfillStats, error) {
	recs, err := ParseRawDropRecords(files)
	if err != nil {
		return BackfillStats{}, err
	}
	if len(recs) == 0 {
		return BackfillStats{}, fmt.Errorf("no raw drop records parsed from source files")
	}
	digest := ComputeFileDigest(files)
	enc := encodeRecords(recs)
	expected := map[string]encodedRecord{}
	for _, e := range enc {
		if _, dup := expected[e.key]; dup {
			return BackfillStats{}, fmt.Errorf("duplicate raw record key %q", e.key)
		}
		expected[e.key] = e
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return BackfillStats{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit.
	rows, err := fetchSnapshots(ctx, tx, true)
	if err != nil {
		return BackfillStats{}, err
	}
	byOrigin, err := validateSnapshots(rows, expectedRepoHead, digest)
	if err != nil {
		return BackfillStats{}, err
	}
	stats := BackfillStats{
		SnapshotIDs: byOrigin,
		Inserted:    map[string]int64{},
		Existing:    map[string]int64{},
		Total:       map[string]int64{},
		RawRecords:  len(recs),
		FileSHA256:  digest,
	}
	for _, origin := range sortedTargets(byOrigin) {
		snap := byOrigin[origin]
		nExisting, err := checkExisting(ctx, tx, snap, expected)
		if err != nil {
			return BackfillStats{}, err
		}
		inserted, err := insertMissing(ctx, tx, snap, enc)
		if err != nil {
			return BackfillStats{}, err
		}
		var total int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id = $1`, snap).Scan(&total); err != nil {
			return BackfillStats{}, err
		}
		if total != int64(len(enc)) {
			return BackfillStats{}, fmt.Errorf("snapshot %d (%s): source_records total=%d want %d", snap, origin, total, len(enc))
		}
		stats.Existing[origin] = nExisting
		stats.Inserted[origin] = inserted
		stats.Total[origin] = total
	}
	if err := tx.Commit(ctx); err != nil {
		return BackfillStats{}, err
	}
	// ANALYZE only refreshes planner statistics; it is not data.
	_, _ = pool.Exec(ctx, `ANALYZE public.source_records`)
	return stats, nil
}
