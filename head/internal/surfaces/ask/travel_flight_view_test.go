package ask

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestRenderTravelFlightViewHermetic(t *testing.T) {
	sec, fromID, toID, est := 78, 2, 4, false
	v := &askengine.ViewPayload{
		Kind:          "travel_flight",
		Seconds:       &sec,
		DurationLabel: "1m 18s",
		FromNodeID:    &fromID,
		ToNodeID:      &toID,
		FromName:      "Stormwind, Elwynn",
		ToName:        "Sentinel <Hill>",
		Estimated:     &est,
		Layer:         "world:inflight",
		SourceCommit:  "38c6a71",
		License:       "MIT",
	}
	out := renderAskView(v)
	for _, want := range []string{
		`<a href="/travel/nodes/2">[Stormwind, Elwynn]</a>`,
		`<a href="/travel/nodes/4">[Sentinel &lt;Hill&gt;]</a>`,
		"Measured flight time", "world:inflight", "38c6a71", "MIT",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("renderAskView output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Sentinel <Hill>") {
		t.Errorf("endpoint name was not HTML-escaped: %s", out)
	}
}
