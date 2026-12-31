package races

// RaceMobileRow is one per-race row in the <768px mobile class-chip list.
// It is derived purely from the desktop matrix row's availability booleans
// (the same MatrixRowVM.Cells data that renders the table cells) so the
// mobile list and the desktop matrix can never disagree.
type RaceMobileRow struct {
	RaceID string
	Name   string
	Href   string
	Count  int
	Chips  []string
}

// buildRaceMobileRows maps each matrix row's availability booleans to the
// list of held class names (exact column labels) and the class count.
// Column i of a row corresponds to classes[i]; unavailable cells contribute
// nothing. No class names are hardcoded here — labels come from the matrix
// columns and membership from the row cells.
func buildRaceMobileRows(classes []ClassCol, rows []MatrixRowVM) []RaceMobileRow {
	out := make([]RaceMobileRow, 0, len(rows))
	for _, row := range rows {
		mr := RaceMobileRow{
			RaceID: row.RaceID,
			Name:   row.Name,
			Href:   row.Href,
		}
		for i, cell := range row.Cells {
			if i >= len(classes) {
				break
			}
			if cell.Available {
				mr.Chips = append(mr.Chips, classes[i].Name)
			}
		}
		mr.Count = len(mr.Chips)
		out = append(out, mr)
	}
	return out
}
