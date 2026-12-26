package coverage

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func iconFacts() oracle2.CoverageFacts {
	return oracle2.CoverageFacts{
		TargetBuild: "1.60.1.71619",
		Kinds: map[string]int64{
			"item": 100, "spell": 200, "item_set": 10,
		},
		IconItems:    80,
		IconSpells:   150,
		IconItemSets: 9,
	}
}

func writeTestIcon(t *testing.T, dir, name string) {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create icon %s: %v", p, err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode png %s: %v", p, err)
	}
}

func isolateIconsState(t *testing.T) {
	t.Helper()
	oldDir, oldFallback := iconsDir, fallbackIconsDir
	iconsDir = ""
	t.Setenv("NOTTHOTT_ICONS_DIR", "")
	t.Cleanup(func() {
		iconsDir = oldDir
		fallbackIconsDir = oldFallback
	})
}

func layerValue(rep Report, key string) string {
	for _, kv := range rep.Layers {
		if kv.Key == key {
			return kv.Value
		}
	}
	return "<absent>"
}

func checkIconState(t *testing.T, rep Report, wantLayer, wantStatus string) {
	t.Helper()
	gotLayer := layerValue(rep, "icons_sidecar")
	if gotLayer != wantLayer {
		t.Errorf("icons_sidecar layer = %q, want %q", gotLayer, wantLayer)
	}
	for _, kind := range []string{"item", "spell", "item_set"} {
		c := rep.Matrix[kind]["media_icon"]
		if c.Status != wantStatus {
			t.Errorf("%s.media_icon status = %q (reason=%q), want %q", kind, c.Status, c.Reason, wantStatus)
		}
		if wantStatus == "ok" {
			if !strings.Contains(c.Evidence, "icons sidecar serving configured") || !strings.Contains(c.Evidence, "icon statements present") {
				t.Errorf("%s.media_icon ok evidence inaccurate: %q", kind, c.Evidence)
			}
		} else {
			if strings.Contains(c.Evidence, "icons sidecar serving configured") || strings.Contains(c.Reason, "record pages render no icon tile") {
				t.Errorf("%s.media_icon falsely claims sidecar or old reason: %+v", kind, c)
			}
		}
	}
}

func TestIconsSidecarExplicitOverrideWins(t *testing.T) {
	isolateIconsState(t)
	pngDir := t.TempDir()
	writeTestIcon(t, pngDir, "132889.png")
	emptyDir := t.TempDir()

	// Explicit setter with PNGs beats empty env dir.
	t.Setenv("NOTTHOTT_ICONS_DIR", emptyDir)
	SetIconsDir(pngDir)
	checkIconState(t, BuildReport(iconFacts()), "available", "ok")

	// Explicit setter pointing at empty dir still wins over PNG-filled env dir.
	t.Setenv("NOTTHOTT_ICONS_DIR", pngDir)
	SetIconsDir(emptyDir)
	checkIconState(t, BuildReport(iconFacts()), "not_wired", "missing")
}

func TestIconsSidecarEnvHonoredWhenSetterUnset(t *testing.T) {
	isolateIconsState(t)
	pngDir := t.TempDir()
	writeTestIcon(t, pngDir, "136018.png")
	t.Setenv("NOTTHOTT_ICONS_DIR", pngDir)
	SetIconsDir("")

	checkIconState(t, BuildReport(iconFacts()), "available", "ok")
}

func TestIconsSidecarFallbackDefaultWithPNGs(t *testing.T) {
	isolateIconsState(t)
	if fallbackIconsDir != "/home/ian/notthott-icons" {
		t.Fatalf("fallbackIconsDir default = %q, want /home/ian/notthott-icons", fallbackIconsDir)
	}
	pngDir := t.TempDir()
	writeTestIcon(t, pngDir, "133069.png")
	// Point fallback at a hermetic PNG dir so the test never touches the real sidecar.
	fallbackIconsDir = pngDir

	rep := BuildReport(iconFacts())
	checkIconState(t, rep, "available", "ok")
	c := rep.Matrix["item"]["media_icon"]
	if !strings.Contains(c.Evidence, "80 ") {
		t.Errorf("item.media_icon evidence missing icon count: %q", c.Evidence)
	}
}

func TestIconsSidecarEmptyOrMissingDirNeverClaimsAvailable(t *testing.T) {
	isolateIconsState(t)
	emptyDir := t.TempDir()
	nonIconDir := t.TempDir()
	writeTestIcon(t, nonIconDir, "notdigits.png")
	writeTestIcon(t, nonIconDir, ".png")
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")

	for name, dir := range map[string]string{
		"empty":       emptyDir,
		"non_numeric": nonIconDir,
		"missing":     missingDir,
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("NOTTHOTT_ICONS_DIR", dir)
			SetIconsDir("")
			checkIconState(t, BuildReport(iconFacts()), "not_wired", "missing")
		})
	}

	// A regular file path (even named .png) is not a directory of icons.
	filePath := filepath.Join(t.TempDir(), "plainfile.png")
	f, err := os.Create(filePath)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	SetIconsDir(filePath)
	checkIconState(t, BuildReport(iconFacts()), "not_wired", "missing")
}
