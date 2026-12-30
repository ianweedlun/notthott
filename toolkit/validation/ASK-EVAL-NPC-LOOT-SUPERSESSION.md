# Ask-Engine Eval — supersession record (2026-12-29)

## Context

Slice 9 (PR #554, merge dc4e0b8, bender t_0db9b355, amy BLESS t_988a4b51 on 5b187500) wired NPC loot-drop union into Ask `npc.drops` and expanded routing for natural NPC drop phrasings (`what does <NPC> drop?`). The Wave-2 Card 2 control row on Jitters (`what does Jitters drop?`, NPC 288) previously pinned `item.fact` fallback only to assert NPC drop phrasing did not misroute to `item.sources`. It now correctly routes to `npc.drops` with `not_found` and reason `npc_drop_sources_not_recorded` because NPC 288's loot union is empty (0 dropped_by loot rows and 0 designed rows in PG verified by bender and amy; still does NOT route to `item.sources`). Only `intent` and `reason` expectations on this single row are superseded.

| CSV file (line) | Field | Before | After | Reason |
|---|---|---|---|---|
| `ask-eval-02.csv` (121) | `` | `{"intent": "item.fact", "field": "", "expected_reason": "item_not_found"}` | `{"intent": "npc.drops", "expected_reason": "npc_drop_sources_not_recorded"}` | Jitters is held NPC 288 with empty loot union; natural NPC drop query now routes to npc.drops (not item.sources) and returns npc_drop_sources_not_recorded (PR #554, amy BLESS t_988a4b51). |

**Byte-identity:** apart from the rows listed above (and an added `notes` header column where needed to carry the pointer), all other CSV lines are unchanged. Original dated run reports are untouched.
