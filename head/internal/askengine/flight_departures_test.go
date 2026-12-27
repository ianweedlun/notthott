package askengine

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
)

func TestFlightDeparturesDispatch(t *testing.T) {
	s := w2tNewStore()
	w2tPutRec(s, "quest", 64, "The Forgotten Heirloom", map[string]any{"title": "The Forgotten Heirloom"})
	for _, tc := range []struct{ query, intent, status string }{
		{"flights from Stormwind", "flight.departures", "clarify"},
		{"where can I fly from Stormwind", "flight.departures", "clarify"},
		{"flight paths from Ironforge", "flight.departures", "clarify"},
		{"  WHERE CAN WE FLY FROM Ironforge?  ", "flight.departures", "clarify"},
		{"how do I get from Stormwind to Ironforge", "route_flight", "answered"},
		{"how much is the flight from Stormwind to Ironforge", "route_flight", "answered"},
		{"where is Stormwind", "map_locate", "not_found"}, // The hermetic store has no map record for Stormwind.
		{"prereqs for The Forgotten Heirloom", "quest.prereq", "partial"},
		{"chain for quest 135", "quest.fact", "answered"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			got := Ask(context.Background(), s, tc.query, nil)
			if got.Intent != tc.intent || got.Status != tc.status {
				t.Fatalf("got %s/%s; want %s/%s", got.Intent, got.Status, tc.intent, tc.status)
			}
		})
	}
}

func TestFlightDeparturePlace(t *testing.T) {
	for input, want := range map[string]string{
		"  Where can WE fly from Stormwind, Elwynn?   ": "Stormwind, Elwynn",
		"FLIGHT PATHS FROM\tIronforge":                  "Ironforge",
		"flights from":                                  "",
		"show flights from Stormwind":                   "",
	} {
		if got := flightDeparturePlace(input); got != want {
			t.Errorf("%q: got %q; want %q", input, got, want)
		}
	}
}

func TestFlightDepartureFrozenQueries(t *testing.T) {
	files, err := filepath.Glob("../../../toolkit/validation/ask-eval-*.csv")
	if err != nil || len(files) < 2 {
		t.Fatalf("find eval fixtures: %v, %v", files, err)
	}
	for _, file := range files {
		if filepath.Base(file) == "ask-eval-16-flight-departures.csv" {
			continue
		}
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		reader := csv.NewReader(f)
		reader.FieldsPerRecord = -1 // Historical fixtures may omit trailing optional columns.
		rows, err := reader.ReadAll()
		f.Close()
		if err != nil || len(rows) == 0 || rows[0][0] != "query" {
			t.Fatalf("%s: invalid eval fixture: %v", file, err)
		}
		for i, row := range rows[1:] {
			if flightDeparturePlace(row[0]) != "" {
				t.Errorf("%s:%d: existing query captured: %q", file, i+2, row[0])
			}
		}
	}
}
