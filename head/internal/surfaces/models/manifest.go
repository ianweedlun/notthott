package models

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/ianweedlun/notthott/head/internal/render"
)

var (
	validModelFileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*\.(glb|gltf|png|bin)$`)
	validSHA256Re    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Manifest is the subset of notthott-model-manifest/1 consumed by the Go head.
type Manifest struct {
	Schema           string            `json:"schema"`
	Build            string            `json:"build"`
	BuildKey         string            `json:"build_key"`
	Locale           string            `json:"locale"`
	Layer            string            `json:"layer"`
	SourceDB         string            `json:"source_db"`
	SourceSHA256     string            `json:"source_sha256"`
	BaseRowRule      string            `json:"base_row_rule"`
	Counts           ManifestCounts    `json:"counts"`
	FirstSet         FirstSetMeta      `json:"first_set"`
	NegativeControls []NegativeControl `json:"negative_controls"`
	Models           map[string]ModelRow `json:"models"`
}

// ManifestCounts holds the top-level counts block from manifest.json.
type ManifestCounts struct {
	Requested                int    `json:"requested"`
	Exported                 int    `json:"exported"`
	NoModelInExport          int    `json:"no-model-in-export"`
	ExportFailed             int    `json:"export-failed"`
	NoModelInClient          int    `json:"no-model-in-client"`
	NegativeControlsExported int    `json:"negative_controls_exported"`
	Scope                    string `json:"scope"`
}

// FirstSetMeta holds the first_set universe and subset counts from manifest.json.
type FirstSetMeta struct {
	Requested               int `json:"requested"`
	Item                    int `json:"item"`
	Creature                int `json:"creature"`
	ItemUniverseLOD0FDIDs   int `json:"item_universe_lod0_fdids"`
	ItemUniverseAllLODFDIDs int `json:"item_universe_all_lod_fdids"`
	CreatureUniverseFDIDs   int `json:"creature_universe_fdids"`
	ExportedSoFarInFirstSet int `json:"exported_so_far_in_first_set"`
	Pending                 int `json:"pending"`
}

// NegativeControl records a named negative control fixture in manifest.json.
type NegativeControl struct {
	ID             int64  `json:"id"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	DisplayRows    int    `json:"display_rows"`
	CreatureRows   int    `json:"creature_rows"`
	ExportedAssets int    `json:"exported_assets"`
}

// ModelFileEntry is one file entry in a manifest model row's files list.
type ModelFileEntry struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// EntityRef is one entity mapping row under a model's entities array.
type EntityRef struct {
	Table                 string `json:"table"`
	ItemID                int64  `json:"item_id"`
	ItemDisplayInfoID     int64  `json:"item_display_info_id"`
	ModelResourcesID      int64  `json:"model_resources_id"`
	CreatureDisplayInfoID int64  `json:"creature_display_info_id"`
	CreatureModelDataID   int64  `json:"creature_model_data_id"`
}

// ModelRow is one entry in manifest.models.
type ModelRow struct {
	FDID              int64            `json:"fdid"`
	Name              string           `json:"name"`
	Kind              string           `json:"kind"`
	FirstSetKind      string           `json:"first_set_kind"`
	SourcePath        string           `json:"source_path"`
	Format            string           `json:"format"`
	File              string           `json:"file"`
	Files             []ModelFileEntry `json:"files"`
	Bytes             int64            `json:"bytes"`
	SHA256            string           `json:"sha256"`
	Status            string           `json:"status"`
	FailureClass      string           `json:"failure_class"`
	BuildPin          string           `json:"build_pin"`
	Triangles         *int64           `json:"triangles"`
	Indices           *int64           `json:"indices"`
	Materials         *int64           `json:"materials"`
	Textures          *int64           `json:"textures"`
	Meshes            *int64           `json:"meshes"`
	Entities          []EntityRef      `json:"entities"`
	CreatureIDsSample []int64          `json:"creature_ids_sample"`
}

// ServableFile is a manifest-verified file allowed under /model-files/{name}.
type ServableFile struct {
	Name   string
	SHA256 string
	Bytes  int64
}

type entityKey struct {
	Kind string
	ID   int64
}

// Store holds the parsed model manifest and derived lookup indexes.
type Store struct {
	Dir               string
	Manifest          Manifest
	fileIndex         map[string]ServableFile
	itemMap           map[int64]ModelRow
	npcMap            map[int64]ModelRow
	negControls       map[entityKey]NegativeControl
	StatusCounts      map[string]int
	ItemFDIDs         int
	NPCFDIDs          int
	ZeroMaterialTotal int
	ZeroMaterialItems int
	ZeroMaterialNPCs  int
}

var (
	storeMu      sync.RWMutex
	currentStore *Store
)

// SetDir loads manifest.json from dir and installs it as the active model sidecar.
// Passing an empty string clears the active sidecar (unwired).
func SetDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		SetStore(nil)
		return nil
	}
	s, err := LoadDir(dir)
	if err != nil {
		SetStore(nil)
		return err
	}
	SetStore(s)
	return nil
}

// SetStore installs a pre-built Store (used by tests) or nil to clear.
func SetStore(s *Store) {
	storeMu.Lock()
	defer storeMu.Unlock()
	currentStore = s
}

// Current returns the active Store, or nil if the sidecar is not wired.
func Current() *Store {
	storeMu.RLock()
	defer storeMu.RUnlock()
	return currentStore
}

// Configured reports whether a model sidecar manifest is currently loaded.
func Configured() bool {
	return Current() != nil
}

// LoadDir reads and indexes <dir>/manifest.json without touching model bytes.
func LoadDir(dir string) (*Store, error) {
	cleanDir := filepath.Clean(dir)
	raw, err := os.ReadFile(filepath.Join(cleanDir, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("read model manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse model manifest: %w", err)
	}
	s := &Store{
		Dir:         cleanDir,
		Manifest:    m,
		fileIndex:   make(map[string]ServableFile),
		itemMap:     make(map[int64]ModelRow),
		npcMap:      make(map[int64]ModelRow),
		negControls: make(map[entityKey]NegativeControl),
		StatusCounts: map[string]int{
			"exported":             0,
			"no-model-in-export":   0,
			"not-in-client-export": 0,
			"export-failed":        0,
			"unstatused":           0,
			"other":                0,
		},
	}

	for _, nc := range m.NegativeControls {
		s.negControls[entityKey{Kind: nc.Kind, ID: nc.ID}] = nc
	}

	preferRow := func(existing, candidate ModelRow) bool {
		if existing.FDID == 0 {
			return true
		}
		if existing.Status != "exported" && candidate.Status == "exported" {
			return true
		}
		if existing.Status == candidate.Status && candidate.FDID < existing.FDID {
			return true
		}
		return false
	}

	for keyStr, row := range m.Models {
		if row.FDID == 0 {
			if parsed, err := strconv.ParseInt(keyStr, 10, 64); err == nil {
				row.FDID = parsed
			}
		}
		switch row.Status {
		case "exported":
			s.StatusCounts["exported"]++
			zeroMat := row.Materials != nil && *row.Materials == 0 && row.Textures != nil && *row.Textures == 0
			if zeroMat {
				s.ZeroMaterialTotal++
			}
			if row.FirstSetKind == "item" {
				s.ItemFDIDs++
				if zeroMat {
					s.ZeroMaterialItems++
				}
			} else if row.FirstSetKind == "creature" {
				s.NPCFDIDs++
				if zeroMat {
					s.ZeroMaterialNPCs++
				}
			}
		case "no-model-in-export":
			s.StatusCounts["no-model-in-export"]++
		case "not-in-client-export":
			s.StatusCounts["not-in-client-export"]++
		case "export-failed":
			s.StatusCounts["export-failed"]++
		case "":
			s.StatusCounts["unstatused"]++
		default:
			s.StatusCounts["other"]++
		}

		// Index servable files ONLY for exported rows or pre-schema spike rows
		// (empty status with explicit files list). Never serve export-failed.
		if row.Status == "exported" || (row.Status == "" && len(row.Files) > 0) {
			if isValidFileName(row.File) && isValidSHA256(row.SHA256) {
				s.fileIndex[row.File] = ServableFile{
					Name:   row.File,
					SHA256: strings.ToLower(row.SHA256),
					Bytes:  row.Bytes,
				}
			}
			for _, f := range row.Files {
				if isValidFileName(f.Name) && isValidSHA256(f.SHA256) {
					s.fileIndex[f.Name] = ServableFile{
						Name:   f.Name,
						SHA256: strings.ToLower(f.SHA256),
						Bytes:  f.Bytes,
					}
				}
			}
		}

		for _, e := range row.Entities {
			if e.ItemID > 0 {
				if cur, ok := s.itemMap[e.ItemID]; !ok || preferRow(cur, row) {
					s.itemMap[e.ItemID] = row
				}
			}
		}
		for _, cid := range row.CreatureIDsSample {
			if cid > 0 {
				if cur, ok := s.npcMap[cid]; !ok || preferRow(cur, row) {
					s.npcMap[cid] = row
				}
			}
		}
	}

	return s, nil
}

func isValidFileName(name string) bool {
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	return validModelFileRe.MatchString(name)
}

func isValidSHA256(sha string) bool {
	return validSHA256Re.MatchString(strings.ToLower(sha))
}

// RecordModelView is the view-model for the 3D model section on /items/{id} and /npcs/{id}.
type RecordModelView struct {
	State                 string // "exported" | "export-failed" | "no-model-in-export" | "not-in-client-export"
	FDID                  int64
	Name                  string
	FileURL               string
	ManifestStatus        string
	FailureClass          string
	AssetBuildPin         string
	BytesUnchangedNote    string
	SourcePath            string
	Triangles             string
	Materials             string
	Textures              string
	ZeroMaterialQualifier bool
	Bytes                 string
	SHA256                string
	ManifestCountsSummary string
}

func dashOrInt(v *int64) string {
	if v == nil {
		return "—"
	}
	return render.FormatInt(*v)
}

func shortHex(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// LookupRecord resolves the 3D model viewer state for an item or npc record.
// Returns nil when the sidecar is unwired or the kind has no model facet.
func LookupRecord(kind, idStr string) *RecordModelView {
	s := Current()
	if s == nil {
		return nil
	}
	if kind != "item" && kind != "npc" {
		return nil
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return nil
	}

	assetPin := fmt.Sprintf("%s (%s, %s, key %s)", s.Manifest.Build, s.Manifest.Locale, s.Manifest.Layer, shortHex(s.Manifest.BuildKey, 8))
	if s.Manifest.Build == "" {
		assetPin = "1.60.1.71542 (enUS, base)"
	}
	countsSummary := fmt.Sprintf("%s exported of %s requested",
		render.FormatInt(int64(s.Manifest.Counts.Exported)),
		render.FormatInt(int64(s.Manifest.Counts.Requested)))

	var (
		row   ModelRow
		found bool
	)
	if kind == "item" {
		row, found = s.itemMap[id]
	} else {
		row, found = s.npcMap[id]
	}

	if found {
		if row.Status == "exported" {
			fileName := row.File
			if _, ok := s.fileIndex[fileName]; ok {
				name := row.Name
				if name == "" {
					name = "—"
				}
				src := row.SourcePath
				if src == "" {
					src = "—"
				}
				sha := row.SHA256
				if sha == "" {
					sha = "—"
				}
				bytesStr := "—"
				if row.Bytes > 0 {
					bytesStr = render.FormatInt(row.Bytes)
				}
				zeroMat := row.Materials != nil && *row.Materials == 0 && row.Textures != nil && *row.Textures == 0
				return &RecordModelView{
					State:                 "exported",
					FDID:                  row.FDID,
					Name:                  name,
					FileURL:               "/model-files/" + fileName,
					ManifestStatus:        "exported",
					AssetBuildPin:         assetPin,
					BytesUnchangedNote:    "bytes unchanged in 1.60.1.71619 (0/1,502 in-scope model FDIDs changed)",
					SourcePath:            src,
					Triangles:             dashOrInt(row.Triangles),
					Materials:             dashOrInt(row.Materials),
					Textures:              dashOrInt(row.Textures),
					ZeroMaterialQualifier: zeroMat,
					Bytes:                 bytesStr,
					SHA256:                sha,
					ManifestCountsSummary: countsSummary,
				}
			}
		}
		if row.Status == "export-failed" {
			fc := row.FailureClass
			if fc == "" {
				fc = "export-failed"
			}
			return &RecordModelView{
				State:                 "export-failed",
				FDID:                  row.FDID,
				Name:                  row.Name,
				ManifestStatus:        "export-failed",
				FailureClass:          fc,
				AssetBuildPin:         assetPin,
				ManifestCountsSummary: countsSummary,
			}
		}
	}

	if nc, ok := s.negControls[entityKey{Kind: kind, ID: id}]; ok && nc.Status == "not-in-client-export" {
		return &RecordModelView{
			State:                 "not-in-client-export",
			ManifestStatus:        "not-in-client-export",
			AssetBuildPin:         assetPin,
			ManifestCountsSummary: countsSummary,
		}
	}

	return &RecordModelView{
		State:                 "no-model-in-export",
		ManifestStatus:        "no-model-in-export",
		AssetBuildPin:         assetPin,
		ManifestCountsSummary: countsSummary,
	}
}

// CoverageSummary exposes live manifest counts for /coverage and /models/coverage.
type CoverageSummary struct {
	Wired                  bool
	Build                  string
	BuildKey               string
	Locale                 string
	Layer                  string
	SourceDB               string
	SourceSHA256           string
	Requested              int
	Exported               int
	ExportFailed           int
	NoModelInExport        int
	NoModelInClient        int
	NegativeControlsExport int
	ItemFDIDsExported      int
	ItemFDIDsRequested     int
	ItemUniverseLOD0       int
	ItemUniverseAllLOD     int
	MappedItems            int
	NPCFDIDsExported       int
	NPCFDIDsRequested      int
	NPCUniverse            int
	MappedNPCs             int
	ZeroMaterialTotal      int
	ZeroMaterialItems      int
	ZeroMaterialNPCs       int
	StatusCounts           map[string]int
}

// Summary returns the live manifest-backed coverage summary.
func Summary() CoverageSummary {
	s := Current()
	if s == nil {
		return CoverageSummary{Wired: false}
	}
	return CoverageSummary{
		Wired:                  true,
		Build:                  s.Manifest.Build,
		BuildKey:               s.Manifest.BuildKey,
		Locale:                 s.Manifest.Locale,
		Layer:                  s.Manifest.Layer,
		SourceDB:               s.Manifest.SourceDB,
		SourceSHA256:           s.Manifest.SourceSHA256,
		Requested:              s.Manifest.Counts.Requested,
		Exported:               s.Manifest.Counts.Exported,
		ExportFailed:           s.Manifest.Counts.ExportFailed,
		NoModelInExport:        s.Manifest.Counts.NoModelInExport,
		NoModelInClient:        s.Manifest.Counts.NoModelInClient,
		NegativeControlsExport: s.Manifest.Counts.NegativeControlsExported,
		ItemFDIDsExported:      s.ItemFDIDs,
		ItemFDIDsRequested:     s.Manifest.FirstSet.Item,
		ItemUniverseLOD0:       s.Manifest.FirstSet.ItemUniverseLOD0FDIDs,
		ItemUniverseAllLOD:     s.Manifest.FirstSet.ItemUniverseAllLODFDIDs,
		MappedItems:            len(s.itemMap),
		NPCFDIDsExported:       s.NPCFDIDs,
		NPCFDIDsRequested:      s.Manifest.FirstSet.Creature,
		NPCUniverse:            s.Manifest.FirstSet.CreatureUniverseFDIDs,
		MappedNPCs:             len(s.npcMap),
		ZeroMaterialTotal:      s.ZeroMaterialTotal,
		ZeroMaterialItems:      s.ZeroMaterialItems,
		ZeroMaterialNPCs:       s.ZeroMaterialNPCs,
		StatusCounts:           s.StatusCounts,
	}
}
