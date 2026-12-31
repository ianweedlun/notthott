package pets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

// referencePetFoodLabels is a pure bitmask loop independent of the production
// formatter, used to check all 256 masks.
func referencePetFoodLabels(labels []string, mask int) string {
	if mask <= 0 {
		return ""
	}
	parts := []string{}
	for bit := 0; bit < len(labels); bit++ {
		if mask&(1<<uint(bit)) != 0 && strings.TrimSpace(labels[bit]) != "" {
			parts = append(parts, labels[bit])
		}
	}
	return strings.Join(parts, ", ")
}

func TestFormatPetFoodMaskLabelsAll256(t *testing.T) {
	for m := 0; m < 256; m++ {
		got := formatPetFoodMaskLabels(testPetFoodLabels, m)
		want := referencePetFoodLabels(testPetFoodLabels, m)
		if got != want {
			t.Fatalf("mask %d: got %q, want %q", m, got, want)
		}
	}
}

func TestFormatPetFoodMaskLabelsNilPartialSafety(t *testing.T) {
	if got := formatPetFoodMaskLabels(nil, 255); got != "" {
		t.Errorf("nil labels mask 255 = %q, want empty", got)
	}
	if got := formatPetFoodMaskLabels(nil, 0); got != "" {
		t.Errorf("nil labels mask 0 = %q, want empty", got)
	}
	if got := formatPetFoodMaskLabels(testPetFoodLabels, -1); got != "" {
		t.Errorf("negative mask = %q, want empty", got)
	}
	partial := []string{"Meat", "", "Cheese"}
	if got := formatPetFoodMaskLabels(partial, 7); got != "Meat, Cheese" {
		t.Errorf("partial labels mask 7 = %q, want %q", got, "Meat, Cheese")
	}
	if got := formatPetFoodMaskLabels(partial, 2); got != "" {
		t.Errorf("empty-label bit mask 2 = %q, want empty", got)
	}
	if got := foodLabelsForMask(nil, 255); len(got) != 0 {
		t.Errorf("foodLabelsForMask(nil,255) = %v, want empty", got)
	}
}

// TestPetFoodLabelsFromPG exercises the real poolQuerier SQL and handlers
// against an isolated PG seeded with the Ledger contract. It skips unless
// PETS_TEST_PG_DSN is set (hermetic suite always skips).
func TestPetFoodLabelsFromPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("PETS_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("PETS_TEST_PG_DSN not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	labels, err := poolQuerier{pool: pool}.PetFoodLabels(context.Background())
	if err != nil {
		t.Fatalf("PetFoodLabels: %v", err)
	}
	if len(labels) != 8 {
		t.Fatalf("labels len = %d, want 8", len(labels))
	}
	for i, want := range testPetFoodLabels {
		if labels[i] != want {
			t.Fatalf("labels[%d] = %q, want %q", i, labels[i], want)
		}
	}

	iconDir = t.TempDir()
	r := chi.NewRouter()
	r.Get("/pets", handleBrowse)
	r.Get("/pets/{id}", handleDetail)
	ctx := platform.WithPool(context.Background(), pool)

	for _, tc := range []struct{ path, want string }{
		{"/pets", "Meat, Fish"},
		{"/pets/2", "Meat, Fish"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s body missing %q", tc.path, tc.want)
		}
		if tc.path != "/pets" && !strings.Contains(rec.Body.String(), "Diet:") {
			t.Fatalf("%s detail missing Diet:", tc.path)
		}
	}
}
