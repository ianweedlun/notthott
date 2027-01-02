package render

// PageTab is one destination in a Spellbook Night page-tab rail. Sub optionally
// renders a small mono sub-label under the tab label (e.g. a count).
type PageTab struct {
	Label  string
	Href   string
	Active bool
	Sub    string
}
