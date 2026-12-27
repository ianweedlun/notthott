package oracle2

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// Decode a text-format field just as pgx does, without a running PostgreSQL server.
type zoneQuestTestRow [3][]byte

func (r zoneQuestTestRow) Scan(dest ...any) error {
	m := pgtype.NewMap()
	for i, src := range r {
		if err := m.Scan(pgtype.TextOID, pgtype.TextFormatCode, src, dest[i]); err != nil {
			return err
		}
	}
	return nil
}

func TestScanZoneQuestLevel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		level []byte
		want  *int64
	}{
		{name: "missing", level: nil},
		{name: "known", level: []byte("24"), want: new(int64(24))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := scanZoneQuestRow(zoneQuestTestRow{[]byte("123"), []byte("Example quest"), tc.level})
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != "123" || got.Title != "Example quest" {
				t.Fatalf("quest identity changed: %+v", got)
			}
			if tc.want == nil {
				if got.Level != nil {
					t.Fatalf("missing level became %d", *got.Level)
				}
			} else if got.Level == nil || *got.Level != *tc.want {
				t.Fatalf("level = %v, want %d", got.Level, *tc.want)
			}
		})
	}
}
