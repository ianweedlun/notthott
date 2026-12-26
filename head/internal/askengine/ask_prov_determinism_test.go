package askengine

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// provDetStore wraps memStore and implements excellenceQuerier. BatchEntityProps
// returns a freshly built map with shuffled insertion order on every call to
// stress map-iteration randomness in npcQuestsGivenAnswer.
type provDetStore struct {
	*memStore
	props      map[string]map[int64]map[string]fieldPropRow
	npcGivers  map[int64][]int64
	npcFinish  map[int64][]int64
	batchErr   error
	batchCalls int
	lastProps  []string
}

func (s *provDetStore) BatchEntityProps(_ context.Context, kind string, ids []int64, props []string) (map[int64]map[string]fieldPropRow, error) {
	s.batchCalls++
	s.lastProps = append([]string(nil), props...)
	if s.batchErr != nil {
		return nil, s.batchErr
	}
	rng := rand.New(rand.NewSource(int64(s.batchCalls)*7919 + 13))
	out := make(map[int64]map[string]fieldPropRow, len(ids))
	for _, id := range ids {
		src := s.props[kind][id]
		keys := append([]string(nil), props...)
		rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		m := make(map[string]fieldPropRow, len(keys))
		for _, p := range keys {
			if row, ok := src[p]; ok {
				m[p] = row
			}
		}
		out[id] = m
	}
	// Also return keys in shuffled top-level insertion order.
	topKeys := append([]int64(nil), ids...)
	rng.Shuffle(len(topKeys), func(i, j int) { topKeys[i], topKeys[j] = topKeys[j], topKeys[i] })
	shuffled := make(map[int64]map[string]fieldPropRow, len(out))
	for _, id := range topKeys {
		shuffled[id] = out[id]
	}
	return shuffled, nil
}

func (s *provDetStore) ExactNameEntityIDs(_ context.Context, kind, prop, name string) ([]int64, error) {
	var ids []int64
	for id, m := range s.props[kind] {
		if v, ok := m[prop]; ok && strings.EqualFold(fmt.Sprint(v.Value), name) {
			ids = append(ids, id)
		}
	}
	return dedupeSortedIDs(ids), nil
}

func (s *provDetStore) NPCQuestRefIDs(_ context.Context, npcID int64, property string) ([]int64, error) {
	if property == "givers" {
		return append([]int64(nil), s.npcGivers[npcID]...), nil
	}
	return append([]int64(nil), s.npcFinish[npcID]...), nil
}

func (s *provDetStore) ZoneLevelRowsByName(_ context.Context, _ string) ([]zoneLevelRow, error) {
	return nil, nil
}

func newProvDetFixture() *provDetStore {
	titleQ := fieldPropRow{Value: "Q title", Layer: "world:questie", Build: "1.60.1.69893"}
	titleOnly := fieldPropRow{Value: "Q title", Layer: "world:titleonly", Build: "9.9.9"}
	poleGivers := fieldPropRow{Value: []any{map[string]any{"id": 197}}, Layer: "world:polestar", Build: "1.60.1.71346"}
	questieRel := fieldPropRow{Value: []any{map[string]any{"id": 197}}, Layer: "world:questie", Build: "1.60.1.69893"}
	props := map[string]map[int64]map[string]fieldPropRow{
		"npc": {
			197: {"name": {Value: "Prov Det Giver", Layer: "world:questie", Build: "1.60.1.69893"}},
		},
		"quest": {
			// Title layer says questie (or titleonly) while givers layer is polestar.
			101: {"title": titleQ, "level": {Value: 5, Layer: "world:questie", Build: "1.60.1.69893"}, "givers": poleGivers, "finishers": {}},
			102: {"title": titleQ, "level": {Value: 6, Layer: "world:questie", Build: "1.60.1.69893"}, "givers": poleGivers, "finishers": {}},
			103: {"title": titleQ, "level": {Value: 7, Layer: "world:questie", Build: "1.60.1.69893"}, "givers": questieRel, "finishers": questieRel},
			104: {"title": titleOnly, "level": {Value: 8, Layer: "world:titleonly", Build: "9.9.9"}, "givers": poleGivers, "finishers": {Value: true, Layer: "", Build: ""}},
			105: {"title": titleOnly, "level": {Value: 9, Layer: "world:titleonly", Build: "9.9.9"}, "finishers": questieRel},
		},
	}
	recs := map[string]map[int64]*RecordData{
		"npc": {
			197: {Kind: "npc", ID: 197, Name: "Prov Det Giver", Layer: "world:questie", Build: "1.60.1.69893", Fields: map[string]any{"name": "Prov Det Giver"}},
		},
		"quest": {},
	}
	for id, m := range props["quest"] {
		f := map[string]any{}
		for p, r := range m {
			f[p] = r.Value
		}
		recs["quest"][id] = &RecordData{Kind: "quest", ID: id, Name: "Q", Layer: "", Build: "", Fields: f}
	}
	return &provDetStore{
		memStore:  &memStore{build: "1.60.1.69893", records: recs},
		props:     props,
		npcGivers: map[int64][]int64{197: {104, 101, 103, 102}},
		npcFinish: map[int64][]int64{197: {105, 103}},
	}
}

func TestNPCQuestsGivenRelationProvenanceDeterministic50(t *testing.T) {
	ctx := context.Background()
	store := newProvDetFixture()
	wantProv := []string{"world:polestar (1.60.1.71346)", "world:questie (1.60.1.69893)"}
	wantBodySubstr := "(givers/finishers layers: world:polestar, world:questie)"
	var firstMain, firstBody string
	for i := 0; i < 50; i++ {
		beforeCalls := store.batchCalls
		resp := npcQuestsGivenAnswer(ctx, store, "Prov Det Giver")
		if store.batchCalls != beforeCalls+1 {
			t.Fatalf("call %d: expected 1 batched props lookup, got %d", i, store.batchCalls-beforeCalls)
		}
		joinedProps := strings.Join(store.lastProps, ",")
		if !strings.Contains(joinedProps, "givers") || !strings.Contains(joinedProps, "finishers") {
			t.Fatalf("call %d: batchPropsOrGet props = %v, want givers+finishers requested", i, store.lastProps)
		}
		if resp.View == nil {
			t.Fatalf("call %d: nil View (status=%s reason=%s)", i, resp.Status, resp.Reason)
		}
		if resp.View.Provenance == nil || !reflect.DeepEqual(resp.View.Provenance, wantProv) {
			t.Fatalf("call %d: view.Provenance = %#v, want %#v", i, resp.View.Provenance, wantProv)
		}
		for _, lbl := range resp.View.Provenance {
			if strings.Contains(lbl, "world:titleonly") {
				t.Fatalf("call %d: title-only layer leaked into provenance: %q", i, lbl)
			}
		}
		main, body := npcQuestsGivenHeadline(resp)
		if main != "Prov Det Giver gives 4 quests" {
			t.Fatalf("call %d: main = %q", i, main)
		}
		if !strings.Contains(body, wantBodySubstr) || strings.Contains(body, "v_field_provenance") {
			t.Fatalf("call %d: unexpected body = %q", i, body)
		}
		if i == 0 {
			firstMain, firstBody = main, body
		} else if main != firstMain || body != firstBody {
			t.Fatalf("call %d: non-deterministic headline/body: %q / %q vs %q / %q", i, main, body, firstMain, firstBody)
		}
		// fields["quest_relation_layers"] is sorted bare relation layers.
		ln, ok := resp.Fields["quest_relation_layers"].([]string)
		if !ok || !reflect.DeepEqual(ln, []string{"world:polestar", "world:questie"}) {
			t.Fatalf("call %d: quest_relation_layers = %#v", i, resp.Fields["quest_relation_layers"])
		}
	}
}

func TestNPCQuestsGivenRelationProvenanceFallbacks(t *testing.T) {
	ctx := context.Background()

	// 1) excellenceQuerier whose BatchEntityProps fails -> GetRecord fallback.
	// rec.Layer is set on givers-bearing records and empty on one finisher-only
	// record (empty Layer must be skipped safely without panicking).
	fb := newProvDetFixture()
	fb.batchErr = errors.New("batch unavailable")
	fb.records["quest"][101].Layer = "world:getrecord"
	fb.records["quest"][101].Build = "1.2.3"
	for _, id := range []int64{102, 103, 104, 105} {
		fb.records["quest"][id].Layer = "world:getrecord"
	}
	wantFB := []string{"world:getrecord", "world:getrecord (1.2.3)"}
	var prevBody string
	for i := 0; i < 20; i++ {
		resp := npcQuestsGivenAnswer(ctx, fb, "Prov Det Giver")
		if resp.View == nil || resp.View.Provenance == nil || !reflect.DeepEqual(resp.View.Provenance, wantFB) {
			t.Fatalf("fallback call %d: provenance = %#v, want %#v", i, resp.View, wantFB)
		}
		main, body := npcQuestsGivenHeadline(resp)
		if main != "Prov Det Giver gives 4 quests" {
			t.Fatalf("fallback call %d: main = %q", i, main)
		}
		if i > 0 && body != prevBody {
			t.Fatalf("fallback call %d: body changed %q -> %q", i, prevBody, body)
		}
		prevBody = body
	}

	// 1b) Fallback where all rec.Layer values are empty -> non-nil empty [] provenance
	// and non-invented body fallback text.
	fbEmpty := newProvDetFixture()
	fbEmpty.batchErr = errors.New("batch unavailable")
	respE := npcQuestsGivenAnswer(ctx, fbEmpty, "Prov Det Giver")
	if respE.View == nil || respE.View.Provenance == nil || len(respE.View.Provenance) != 0 {
		t.Fatalf("empty-layer fallback provenance = %#v, want non-nil empty slice", respE.View)
	}
	_, bodyE := npcQuestsGivenHeadline(respE)
	if !strings.Contains(bodyE, "held quest giver/finisher fields") || strings.Contains(bodyE, "world:questie") {
		t.Fatalf("empty-layer fallback body invented a layer: %q", bodyE)
	}

	// 2) Plain Store (memStore only, no excellenceQuerier): partial, never panics,
	// deterministic across 20 calls.
	plain := newProvDetFixture().memStore
	var prevMain, prevPlainBody string
	for i := 0; i < 20; i++ {
		resp := npcQuestsGivenAnswer(ctx, plain, "Prov Det Giver")
		if resp.Status != "partial" || resp.Reason != "npc_quests_layer_unavailable" {
			t.Fatalf("plain store call %d: status=%s reason=%s", i, resp.Status, resp.Reason)
		}
		main, body := npcQuestsGivenHeadline(resp)
		if i > 0 && (main != prevMain || body != prevPlainBody) {
			t.Fatalf("plain store call %d: non-deterministic output", i)
		}
		prevMain, prevPlainBody = main, body
	}

	// 3) []any form of quest_relation_layers in headline helper is sorted.
	r := Response{Fields: map[string]any{
		"npc_name":              "X",
		"given_total":           2,
		"finished_total":        1,
		"quest_relation_layers": []any{"world:questie", "world:polestar"},
	}}
	_, bodyAny := npcQuestsGivenHeadline(r)
	if !strings.Contains(bodyAny, "(givers/finishers layers: world:polestar, world:questie)") {
		t.Fatalf("[]any relation layers body = %q", bodyAny)
	}
}
