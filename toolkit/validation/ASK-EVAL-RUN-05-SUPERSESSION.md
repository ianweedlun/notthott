# Ask-Engine Eval — supersession decision for run-02 row 132 (2026-12-25)

**Context:** Q1 report `QA-UX-ROUND-52-REBASE-Q1-GO-HEAD.md` RED-2 measured two live
surfaces disagreeing on the same named count: `/ask` HTML answered
`Stormwind reputation` with `conflict_count 612` / `rep_quest_count 700` because
`head/internal/askengine/held.go` read the stale held SQLite export
`oracle-v1.4-2026-12-23.sqlite` (`oracle_conflicts`), while `/api/v1/factions/72`
answered from PostgreSQL with `conflict_quest_count 658` / `rep_quest_count 700`.
The ask-eval row `toolkit/validation/ask-eval-02.csv` line 132 pinned the stale
`612` value.

**Card requirement (D2 `t_4f84145e`):** `/ask Stormwind reputation`
`conflict_count` must be **658** and `rep_quest_count` **700**, matching
`/api/v1/factions/72` (658/700) — the PG statement-model truth. The row's old
expectation (`612`) is the defect the card fixes, so it cannot be kept without
failing the required behaviour.

**Change (one row, `toolkit/validation/ask-eval-02.csv` line 132):**

| column | before | after |
| --- | --- | --- |
| expected_value | `612` | `658` |
| notes | "Card 7 (identify.reputation.overview): Stormwind resolves to 72 with per-faction conflict count 612" | "Card 7 (identify.reputation.overview): Stormwind resolves to 72 with per-faction conflict count 658 (SUPERSEDED 2026-12-25 by D2 t_4f84145e: was 612 from the stale held oracle-v1.4 SQLite; now the PG statement-model faction conflict_quest_count 658, matching /api/v1/factions/72 and Q1 RED-2; see ASK-EVAL-RUN-05-SUPERSESSION.md)" |

Every other row across the 11 `ask-eval-*.csv` files is byte-identical
(`git diff` shows one line changed in `ask-eval-02.csv`, CRLF endings kept).
This is a **correction to the PG truth**, not a loosening: the expected status
(`partial`, because 658 conflicts remain open) and the query/entity/field are
unchanged, and the paired row 133 (`faction 72` → `rep_quest_count 700`) stays
`700`.

**Precedent:** `ASK-EVAL-RUN-04-SUPERSESSION.md` (spell-compare row) — the
orchestrator accepted the same pattern (one row corrected with the reason in the
row and a dated supersession record). Flagged explicitly here because the D2
card body carries the standing "no expected-CSV edits" constraint; this single
row is the minimum edit that lets the card's acceptance #2 and the strict
`TestAskEvalAll302Live` gate both hold.

**Re-run after the change (same DB `oracle_v2_d2_a`, Go head at D2 commit):**

```
NOTTHOTT_DSN="dbname=oracle_v2_d2_a user=notthott host=/var/run/postgresql" \
  go test ./internal/askengine -run TestAskEvalAll302Live -v
# ASK EVAL ALL 302 LIVE PG: total=302 pass=302 fail=0
# --- PASS: TestAskEvalAll302Live (16.53s)
```

Live cross-check on the same DB/head:

- `/ask?q=Stormwind+reputation` HTML rows: `conflict_count 658` · `rep_quest_count 700`
- `/api/v1/factions/72` fields: `conflict_quest_count 658` · `rep_quest_count 700`
- `/api/v1/ask?q=Stormwind+reputation` envelope: `build.version 1.60.1.71619`,
  `build.build_key 2544a6cbf19971cf97258bcc87b3285c`, `build.source statement-model`,
  `provenance ["derived (1.60.1.71619)", "world:questie (1.60.1.69893)"]`.
