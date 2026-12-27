package apiv1

import (
	"encoding/json"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestViewForAPIEnvelopeNil(t *testing.T) {
	if got := viewForAPIEnvelope(nil); got != nil {
		t.Fatalf("viewForAPIEnvelope(nil) = %v, want nil", got)
	}
}

func TestViewForAPIEnvelopeChainZeroEdgesEmitsRequiredArrays(t *testing.T) {
	v := &askengine.ViewPayload{
		Kind:     "chain",
		HasCycle: false,
		FocusQuest: &askengine.ViewChainQuest{
			ID:    64,
			Title: "The Forgotten Heirloom",
		},
	}
	wrapped := viewForAPIEnvelope(v)
	raw, err := json.Marshal(wrapped)
	if err != nil {
		t.Fatalf("json.Marshal(wrapped) error = %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}

	requiredKeys := []string{
		"kind",
		"focus_quest",
		"nodes",
		"edges",
		"has_cycle",
		"rows",
		"total_matching",
		"cap",
		"alt",
		"truncated",
		"gaps",
		"provenance",
	}
	for _, k := range requiredKeys {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing required AskChainView key %q in %s", k, string(raw))
		}
	}

	for _, arrKey := range []string{"nodes", "edges", "rows", "gaps", "provenance"} {
		val, ok := m[arrKey].([]any)
		if !ok {
			t.Fatalf("key %q = %T (%v), want non-null JSON array", arrKey, m[arrKey], m[arrKey])
		}
		if len(val) != 0 {
			t.Fatalf("key %q len = %d, want 0", arrKey, len(val))
		}
	}
}

func TestViewForAPIEnvelopeChainPreservesNonEmptySlices(t *testing.T) {
	count := 1
	v := &askengine.ViewPayload{
		Kind: "chain",
		Nodes: []askengine.ViewChainNode{
			{ID: 163, Title: "Raven Hill", Col: 0, Row: 0},
			{ID: 5, Title: "Jitters' Growling Gut", Col: 1, Row: 0},
		},
		Edges: []askengine.ViewChainEdge{
			{From: 163, To: 5, Relation: "next_in_chain", Style: "solid"},
		},
		Rows:       []map[string]any{{"id": 163}, {"id": 5}},
		Gaps:       []askengine.GapEntry{{Code: "quest_objectives_missing", Count: &count}},
		Provenance: []string{"statements · 1.60.1.71619"},
	}
	raw, err := json.Marshal(viewForAPIEnvelope(v))
	if err != nil {
		t.Fatalf("json.Marshal error = %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}

	edges, ok := m["edges"].([]any)
	if !ok || len(edges) != 1 {
		t.Fatalf("edges = %#v, want 1 edge", m["edges"])
	}
	edge, ok := edges[0].(map[string]any)
	if !ok || edge["from"] != float64(163) || edge["to"] != float64(5) || edge["relation"] != "next_in_chain" || edge["style"] != "solid" {
		t.Fatalf("unexpected edge payload: %#v", edge)
	}
	if nodes, ok := m["nodes"].([]any); !ok || len(nodes) != 2 {
		t.Fatalf("nodes = %#v, want 2 nodes", m["nodes"])
	}
	if rows, ok := m["rows"].([]any); !ok || len(rows) != 2 {
		t.Fatalf("rows = %#v, want 2 rows", m["rows"])
	}
	if gaps, ok := m["gaps"].([]any); !ok || len(gaps) != 1 {
		t.Fatalf("gaps = %#v, want 1 gap", m["gaps"])
	}
	if prov, ok := m["provenance"].([]any); !ok || len(prov) != 1 {
		t.Fatalf("provenance = %#v, want 1 provenance entry", m["provenance"])
	}
}

func TestViewForAPIEnvelopeNonChainUnchanged(t *testing.T) {
	for _, kind := range []string{"area", "locate"} {
		v := &askengine.ViewPayload{Kind: kind}
		got := viewForAPIEnvelope(v)
		gotPtr, ok := got.(*askengine.ViewPayload)
		if !ok || gotPtr != v {
			t.Fatalf("kind=%q: viewForAPIEnvelope returned %T (%p), want identical pointer %p", kind, got, got, v)
		}
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("kind=%q: json.Marshal error = %v", kind, err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("kind=%q: json.Unmarshal error = %v", kind, err)
		}
		if _, hasEdges := m["edges"]; hasEdges {
			t.Fatalf("kind=%q: unexpected edges key in %s", kind, string(raw))
		}
		if _, hasNodes := m["nodes"]; hasNodes {
			t.Fatalf("kind=%q: unexpected nodes key in %s", kind, string(raw))
		}
	}
}
