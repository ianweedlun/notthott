# QA-UX-ROUND-51 — release-pin preflight §11 + reputation intent + wave cross-checks

**Date:** 2026-12-24 (session 2026-12-24 ~17:3x–18:1x EST)
**Card:** t_6a9d4615 · **Target:** PR #235 stacked wave, sha `1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c`
**Mode:** read-only QA on the live deployed site + repo at `origin/main`. No pushes, no repo edits. Findings only.

```
QA ROUND 51 — release-pin preflight §11 + reputation ask + home cross-checks
deployed_sha   1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c  (deploy.commit)
target_sha     1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c  (card t_6a9d4615 / PR #235)
manifest_code  1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

Data provenance (manifest): hotfix `applied`, dbcache_sha256 `0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11`
(entries 113,135); tool forever-db v0.2.0 (defs `3a7954cf`); export counters **not provided**
(manifest `export.note` = "not provided; pass --summary…") — honest absence, recorded as-is. Client
layer retrieved_at 2026-12-23T16:05:06Z (rendered as "Exported 2026-12-23T16:05:06Z" in the Details drawer).

Gate re-run at close of round: **MATCH** (same sha start and end; header above is the close stamp).

---

## Verdict: **GREEN** — every card-spec assertion verified first-hand against the deployed sha.

2 YELLOW findings filed (both in the new reputation ask view; detector-visible, cosmetic/a11y class,
no provenance impact). No REDs. Ticket routing in §F.

## 1. RELEASE-PIN-PREFLIGHT §11 — live surface

| Check | Expected | Observed | Verdict |
|---|---|---|---|
| `/data-releases` index | renders v2026.12.3, no mismatch banner | v2026.12.3 present; the only "banner" strings in the page are the `.banner-row` CSS class and the Details "Build banner" label — zero rendered "mismatch" text | PASS |
| `/data-releases/v2026.12.3` | v1.4 oracle pin rendered | `oracle-v1.4-2026-12-23.sqlite` · sha256 `d5fc48ca…f9e9b` · rules_version 1.4 · "Matches served yes" | PASS |
| `/api/v1/manifest` release block | `matches_served: true`, `mismatched: []`, `code.sha` = deployed sha | all three exact | PASS |
| `served_check` (detail API) | current release evaluated | `release_current: true`, **7/7 checks match** (build, client, world, oracle, eglink, annot, diff) — every `release_sha256 == served_sha256` | PASS |
| **Independent pin verification (not self-referential)** | disk files hash to the pins | `sha256sum` on `/home/ian/notthott-data/`: client `88f9458a…`, world `83b2e297…`, oracle `d5fc48ca…`, eglink `86714c79…`, annot `7dba40fe…` — **all 5 match the served pins**; diff pin `7d53ae4b…` matches the served diff envelope | PASS |
| Non-current release honesty | v2026.12.2 detail says not checked | API `served_check: {release_current: false, ok: null, checks: []}`; HTML: "Matches served **not checked — not the current release** … the served check applies to v2026.12.3" | PASS |
| Bad routes | honest 404s | `/data-releases/v9999.1.1` → 404 HTML; `/api/v1/data-releases/bogus` → 404 `{"error":"not_found"}`; trailing-slash variants → 200 equivalent | PASS |
| Boot preflight states | verified pre-merge (per card) | not re-attacked live; live surface only, per card scope | n/a |

## 2. Reputation overview intent — `/api/v1/ask` + `/ask` HTML

All 5 card-spec probes + 8 eval-row/adversarial probes, 15 total (full JSON:
`ask_probes.json` in the round workspace):

| Query | Expected (eval-02 @1ada816) | Observed | Verdict |
|---|---|---|---|
| "Stormwind reputation" | partial, faction 72, conflicts 612, per-source drawer | partial · 72 · `conflicts_total: 612` · drawer rows carry `chosen_layer world:questie/1.60.1.69893` vs `other_layer world:polestar/1.60.1.71346` with both amounts; HTML drawer renders both layer names (55×questie / 2×polestar hits) | PASS |
| "faction 72" | partial, rep_quest_count 700 | partial · `total_matching: 700` · "showing first 50 of 700" | PASS |
| "What rewards does Hydraxian Waterlords give?" | answered, conflicts 0 | answered · faction 749 · conflicts 0 · "1 rep quests", template_rows=1, item_links=2 | PASS |
| "which quests give Wildhammer Clan reputation?" | answered, 8 rep quests | answered · faction 471 · 8 quests, 0 conflicts | PASS |
| "which faction and what rewards?" | clarify, faction_not_specified | clarify · 8 faction candidates listed · "Which faction?" | PASS |
| "Timbermaw reputation" | ambiguous 576;2745;2746 | ambiguous, exactly those 3 candidates | PASS |
| "Zzyth Syndicate reputation" | not_found | not_found, "Reported, not guessed" | PASS |
| "what reputation is needed for Thunderfury?" | item_not_found (no hijack) | item.fact · item_not_found | PASS |
| "STORMWIND REPUTATION" / "stormwind  reputation" | case/whitespace tolerance | identical partial answer | PASS |
| bare "reputation" | clarify | clarify + candidates | PASS |
| "reputation of the Argent Dawn" / "Horde reputation" | pattern breadth | 529 partial 54 conflicts / 67 partial 534 conflicts | PASS |
| "faction 999999" / XSS payload | honest not_found | not_found | PASS |
| XSS echo (HTML) | escaped | payload renders as `&quot;&gt;&lt;script` — no raw script tag | PASS |

## 3. Cross-surface

- **Home chips:** `srchint` copy lists "vendors, trainers" ✓; the 2 QA-48 C3 pinned chips present
  (`“who sells coarse thread?”`, `“who teaches Frostbolt rank 1?”`, `button.ex.q[data-q]`, JS handler
  `.ex[data-q]` wired) ✓; the 2 trimmed old chips absent ("what is the item level of Thunderfury?",
  "compare Worn Shortsword and Worn Wooden Shield") ✓. The two bare `button.ex` search examples
  ("thunderfury", "worn shortsword") remain by design (search examples, not question chips).
- **Density:** `density_budget.py --base https://notthott.weedlun.me --budget toolkit/density-budget.json`
  (budget file read from `origin/main` = deployed sha): **`ok: true, breaches: []` — all 11 rows pass**.
  `/` reading **235 / 235** exactly at gate (card quoted 232; live equals the budget baseline `now`
  for `/`, which is also 235 — the card's 232 was a stale pre-landing probe; gate holds either way).
  DOM 235, `map_label_words` 0.
- **Impeccable detector 4.13.20** (TMPDIR=/tmp/imp-tmp):
  - `/` 1440×900: **0** · 390×844: **0**
  - `/data-releases` both widths: **0 · 0**
  - `/data-releases/v2026.12.3` both widths: **0 · 0**
  - `/ask?q=Stormwind+reputation` 1440×900: **2 findings** · 390×844: **3 findings** → triaged in §F.

## F. Findings (2 YELLOW + 1 discarded advisory + 1 observation)

### YELLOW-1 — skipped heading level on the new reputation ask view
- **Where:** `/ask?q=Stormwind+reputation` (deployed sha 1ada816) — new code `ask_surface.py` (PR #235).
- **Evidence:** detector 4.13.20 `skipped-heading` (warning): `<h1> "Ask"` followed by `<h3> "Quest
  reputation rewards (world:questie) (showing first 50 of 700)"` — no h2 between. Confirmed in served
  HTML: the reputation view's only heading below h1 is the h3; every other ask view tested
  (`?q=thunderfury` item view, `?q=who sells coarse thread?` vendor view) renders h1-only — the skip
  is unique to the reputation view.
- **Impact:** document outline break for screen-reader heading navigation; class = 1 view (the new one).
- **Fix routing:** code (ask_surface.py) — promote the section heading to h2 (or insert an h2). One-line fix.

### YELLOW-2 — nested card inside the reputation results card
- **Where:** same view. Detector `nested-cards` (warning): `div.reputation-ask > div.sources-tablewrap`
  — `.sources-tablewrap` carries its own `border + background: var(--panel) + border-radius`
  inside the card container (at 390px the detector sees "and 1 more").
- **Impact:** visual depth/noise on every reputation overview render; cosmetic, no data impact.
- **Fix routing:** code (ask_surface.py / page CSS) — drop the wrap's border/background, keep overflow-x
  for the table; separation by spacing/divider per house style.

### Discarded (WHITE) — unbalanced heading wrap (advisory, 390px only)
- h3 "Quest reputation rewards … (showing first 50 of 700)" wraps with its last line at 21% width at
  390×844. Advisory-tier; the YELLOW-1 fix (shorter heading copy / level change) addresses the same
  node. Not filed separately.

### Observation (not a ticket) — burst 429s under multi-fetch tooling
- The impeccable detector (several page loads per run) hit HTTP 429 twice this session after
  back-to-back density+detector runs; 12 sequential 1/s requests and a 40-parallel burst did **not**
  trip it. The 429 body is honest ("Too many requests. Retry shortly.") and the site recovered within
  a minute. Single-player browsing unaffected. Recorded so future rounds don't misread a 429 as a
  defect; no action requested.

## Check count

~40 checks: SHA gate ×2 (open+close), manifest + release envelope + 7-pin served_check, 5 disk
sha256 independent verifications, 8 release-surface route/state probes, 15 ask probes (API) + 2 HTML
render/escape checks, 4 home-chip assertions, 11-row density run, 8 detector passes, 6 malformed-route
probes. All card-spec assertions PASS first-hand; no REDs.
