package layerindex

import (
	"context"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// TestIndexMetaTitleNotDoubled pins dwight F6: indexMeta used to pass
// Title "Notthott", and DocumentTitle appends " — Notthott", so /trainers and
// /vendors rendered "Notthott — Notthott". The page title must be the surface
// name. (stubIndexStore is declared in layerindex_test.go.)
func TestIndexMetaTitleNotDoubled(t *testing.T) {
	store := stubIndexStore{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588}}
	for _, tc := range []struct{ surface, want string }{
		{"Trainers", "Trainers — Notthott"},
		{"Vendors", "Vendors — Notthott"},
	} {
		meta, ok := indexMeta(context.Background(), &store, tc.surface)
		if !ok {
			t.Fatalf("indexMeta(%q) not ok", tc.surface)
		}
		if meta.Title != tc.surface {
			t.Errorf("indexMeta(%q).Title = %q, want %q", tc.surface, meta.Title, tc.surface)
		}
		if got := meta.DocumentTitle(); got != tc.want {
			t.Errorf("indexMeta(%q).DocumentTitle() = %q, want %q", tc.surface, got, tc.want)
		}
	}
}
