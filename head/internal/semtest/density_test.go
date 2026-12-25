package semtest

import "testing"

func TestMeasureHTML(t *testing.T) {
	doc := `<!doctype html><html><head><title>Test</title><style>.a{color:red}</style></head>
<body>
<nav>One two</nav>
<details><summary>Details</summary><p>Hidden four five six</p></details>
<svg><text>Map label</text></svg>
<script>console.log("ignored seven eight")</script>
<main>Three four</main>
</body></html>`

	got := MeasureHTML(doc)
	// Reading: Test (1) + One (2) + two (3) + Details (4) + Three (5) + four (6) = 6
	if got.Reading != 6 {
		t.Fatalf("Reading = %d, want 6", got.Reading)
	}
	if got.HiddenInClosedDetails != 4 {
		t.Fatalf("HiddenInClosedDetails = %d, want 4", got.HiddenInClosedDetails)
	}
	if got.MapLabelWords != 2 {
		t.Fatalf("MapLabelWords = %d, want 2", got.MapLabelWords)
	}
	if got.ClosedDetails != 1 {
		t.Fatalf("ClosedDetails = %d, want 1", got.ClosedDetails)
	}
	if err := CheckBudget(got, 6, 2); err != nil {
		t.Fatalf("CheckBudget unexpected error: %v", err)
	}
	if err := CheckBudget(got, 5, 2); err == nil {
		t.Fatalf("CheckBudget expected breach for maxReading=5")
	}
}
