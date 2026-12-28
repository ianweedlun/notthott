package oracle2

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

func TestTrainersInPlacePGCacheCachesByPin(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	fetch := func() (TrainerInPlacePG, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		return TrainerInPlacePG{Labels: map[int64]string{7: "Training"}}, nil
	}
	var c trainersInPlacePGCacheEntry
	first, err := c.get(nil, "pin-1", fetch)
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	second, err := c.get(nil, "pin-1", fetch)
	if err != nil {
		t.Fatalf("second fetch: %v", err)
	}
	if calls != 1 {
		t.Fatalf("fetch calls = %d, want 1 (cache hit on second call)", calls)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("cached result differs:\nfirst  %#v\nsecond %#v", first, second)
	}
}

func TestTrainersInPlacePGCacheRefetchesOnNewPin(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	fetch := func(tag string) func() (TrainerInPlacePG, error) {
		return func() (TrainerInPlacePG, error) {
			mu.Lock()
			calls++
			mu.Unlock()
			return TrainerInPlacePG{Labels: map[int64]string{1: tag}}, nil
		}
	}
	var c trainersInPlacePGCacheEntry
	if _, err := c.get(nil, "pin-1", fetch("one")); err != nil {
		t.Fatalf("pin-1: %v", err)
	}
	second, err := c.get(nil, "pin-2", fetch("two"))
	if err != nil {
		t.Fatalf("pin-2: %v", err)
	}
	if calls != 2 {
		t.Fatalf("fetch calls = %d, want 2 (new pin must refetch)", calls)
	}
	if second.Labels[1] != "two" {
		t.Fatalf("new pin returned stale labels: %v", second.Labels)
	}
}

func TestTrainersInPlacePGCacheErrorDoesNotPopulate(t *testing.T) {
	wantErr := errors.New("boom")
	var mu sync.Mutex
	calls := 0
	fetch := func() (TrainerInPlacePG, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		return TrainerInPlacePG{}, wantErr
	}
	var c trainersInPlacePGCacheEntry
	if _, err := c.get(nil, "pin", fetch); !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if _, err := c.get(nil, "pin", fetch); !errors.Is(err, wantErr) {
		t.Fatalf("second error = %v, want %v", err, wantErr)
	}
	if calls != 2 {
		t.Fatalf("fetch calls = %d, want 2 (error must not cache)", calls)
	}
}

func TestTrainersInPlacePGCacheErrorInvalidatesEntry(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	fetch := func(ok bool) func() (TrainerInPlacePG, error) {
		return func() (TrainerInPlacePG, error) {
			mu.Lock()
			calls++
			mu.Unlock()
			if ok {
				return TrainerInPlacePG{Labels: map[int64]string{1: "fresh"}}, nil
			}
			return TrainerInPlacePG{}, errors.New("boom")
		}
	}
	var c trainersInPlacePGCacheEntry
	if _, err := c.get(nil, "pin", fetch(true)); err != nil {
		t.Fatalf("good fetch: %v", err)
	}
	// A failed fetch for any key invalidates the memoized entry, so the
	// original key must refetch instead of serving the stale view.
	if _, err := c.get(nil, "pin-fail", fetch(false)); err == nil {
		t.Fatal("want error from failing fetch")
	}
	second, err := c.get(nil, "pin", fetch(true))
	if err != nil {
		t.Fatalf("retry after error: %v", err)
	}
	if calls != 3 {
		t.Fatalf("fetch calls = %d, want 3 (error must invalidate the cached entry)", calls)
	}
	if second.Labels[1] != "fresh" {
		t.Fatalf("retry returned stale labels: %v", second.Labels)
	}
}

func TestTrainersInPlaceZoneIDsKeyIsStableAfterNormalize(t *testing.T) {
	a := normalizeZoneIDs([]int64{40, 0, 8, 0, 1519})
	b := normalizeZoneIDs([]int64{1519, 8, 40, 0})
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("normalizeZoneIDs order/content differs: %v vs %v", a, b)
	}
	if zoneIDsKey(a) != zoneIDsKey(b) {
		t.Fatalf("zoneIDsKey not stable: %q vs %q", zoneIDsKey(a), zoneIDsKey(b))
	}
	if got := zoneIDsKey([]int64{}); got != "" {
		t.Fatalf("empty zoneIDsKey = %q, want empty", got)
	}
}

func TestTrainersInPlaceZoneNamesCacheEntryCaches(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	fetch := func() (map[int64]string, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		return map[int64]string{1: "A"}, nil
	}
	var c zoneNamesCacheEntry
	first, err := c.get(nil, "pin|1,2", fetch)
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	second, err := c.get(nil, "pin|1,2", fetch)
	if err != nil {
		t.Fatalf("second fetch: %v", err)
	}
	if calls != 1 {
		t.Fatalf("fetch calls = %d, want 1", calls)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("cached zone names differ: %v vs %v", first, second)
	}
	if _, err := c.get(nil, "pin|1,3", fetch); err != nil {
		t.Fatalf("new id set: %v", err)
	}
	if calls != 2 {
		t.Fatalf("fetch calls = %d, want 2 (new id set must refetch)", calls)
	}
}
