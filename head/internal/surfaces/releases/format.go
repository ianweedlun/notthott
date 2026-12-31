package releases

import (
	"strconv"
	"strings"
)

// releaseSemver is the numeric (year, month, patch) tuple of a vYYYY.M.P
// release id. Comparison is numeric per segment: v2026.12.10 sorts after
// v2026.12.9, where a plain string sort would get it wrong.
type releaseSemver struct {
	Year  int
	Month int
	Patch int
}

func parseReleaseSemver(id string) (releaseSemver, bool) {
	s := strings.TrimPrefix(id, "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return releaseSemver{}, false
	}
	var nums [3]int
	for i, part := range parts {
		if part == "" {
			return releaseSemver{}, false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return releaseSemver{}, false
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return releaseSemver{}, false
		}
		nums[i] = n
	}
	return releaseSemver{Year: nums[0], Month: nums[1], Patch: nums[2]}, true
}

func semverBefore(a, b releaseSemver) bool {
	if a.Year != b.Year {
		return a.Year < b.Year
	}
	if a.Month != b.Month {
		return a.Month < b.Month
	}
	return a.Patch < b.Patch
}

// maxReleaseID returns the release id whose numeric (year, month, patch)
// semver tuple is highest across ids. Unparseable ids are ignored; "" is
// returned when no id parses.
func maxReleaseID(ids []string) string {
	best := ""
	var bestTuple releaseSemver
	found := false
	for _, id := range ids {
		tuple, ok := parseReleaseSemver(id)
		if !ok {
			continue
		}
		if !found || semverBefore(bestTuple, tuple) {
			best, bestTuple, found = id, tuple, true
		}
	}
	return best
}

// formatReleaseDate renders a raw ISO-8601 UTC timestamp as a readable
// "YYYY-MM-DD HH:MM:SS UTC" display string: it replaces the T with a space
// and the trailing Z with " UTC", keeping the date and exact time digits.
// Values that are not UTC ISO timestamps are returned unchanged rather than
// guessed.
func formatReleaseDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasSuffix(s, "Z") && strings.Contains(s, "T") {
		return strings.Replace(strings.TrimSuffix(s, "Z"), "T", " ", 1) + " UTC"
	}
	return raw
}
