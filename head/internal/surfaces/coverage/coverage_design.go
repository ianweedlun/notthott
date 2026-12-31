package coverage

// TypeAccordionFeature is one feature row rendered inside a mobile per-type
// <details> accordion. State is the exact four-state cell state the desktop
// matrix renders in data-state; Status is the player-facing word.
type TypeAccordionFeature struct {
	Surface string
	Label   string
	State   string
	Status  string
}

// TypeAccordionRow is one mobile `<details class="type-acc">` built from the
// same rep.Matrix cell states the desktop matrix table renders, so the
// accordion status counts can never drift from the table.
type TypeAccordionRow struct {
	Kind          string
	Label         string
	Records       string
	Features      []TypeAccordionFeature
	Working       int
	Missing       int
	Planned       int
	NotApplicable int
	Total         int
}

// buildTypeAccordions derives the mobile accordion rows (and their per-status
// summary counts) from the assembled report matrix. Counts are computed from
// the same cellState values as rep.StateCounts — never hardcoded.
func buildTypeAccordions(rep Report) []TypeAccordionRow {
	rows := make([]TypeAccordionRow, 0, len(kinds))
	for _, kind := range kinds {
		row := TypeAccordionRow{
			Kind:    kind,
			Label:   kindLabel(kind),
			Records: rep.Counts[kind],
			Total:   len(surfaces),
		}
		row.Features = make([]TypeAccordionFeature, 0, len(surfaces))
		for _, s := range surfaces {
			state := cellState(rep.Matrix[kind][s])
			switch state {
			case "ok":
				row.Working++
			case "missing":
				row.Missing++
			case "held_pending_slice":
				row.Planned++
			case "by_design":
				row.NotApplicable++
			}
			row.Features = append(row.Features, TypeAccordionFeature{
				Surface: s,
				Label:   surfaceLabels[s],
				State:   state,
				Status:  stateLabel[state],
			})
		}
		rows = append(rows, row)
	}
	return rows
}
