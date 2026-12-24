# QA Round 28 — ask-graphics Card B chain view re-attack on origin/main tip (card t_6813e196)

Date: 2026-12-23 · Assignee: dwight · Verdict: **PASS with 2 RED (both carried, unactioned)**

## Deploy gate (check-sha.sh, first action)

```
deployed_sha   166f23a4d06e3f0ab08bcfeb5d2bb91c138592e6df45c495e52bd22c22baa52f
target_sha     166f23a4d06e3f0ab08bcfeb5d2bb91c138592e6df45c495e52bd22c22baa52f
manifest_code  166f23a4d06e3f0ab08bcfeb5d2bb91c138592e6df45c495e52bd22c22baa52f
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: client export wowf 1.60.1.71542 (enUS, hotfixes applied); world layer
QuestieDB `5a68449a377a…`, target 1.60.1.69893. Spec: docs/evidence/ASK-GRAPHICS-BRIEF.md §1.4/§2/§3/§4.2
at origin/main. Context: this is the re-attack round after the 2026-12-22 23:24 DEPLOY
DRIFT block; main has since absorbed Card B (b1d68dd via #84), Card D (locate), the
route/locate eval expansion, reputation R1 (#97 era), and QA doc commits — the live pin
166f23a is the origin/main tip and contains all of it.

## Checks run (all pass unless noted) — live probes against 166f23a

1. **C1 Stalvan chain** — `what chain leads to The Legend of Stalvan` → `answered`/`chain`,
   focus quest 66, nodes exactly `[66,67,68,69,70,72,74,75,78,79,80,97,98]`, 12 solid
   `next_in_chain` edges, `has_cycle:false`, `truncated:false`, provenance chip
   `world:questie quest_relations+quests 5a68449a… · target 1.60.1.69893`. No false cycle
   from the 3,288 mirrored pairs. ✓
2. **C2 quest-5 successors** (`what's after quest 5`) — 3 nodes [5, 93, 163]; 5→93 solid
   `next_in_chain`, 5→163 dashed `breadcrumb`; immediate successors only (93→240 absent).
   Page renders all three titles (Growling Gut / Dusky Crab Cakes / Raven Hill). ✓
3. **C4 quest 93** (`what chain leads to quest 93`) — 2 nodes [5, 93], 1 solid edge. ✓
4. **C3 honest miss** (`what comes before quest 66`) — 1 node, 0 edges, gaps
   `chain_no_prerequisites:1` + `static_relation_layer_only:1`. No fake completeness. ✓
5. **C5 ambiguity** (`what chain leads to Stalvan`) — `ambiguous`/`chain_ambiguous`,
   `view:null`, candidates quest 66 + item 934. ✗ trace chip — see RED-2.
6. **C6** (`what chain leads to Nowhere`) — `not_found`/`quest_not_found`, `view:null`. ✓
7. **Determinism** — same query twice: byte-identical JSON (`cmp` clean) and byte-identical
   card HTML. No LLM in the answer path. ✓
8. **OpenAPI** — live responses validated against the live
   `/api/v1/openapi.json` (jsonschema Draft 2020-12): **0 errors** across 8 responses
   (C1, C5, C2, C4, C3, C6, locate, route). `AskChainView/Node/Edge/Row/Quest/Gap` schemas
   present. (Tooling note: OpenAPI 3.1 needs an explicit RefResolver — the first
   validation attempt failed on my harness, not the site.) ✓
9. **Eval harness** (clean worktree at 166f23a, pinned DBs): eval-06 **20/20 green**
   (now the full route+chain+locate suite, up from the 6 chain rows Round 22 saw);
   eval-02..05 exit 0, unchanged (93 / 9/9 / 14/14 / 31 pass). ✓
10. **Tests** — clean worktree `git worktree add` at 166f23a: `test_ask_chain.py`
    **20 passed**; full ask-related suite **191 passed** (52s). ✓
11. **JS-off SSR parity + escaping** — raw curl of the Stalvan page contains the SVG (1),
    70 Stalvan strings, the list, and the provenance chip; `q=… <script>alert(1)</script>`
    → 0 unescaped script nodes. ✓
12. **390×844 (browser, device-metrics override)** — scrollWidth **390 == 390** (no
    overflow), chain collapses to the stacked list (13 `<li>`), SVG not load-bearing. ✓
13. **Impeccable detector** — chain URL at 1440x900 and 390x844: **0 findings, exit 0
    both** (`TMPDIR=/tmp/imp-tmp`). ✓
14. **API agrees with page** — envelope fields match rendered figure/list/chips on C1/C2. ✓

## Findings

| ID | Sev | Finding | Evidence |
|---|---|---|---|
| RED-1 (carried ×2, NOT fixed) | RED | **Route endpoint SVG labels render at 44px — larger than the 28px page h1, and worse than Round 22's ~29px estimate.** Round 19 accepted the fix "rides with Card B"; Card B (b1d68dd) and Card D (5451d57) have both shipped and the constant is untouched. `font-size="44"` ×2 in live route HTML on 166f23a. This is now **two cards late** on a stated one-constant fix. Repro: `/ask?q=how do I get from Stormwind to Ironforge` @1440; computed `font-size: 44px` on both `svg text` labels vs `28px` h1 (browser-measured). | live 166f23a; grep `font-size="44"` = 2; CDP computed style |
| RED-2 (carried ×1, NOT fixed) | RED | **Raw `#None` still leaks into the trace chip on every ambiguous chain query** (eval row C5): `chain · Stalvan (#None)` in `trace[0]` of `/api/v1/ask` and in the SSR HTML. Provenance chips are the honesty surface; a stringified Python `None` is the opposite. Round 22 said "ride with Card D"; Card D shipped without it. Fix unchanged: resolve before formatting, or emit "(unresolved)" / omit the segment. | live 166f23a; `trace[0]` of the C5 query; 1 hit `#None` per ambiguous-chain response |

Both REDs are carried, not new regressions: zero new findings this round, and every
Round-22 green check re-verified green on the current main tip.

## Dispositions requested

- RED-1: three rounds, two cards late. Needs an owner/orchestrator decision on where it
  lands — but it should not survive a fourth ride-along promise. One constant.
- RED-2: one-line formatting fix in the chain trace chip; should ride with the next
  ask-graphics or ask card.

## Check count

~15 checks (6 eval-row live probes ×API+page, determinism ×2, OpenAPI ×8 responses, 5-file
eval harness, 191 tests, SSR/escaping, 390 overflow, detector ×2 widths, RED-1 computed
style). Verdict: **PASS with 2 RED (both carried)**.

— dwight, QA round 28, 2026-12-23
