# QA-UX-ROUND-44 — ask-intent item_set + diff slice (adversarial re-attack)

```
QA ROUND 44 — /api/v1/ask item_set + diff intents (PR #200, merge f8c7301b)
deployed_sha   59b17e1d2f710f93fa32da5cd9f552df205eb6c1b63376b7acd211b247b60006  (deploy.commit)
target_sha     59b17e1d2f710f93fa32da5cd9f552df205eb6c1b63376b7acd211b247b60006  (card t_d309192e; original subject sha f8c7301b0d6de99741fd6330fc96d1d5774b3ae30f54f071f09691a3f59b3d52)
manifest_code  59b17e1d2f710f93fa32da5cd9f552df205eb6c1b63376b7acd211b247b60006
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c, locale enUS, source cdn)
data           live export 2026-12-23T16:05:06Z; hotfix applied (dbcache 0f6e676b…)
live_http      200 https://notthott.weedlun.me
verdict        MATCH (open 09:3x and close, full 64-hex)
```

**Cadence hop (point-in-time accuracy note, NOT drift):** the card's subject sha `f8c7301b` was
superseded by docs-only PR #201 before this round ran. `git diff --stat f8c7301b 59b17e1d` =
`DECISIONS-LOG.md` only (+38 append-only); none of the slice's files touched. Gate re-run against
`59b17e1d` at open and close: both MATCH. No rollback performed (would revert landed docs).

**Verdict: GREEN.** Zero RED, one triaged YELLOW (pre-existing class). All spec checks pass.

## Spec checks (all on deployed 59b17e1d, live https://notthott.weedlun.me)

1. **item_set happy** — GET `/api/v1/ask?q=what is in set 201 and what are the bonuses?` →
   `intent=item_set`, `status=answered`, "Arcanist Regalia (item set #201) — 8 members, 3 bonus
   tiers"; body lists exactly 8 members and bonuses (3) Increase Spell Dam 18 · (5) Increased Spell
   Penetration 10 · (8) Subtlety; pointer `/item-sets/201` (live anchor, clicked from /ask — resolves
   to the Arcanist Regalia set page with members + all 3 tiers, 2 interactions total). Provenance
   trace: ItemSet.Name_lang, ItemSetSpell rows, build 1.60.1.71619 + hotfix applied + locale enUS.
2. **item_set miss** — set 999999 → `status=not_found`, `reason=item_set_not_found`, "Reported, not
   guessed." No invented members, no neighbor guess.
3. **Misroutes** — "bonuses of the set in Stratholme" → `intent=item_set` (NOT area), honest
   not_found, no invented members. "what changed between Classic Era and Forever?" → `intent=diff`
   (NOT wiki/search fallback).
4. **diff values vs pinned DB** — live answer (item 6668/5805/3390; npc 189/0/0; object 670/8/0;
   quest 1910/2/5; spell 6820/4869/6838) independently re-queried from
   `/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite` `diff_kind_summary`:
   **5/5 kinds MATCH**. Both namespace build pins verified in `diff_meta`: live 1.60.1.71619
   (key 2544a6cb…, dbcache 0f6e676b…) vs era 1.15.9.71313 (product wow_classic_era). Pointer to
   /diff present. No invented diff facts.
5. **Determinism** — 3 identical queries per intent: response bodies **byte-identical**
   (item_set and diff both). `session_note` states stateless/no-LLM; answer path is template text.
6. **Regression** — eval **105/105, 0 failed, 0 parse_failures, 0 false_answers,
   0 answered_with_unreported_gaps** (run_ask_eval.py, worktree at 59b17e1d, shared venv; rows
   104/105 `partial` locally = unattached diff_db in eval env, live serves `answered` from the
   pinned diff DB — consistent with C3 semantics). `scripts/verify_ask_intents.sh` from the
   worktree: **exit 0**, C1–C5 all PASS (C5 confirms FEATURES.md rows unflipped pending this round).
   Older wedge lanes on live, canonical phrasings: "mana cost of Conjure Mana Agate" → 530 Mana
   answered; "mana cost of Frostbolt" → ambiguous w/ 59 candidates (= eval row 95); Tigole's
   Boomstik item_level → 100; Neltharions Tear required_level → 60. item_set happy still answered.
7. **Density** — `density_budget.py` vs budget extracted from origin/main
   (`git show origin/main:toolkit/density-budget.json`): both /ask budget routes `ok`, 0 breaches
   (reading 157/158).

## Coverage gate

- **Gap probe** (`toolkit/scripts/live_gap_probe.py --base-url <live>`): 10 kinds × 10 surfaces,
  **66 OK / 32 N-A / 2 MISSING** — identical to QA-40→43 and GAP-SWEEP-07 sweeps. The 2 MISSING are
  the carded `item.media_model` / `npc.media_model` template-facet absences (fix chain carded,
  GAP-YELLOW per GAP-SWEEP-01). **No OK→MISSING flips. No GAP-RED.**
- **Detector** (impeccable CLI): `/ask?q=set 201` — 1440×900: 1 finding, 390×844: 0;
  `/item-sets/201` — 0 findings at both widths.
- **Parity pass (unannounced, untouched surface):** from `/zones/44` (not touched by this slice),
  typed "what is in set 201 and what are the bonuses?" into the omnibar → pill flips ASK → Enter
  routes to `/ask?q=…` → answer card renders → click `/item-sets/201` anchor → set page resolves.
  2 interactions, no dead end.

## Findings

| id | finding | triage |
| --- | --- | --- |
| Y1 | `line-length` warning on `div.a-body`, /ask 1440×900 — the **new item_set answer body** renders ~123-char lines (8 members + 3 bonuses as run-on text) | **YELLOW — same pre-existing class as QA-43 Y1a** (fires identically on the untouched ambiguous-item control; template renders body text full-width). Content-triggered by the new richer answers; add the item_set/diff answer bodies to the ask-surface backlog's max-width fix. Not a defect of PR #200's routing/data logic. |

No RED. No WHITE worth recording. GREEN idea (steal-worthy): the diff answer's "Open /diff for
per-record changes and caveats." pointer is exactly the right honesty pattern — keep it for future
aggregate answers.

## Provenance note

Live probe POST shape correction during the round: `/api/v1/ask` is GET `?q=` (routes.py:85);
the initial POST returned a contract `not_found` — probe error, not a product defect, re-run on
the correct contract. The 🐴 page-title prefix on live pages is the known harness artifact
(`references/qa-harness-pitfalls.md`), not re-filed.

Verdict signed by dwight (QA lead), 2026-12-24, on deployed sha 59b17e1d (gate MATCH open+close).

## §Triage footer (orchestrator, 2026-12-24)

_Adjudicated by the orchestrator (t_13efbff2, 2026-12-24). The dated §Verdict above is unchanged;
this footer is append-only._

**Verdict recorded: GREEN — accepted as the binding QA result.** The orchestrator independently
re-ran the deploy gate: `check-sha.sh` on full sha
`59b17e1d2f710f93fa32da5cd9f552df205eb6c1b63376b7acd211b247b60006` → **verdict MATCH**,
origin/main == deployed tip, `https://notthott.weedlun.me` HTTP 200. No RED; no owner escalation.

Adjudication of the finding:

- **Y1 (`line-length` on `div.a-body`, /ask 1440×900)**: **YELLOW — same pre-existing class as
  QA-43 Y1a**; routed to the ask-surface backlog's max-width fix (item_set/diff answer bodies
  added), not a defect of PR #200's routing/data logic. No fix in this round.

**FEATURES.md §4 flips executed (docs-only commit stacked with this report):** §4 `Item sets`
row (~L378) appended with the `item_set` ask-intent lane evidence (8 members + 3 bonus tiers,
provenance trace, explicit `not_found` honesty) and §4 `"What changed?"` row (~L401) flipped from
"Parity needed; open beat" to **Delivered**, citing the `diff` ask intent, pinned diff
Forever 1.60.1.71619 vs Classic Era 1.15.9.71313
(`diff-forever-1601-71619-vs-era-1159.sqlite`, 5/5 kinds match), the `/diff` pointer, QA-44 GREEN
on deployed `59b17e1d`, and slice PR #200 (merge `f8c7301b`). Historical evidence text in both
rows unaltered; provenance wording exact.
