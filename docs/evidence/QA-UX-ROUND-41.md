# QA-UX-ROUND-41 — trainers surface on ab0feff (page↔API parity, D3=A two tiers, honest states, detector both widths)

Date: 2026-12-23 (EST), evidence gathered 20:05–20:15 EST. New dated report; historical
reports are dated evidence records and were not edited.
Card `t_399a6219` (child triage `t_c9343172`). Deployed landing: PR #178 squash of BLESSED
684185a → `ab0feff`. Skills loaded: `notthott` (qa-deploy-gate, live-probing references);
`notthott-qa` playbook = the notthott skill's QA references (no separate skill installed).
Vendors lane = authoritative QA-UX-ROUND-39 (`t_c49b60cc` chain, PASS GREEN, 0 RED / 1 YELLOW);
drop sources = QA-38/40 (RED-1 re-attacked GREEN). This round covers trainers (§6.C).

## 0. Deploy-SHA gate (hard gate #1, first action)

```
$ /home/ian/notthott-serve/check-sha.sh ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451
deployed_sha   ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451
target_sha     ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451
manifest_code  ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Full 64-hex, exit 0, run at open (20:05 EST) and **re-run at close (20:15 EST): still MATCH**
— the pin did not move mid-round, so this verdict covers exactly `ab0feff…`. Data provenance:
build 1.60.1.71619 / key `2544a6cbf19971cf97258bcc87b3285c` / enUS / cdn; hotfix applied,
dbcache_sha256 `0f6e676bdbc1…`; exported_at `2026-12-23T16:05:06Z` (Details drawer + spell
API envelope agree). Oracle rules v1.3.

## 1. `/trainers` list — page↔API parity (re-measured, not pasted)

`GET /api/v1/trainers` → 200, `kind=trainer_index`, `total=423`, `page_size=50`:

| metric | API (measured) | brief §6 | page render |
| --- | --- | --- | --- |
| total | 423 | 423 | `423 total trainer NPCs` ✓ |
| recorded (EG) | 15 | 15 | `15 trainers recorded by players through EG Link` ✓ |
| class_trainers | 222 | 222 | `222 class-trainer NPCs` ✓ |
| trainer_sets | 51 sets / 216 npcs | 51/216 | `51 sets · 216 distinct NPCs` ✓ |
| cjber_union | 417 | 417 | `417 cjber union` ✓ |
| overlap | 21 | 21 | `222 class + 216 sets − 21 overlap` ✓ |
| eg_cjber_overlap | 9 | 9 | `9 EG trainers also appear in cjber` ✓ |

Arithmetic check (terminal-verified): 222 + 216 − 21 = 417; 423 − 417 = 6 EG-only — the page
sentence states exactly this decomposition. Sampled page row vs API row (page 1):
`Brother Wilhelm (NPC #927) · 147 services · 1 player · 2026-12-19 · EG Link observed` =
API `recorded.services_count=147, sources_players=1, last_seen=2026-12-19` for `/api/v1/trainers/927`.
Page 2 (`?page=2`) returns 50 rows (Snarl #1383 first) — pagination live.

## 2. `/trainers/{id}` — the three record shapes + honest 404/400

- **`/trainers/927`** (200): both layers — `Layers: EG Link observed (build 1.60.1.71542) ·
  cjber class trainer: PALADIN (build 1.60.1.71542; server-derived, low confidence)`. EG tier
  head `Recorded services (EG Link — primary observed tier)` with sparse-sample copy
  `Services observed by 1 player(s); sample, not a complete trainer spell list.` API:
  `availability=available`, `services_count=147`, `eg_recorded=true`, `cjber_class=PALADIN`. ✓
- **`/trainers/542`** (200): partial — API `availability=partial`, `missing=[recorded_services]`,
  `gaps=[eglink_trainer_not_recorded]`, `cjber_class=DRUID`, `recorded=null`. Page renders only
  the cjber tier (`Class trainer list (cjber — server-derived, low confidence)`, `Class: DRUID ·
  trainer_index: 0 · Class spell count: 171.`) and the Layers line states exactly which layers
  exist (eglink absent = honest absence, not an invented "teaches nothing" claim). ✓
- **`/trainers/1383`** (200, third shape, profession set): API `availability=partial`,
  `cjber_set_ids=[11,13,16]`, `gaps=[eglink_trainer_not_recorded]`. Page: `Profession trainer
  set (cjber — server-derived, low confidence)`, per-set `Set #11` section, co-set trainer NPC
  cross-links, recipe/fee table with `server-derived, low confidence` per row. ✓
- **`/trainers/999999`** → 404 `Trainer not found — Notthott`; API → 404 `{"error":"trainer_not_found"}`. ✓
- **`/api/v1/trainers/abc`** → 400 `{"error":"invalid_id"}`. ✓

## 3. `/spells/1020` #taught-by ↔ `/api/v1/spells/1020` taught_by — D3=A two-tier separation

API: `taught_by.availability=available`, `recorded_count=1`, `class_count=1`, `set_count=0` —
exactly the brief. Recorded row = `npc_id 927, Brother Wilhelm, Rank 2, level 50,
costs_decoded [Friendly: 2g 30s from client:GlobalStrings.FACTION_STANDING_LABEL5]`;
class row = `PALADIN, level 50, fee 28000, skill_line 267, confidence "server-derived, low
confidence", caveat "Class-level list: cjber does not record which individual NPC teaches
this spell."`; `set_rows: []`.

Page `#taught-by` renders **two separate tiers, never merged**:
1. `Recorded trainers (EG Link: primary observed tier)` — EG CC BY 4.0 attribution, table
   row Brother Wilhelm / Rank 2 / 50 / `Friendly: 2g 30s` / `1 player(s)`.
2. `Class trainer list (cjber: server-derived, low confidence)` — cjber GPL-3.0 attribution,
   PALADIN / `server-derived, low confidence` / 50 / 2g 80s / 267 / the per-tier caveat.

Attribution is per tier; the two layers are never merged into one table. Copy nit (WHITE,
discarded): the /trainers index uses `Recorded trainers (EG Link — primary observed tier)` /
`Class trainer lists` while the spell page uses `(EG Link: …)` / `Class trainer list` —
same concept, slightly different strings; not player-visible pain.

## 4. Provenance / build-gap honesty + dict-repr sweep

- `Served client 1.60.1.71619` + `Layer builds: world:eglink 1.60.1.71542 · annot:cjber
  1.60.1.71542 (served client 1.60.1.71619)` on every tested trainers page and the spell
  taught-by panel — the 71542-vs-71619 build gap is stated, not hidden. The "Where this came
  from" table on /spells/1020 pins `taught_by (EG) 1.60.1.71542 (served 1.60.1.71619)`. ✓
- Raw Python dict-repr tokens (`{'…'`, `': '`, `&#x27;`) — **0 hits across all 6 fetched
  trainers/spell pages** (trainers list, 542, 927, 1383, 404 body, spell 1020). The shared
  `client_build` fix from QA-38/40 holds on this surface. ✓

## 5. Impeccable detector — both widths (hard gate #2)

`impeccable detect --json` (bundled CLI, TMPDIR=/tmp/imp-tmp), URLs × {1440x900, 390x844}:

| URL | 1440x900 | 390x844 |
| --- | --- | --- |
| /trainers | 0 | 0 |
| /trainers/927 | 0 | 0 |
| /trainers/542 | 0 | 0 |
| /spells/1020 | 1 advisory `flat-type-hierarchy` | 1 advisory `flat-type-hierarchy` |

The one finding is the **known advisory class** already baselined 2026-12-22 on `/spells/87`
(b93354e): spell-record pages carry a flat type hierarchy. Triaged: pre-existing class on the
spell surface, not introduced by `ab0feff`, no trainers surface affected. Detector baseline
diff: the `body-text-viewport-edge` (footer > div) advisory that hit **every** page at 390 in
the 2026-12-22 baseline is **gone on all four tested pages** — the ≤480px footer padding fix
holds. Harness note: the detector's bursty subresource loads tripped the proxy burst limiter
mid-sweep (see YELLOW-1); re-runs after the 7s retry-after completed clean.

## 6. Coverage gate (hard gate #3)

1. Deploy-SHA gate — §0, MATCH at open and close.
2. `toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me` → same matrix
   as the previous sweep (QA-40): 66 OK / 32 N-A / **2 MISSING**, both `media_model`
   template-facet absences (`item.media_model`, `npc.media_model`) — **no OK→MISSING flips**,
   and both cells are **already carded in FEATURES.md §4** (docs/evidence/QA-UX-ROUND-40.md line 109; the
   coverage-dashboard row's 2 `media_model` definition diffs are stated there). No GAP-RED.
3. Unannounced player-question parity pass (omnibar, surface the last card did not touch):
   `brother wilhelm` → npc #927 (1 hit, exact); `califex` → npc #542 (exact); `divine shield` →
   spell #1020 among 7 hits (items + spells, correct tiering); `trainer` → 109 hits led by
   trainer-named NPCs (`Secondary Skill Trainer`, `Undead Druid Trainer`), object, faction —
   no dead ends. The question "who teaches Divine Shield rank 2" is answered by
   omnibar → `/spells/1020` → `#taught-by` in 2 interactions (named trainer, rank, level,
   cost). At `/ask` the same phrasing dead-ends honestly (`not_found`, "Reported, not
   guessed") — see YELLOW-2.
4. Detector baseline diff — §5 (footer-390 advisory cleared; flat-type-hierarchy advisory
   persists on spell pages).

## 7. Control-surface regression sweep

`/` 200 · `/items/14047` 200 · `/vendors` 200 · `/vendors/66` 200 · `/items/99999999` 404 ·
`/api/v1/search?q=&limit=abc` 400 · `/api/v1/items/abc` 400. `/diff` → 503 with
`Diff not configured — no pinned diff artifact is attached to this server.` and
`/data-releases` → 503 with `No release metadata is attached to this server. Releases are
minted by an operator at release creation; none is recorded here yet.` — both honest
not-configured states as the card expected (prod unit has no sidecar flags attached); judged
honest, not failed. Nav on every page carries Trainers + Diff + Data releases links; build
banner (1.60.1.71619 / key 2544a6cb / ab0feff / enUS / hotfix applied / exported
2026-12-23T16:05:06Z / forever-db v0.2.0) consistent across all pages.

## 8. Density budgets

`python3 toolkit/scripts/density_budget.py --base https://notthott.weedlun.me` → exit 0,
**every gate row `ok`** (/models/coverage 532/1500, /zones/44 510/800, /quests/5 476/487,
/npcs/2671 284/295, /items/19019 429/440, /items/733 386/397, both /ask rows 147–146/158–157,
/ 224/235, /vendors/66 363/374, **/trainers/542 208 reading / 219 gate — ok**). Trainers
rows within budget. Ad-hoc Method-M reading counts for the non-gated trainers routes
(recorder observation, no gate rows exist): /trainers 2681 (full-corpus index, all tiers
enumerated — same shape as /vendors, dense by design), /trainers/927 1250, /spells/1020 421.

## 9. Findings — pragmatism filter

**RED: none.** (0 REDs against `ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451`,
build 1.60.1.71619, key 2544a6cbf19971cf97258bcc87b3285c.)

**YELLOW-1 — proxy burst limiter at ~85 requests / <2s per IP (retry-after 7).**
Measured live: 88 rapid requests (1 full-page subresource walk + page loads) → first 429 at
request #86, 1.8s in; `retry-after: 7`; second burst of 30 plain sequential GETs does NOT
trip it, so the bucket is burst-shaped (~85/window), not a low QPS cap. The 429 body is the
branded honest page (`Rate limited — Notthott · Too many requests. Retry shortly.`), so the
failure mode is graceful. Why YELLOW not RED: a normal session (one page + omnibar) never sees
it, but a Wowhead-style player middle-clicking 5–6 search results at once (50–100 subresource
fetches in ~1s) can. Not previously carded (QA-40 has no 429 finding; FEATURES §open-question
line 616 asks "no rate limit?" for the API — the proxy answer is now measured: there is one).
Route: any; repro: fetch ~85 URLs from one IP in <2s.

**YELLOW-2 — ask dead-ends on trainer-phrased questions while the data exists (same class as
QA-39 YELLOW-1, trainer instance).** `GET /api/v1/ask?q=who+teaches+divine+shield+rank+2` →
`not_found`, intent misrouted `item.fact`, reason `item_not_found`, `suggestions: []` — while
`/spells/1020 #taught-by` names the trainer (Brother Wilhelm, Rank 2, 50, Friendly 2g 30s).
Also `q=divine+shield+rank+2` → item_not_found (spell #1020 subtext is "Rank 2" but the "rank
N" phrasing is not normalized into spell.fact), and `q=divine+shield` returns item-only
candidates (two Librams) with the spell absent from candidates. Control: `q=how do I get
spell Fireball?` → `spell.fact` + 3 spell suggestions (known eval behavior works). QA-39
YELLOW-1 filed a vendor ask/search parity follow-up card; this is the trainer instance of the
same class — **not re-filed as new**; evidence recorded here so that card's scope can cover
trainer phrasing. Not a RED: ask copy is honest ("Reported, not guessed"), the omnibar
answers in ≤2 interactions, and Wowhead has no NL ask at all.

**WHITE (discarded):** tier-heading copy differs across surfaces (em-dash vs colon, "lists" vs
"list" — §3); /trainers index reading density 2681 words (full-corpus index by design, no
gate row); "trainer" search does not return a dedicated kind row (NPC/object/faction hits are
correct — there is no trainer kind, and the nav link is one click away).

**GREEN-1 (worth stealing/keeping):** per-tier faction-standing cost decode on trainer
services — `Friendly: 2g 30s` with provenance `client:GlobalStrings.FACTION_STANDING_LABEL5`
per row is a Wowhead-parity beater, and the co-set trainer cross-links on set pages
(Snarl → 18 sibling NPCs, all linked) is exactly the "who else teaches this" navigation
Wowhead makes you scroll for.

## 10. FEATURES §4 line 339 evidence (reported, NOT flipped — triage owns the record)

Brief §7 requires BOTH vendors (§6.B, QA-39) and trainers (§6.C, this round) GREEN + API
parity. Evidence now complete:

- **Vendors (authoritative QA-UX-ROUND-39, `t_c49b60cc` chain, deployed ab0feff): PASS
  (GREEN)** — 0 RED / 1 YELLOW / 1 GREEN / 3 WHITE; API parity verified there (68/1,062/570
  counts, sold_by contract, key5 238/238).
- **Trainers (this round, same deployed sha ab0feff…): GREEN** — 0 RED / 2 YELLOW / 2 WHITE /
  1 GREEN; page↔API parity measured (§1–§3: 423/15/222/51/216/417/21/9 all equal, D3=A
  two-tier separation never merged, honest 400/404/503 + sparse-sample copy + build-gap
  labels + zero dict-repr; detector 0 errors on all trainers routes both widths; density
  gate rows all ok).

Both lanes GREEN on the same deployed sha with API parity — the §4 line 339
"Vendors / trainers" row (`wait-for-data`) is eligible to flip. The flip is NOT performed
here; the triage loop owns the record.

## §Triage

_Placeholder for the orchestrator (append-only; do not edit §verdict above)._

---

**Verdict: GREEN.** 0 RED / 2 YELLOW / 2 WHITE / 1 GREEN against deployed
`ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451` (check-sha MATCH at open
and close), build 1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c), oracle rules v1.3,
exported 2026-12-23T16:05:06Z. ~45 checks: gate ×2, 8 page↔API fetch pairs, 4 detector runs
(both widths), gap probe, density gate (10 rows), 4 omnibar queries + 4 ask queries + 1 ask
control, control sweep (7 routes), dict-repr sweep (6 pages), arithmetic parity check.
