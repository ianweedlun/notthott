package travel

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestCleanUIProvenanceTravelRemoved(t *testing.T) {
	vm := DetailViewModel{
		ID:          "2",
		Name:        "Stormwind, Elwynn",
		DisplayName: "Stormwind, Elwynn",
		TargetBuild: "1.60.1.71619",
		MeasuredFlights: MeasuredFlightsVM{
			Available:         true,
			Layer:             "world:inflight",
			SourceURL:         "https://github.com/LudiusMaximus/InFlight",
			License:           "MIT",
			SourceCommitShort: "38c6a71",
			Legs: []MeasuredFlightRowVM{
				{ToNode: "4", Href: "/travel/nodes/4", LinkText: "[Sentinel Hill, Westfall]", Duration: "1m 18s", Seconds: "78", Layer: "world:inflight"},
			},
		},
	}
	doc := semtest.ParseHTML(t, renderDetailVMHTML(t, vm))
	sec := doc.Find("section#measured-flights")
	if sec.Length() != 1 {
		t.Fatalf("section#measured-flights count = %d, want 1", sec.Length())
	}
	if doc.Find(".mft-layer").Length() != 0 {
		t.Errorf(".mft-layer elements = %d, want 0", doc.Find(".mft-layer").Length())
	}
	text := sec.Text()
	for _, want := range []string{"Measured by community InFlight players (MIT license)", "not fixed game timers", "unrecorded legs show no time rather than an estimate"} {
		if !strings.Contains(text, want) {
			t.Errorf("section text missing %q: %q", want, text)
		}
	}
	for _, banned := range []string{"world:", "layer:", "38c6a71", "client DB2", "pinned"} {
		if strings.Contains(text, banned) {
			t.Errorf("section text leaked %q: %q", banned, text)
		}
	}
}
