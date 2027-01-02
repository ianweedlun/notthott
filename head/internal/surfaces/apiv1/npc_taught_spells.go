package apiv1

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// taughtSpellsQuerier is the optional read extension on Store for NPC
// spells-taught lists from canonical PG trainer_service.trainers winners.
// Existing Store mocks/stubs without this method omit the taught_spells* keys
// and are completely unaffected (0-byte behavior change).
type taughtSpellsQuerier interface {
	TaughtSpellsForNPC(ctx context.Context, npcID int64) (*oracle2.TaughtSpellsForNPC, error)
}

func (l livePGStore) TaughtSpellsForNPC(ctx context.Context, npcID int64) (*oracle2.TaughtSpellsForNPC, error) {
	return oracle2.QueryTaughtSpellsForNPC(ctx, l.pool, npcID)
}

// attachSectionNpcTaughtSpells adds the additive NPC taught-spells fields from
// the shared oracle2 reader (identical deduped/sorted rows and provenance to the
// HTML "Spells taught" section):
//   - fields.taught_spells: full []map[string]any with exact keys
//     spell_id (int64), name (string, "" when absent), level (int, 0 when
//     unrecorded) and cost_copper (int64, <=0 when unrecorded) per entry.
//   - fields.taught_spells_total: int, equals len(taught_spells) and the count of
//     taught-spell links in the HTML section DOM.
//   - fields.taught_spells_provenance: {layer, attribution, target_build, source}
//     read from the queried trainer_service PG rows.
//
// Only new keys are added; an NPC with no taught spells, a Store lacking the
// optional interface, or a DB error/timeout omits all three keys cleanly.
func attachSectionNpcTaughtSpells(ctx context.Context, store Store, id string, fields map[string]any) {
	if fields == nil || store == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	tq, ok := store.(taughtSpellsQuerier)
	if !ok {
		return
	}
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, qerr := tq.TaughtSpellsForNPC(qctx, npcID)
	if qerr != nil || res == nil || len(res.Rows) == 0 {
		return
	}
	out := make([]map[string]any, 0, len(res.Rows))
	for _, e := range res.Rows {
		out = append(out, e.APIRow())
	}
	fields["taught_spells"] = out
	fields["taught_spells_total"] = len(out)
	fields["taught_spells_provenance"] = res.ProvenanceMap()
}
