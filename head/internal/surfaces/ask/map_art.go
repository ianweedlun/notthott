package ask

import (
	"fmt"
	"image"
	_ "image/png" // register PNG for image.DecodeConfig
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

const (
	defaultMapArtDir = "/home/ian/notthott-maps/zone/art"
	clientMapBuild   = "1.60.1.71619"
)

type sidecarArtInfo struct {
	UIMap         int64
	Width, Height int
}

func mapArtSidecarDir() string {
	if d := strings.TrimSpace(os.Getenv("NOTTHOTT_MAP_ART_DIR")); d != "" {
		return d
	}
	return defaultMapArtDir
}

// findSidecarArt locates the on-disk UiMap PNG the /map-art/<uimap>.png route
// serves and decodes its true pixel dimensions with stdlib image.DecodeConfig.
func findSidecarArt(uimapID int64) (sidecarArtInfo, bool) {
	if uimapID <= 0 {
		return sidecarArtInfo{}, false
	}
	dir := mapArtSidecarDir()
	id := strconv.FormatInt(uimapID, 10)
	for _, cand := range []string{
		id + ".png",
		filepath.Join("zone", "art", id+".png"),
		filepath.Join("zone", id+".png"),
	} {
		full := filepath.Join(dir, cand)
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			continue
		}
		f, err := os.Open(full)
		if err != nil {
			continue
		}
		cfg, _, decErr := image.DecodeConfig(f)
		_ = f.Close()
		if decErr == nil && cfg.Width > 0 && cfg.Height > 0 {
			return sidecarArtInfo{UIMap: uimapID, Width: cfg.Width, Height: cfg.Height}, true
		}
	}
	return sidecarArtInfo{}, false
}

func (a sidecarArtInfo) px(xPct float64) float64 { return xPct / 100.0 * float64(a.Width) }
func (a sidecarArtInfo) py(yPct float64) float64 { return yPct / 100.0 * float64(a.Height) }

func inZonePct(x, y float64) bool {
	return x >= 0 && x <= 100 && y >= 0 && y <= 100
}

// mapArtPinShape draws one pin at pixel (px, py) on a canvas of width w.
// u = pixels per 1% keeps marker size proportional across image dimensions.
func mapArtPinShape(lay askengine.ViewMapLayer, px, py, u float64) string {
	role := "pin"
	if len(lay.Roles) > 0 {
		role = lay.Roles[0]
	}
	switch {
	case lay.Kind == "flight":
		return fmt.Sprintf(`<polygon points="%.2f,%.2f %.2f,%.2f %.2f,%.2f %.2f,%.2f" fill="#7cc7ff" stroke="#101418" stroke-width="%.2f"/>`,
			px, py-2.4*u, px+2.4*u, py, px, py+2.4*u, px-2.4*u, py, 0.5*u)
	case role == "finisher":
		return fmt.Sprintf(`<polygon points="%.2f,%.2f %.2f,%.2f %.2f,%.2f %.2f,%.2f" fill="#f2c14e" stroke="#101418" stroke-width="%.2f"/>`,
			px, py-2.4*u, px+2.4*u, py, px, py+2.4*u, px-2.4*u, py, 0.5*u)
	case role == "target":
		return fmt.Sprintf(`<polygon points="%.2f,%.2f %.2f,%.2f %.2f,%.2f" fill="#e06c75" stroke="#101418" stroke-width="%.2f"/>`,
			px, py-2.6*u, px+2.4*u, py+2*u, px-2.4*u, py+2*u, 0.5*u)
	default:
		return fmt.Sprintf(`<circle cx="%.2f" cy="%.2f" r="%.2f" fill="#2fbf71" stroke="#101418" stroke-width="%.2f"/>`,
			px, py, 2*u, 0.5*u)
	}
}

func mapCoordinateSources(layers []askengine.ViewMapLayer) string {
	seen := map[string]bool{}
	var out []string
	for _, lay := range layers {
		for _, s := range strings.Split(lay.Provenance, ", ") {
			s = strings.TrimSpace(s)
			if s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
		for _, pt := range lay.Points {
			if pt.Source != "" && !seen[pt.Source] {
				seen[pt.Source] = true
				out = append(out, pt.Source)
			}
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		return "client TaxiNodes"
	}
	return strings.Join(out, ", ")
}
