package oracle

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pipeline/dungeon"
	"github.com/ianweedlun/notthott/head/internal/pipeline/vendor"
)

func init() {
	RegisterKind("vendor", synthesizeVendors)
	RegisterKind("dungeon", synthesizeDungeons)
}

func synthesizeVendors(sctx *SynthContext) error {
	rows, err := vendor.Load("", sctx.Client)
	if err != nil {
		return err
	}
	stmts, err := vendor.ToStatements(rows, sctx.Builder.targetBuild)
	if err != nil {
		return err
	}
	sctx.Builder.stmts = append(sctx.Builder.stmts, stmts...)
	return nil
}

func synthesizeDungeons(sctx *SynthContext) error {
	npcByName := make(map[string][]int64)
	seenNPC := make(map[int64]bool)
	for _, st := range sctx.Builder.stmts {
		if st.Kind != "npc" || st.Property != "name" || strings.Contains(st.GUID, ":c") {
			continue
		}
		id, err := strconv.ParseInt(st.EntityID, 10, 64)
		if err != nil || seenNPC[id] {
			continue
		}
		var name string
		if err := json.Unmarshal([]byte(st.ValueJSON), &name); err != nil || name == "" {
			continue
		}
		seenNPC[id] = true
		npcByName[name] = append(npcByName[name], id)
	}

	rows, err := dungeon.Load("", sctx.CJBEr, npcByName)
	if err != nil {
		return err
	}
	stmts, err := dungeon.ToStatements(rows, sctx.Builder.targetBuild)
	if err != nil {
		return err
	}
	sctx.Builder.stmts = append(sctx.Builder.stmts, stmts...)
	return nil
}
