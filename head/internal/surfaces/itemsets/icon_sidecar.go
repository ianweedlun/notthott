package itemsets

import (
	"os"
	"path/filepath"
	"strconv"
)

// itemSetIconsDir is the icon sidecar directory used to decide whether an item
// set member row may emit <img src="/icons/<fdid>.png">. Empty means sidecar
// presence checks are disabled and every IconID > 0 is treated as present,
// which keeps hermetic tests and CI runners (no /home/ian/notthott-icons)
// deterministic.
var itemSetIconsDir string

// SetIconDir sets the icon sidecar directory used for item-set member icon
// presence checks (wired from the server's --icons-dir flag in main).
func SetIconDir(dir string) {
	itemSetIconsDir = dir
}

// itemSetIconAvailable reports whether an item set member row may emit
// <img src="/icons/<id>.png">. With no sidecar dir configured every positive
// IconID is treated as present; otherwise the PNG must exist as a regular file.
func itemSetIconAvailable(id int64) bool {
	if id <= 0 {
		return false
	}
	if itemSetIconsDir == "" {
		return true
	}
	info, err := os.Stat(filepath.Join(itemSetIconsDir, strconv.FormatInt(id, 10)+".png"))
	return err == nil && !info.IsDir()
}
