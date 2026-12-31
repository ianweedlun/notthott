package apiv1

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var (
	releaseIDRe = regexp.MustCompile(`^v\d{4}\.\d{1,2}\.\d{1,4}$`)
	repinOK     = map[string]bool{
		"build-pin-change": true, "layer-reimport": true, "rules-version-change": true, "other": true,
	}
	policyOK = map[string]bool{"live_only": true, "live_vs_era": true}
)

type releaseIndex struct {
	SchemaVersion int
	Releases      []map[string]any
}

func loadReleaseIndexFile(path string) (*releaseIndex, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("release index unreadable: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("release index is not valid JSON: %w", err)
	}
	relVal, ok := doc["releases"].([]any)
	if !ok {
		return nil, fmt.Errorf("release index must be an object with a 'releases' array")
	}
	idx := &releaseIndex{}
	if sv, ok := asInt64(doc["schema_version"]); ok {
		idx.SchemaVersion = int(sv)
	}
	var lastDT time.Time
	hasLast := false
	seen := map[string]bool{}
	required := []string{"id", "created_at", "build", "layers", "diff", "repin_trigger", "policy"}
	for i, item := range relVal {
		where := fmt.Sprintf("release #%d", i+1)
		rel, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: not an object", where)
		}
		for _, k := range required {
			if _, exists := rel[k]; !exists {
				return nil, fmt.Errorf("%s: missing key %s", where, k)
			}
		}
		rid, _ := rel["id"].(string)
		if !validReleaseID(rid) {
			return nil, fmt.Errorf("%s: id %q does not match vYYYY.M.P", where, rid)
		}
		if seen[rid] {
			return nil, fmt.Errorf("%s: duplicate release id %s", where, rid)
		}
		seen[rid] = true
		created, _ := rel["created_at"].(string)
		dt, err := parseISO8601(created)
		if err != nil {
			return nil, fmt.Errorf("%s: created_at %q is not ISO-8601", where, created)
		}
		if hasLast && dt.Before(lastDT) {
			return nil, fmt.Errorf("%s: created_at goes backwards (releases are monotonic)", where)
		}
		lastDT, hasLast = dt, true
		build, ok := rel["build"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: build must be an object carrying product and version", where)
		}
		prod, _ := build["product"].(string)
		ver, _ := build["version"].(string)
		if prod == "" || ver == "" {
			return nil, fmt.Errorf("%s: build must be an object carrying product and version", where)
		}
		layers, ok := rel["layers"].([]any)
		if !ok {
			return nil, fmt.Errorf("%s: layers must be a list", where)
		}
		for _, l := range layers {
			if _, ok := l.(map[string]any); !ok {
				return nil, fmt.Errorf("%s: every layer must be an object", where)
			}
		}
		if rel["diff"] != nil {
			if _, ok := rel["diff"].(map[string]any); !ok {
				return nil, fmt.Errorf("%s: diff must be an object or null", where)
			}
		}
		trigger, _ := rel["repin_trigger"].(string)
		if !repinOK[trigger] {
			return nil, fmt.Errorf("%s: repin_trigger %q unknown", where, trigger)
		}
		pol, ok := rel["policy"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: policy must be an object", where)
		}
		pub, _ := pol["diff_publish"].(string)
		if !policyOK[pub] {
			return nil, fmt.Errorf("%s: policy.diff_publish must be one of live_only, live_vs_era", where)
		}
		idx.Releases = append(idx.Releases, rel)
	}
	return idx, nil
}

func validReleaseID(rid string) bool {
	if !releaseIDRe.MatchString(rid) {
		return false
	}
	parts := strings.Split(rid, ".")
	if len(parts) < 2 {
		return false
	}
	month, err := strconv.Atoi(parts[1])
	return err == nil && month >= 1 && month <= 12
}

func parseISO8601(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty")
	}
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("not ISO-8601")
}

func resolveCodeBlock(cfg Config) map[string]any {
	sha := strings.ToLower(strings.TrimSpace(cfg.CodeSHA))
	if codeSHARe.MatchString(sha) {
		short := sha
		if len(short) > 7 {
			short = short[:7]
		}
		return map[string]any{"sha": sha, "short": short, "source": "env"}
	}
	root := ""
	if _, file, _, ok := runtime.Caller(0); ok {
		root = filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	}
	if root != "" {
		cmd := exec.Command("git", "-C", root, "rev-parse", "HEAD")
		out, err := cmd.Output()
		if err == nil {
			cand := strings.ToLower(strings.TrimSpace(string(out)))
			if codeSHARe.MatchString(cand) {
				short := cand
				if len(short) > 7 {
					short = short[:7]
				}
				return map[string]any{"sha": cand, "short": short, "source": "git"}
			}
		}
	}
	return map[string]any{"sha": "", "short": "", "source": "unknown"}
}

func sha256File(path string) (string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// computeServedCheck mirrors releases.served_checks for one release record.
func computeServedCheck(rel, current map[string]any, servedVersion, servedKey string, artifactPaths map[string]string, diffPath string) map[string]any {
	relID, _ := rel["id"].(string)
	curID, _ := current["id"].(string)
	if current == nil || relID != curID {
		return map[string]any{
			"release_current": false,
			"ok":              nil,
			"matched":         nil,
			"total":           nil,
			"checks":          []any{},
		}
	}
	checks := []any{}

	build, _ := rel["build"].(map[string]any)
	relVer, _ := build["version"].(string)
	relKey, _ := build["build_key"].(string)
	bStatus := "not_recorded"
	if relVer != "" && relKey != "" {
		switch {
		case servedVersion == "" || servedKey == "":
			bStatus = "unverified"
		case relVer == servedVersion && relKey == servedKey:
			bStatus = "match"
		default:
			bStatus = "mismatch"
		}
	}
	checks = append(checks, map[string]any{
		"pin": "build", "label": "build", "status": bStatus,
		"release": relVer, "served": servedVersion,
	})

	layers, _ := rel["layers"].([]any)
	for _, lv := range layers {
		layer, _ := lv.(map[string]any)
		label, _ := layer["layer"].(string)
		artifact, _ := layer["artifact"].(string)
		relSha, _ := layer["sha256"].(string)
		path := artifactPaths[label]
		entry := map[string]any{"pin": "layer", "label": label, "release": artifact}
		if path == "" {
			entry["status"] = "not_checked"
			entry["served"] = ""
		} else {
			entry["served"] = filepath.Base(path)
			servedSha, err := sha256File(path)
			switch {
			case err != nil:
				entry["status"] = "unverified"
			case relSha == "":
				entry["status"] = "not_recorded"
			case servedSha == relSha:
				entry["status"] = "match"
			default:
				entry["status"] = "mismatch"
			}
			if relSha != "" {
				entry["release_sha256"] = relSha
			}
			if err == nil {
				entry["served_sha256"] = servedSha
			}
		}
		if relSha != "" {
			if _, has := entry["release_sha256"]; !has {
				entry["release_sha256"] = relSha
			}
		}
		checks = append(checks, entry)
	}

	if relDiff, ok := rel["diff"].(map[string]any); ok && len(relDiff) > 0 {
		diffID, _ := relDiff["id"].(string)
		diffSha, _ := relDiff["sha256"].(string)
		entry := map[string]any{"pin": "diff", "label": "diff", "release": diffID}
		if diffPath == "" {
			entry["status"] = "not_checked"
			entry["served"] = ""
		} else {
			stem := strings.TrimSuffix(filepath.Base(diffPath), filepath.Ext(diffPath))
			entry["served"] = stem
			servedSha, err := sha256File(diffPath)
			switch {
			case err != nil:
				entry["status"] = "unverified"
			case diffSha != "" && servedSha != "":
				if diffSha == servedSha {
					entry["status"] = "match"
				} else {
					entry["status"] = "mismatch"
				}
			case diffID != "":
				if diffID == stem {
					entry["status"] = "match"
				} else {
					entry["status"] = "mismatch"
				}
			default:
				entry["status"] = "not_recorded"
			}
			if err == nil {
				entry["served_sha256"] = servedSha
			}
		}
		if diffSha != "" {
			entry["release_sha256"] = diffSha
		}
		checks = append(checks, entry)
	}

	matched := 0
	for _, c := range checks {
		if c.(map[string]any)["status"] == "match" {
			matched++
		}
	}
	total := len(checks)
	return map[string]any{
		"release_current": true,
		"ok":              matched == total,
		"matched":         matched,
		"total":           total,
		"checks":          checks,
	}
}

func releaseManifestBlock(idx *releaseIndex, cfg Config, servedVersion, servedKey string) map[string]any {
	if idx == nil || len(idx.Releases) == 0 {
		return map[string]any{
			"id":             nil,
			"created_at":     nil,
			"policy":         nil,
			"diff_available": false,
			"matches_served": nil,
			"mismatched":     []string{},
			"note":           "no data release recorded",
		}
	}
	current := idx.Releases[len(idx.Releases)-1]
	sc := computeServedCheck(current, current, servedVersion, servedKey, cfg.ArtifactPaths, cfg.DiffPath)
	matches, ok := sc["ok"].(bool)
	var matchesServed any
	mismatched := []string{}
	if ok {
		matchesServed = matches
		for _, c := range sc["checks"].([]any) {
			cm := c.(map[string]any)
			if cm["status"] == "mismatch" {
				label, _ := cm["label"].(string)
				mismatched = append(mismatched, label)
			}
		}
	}
	var policy any
	if pol, ok := current["policy"].(map[string]any); ok {
		policy = pol["diff_publish"]
	}
	block := map[string]any{
		"id":             current["id"],
		"created_at":     current["created_at"],
		"policy":         policy,
		"diff_available": false,
		"matches_served": matchesServed,
		"mismatched":     mismatched,
	}
	if cfg.DiffPath != "" {
		if relDiff, ok := current["diff"].(map[string]any); ok && len(relDiff) > 0 {
			diffID, _ := relDiff["id"].(string)
			stem := strings.TrimSuffix(filepath.Base(cfg.DiffPath), filepath.Ext(cfg.DiffPath))
			if diffID != "" && diffID != stem {
				block["note"] = "release diff pin does not match the attached diff artifact"
			}
		}
	}
	return block
}

func handleManifest(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	ctx := r.Context()
	info, err := store.BuildInfo(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	cfg := getConfig(ctx)
	idx, _ := loadReleaseIndexFile(cfg.ReleaseIndexPath)
	servedVersion := info.Version
	servedKey := info.BuildKey
	if cfg.BuildKey != "" {
		servedKey = cfg.BuildKey
	}
	releaseBlock := releaseManifestBlock(idx, cfg, servedVersion, servedKey)
	writeJSON(w, http.StatusOK, map[string]any{
		"schema_version": 1,
		"code":           resolveCodeBlock(cfg),
		"product":        "wowf",
		"build":          buildBlock(info),
		"hotfix": map[string]any{
			"status":          hotfixBlock(info)["status"],
			"dbcache_sha256":  hotfixBlock(info)["dbcache_sha256"],
			"entries":         map[string]int{},
			"entries_total":   0,
			"errors_reported": nil,
		},
		"tool": map[string]any{
			"name":    "notthott-head",
			"version": "0.6.2",
		},
		"export": map[string]any{
			"statement_count": info.StatementCount,
		},
		"tables": map[string]any{},
		"layers": map[string]string{
			"client":  "available",
			"world":   "available",
			"derived": "available",
		},
		"gaps": map[string]any{
			"total": 0, "open": 0, "tool_limitation": 0, "accepted": 0,
		},
		"release": releaseBlock,
	})
}

func handleDataReleases(w http.ResponseWriter, r *http.Request) {
	cfg := getConfig(r.Context())
	if cfg.ReleaseIndexPath == "" {
		writeError(w, http.StatusServiceUnavailable, "releases_not_configured", "No data release recorded.")
		return
	}
	idx, err := loadReleaseIndexFile(cfg.ReleaseIndexPath)
	if err != nil || idx == nil || len(idx.Releases) == 0 {
		writeError(w, http.StatusServiceUnavailable, "releases_not_configured", "No data release recorded.")
		return
	}
	q := r.URL.Query()
	page, pageSize := 1, 50
	if raw := strings.TrimSpace(firstQuery(q, "page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			m := map[string]any{"error": "invalid_page"}
			if err == nil {
				m["page"] = v
			}
			writeJSON(w, http.StatusBadRequest, m)
			return
		}
		page = v
	}
	if raw := strings.TrimSpace(firstQuery(q, "page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_page_size", "page_size": raw, "max": 100})
			return
		}
		pageSize = v
	}
	summaries := make([]map[string]any, 0, len(idx.Releases))
	for _, rel := range idx.Releases {
		b, _ := rel["build"].(map[string]any)
		var diffID any
		if d, ok := rel["diff"].(map[string]any); ok && d != nil {
			diffID = d["id"]
		}
		layers := rel["layers"]
		if layers == nil {
			layers = []any{}
		}
		summaries = append(summaries, map[string]any{
			"id":         rel["id"],
			"created_at": rel["created_at"],
			"build": map[string]any{
				"version":   b["version"],
				"build_key": b["build_key"],
				"product":   b["product"],
				"locale":    b["locale"],
			},
			"layers":  layers,
			"diff_id": diffID,
		})
	}
	total := len(summaries)
	lastPage := 1
	if total > 0 {
		lastPage = (total + pageSize - 1) / pageSize
	}
	if page > lastPage {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": "page_not_found", "page": page, "last_page": lastPage, "total": total,
		})
		return
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if end > total {
		end = total
	}
	slice := []map[string]any{}
	if start < total {
		slice = summaries[start:end]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"releases":  slice,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func handleDataReleaseDetail(w http.ResponseWriter, r *http.Request) {
	cfg := getConfig(r.Context())
	if cfg.ReleaseIndexPath == "" {
		writeError(w, http.StatusServiceUnavailable, "releases_not_configured", "No data release recorded.")
		return
	}
	idx, err := loadReleaseIndexFile(cfg.ReleaseIndexPath)
	if err != nil || idx == nil || len(idx.Releases) == 0 {
		writeError(w, http.StatusServiceUnavailable, "releases_not_configured", "No data release recorded.")
		return
	}
	rid := urlParam(r, "releaseId")
	if !validReleaseID(rid) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	var rel map[string]any
	for _, r := range idx.Releases {
		if id, _ := r["id"].(string); id == rid {
			rel = r
			break
		}
	}
	if rel == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	servedVersion, servedKey := "", cfg.BuildKey
	if store, ok := resolveStore(r.Context()); ok {
		if info, err := store.BuildInfo(r.Context()); err == nil {
			servedVersion = info.Version
			if servedKey == "" {
				servedKey = info.BuildKey
			}
		}
	}
	current := idx.Releases[len(idx.Releases)-1]
	payload := make(map[string]any, len(rel)+1)
	for k, v := range rel {
		payload[k] = v
	}
	payload["served_check"] = computeServedCheck(rel, current, servedVersion, servedKey, cfg.ArtifactPaths, cfg.DiffPath)
	writeJSON(w, http.StatusOK, payload)
}
