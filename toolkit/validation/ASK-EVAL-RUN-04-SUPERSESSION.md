# Ask-Engine Eval — supersession decision for run-02 row 49 (2026-12-22)

**Context:** `ASK-EVAL-RUN-04.md` reported `ask-eval-02.csv` rerun at **92/93**: the one
failure is the row *"Compare spell 56 and spell 67."*, whose expectation
(`clarify` / `spell_compare_not_supported`) was written when spell compare was
explicitly deferred. Ask scope v2 (`t_400d756b`, commit `65f3a5a`) implements
`compare.spells`, so the behaviour is now `answered`. The card left
`ask-eval-02.csv` byte-identical and flagged the supersession to the
orchestrator rather than editing an expectation itself.

**Orchestrator decision (2026-12-22):** supersession accepted. Spell compare is
in scope by design (docs/evidence/ASK-ENGINE-SPIKE-SPEC.md now tables `compare.spells` rather
than deferring it), so the old expectation is corrected — not loosened to hide
a mismatch — with the reason recorded inside the row and here.

**Change (one row, `toolkit/validation/ask-eval-02.csv` line 49):**

| column | before | after |
| --- | --- | --- |
| intent | `compare.items` | `compare.spells` |
| entity_kind | `item` | `spell` |
| entity_id | *(empty)* | `56;67` |
| expected_status | `clarify` | `answered` |
| expected_reason | `spell_compare_not_supported` | *(empty)* |
| notes | "Spell compare is out of scope; explicit deferral, not a silent item match." | "Superseded by ask scope v2 (eval run 04): spell compare is implemented; this expectation changed from clarify/spell_compare_not_supported by orchestrator decision 2026-12-22. Every other run-02 row byte-identical. See ASK-EVAL-RUN-04-SUPERSESSION.md." |

Every other row in `ask-eval-02.csv` is byte-identical (`git diff` shows one line
changed). The same query is pinned in `ask-eval-04.csv` row 1 with the new
behaviour, so this is a duplicate pin kept in the older file with an updated
expectation, not a new test.

**Re-run after the change (same DB, same runner):**

```
python3 toolkit/validation/run_ask_eval.py \
  --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --template toolkit/validation/ask-eval-02.csv \
  --out toolkit/validation/ask-eval-report-02-rerun04b.json
# 93/93 passed; 0 failed; exit 0
```

Run-04 (14/14, exit 0) and run-03 (9/9, exit 0) were re-run independently by the
orchestrator before this change and are unchanged. `ASK-EVAL-RUN-04.md` itself
is a dated run record and keeps its 92/93 verdict — this file is the newer
record.
