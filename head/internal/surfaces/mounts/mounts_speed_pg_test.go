package mounts

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestMountsPoolQuerierSpeedsPG verifies poolQuerier.MountSpeeds reads the
// PG Assertion Ledger mount_type.speed assertions. It runs only when
// MOUNTS_TEST_PG_DSN points at an isolated test database seeded with the
// 28 mount_type.speed rows; the hermetic suite skips it.
func TestMountsPoolQuerierSpeedsPG(t *testing.T) {
	dsn := os.Getenv("MOUNTS_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("MOUNTS_TEST_PG_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	got, err := poolQuerier{pool}.MountSpeeds(ctx)
	if err != nil {
		t.Fatalf("MountSpeeds: %v", err)
	}
	want := map[string]mountSpeed{
		"241": {Primary: 100},
		"453": {Primary: 60},
		"454": {Primary: 100},
		"455": {Primary: 60},
		"456": {Primary: 100},
		"457": {Primary: 60},
		"458": {Primary: 100},
		"459": {Primary: 60},
		"460": {Primary: 100},
		"461": {Primary: 60},
		"462": {Primary: 100},
		"463": {Primary: 60},
		"464": {Primary: 100},
		"465": {Primary: 60},
		"466": {Primary: 100},
		"467": {Primary: 60},
		"468": {Primary: 100},
		"469": {Primary: 60},
		"470": {Primary: 100},
		"471": {Primary: 60},
		"472": {Primary: 100},
		"473": {Primary: 100},
		"474": {Primary: 60},
		"475": {Primary: 60},
		"476": {Primary: 100},
		"485": {Primary: 100, Alt: 60},
		"487": {Primary: 100},
		"488": {Primary: 100},
	}
	if len(got) != 28 {
		t.Fatalf("MountSpeeds returned %d entries, want 28: %v", len(got), got)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MountSpeeds = %v, want %v", got, want)
	}
	if txt := speedTextFrom(got, "485"); txt != "+100% (or +60%)" {
		t.Errorf("speedTextFrom(485) = %q, want %q", txt, "+100% (or +60%)")
	}
	if txt := speedTextFrom(got, "453"); txt != "+60%" {
		t.Errorf("speedTextFrom(453) = %q, want %q", txt, "+60%")
	}
}
