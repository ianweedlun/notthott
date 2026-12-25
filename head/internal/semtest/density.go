package semtest

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// DensityCounts holds Method M word counts for one rendered HTML document,
// matching toolkit/scripts/density_budget.py.
type DensityCounts struct {
	Reading               int
	MapLabelWords         int
	HiddenInClosedDetails int
	DOM                   int
	ClosedDetails         int
}

var skipElements = map[string]bool{
	"script":   true,
	"style":    true,
	"noscript": true,
	"template": true,
}

// MeasureHTML computes Method M word counts for an HTML document.
func MeasureHTML(htmlText string) DensityCounts {
	z := html.NewTokenizer(strings.NewReader(htmlText))

	var (
		readingParts []string
		mapParts     []string
		hiddenParts  []string
		closedCount  int

		skipDepth   int
		svgDepth    int
		inClosed    bool
		keptSummary bool
		summarySeen bool
	)

	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken:
			tn, hasAttr := z.TagName()
			tag := strings.ToLower(string(tn))
			if skipElements[tag] {
				skipDepth++
				continue
			}
			if skipDepth > 0 {
				continue
			}
			if tag == "svg" {
				svgDepth++
			} else if tag == "details" {
				isOpen := false
				for hasAttr {
					k, _, more := z.TagAttr()
					if strings.ToLower(string(k)) == "open" {
						isOpen = true
					}
					hasAttr = more
				}
				if !isOpen && !inClosed {
					inClosed = true
					keptSummary = false
					summarySeen = false
					closedCount++
				}
			} else if tag == "summary" && inClosed && !summarySeen {
				keptSummary = true
				summarySeen = true
			}
		case html.EndTagToken:
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))
			if skipElements[tag] {
				if skipDepth > 0 {
					skipDepth--
				}
				continue
			}
			if skipDepth > 0 {
				continue
			}
			if tag == "svg" {
				if svgDepth > 0 {
					svgDepth--
				}
			} else if tag == "summary" {
				keptSummary = false
			} else if tag == "details" {
				inClosed = false
				keptSummary = false
			}
		case html.TextToken:
			if skipDepth > 0 {
				continue
			}
			data := string(z.Text())
			if inClosed && !keptSummary {
				hiddenParts = append(hiddenParts, data)
			} else if svgDepth > 0 {
				mapParts = append(mapParts, data)
			} else {
				readingParts = append(readingParts, data)
			}
		}
	}

	reading := countWords(readingParts)
	mapWords := countWords(mapParts)
	hidden := countWords(hiddenParts)
	return DensityCounts{
		Reading:               reading,
		MapLabelWords:         mapWords,
		HiddenInClosedDetails: hidden,
		DOM:                   reading + mapWords + hidden,
		ClosedDetails:         closedCount,
	}
}

func countWords(parts []string) int {
	return len(strings.Fields(strings.Join(parts, " ")))
}

// CheckBudget verifies that counts are within the given reading and map-label budgets.
func CheckBudget(counts DensityCounts, maxReading, maxMapLabelWords int) error {
	if counts.Reading > maxReading {
		return fmt.Errorf("reading word count %d exceeds budget %d (delta +%d)",
			counts.Reading, maxReading, counts.Reading-maxReading)
	}
	if counts.MapLabelWords > maxMapLabelWords {
		return fmt.Errorf("map_label_words %d exceeds budget %d (delta +%d)",
			counts.MapLabelWords, maxMapLabelWords, counts.MapLabelWords-maxMapLabelWords)
	}
	return nil
}
