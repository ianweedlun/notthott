package records

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// LedgerStatementQuerier is the optional Querier extension for reading non-canonical
// Ledger statement assertions for provenance drawers. Base Querier mocks that do
// not implement it simply render canonical provenance unchanged.
type LedgerStatementQuerier interface {
	QueryLedgerStatements(ctx context.Context, kind, entityID string) ([]oracle2.StatementRow, error)
}

// mergeLedgerStatements appends Ledger rows whose (property, layer, normalized
// value) tuple is not already present in existing. Canonical rows are never
// modified or removed, input slices are not mutated, and ledger rows retain their
// incoming deterministic order.
func mergeLedgerStatements(existing, ledger []oracle2.StatementRow) []oracle2.StatementRow {
	out := make([]oracle2.StatementRow, 0, len(existing)+len(ledger))
	out = append(out, existing...)
	if len(ledger) == 0 {
		return out
	}
	seen := make(map[string]struct{}, len(existing)+len(ledger))
	keyOf := func(st oracle2.StatementRow) string {
		return st.Property + "\x00" + st.Layer + "\x00" + normalizeLedgerValue(st.ValueJSON)
	}
	for _, st := range existing {
		seen[keyOf(st)] = struct{}{}
	}
	for _, st := range ledger {
		k := keyOf(st)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, st)
	}
	return out
}

// normalizeLedgerValue canonicalizes JSON whitespace and key order while keeping
// numbers exact (UseNumber avoids float precision loss on 64-bit values).
func normalizeLedgerValue(raw string) string {
	dec := json.NewDecoder(bytes.NewBufferString(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return string(b)
}
