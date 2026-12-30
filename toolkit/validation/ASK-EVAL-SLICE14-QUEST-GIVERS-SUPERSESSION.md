# Ask-Engine Eval — supersession record (2026-12-30)

## Context

Wave-2 Slice 14 candidate d36f74fad8520bdb4554ada30a2dee2293dc2b834c39e8f6c7ee6343e39da583 (amy verify t_7a2c6c62): 'who gives quest 93?' and 'who gives quest 5?' superseded from quest.fact/title to quest.givers/giver_total=1 by independent PG SQL union on oracle_v3_objq_f1c2d439 (93=npc:272, 5=npc:288). Live eval pre 440/442, post via supersede_ask_eval.py.

| CSV file (line) | Field | Before | After | Reason |
|---|---|---|---|---|
| `ask-eval-09-facts.csv` (16) | `title` | `{"expected_missing": "", "expected_status": "answered", "expected_value": "Dusky Crab Cakes", "field": "title", "intent": "quest.fact"}` | `{"expected_status": "answered", "expected_value": "1", "field": "giver_total", "intent": "quest.givers"}` | Slice 14 quest.givers intent supersedes Wave-2 quest.fact fallback: giver_total=1 (SQL distinct (kind,id) union = npc:272). |
| `ask-eval-09-facts.csv` (17) | `title` | `{"expected_missing": "", "expected_status": "answered", "expected_value": "Jitters' Growling Gut", "field": "title", "intent": "quest.fact"}` | `{"expected_status": "answered", "expected_value": "1", "field": "giver_total", "intent": "quest.givers"}` | Slice 14 quest.givers intent supersedes Wave-2 quest.fact fallback: giver_total=1 (SQL distinct (kind,id) union = npc:288). |

**Byte-identity:** apart from the rows listed above (and an added `notes` header column where needed to carry the pointer), all other CSV lines are unchanged. Original dated run reports are untouched.
