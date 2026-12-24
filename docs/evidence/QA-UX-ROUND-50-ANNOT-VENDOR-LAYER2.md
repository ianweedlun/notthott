# QA-UX-ROUND-50 — annot reader + /vendors/{id} vendor-depth layer-2 re-attack (dwight)

Date: 2026-12-24. Card `t_35b92958` (parent land `t_ab05cb85`, PR #214). Adversarial
re-attack of the `annot:foreverdb-addon` reader (R1, read-only) + vendor-depth layer-2
section (S8) on the deployed sha. Rulings R1/R2 respected — defect reports only.

## Header

```
QA ROUND 50 — annot reader + /vendors/{id} layer-2 pilot
deployed_sha   f414be1f3f48efe49f6a5780daf01d7685a4217ec54bbd1d26de235ddb6e6fc6
target_sha     f414be1f3f48efe49f6a5780daf01d7685a4217ec54bbd1d26de235ddb6e6fc6 (card/PR #214)
manifest_code  f414be1f3f48efe49f6a5780daf01d7685a4217ec54bbd1d26de235ddb6e6fc6
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200 https://notthott.weedlun.me
verdict        MATCH (re-checked at round end: still MATCH)
```

Data provenance: hotfix dbcache `0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11`
(applied, 113,135 entries), release `v2026.12.2`, oracle rules v1.3 (generated 2026-12-22).
Annot layer per-page pin on every probed page: `annot:foreverdb-addon · commit
c739c0abd6a98f0e31c386e0c980b3390ca6abd8 · tag v2026.12.22.302 · source build 1.60.1.71542 ·
retrieved 2026-12-22T19:46:03.431911+00:00` — matches the annot DB's `import_meta` exactly
(read directly from `/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite`, read-only).
Deployed unit flags read from
`/home/ian/notthott-serve/deploy/toolkit` drop-in chain (`zzz-annot-foreverdb.conf`).

**Verdict: GREEN — 0 RED, 1 YELLOW, 1 watch note.** All card-scope functional,
parity, honesty, escaping, search-regression, mobile and coverage probes PASS.
The one YELLOW is a density-gate anchoring error (see YELLOW-1) — it needs a dated
re-baseline ruling (amy co-sign per §17), not a code fix, and does not block the surface.

## 1. Independent data recount (annot DB read directly, read-only)

Method M style honesty check: recomputed every number the section claims, from the
annot sqlite, not from the page or API.

| claim | page | API | annot DB (mine) | |
| --- | --- | --- | --- | --- |
| store vp | 615 NPCs / 9,207 entries / 1,754 items | same counts | 615 / 9,207 / 1,754 | MATCH |
| store vlim | 296 / 1,038 / 341 | same | 296 / 1,038 / 341 | MATCH |
| /vendors/66 | vp 21/21 (0 unknown), vlim 1/1 | same | 21 / 21, vlim {6270: [1,7200]} | MATCH |
| /vendors/12793 | vp 9/9 (3 unknown) | same | 9, 3 zero-priced | MATCH |
| /vendors/12792 | vp 32/32 (32 unknown) | same | 32, all price 0 | MATCH |
| /vendors/214954 | vp 1/1 | same | 1 ({19141: [46737,…]}) | MATCH |

Conflict arithmetic on 12793 verified line by line: 45000→"4g 50s" vs EG 50000→"5g";
900→"9s" vs 1000→"10s"; 990→"9s 90c" vs 1100→"11s"; 9000→"90s" vs 10000→"1g";
36000→"3g 60s" vs 40000→"4g"; 13500→"1g 35s" vs 15000→"1g 50s". All correct;
"both shown; no layer preferred" present on every conflict row, absent elsewhere.

## 2. Honest-state sweep (the section must not lie)

- **/vendors/268663 — zero annot rows** (found by intersecting the served 68 with all
  34 annot tables): page renders "No vp or vlim rows recorded for this vendor in
  annot:foreverdb-addon. **This is not a claim the vendor has no vendor data outside
  this layer.**" API `/api/v1/vendors/268663` `annotation.availability="empty"`,
  `layers["annot:foreverdb-addon"]="empty"`, reason null. Page↔API consistent,
  disclosure is exact. Praise: this is the right sentence and it generalizes.
- **Partial-annot vendors** (3935, 4557, 4570, 5121, 5189, 11287, 12024 — annot rows in
  other tables, no vp/vlim): same honest empty note, counts lead "vp 0 entries / 0 items".
- **/vendors/12792 honest zero**: all 32 vp entries price 0 → page renders
  "unknown (not free)" per row; API `state=unknown, copper=null,
  note="price 0 = unknown (not free)"`. Re-verified against land card claim — holds.
- **/vendors/214954 layer-1-empty / layer-2-1-row**: API index counts it
  `entries_count: 0` (EG layer) while the annot layer carries 1 vp entry (Luffa).
  Page shows layer-1 empty AND layer-2 row; no false merge, no conflict note needed.
  Not a lie — two layers, both labeled.
- **/vendors/5193** (vp-only, EG-absent): heading + Guild Tabard row +
  `vp entry (positional)` th + "Not in the EG Link recorded-vendor sample" — re-verified.

## 3. Page↔API parity

Full row-level match on 66, 12793, 12792, 214954: every page row resolved to an API
`annotation.vp[]` entry by name, price strings recomputed from API copper, unknown notes
and conflict strings checked both directions (no missing, no spurious). Store totals in
`annotation.counts` match the page lead on all five probed vendors.

## 4. HTML-entity escaping (card angle)

Measured first: swept `ItemSparse` for names containing `[&<>"']` (5,191 rows) and
intersected with the annot vp item-id set (262 special-char names in the store).
**0 served vendors** carry any of them in their vp tables (the served 68 are a subset
of the annot 615; the double-quoted names `BKP 2700 "Enforcer"` / `BKP 42 "Ultra"` are
sold only by non-served annot vendors) — so the reachable vp surface cannot show an
unescaped name today. Escaping verified where reachable: apostrophes render as
`&#x27;` (`Apprentice&#x27;s Mining Pack`, v66), quotes as `&quot;` in the raw-costs
cell (`{&quot;5&quot;: 10}`). No `&`-containing name exists in vp at all (checked).
Verdict: no defect reachable; escaping machinery correct on the samples that exist.

## 5. Omni/search/vendor-index regression

- `/api/v1/search?q=…` JSON: **zero** `annot` mentions (no annotation leakage into search).
- Tiering correct: `Luffa` → item 19141 (exact name) before spells 23595/1317604;
  `Tharynn` → npc 66 + vendor 66.
- `/vendors` index: 68 vendor links, unchanged; API index counts unchanged
  (68 / 1,062 / 570 / 76 / 20 / 26 / 1 empty; key5 238/238).
- Coverage gate parity pass (unannounced, surface the card didn't touch — /sets):
  omnibar → "what are the bonuses of the Bloodfang set?" → honest ambiguous
  (Bloodfang Armor #213 / Bloodfang Thrill #1814 / Bloodfang Battlearmor #1815,
  "Pick a record below; no set was picked") → chip click → `/item-sets/213` renders
  8 members + set bonuses. Dead-end-free in 2 interactions. PASS.

## 6. Density (card angle) — YELLOW-1

`toolkit/scripts/density_budget.py --base https://notthott.weedlun.me`:
10/11 gated routes **exact** match; `/vendors/66` **BREACH — reading 665 vs gate 654
(+11), dom 854**. The 800-word cap is NOT breached; the "no increase" regression anchor
is. Bisected with local replicas of the deployed unit:

- Replica with the exact deployed flags (incl. `--release-index`): **665** (== live).
- Minimal replica (db + world + oracle-v1.4 + annot-foreverdb only): **654** (== the
  re-baseline amendment's value, exact).
- Minimal + `--release-index`: **665**. The +11 words are the data-release footer
  provenance line "Data release v2026.12.2 · every input layer pinned".
- Oracle v1.3 vs v1.4 makes no difference (both 665 with release-index present).

**Cause**: the pilot's dated re-baseline amendment (density-budget.json, t_43c39d8f:
"/vendors/66 374->654 … measured on the full response with --oracle
oracle-v1.4-2026-12-23 --annot-foreverdb-db annot-foreverdb-c739c0ab") was measured
**without `--release-index`**, but the deployed unit carries it
(release-index/diff landed earlier on 2026-12-23, t_b57d1279). The card's claim
"measured reading=654 dom=843 on 66" therefore does not hold on the deployed build
(measured 665 / 854).

**Triage — YELLOW** (per QA-UX-ROUND-34 precedent: +1/+17 stale-baseline breaches were
YELLOW, "needs an owner re-baseline ruling, not a code fix"; the RED there was a real 6×
cap blowout with visible unreadability, which this is not). Repro:
`python3 toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --route /vendors/66 --json`
→ exit 0 with BREACH row (the script reports; the *verifier gate* exits 1 on breach).
Fix: dated re-baseline amendment 654→665 on /vendors/66 (legitimate landed-feature words,
data-release provenance line), **amy co-sign required** (binding verifier criterion, §17);
not decidable by this round.

**Watch note (no ticket)**: `/vendors/12792` measures reading=902 ungated. If a 12792-class
page ever enters the budget routes it lands over the 800 cap out of the box. Nothing to
fix today; noting so nobody is surprised.

## 7. Mobile + detector + console

- 390×844 on /vendors/66 and /vendors/5193: `scrollWidth == clientWidth` (390),
  no horizontal overflow anywhere (`documentElement.scrollWidth` check per skill);
  `.annotation-layer2` renders 1977px (66) / 554px (5193), tables wrap inside
  `.sources-tablewrap`, honest notes intact. Header cells word-break mid-word
  ("Annotati on price") — same shared `.sources-table` pattern as layer-1 tables;
  cosmetic, WHITE (discarded).
- 1440×900 on 66: section 1392px tall, no h-overflow, tables render 4-col with the
  labeled mono "vp entry (positional)" raw-array column (deliberate provenance, not a leak).
- Console: `readyState=complete` on both pages, zero broken images.
- Impeccable detector **4.13.20**: 0 findings on /vendors/66 and /vendors/5193 at
  1440x900 AND 390x844 (4 scans, all exit 0).

## 8. Coverage gate

- `toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me`:
  10 kinds × 10 surfaces, **zero flips** vs `docs/evidence/QA-GAP-SWEEP-07.md`; 2 MISSING cells
  (`item.media_model`, `npc.media_model`) are the carried PARTIAL under
  docs/evidence/MODEL-VIEWER-BRIEF.md / `t_413a6b35` — cited, not re-filed.
- Parity pass: §5 above (sets question, PASS).
- Detector baseline diff: /vendors pages were clean at baseline; still 0 findings.

## 9. Checks run (count)

1. deploy-SHA gate (start + end) · 2. manifest provenance read · 3. annot DB direct
recount (store + 5 vendors) · 4. page↔API row-level parity ×4 vendors · 5. conflict
arithmetic ×6 · 6. honest-state sweep ×10 vendors (268663, 3935-class ×7, 12792,
214954, 5193) · 7. escaping sweep (export × annot intersection + live samples) ·
8. API search leakage ×3 queries · 9. search tiering ×2 · 10. vendor index counts ·
11. density budget full run (11 routes) · 12. density bisect ×3 replicas ·
13. mobile 390 ×2 pages (overflow + layout) · 14. desktop 1440 measurements ·
15. console/image checks ×2 · 16. detector ×4 scans · 17. gap probe (100 cells) ·
18. omnibar parity pass (/sets, 2 interactions) · 19. re-gate at end.
**19 checks; 0 RED; 1 YELLOW; 1 watch note; 1 WHITE discarded.**

## 10. Tickets

- **YELLOW-1** — /vendors/66 density regression anchor stale on the deployed unit
  (665 vs 654, +11 = data-release footer line; re-baseline measured without
  `--release-index`). Needs dated amendment 654→665, amy co-sign. Repro + bisect in §6.
  Routed to triage loop `t_26d27c6c`.

Not re-filed: media_model PARTIAL (`t_413a6b35`), R1/R2 rulings, /omni 404 (endpoint
never existed; omnibar is client-side over `/search` + `/ask`), mobile th word-break
(shared pre-existing pattern).
