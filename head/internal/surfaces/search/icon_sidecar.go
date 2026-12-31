package search

import (
	"os"
	"path/filepath"
	"strconv"
)

// searchIconsDir is the icon sidecar directory used to decide whether a search
// result row may emit <img src="/icons/<fdid>.png">. Empty means sidecar
// presence checks are disabled and every IconID > 0 is treated as present,
// which keeps hermetic tests and CI runners (no /home/ian/notthott-icons)
// deterministic.
var searchIconsDir string

// SetIconDir sets the icon sidecar directory used for search result icon
// presence checks (wired from the server's --icons-dir flag in main).
func SetIconDir(dir string) {
	searchIconsDir = dir
}

// searchIconAvailable reports whether a search result row may emit
// <img src="/icons/<id>.png">. With no sidecar dir configured every positive
// IconID is treated as present; otherwise the PNG must exist as a regular file.
func searchIconAvailable(id int64) bool {
	if id <= 0 {
		return false
	}
	if searchIconsDir == "" {
		return true
	}
	info, err := os.Stat(filepath.Join(searchIconsDir, strconv.FormatInt(id, 10)+".png"))
	return err == nil && !info.IsDir()
}
