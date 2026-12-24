# QA-UX-ROUND-22 — ask-graphics Card B: chain view (card t_6813e196) — PASS with 2 RED

## Gate header

```
QA ROUND 22 — ask-graphics Card B (chain view, /ask kind:"chain")
deployed_sha   b1d68dd0599c3b047899709e5d312e47c6dbc4c4561ab160d558185817a796b9
target_sha     b1d68dd0599c3b047899709e5d312e47c6dbc4c4561ab160d558185817a796b9 (PR #84 squash of 70047d6)
manifest_code  b1d68dd… (deploy.commit == manifest code)
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH — all checks below ran against the deployed build.
```

Data provenance: client export wowf 1.60.1.71542 (enUS, hotfixes applied); world layer
QuestieDB 5a68449a377a, target 1.60.1.69893. Spec: docs/evidence/ASK-GRAPHICS-BRIEF.md §1.4, §2 (C1–C6),
§3, §4.2 at b1d68dd.

## Checks run (all pass unless noted)

1. **C1 Stalvan chain** — `what chain leads to The Legend of Stalvan` → `answered`,
   focus 66, nodes exactly `[66,67,68,69,70,72,74,75,78,79,80,97,98]`, 12 solid
   `next_in_chain` edges, `has_cycle:false`, `truncated:false`, no false cycle from the
   3,288 mirrored pairs (dedup/orientation policy works). All 13 titles are "The Legend of
   Stalvan" — verified against the API, this is genuine classic data (the whole chain
   shares one title), not a rendering bug. Resolves to the **quest**, not item 934. ✓
2. **C2 quest-5 successors** — nodes 5 ("Jitters' Growling Gut"), 93 ("Dusky Crab Cakes"),
   163 ("Raven Hill"); 5→93 solid `next_in_chain`, 5→163 dashed `breadcrumb`; immediate
   successors only (93→240 correctly absent); `rows` carry next/prev/relations. ✓
3. **C3 honest miss** — `what comes before quest 66` → 1 node, 0 edges,
   `chain_no_prerequisites:1` + `static_relation_layer_only:1`; page copy "no prerequisite
   recorded (1); static world relation layer only". Gap not papered over. ✓
4. **C4** — quest 93 → 2 nodes (5, 93), 1 solid edge. ✓
5. **C5 ambiguity** — `what chain leads to Stalvan` → `ambiguous`/`chain_ambiguous`,
   `view:null`, candidates quest 66 + item 934, body tells the user to use an ID. ✗ trace
   chip — see RED-2.
6. **C6** — `what chain leads to Nowhere` → `not_found`/`quest_not_found`, `view:null`. ✓
7. **Determinism** — same query twice → byte-identical view JSON AND byte-identical card
   HTML (`cmp` clean on both). No LLM in the answer path. ✓
8. **OpenAPI** — live response validated against live `/api/v1/openapi.json` with
   jsonschema Draft 2020-12: **0 errors**. `AskChainView`/`AskChainNode`/`AskChainEdge`/
   `AskChainRow` present with the §1.4 required sets; `view` oneOf area/route/chain/null. ✓
9. **Eval harness** (local run against the pinned DBs at b1d68dd): ask-eval-06 **6/6
   green**; 02–05 rerun unchanged and green (93, 9, 14, 31 / 0 failed).
   Note: brief §4.2 estimated "20/20" for eval-06; the landed file carries the 6 chain
   rows C1–C6 — consistent with the card split, recorded here as informational.
10. **Tests** — clean worktree at b1d68dd: `test_ask_chain.py` **20 passed**. (The shared
    checkout at /home/ian/projects/notthott had uncommitted sibling edits reverting the
    chain files at QA time — see Environment note; in the dirty tree 1 OpenAPI-validation
    test fails for that reason only, not in the deployed build.)
11. **SVG DAG + table/list** — 1440: layered serpentine DAG in a quiet panel, focus ring on
    #66, arrow-markered solid edges, legend (solid = next-in-chain, dashed = breadcrumb /
    cycle back-edge), mono provenance footer `world:questie quest_relations+quests
    5a68449a… · target 1.60.1.69893`; SVG `viewBox` 830×262 scales to the 802px frame, no
    clipping, page scrollWidth 1425 ≤ 1440. SSR figure + list in the raw HTML — JS-off
    parity holds (all content server-rendered; curl contains the SVG, list, chips, copy).
12. **390×844** — chain collapses to a stacked ordered list (13 `<li>`, linked quest IDs,
    next/prev, relations), scrollWidth 390 == 390, no clipped provenance, links tappable.
    Screenshot verified. ✓
13. **Escaping** — `q=what chain leads to <script>alert(1)</script>` renders 0 unescaped
    `<script>` nodes; no innerHTML from rows. ✓
14. **Impeccable detector** — 0 findings on the Stalvan chain URL at 1440x900 AND
    390x844 (both exit 0). No new findings beyond the b93354e baseline. ✓
15. **API agrees with page** — envelope fields (focus/nodes/edges/gaps/provenance) match
    the rendered figure/list/chips query for query. ✓

## Findings (pragmatism filter)

| ID | Sev | Finding | Evidence |
|---|---|---|---|
| RED-1 (carried, NOT fixed) | RED | **Route endpoint labels still render ~29px — the Round-19 RED-1 was supposed to ride with Card B and didn't.** `font-size="44"` map units on `svg text` in the route view; at 1440 that scales to ~29px rendered, bigger than the 28px h1, on every answered desktop route. Round 19's stated disposition was "one-constant fix, rides with Card B"; b1d68dd shipped without it. Repro: `/ask?q=how do I get from Stormwind to Ironforge` @1440; live HTML contains `font-size="44"` (×2). | live b1d68dd, grep `font-size="44"` = 2 hits |
| RED-2 (new) | RED | **Raw `None` leaks into a user-facing trace chip on every ambiguous chain query.** `what chain leads to Stalvan` (eval row C5 — a first-class eval row, so every user hitting ambiguity sees this) renders trace chip `chain · Stalvan (#None)` — a Python `None` stringified into the provenance chip, in JSON and in the SSR HTML. Provenance chips are this product's honesty surface; `#None` is the opposite. Fix: resolve before formatting, or render "(unresolved)" / omit the chip segment. | live b1d68dd; `/api/v1/ask?q=what chain leads to Stalvan` trace[0]; 1 hit of `#None` in the /ask HTML |
| NOTE-1 | WHITE | eval-06 is 6 rows (C1–C6), not the 20 the brief's §4.2 estimated named — consistent with the card split; all green. Recorded so nobody "fixes" it later. | harness run above |
| NOTE-2 | WHITE | Stalvan chain showing 13 identical titles is correct classic data, not a bug — QA'd it because it *looks* like a bug. | API node titles, world `quests` |

hotspot: none for this card's own files. Environment note: the shared repo working tree at
/home/ian/projects/notthott held uncommitted sibling edits (openapi.yaml/json, eval-06,
make_ask_eval06.py modified toward pre-chain state; test_ask_chain.py deleted) at QA time.
I restored only the deleted test file (byte-identical to HEAD b1d68dd); the other
modifications were left untouched as possible in-flight sibling work. Tests verified in an
isolated worktree instead.

## Verdict

**PASS with 2 RED** — Card B's own contract (envelope, honesty, determinism, OpenAPI,
eval, SSR, 390, detector) is green on deployed b1d68dd. RED-2 (`#None` trace chip) is a
small fix that should ride with Card D. RED-1 is now **two cards late** — it was accepted
on Round 19 with the explicit promise it would land with Card B; it must not slip past
Card D.

— dwight, QA round 22, 2026-12-22, ~15 checks
