package oracle2

import "testing"

func TestTrainerProvenancePreservesCJBERLayer(t *testing.T) {
	prov := trainerProvenance(true, true)
	ann, ok := prov["annotation"].(map[string]any)
	if !ok {
		t.Fatalf("annotation provenance missing: %#v", prov["annotation"])
	}
	if ann["layer"] != "annot:cjber" {
		t.Errorf("annotation.layer = %v, want annot:cjber", ann["layer"])
	}
}
