package talents

import "fmt"

// meterFillPct returns the clamped 0..100 fill percentage for the S5 planner
// bar meter: spent points over the 51-point class cap.
func meterFillPct(spent int) int {
	if spent <= 0 {
		return 0
	}
	if spent >= plannerTotalCap {
		return 100
	}
	return spent * 100 / plannerTotalCap
}

// meterFillStyle renders the initial inline width for the meter fill element.
// The browser script keeps it in sync with the live spent/cap counters.
func meterFillStyle(spent int) string {
	return fmt.Sprintf("width:%d%%", meterFillPct(spent))
}

// treePointsText formats the per-tree spent/cap counter ("0/31").
func treePointsText(spent int) string {
	return fmt.Sprintf("%d/%d", spent, plannerTreeCap)
}
