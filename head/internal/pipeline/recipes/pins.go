package recipes

import (
	"fmt"
	"regexp"
	"strconv"
)

var (
	// namespaceBuildRe matches the _<digits>- segment, e.g. _70399- in
	// static-1.60.1_70399-forever-us.
	namespaceBuildRe = regexp.MustCompile(`_(\d+)-`)
	// dottedTargetBuildRe matches a trailing .<digits> version build, e.g.
	// 71619 in 1.60.1.71619.
	dottedTargetBuildRe = regexp.MustCompile(`\.(\d+)$`)
)

// APIBuildComparable reports whether a Battle.net response's served
// battlenet-namespace header (e.g. static-1.60.1_70399-forever-us, using the
// last _<digits>- segment) and our target build version (e.g. 1.60.1.71619 or
// 1.60.1_71619-forever-us) resolve to the same numeric build ID.
// Per ORACLE.md Principle 1 (client-tier-0 rule), API fields from a different
// build namespace are not comparable for conflict resolution.
func APIBuildComparable(servedBattlenetNamespace, targetBuildVersion string) (bool, string) {
	nsMatches := namespaceBuildRe.FindAllStringSubmatch(servedBattlenetNamespace, -1)
	if len(nsMatches) == 0 {
		return false, fmt.Sprintf("unparseable namespace %q (want _<digits>- segment)", servedBattlenetNamespace)
	}
	nsBuildStr := nsMatches[len(nsMatches)-1][1]
	nsBuild, err := strconv.ParseUint(nsBuildStr, 10, 64)
	if err != nil {
		return false, fmt.Sprintf("unparseable namespace %q build %q", servedBattlenetNamespace, nsBuildStr)
	}

	targetBuildStr := ""
	if m := namespaceBuildRe.FindAllStringSubmatch(targetBuildVersion, -1); len(m) > 0 {
		targetBuildStr = m[len(m)-1][1]
	} else if m := dottedTargetBuildRe.FindStringSubmatch(targetBuildVersion); len(m) > 0 {
		targetBuildStr = m[1]
	}
	if targetBuildStr == "" {
		return false, fmt.Sprintf("unparseable target build version %q", targetBuildVersion)
	}
	targetBuild, err := strconv.ParseUint(targetBuildStr, 10, 64)
	if err != nil {
		return false, fmt.Sprintf("unparseable target build version %q build %q", targetBuildVersion, targetBuildStr)
	}

	if nsBuild != targetBuild {
		return false, fmt.Sprintf("namespace build %d != target build %d (not comparable)", nsBuild, targetBuild)
	}
	return true, ""
}
