# Community feedback synthesis — Wowhead & ForeverDB -> Notthott improvements (2026-12-26)

Companion synthesis to the two full research records (raw fetched evidence saved outside git in `/home/ian/notthott-artifacts/` and their raw subdirectories):

- [COMMUNITY-FEEDBACK-WOWHEAD-2026-12-26.md](COMMUNITY-FEEDBACK-WOWHEAD-2026-12-26.md) — 16 pages read in full, 160/160 posts read on official WoW forum thread 2195404 plus 2 more full Blizzard threads, 10 Firecrawl-backed searches. Reddit pages blocked extraction and plain GET (403); all Reddit-only quotes are explicitly labelled `snippet_only` and never invented.
- [COMMUNITY-FEEDBACK-FOREVERDB-2026-12-26.md](COMMUNITY-FEEDBACK-FOREVERDB-2026-12-26.md) — 16 searches, 14 single-page extracts, 5 ForeverDB plain GETs (robots.txt + llms.txt + 3 allowed HTML pages), zero `/api/` requests. Direct public opinion on ForeverDB was small (4 opinionated threads) and is reported plainly as such rather than padded.

## Key findings -> what shipped on deployed code (same day, each code slice amy-BLESSED and merged/deployed by orchestrator)

### 1. Ask answer appearance and `templ` templates (owner directive + visual review of 20 before and 28 after screenshots)
- **What feedback said:** Wowhead users value a clean reference database (Blizzard thread 2195404: `"Wowhead is a good reference site or database, as long as that's what you use it for"`, 26 likes) and find cluttered/unintuitive layouts hard to use.
- **What we found on our own `/ask` before shots:** machine badges (`answered`, `spell.attr`, `item.class_mask`) above answers, duplicate entity headers, raw snake_case/JSON `FieldPairs` (`class_mask_mode`, `allowed_classes` `["Mage"]`) above answers, dungeon JSON tables overflowing 390px, 34 identical rows on cost answers, tiny locate pins without legends.
- **Shipped:**
  - PR #335 (`48a8a194`) — rich answer views converted into typed `templ` components (`answer_templates.templ`) instead of string-built `@templ.Raw(vm.ViewHTML)` on converted modes; single `<h2>` answer first; machinery collapsed into `Where this came from` disclosure; compact icon candidate rows; framed locate map with legend. Binding amy BLESS `edc611b2` (20/20 JSON parity, 27/27 OpenAPI, 14/14 DOM pages, density 13/13 ok, Impeccable 0 non-advisory). Three post-template vision reviewers (`PIXELS RECEIVED` on 24 screenshots) reported 0 blocking layout defects.
  - PR #337 (`38e7546`) — copy polish fixing `reSourceSentence`/`reGapsSentence` `[^.]*\.` truncating `"1."` off version numbers into orphan `.60.1.71619)` text, removing raw `quest.prereq`/`breadcrumb: true` prose outside `<details>`, and moving duplicate unit-less `cast_time_ms 1500` rows into disclosure while preserving `item.class_mask` armor-proficiency note and 0-diff `partitionFieldPairs`. Amy BLESS `17c24c5d`.

### 2. Quest location guidance without stale comment folklore (Wowhead praise P1 + comments trust failure C6)
- **What feedback said:** top-liked praise for Wowhead is quest comments pointing out cave entrances and unclear objectives (Blizzard thread 2195404: 31 likes and 28 likes on Nov 2025 posts); its pain is outdated vanilla/TBC comments contradicting current data and high-upvote folklore. Community also distrusted ForeverDB AI-slop/PTR data (`foreverdb` report C1–C5).
- **Shipped:**
  - PR #331 (`f68cd3f6`) — quest maps now plot verified `world:questie` `npc_spawn` representative pins for `kill` `typed_objectives` targets (e.g. `/quests/12` now marks Defias Trapper NPC 504 and Defias Smuggler NPC 95 on Westfall), in both HTML (`#8fb3e8`, `O` suffix, legend) and `/api/v1/quests/{id}` `fields.map_pins` (`role: "objective"` additive enum). Quests without giver/finisher pins but with plottable kill targets get their map. Amy BLESS `61758995`.
  - PR #338 (`ade34908`) — fixed `npc.quests_given` provenance truth/determinism bug where `view.provenance` cited one random quest title's layer per request and `body` hardcoded `world:questie`. Now `view.provenance` lists the sorted actual relation layers (e.g. both `world:polestar (1.60.1.71346)` and `world:questie (1.60.1.69893)` on Marshal McBride) and body names the real layers; 12/12 live calls identical after deploy. Amy BLESS `148f9b75`.
  - Earlier same wave (Wave 4 PR #330 `048b42ba`, amy BLESS): entrance/rare/locate aliases, `quest.prereq` linked breadcrumb-vs-prereq answers, and `zone.npcs` held zone NPC answers.

### 3. Intuitive filters instead of raw internal IDs (Wowhead C10 layout/findability complaints)
- **Shipped:**
  - PR #332 (`d1ee7db6`) — `/zones` `continent` options now show client `Map.MapName_lang` names (Map 0 was mislabelled `Continent 0 (none)`; now `Eastern Kingdoms`, Map 1 `Kalimdor`, map 33 `Shadowfang Keep (map 33)`, placeholder maps `Map <id>` without leaking `<unused>`/`Scott Test`) and `state` options explain `no_uimap`/`ok`/`quest_sort` truthfully. Option values and filter params unchanged. Amy BLESS `5a560a64`.
  - PR #333 (`1f3caa85`) — `/search` kind filter options and summary show distinct human labels (`Items` vs `Item detail rows`, `Rare NPC records`, `Taxi flight paths`) instead of raw storage snake_case keys. Amy BLESS `ed6e8203`.

### 4. Surfacing held ForeverDB-derived rare data with positive-only honesty (ForeverDB cross-check §4 quick win)
- **Shipped:**
  - PR #336 (`7c23cef`) — `/api/v1/npcs/{id}` now emits `rare_status`, `rare_src`, `rare_build`, `rare_commit` (`null`), `rare_evidence` matching the already-published `NpcRecord` OpenAPI schema (zero spec edits; closes spec drift), and `/npcs/{id}` renders a `Rare status` row with `community:foreverdb` provenance drawer only for `listed` NPCs (`not_listed` and build-drift `unknown` never display as "not rare"). Amy BLESS `f7e2ee65` (cycle 2 after script-port harness REFUSE cycle 1).

### 5. Explicit verifiable "no ads / no trackers / no AI-written answers" proposition (Wowhead C1–C3, ForeverDB AI-slop distrust)
- **Shipped:**
  - PR #334 (`8b7cdcfc` -> merged into `8b7cdcf8`) — homepage `<p class="home-trust">` copy: `"No ads, no third-party scripts, no trackers, no news feed. Deterministic answers — never written by an AI — with layer and build provenance."` Backed by automated probe `scripts/verify_home_trust.sh` asserting 0 non-first-party scripts and 0 external `src`/`href` URLs on sampled pages; home Method M reading words stayed within the existing 235-word budget. Amy BLESS `23c28eea`.

## Deliberately NOT chased (out of scope, owner-only, or unheld)
- User comment system or importing/republishing Wowhead comments/screenshots: ToS/legal and owner scope call (default: no — keep `/corrections` audit only).
- Gear/BiS planners, DPS simulators, simulated tier lists, talent calculators: house out-of-scope list and directly distrusted by the very communities surveyed.
- `$o` / negative-`abs` spell token formula display rules: `ORACLE.md` rules-bump decision is owner-only (`rules_version` unchanged at `1.5.1`).
- Item stat facets: live item fields do not carry item-stat arrays — needs client DB2 measurement before any claim; never faked.

## Final deployed state at synthesis time
- Product deployed SHA: `ade34908c39d70ad6bd0ea947efe4107d8c758a1d9fb6d0762adaafdb947364b` (`deploy.commit` and manifest `code.sha` equal it; `check-sha.sh` prints `verdict MATCH`).
- Served DB `oracle_v2_b1_prod_02a730c3`, `canon-reprohash` matches, release `v2026.12.6` `matches_served: true` with `mismatched: []`.
- Docs-only commits of these reports intentionally do NOT run `deploy.sh`, keeping production pinned to the deployed product SHA above.
