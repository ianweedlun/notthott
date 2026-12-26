package models

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

var modelContentTypes = map[string]string{
	".glb":  "model/gltf-binary",
	".gltf": "model/gltf+json",
	".png":  "image/png",
	".bin":  "model/gltf-binary",
}

// Routes exports the display-only model sidecar route /model-files/{name}.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/model-files/{name}", Handler: handleModelFile},
		{Method: http.MethodHead, Pattern: "/model-files/{name}", Handler: handleModelFile},
	}
}

func handleModelFile(w http.ResponseWriter, r *http.Request) {
	s := Current()
	if s == nil {
		http.NotFound(w, r)
		return
	}
	name := platform.URLParam(r, "name")
	if !isValidFileName(name) {
		http.NotFound(w, r)
		return
	}
	entry, ok := s.fileIndex[name]
	if !ok {
		http.NotFound(w, r)
		return
	}

	full := filepath.Join(s.Dir, name)
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		http.Error(w, "model read error", http.StatusInternalServerError)
		return
	}
	actualSHA := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actualSHA, entry.SHA256) {
		http.Error(w, "model integrity mismatch", http.StatusInternalServerError)
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "model seek error", http.StatusInternalServerError)
		return
	}

	ext := strings.ToLower(filepath.Ext(name))
	ct := modelContentTypes[ext]
	if ct == "" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+entry.SHA256+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, info.ModTime(), f)
}
