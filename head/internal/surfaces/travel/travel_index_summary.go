package travel

import (
	"context"
	"strconv"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

const (
	indexFlightCommitShort       = "38c6a71"
	indexFlightJSONExample       = "/api/v1/travel/flights?from=2&to=4"
	indexFlightSummarySQLTimeout = 5 * time.Second
)

// IndexFlightLegVM is one sample measured leg on the /travel index summary card.
type IndexFlightLegVM struct {
	FromID       string
	ToID         string
	FromName     string
	ToName       string
	FromHref     string
	ToHref       string
	FromLinkText string
	ToLinkText   string
	Duration     string
	SecondsText  string
}

// IndexFlightSummaryVM backs the JS-off measured-flight summary card on /travel.
type IndexFlightSummaryVM struct {
	Available      bool
	RouteCount     int64
	RouteCountText string
	Legs           []IndexFlightLegVM
	Layer          string
	License        string
	SourceURL      string
	CommitShort    string
}

type indexSummaryLegRow struct {
	fromNode int
	toNode   int
	fromName string
	toName   string
	seconds  int
}

func indexFlightSamplePairs() [][2]int {
	return [][2]int{
		{2, 4},   // Stormwind -> Sentinel Hill
		{2, 6},   // Stormwind -> Ironforge
		{2, 19},  // Stormwind -> Booty Bay
		{4, 2},   // Sentinel Hill -> Stormwind
		{4, 6},   // Sentinel Hill -> Ironforge
		{6, 2},   // Ironforge -> Stormwind
		{6, 19},  // Ironforge -> Booty Bay
		{23, 22}, // Orgrimmar -> Thunder Bluff
	}
}

func indexFlightSampleParams(pairs [][2]int) ([]int, []int) {
	froms := make([]int, 0, len(pairs))
	tos := make([]int, 0, len(pairs))
	for _, p := range pairs {
		froms = append(froms, p[0])
		tos = append(tos, p[1])
	}
	return froms, tos
}

func buildIndexFlightSummaryVM(total int64, rows []indexSummaryLegRow, names map[string]string) IndexFlightSummaryVM {
	vm := IndexFlightSummaryVM{
		Available:      true,
		RouteCount:     total,
		RouteCountText: strconv.FormatInt(total, 10),
		Legs:           make([]IndexFlightLegVM, 0, len(indexFlightSamplePairs())),
		Layer:          oracle2.FlightLayer,
		License:        oracle2.FlightLicense,
		SourceURL:      measuredFlightsDefaultURL,
		CommitShort:    indexFlightCommitShort,
	}
	byPair := make(map[[2]int]indexSummaryLegRow, len(rows))
	for _, r := range rows {
		byPair[[2]int{r.fromNode, r.toNode}] = r
	}
	for _, pair := range indexFlightSamplePairs() {
		r, ok := byPair[pair]
		if !ok || pair[0] <= 0 || pair[1] <= 0 {
			continue
		}
		fromID := strconv.Itoa(r.fromNode)
		toID := strconv.Itoa(r.toNode)
		fromName := names[fromID]
		if fromName == "" {
			fromName = r.fromName
		}
		if fromName == "" {
			fromName = "Flight point " + fromID
		}
		toName := names[toID]
		if toName == "" {
			toName = r.toName
		}
		if toName == "" {
			toName = "Flight point " + toID
		}
		vm.Legs = append(vm.Legs, IndexFlightLegVM{
			FromID:       fromID,
			ToID:         toID,
			FromName:     fromName,
			ToName:       toName,
			FromHref:     "/travel/nodes/" + fromID,
			ToHref:       "/travel/nodes/" + toID,
			FromLinkText: render.BracketName(fromName),
			ToLinkText:   render.BracketName(toName),
			Duration:     formatFlightDuration(r.seconds),
			SecondsText:  strconv.Itoa(r.seconds),
		})
	}
	return vm
}

// loadIndexFlightSummaryVM reads total route count, a curated set of measured
// sample legs, and their node names in at most 3 batched SQL statements on the
// request pool. Unavailable pool/table or query error degrades to Available=false
// and never fails /travel.
func loadIndexFlightSummaryVM(ctx context.Context) IndexFlightSummaryVM {
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return IndexFlightSummaryVM{}
	}
	ctx, cancel := context.WithTimeout(ctx, indexFlightSummarySQLTimeout)
	defer cancel()

	var total int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.flight_durations`).Scan(&total); err != nil {
		return IndexFlightSummaryVM{}
	}

	pairs := indexFlightSamplePairs()
	froms, tos := indexFlightSampleParams(pairs)
	rows, err := pool.Query(ctx, `
SELECT d.from_node, d.to_node, d.from_name, d.to_name, d.seconds
  FROM public.flight_durations d
  JOIN unnest($1::int[], $2::int[]) AS p(from_node, to_node)
    ON d.from_node = p.from_node AND d.to_node = p.to_node
 WHERE d.estimated = false
 LIMIT 16`, froms, tos)
	if err != nil {
		return IndexFlightSummaryVM{}
	}
	var legRows []indexSummaryLegRow
	for rows.Next() {
		var r indexSummaryLegRow
		if err := rows.Scan(&r.fromNode, &r.toNode, &r.fromName, &r.toName, &r.seconds); err != nil {
			rows.Close()
			return IndexFlightSummaryVM{}
		}
		legRows = append(legRows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return IndexFlightSummaryVM{}
	}
	if len(legRows) == 0 {
		return IndexFlightSummaryVM{}
	}

	idSet := make(map[string]struct{}, len(legRows)*2)
	for _, r := range legRows {
		idSet[strconv.Itoa(r.fromNode)] = struct{}{}
		idSet[strconv.Itoa(r.toNode)] = struct{}{}
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	names := make(map[string]string, len(ids))
	nameRows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'taxi_node' AND entity_id = ANY($1::text[]) AND property = 'node_name'`, ids)
	if err == nil {
		for nameRows.Next() {
			var id, raw string
			if scanErr := nameRows.Scan(&id, &raw); scanErr == nil {
				if name, ok := jsonString(raw); ok && name != "" {
					names[id] = name
				}
			}
		}
		nameRows.Close()
	}

	return buildIndexFlightSummaryVM(total, legRows, names)
}
