package consumables

import (
	"os"
	"path/filepath"
	"strconv"
)

// consumableIconsDir is the icon sidecar directory used to decide whether a
// browse row may emit <img src="/icons/<fdid>.png">. Empty means sidecar
// presence checks are disabled and every IconID > 0 is treated as present,
// which keeps hermetic tests and CI runners (no /home/ian/notthott-icons)
// deterministic.
var consumableIconsDir string

// SetIconDir sets the icon sidecar directory used for browse row icon presence
// checks (wired from the server's --icons-dir flag in main).
func SetIconDir(dir string) {
	consumableIconsDir = dir
}

// consumableIconAvailable reports whether a browse row may emit
// <img src="/icons/<id>.png">. With no sidecar dir configured every positive
// IconID is treated as present; otherwise the PNG must exist as a regular file.
func consumableIconAvailable(id int64) bool {
	if id <= 0 {
		return false
	}
	if consumableIconsDir == "" {
		return true
	}
	info, err := os.Stat(filepath.Join(consumableIconsDir, strconv.FormatInt(id, 10)+".png"))
	return err == nil && !info.IsDir()
}
