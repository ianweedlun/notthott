package oracle

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
)

const (
	// DefaultRareArtifact is the pinned ForeverDB annotation artifact (same file
	// toolkit/notthott/rare_annotation.py gates).
	DefaultRareArtifact = "/home/ian/notthott-external/forever.json.gz"
	rareLayer           = "community:foreverdb"
	rareSourceCommit    = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
	rareDataHash        = "0c26da723291724e"
	rareMetaBuild       = "2026-12-22"
	rareArtifactBuild   = "1.60.1.71542"
	rareEntryCount      = 414
)

// rareSource is the gated rare-NPC annotation artifact.
type rareSource struct {
	IDs   map[int64]bool
	Layer string
}

// loadRareSource reads and gates the pinned forever.json.gz artifact. The
// artifact hash/build/count checks mirror rare_annotation.load_rarenpc so a
// drifted artifact refuses the build instead of silently mislabelling data.
func loadRareSource(path string) (*rareSource, error) {
	if path == "" {
		path = DefaultRareArtifact
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open rare artifact %s: %w", path, err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("gunzip rare artifact %s: %w", path, err)
	}
	defer gz.Close()
	var doc struct {
		Meta struct {
			Hash   string `json:"hash"`
			Build  string `json:"build"`
			Counts struct {
				Rarenpc int `json:"rarenpc"`
			} `json:"counts"`
		} `json:"meta"`
		Sbuild struct {
			Build string `json:"build"`
		} `json:"sbuild"`
		Rarenpc map[string]struct {
			R  int   `json:"r"`
			Lv []int `json:"lv"`
		} `json:"rarenpc"`
	}
	if err := json.NewDecoder(gz).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode rare artifact %s: %w", path, err)
	}
	if doc.Meta.Hash != rareDataHash {
		return nil, fmt.Errorf("rare artifact meta.hash=%q, want %q", doc.Meta.Hash, rareDataHash)
	}
	if doc.Meta.Build != rareMetaBuild {
		return nil, fmt.Errorf("rare artifact meta.build=%q, want %q", doc.Meta.Build, rareMetaBuild)
	}
	if doc.Sbuild.Build != rareArtifactBuild {
		return nil, fmt.Errorf("rare artifact sbuild.build=%q, want %q", doc.Sbuild.Build, rareArtifactBuild)
	}
	if doc.Meta.Counts.Rarenpc != len(doc.Rarenpc) {
		return nil, fmt.Errorf("rare artifact declares %d rarenpc entries, has %d", doc.Meta.Counts.Rarenpc, len(doc.Rarenpc))
	}
	if len(doc.Rarenpc) != rareEntryCount {
		return nil, fmt.Errorf("rare artifact rarenpc entries=%d, want %d", len(doc.Rarenpc), rareEntryCount)
	}
	ids := make(map[int64]bool, len(doc.Rarenpc))
	for k, v := range doc.Rarenpc {
		var id int64
		if _, err := fmt.Sscanf(k, "%d", &id); err != nil || id <= 0 {
			return nil, fmt.Errorf("rare artifact bad rarenpc id %q", k)
		}
		if v.R != 2 && v.R != 4 {
			return nil, fmt.Errorf("rare artifact rarenpc %d r=%d, want 2 or 4", id, v.R)
		}
		ids[id] = true
	}
	return &rareSource{IDs: ids, Layer: rareLayer}, nil
}
