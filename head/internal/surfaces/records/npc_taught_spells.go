package records

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Additive NPC "Spells taught" block from canonical PG trainer_service.trainers
// winners (shared reader oracle2.QueryTaughtSpellsForNPC — the exact same
// deduplicated, sorted rows and provenance served on /api/v1/npcs/{id}). The
// number of taught-spell links in the section DOM always equals Total (and the
// API fields.taught_spells_total) by construction.

type NPCTaughtSpellRowVM struct {
	SpellID    int64
	Link       LinkedEntity
	IconID     int64
	Level      int
	CostCopper int64
	CostText   string // formatted money only when CostCopper > 0 (else "")
	LevelText  string // "Req. level N" only when Level > 0 (else "")
	RankText   string // verbatim PG rank_text (shown only when non-blank)
}

type NPCTaughtSpellsVM struct {
	NPCID       int64
	Entries     []NPCTaughtSpellRowVM
	Total       int
	TrainerHref string
	LayerText   string
	Build       string
	Attribution string
	Source      string
}

// taughtSpellLevelText formats the positive required player level badge and
// omits non-positive/zero levels (never "Level 0").
func taughtSpellLevelText(level int) string {
	if level <= 0 {
		return ""
	}
	return "Req. level " + strconv.Itoa(level)
}

// taughtSpellCostText formats positive copper via render.FormatMoney and omits
// zero/negative cost (unknown cost is never rendered as free "0c").
func taughtSpellCostText(copper int64) string {
	if copper <= 0 {
		return ""
	}
	return render.FormatMoney(copper)
}

// taughtSpellMetaText joins the present meta parts (level, cost, optional
// rank_text) for a row's short muted meta caption.
func taughtSpellMetaText(r NPCTaughtSpellRowVM) string {
	parts := make([]string, 0, 3)
	if r.Level > 0 {
		parts = append(parts, taughtSpellLevelText(r.Level))
	}
	if r.CostText != "" {
		parts = append(parts, r.CostText)
	}
	if rt := strings.TrimSpace(r.RankText); rt != "" {
		parts = append(parts, rt)
	}
	return strings.Join(parts, " · ")
}

// NPCTaughtSpellsForResult converts the shared oracle2 result into the HTML
// block VM. Returns nil when the NPC has no taught spells (no section rendered).
func NPCTaughtSpellsForResult(res *oracle2.TaughtSpellsForNPC, npcID int64) *NPCTaughtSpellsVM {
	if res == nil || len(res.Rows) == 0 || npcID <= 0 {
		return nil
	}
	vm := &NPCTaughtSpellsVM{
		NPCID:       npcID,
		Entries:     make([]NPCTaughtSpellRowVM, 0, len(res.Rows)),
		Total:       len(res.Rows),
		TrainerHref: "/trainers/" + strconv.FormatInt(npcID, 10),
		LayerText:   res.LayerText(),
		Build:       res.TargetBuild(),
		Attribution: res.AttributionText(),
		Source:      res.SourceText(),
	}
	for _, e := range res.Rows {
		vm.Entries = append(vm.Entries, NPCTaughtSpellRowVM{
			SpellID:    e.SpellID,
			Link:       LinkedEntity{Href: "/spells/" + strconv.FormatInt(e.SpellID, 10), Name: e.Name},
			IconID:     e.IconID,
			Level:      e.Level,
			CostCopper: e.CostCopper,
			CostText:   taughtSpellCostText(e.CostCopper),
			LevelText:  taughtSpellLevelText(e.Level),
			RankText:   e.RankText,
		})
	}
	return vm
}

func taughtSpellsPreviewRows(s NPCTaughtSpellsVM) []NPCTaughtSpellRowVM {
	limit := oracle2.TaughtSpellsPreviewLimit
	if limit > len(s.Entries) {
		limit = len(s.Entries)
	}
	return s.Entries[:limit]
}

func taughtSpellsOverflowRows(s NPCTaughtSpellsVM) []NPCTaughtSpellRowVM {
	limit := oracle2.TaughtSpellsPreviewLimit
	if limit >= len(s.Entries) {
		return nil
	}
	return s.Entries[limit:]
}

// taughtSpellsQuerier is the optional read extension on StatementQuerier used
// by NPC record pages. Stubs/queriers without this method leave the block nil
// (compiling and rendering exactly as before).
type taughtSpellsQuerier interface {
	TaughtSpellsForNPC(ctx context.Context, npcID int64) (*oracle2.TaughtSpellsForNPC, error)
}

func (p pgStatementQuerier) TaughtSpellsForNPC(ctx context.Context, npcID int64) (*oracle2.TaughtSpellsForNPC, error) {
	return oracle2.QueryTaughtSpellsForNPC(ctx, p.pool, npcID)
}

// attachNPCTaughtSpellsDisplay sets vm.NPCTaughtSpells when the NPC has taught
// spells in PG. DB errors or timeouts fail open cleanly (block omitted, page
// still renders 200, no error text ever emitted into HTML).
func attachNPCTaughtSpellsDisplay(ctx context.Context, vm *DetailViewModel, id string, stmtSrc StatementQuerier) {
	if vm == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	tq, ok := stmtSrc.(taughtSpellsQuerier)
	if !ok || stmtSrc == nil {
		return
	}
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, qerr := tq.TaughtSpellsForNPC(qctx, npcID)
	if qerr != nil || res == nil {
		return
	}
	vm.NPCTaughtSpells = NPCTaughtSpellsForResult(res, npcID)
}
