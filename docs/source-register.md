# Source register

The standing inventory of first-party sources this product may read: five
surfaces, one probe each, a committed verdict per row. This document is the
source inventory; `docs/data-precedence.md` stays the authority on which tier
owns which field. A register row without a committed probe verdict is
`not-yet`, never assumed.

| # | Surface | Authority in the ladder | Probe | Cadence | Verdict |
|---|---|---|---|---|---|
| 1 | Blizzard CDN/TACT (unauthenticated) | tier 1 (client build) | the census: manifest keys → files → tables (levels 0–2) | build watcher fires the diff per build | **SHIPPED** via #553 / 9304176907: `manifest-keys-71427.json` — 1,187 BuildConfig + 10 CDNConfig keys (seqn 4194385, build 71427); `files-71427.json` — 1,250,209 file data ids / 2,201,969 content keys / 231,049 named entries / 275 loose install files; `census-1.60.1.71427.json` — 1,161 tables, 26 oracle tables (19 unchanged, 7 changed). Committed: the three JSONs under `data/importer/client-oracle/` |
| 2 | Game Data API (OAuth; creds in host env, never printed) | additional source, not a general authority tier (`docs/data-precedence.md` line 26) | api-census probe (market lane brief) | re-run with each market capture | **not-yet** until the market lane lands a committed `api-census.json` |
| 3 | Forever armory (Blizzard web, unauthenticated) | feeds the character-state path (`armory_parse.py`, proven) | armory-surface census: character proven; probe guild, realm, search and the SPA's JSON endpoints; named refusal per 404 | per build | **LANDED** via #554 / 7b24028f: 18 fixed paths; character page + 4 SSR sub-pages (`/character/saint-durgen`, `/achievements`, `/pvp`, `/collections`, `/reputation`) = 200 + SSR payload via the `characterProfileInitialState` marker; guild = 200 shell (SPA-only, roster behind `/graphql` persisted queries, unpersisted POST 400); realm list / search / roster tab / gear tab / character index = named refusals (404 absent or 500 shell, no payload). No quest log anywhere — that is the addon's dump. Committed: `data/importer/armory-census.json` + 18 captures |
| 4 | Our server world DB — derived from the client-data oracle (was: owner-staged) | tier 2 authority (drops, vendor stock, spawns — what the client cannot answer) | the oracle derivation build + the pinned overlay's hash-verified reads | re-derive on each build bump (routine, never panic — the 2026-12-15 ruling) | **SHIPPED** via #584 / 73db8e0af0: `wow_world_db_build.py` derives `wow_forever.db` from the pinned forge extraction at `1.60.1.71427`, per-table sha256-verified against `source.json` — items 19,377, spells 32,184, skill lines 154, item sets 545, recipes 2,307, reagents 7,956, all stamped `source=client-oracle@1.60.1.71427`. The world DB itself carries 179 `npcs` (the client identity band only — all `classification` 0, level/faction/zone NULL), 0 `quests` and 0 `item_sources`, and no spawn/vendor tables; the NPC pages join the pinned polestar `forever-db` overlay hash-verified against its `datapackage.json` declarations (npc 15,310 / spawn 63,784 npc points / npc-kind drops 36,838 at `2026.11.2`) and the reduced EG Link vendor cache from the newest build (177 vendors / 176 with entries / 2,731 entries, declared sha). The owner-staged framing is retired: CMaNGOS data of any vintage is dead as a source (`docs/decisions/2026-12-15-retire-cmangos-world-db-ruling.md`) |
| 5 | The addon (volunteer, opt-in) | tier 3 | the dump import pipeline | in flight (R6) | **LANDED** via t_b023a35b / PR #620 (squash 04508b1031, merged 2026-12-16T17:39:56Z): addon v1 #542 merged; the Lua addon is live in `notthott-addon` v0.25.0; planted `NotthottAddonDB` dump + all 57 `HermesAddonDB` captures import clean (175 characters); unknown root refused by name |


Rules from comment 135, verbatim in force:

- "A register row without a committed probe verdict is `not-yet`, never assumed."
- "A source cited in a rendered answer must appear in the register; the
  precedence gate (rule 5, shipped in #545's gate work) already forces every
  answer to print its tier — extending it to check the register is the
  eventual enforcement, not a new gate."
- "New-surface discovery is a census *diff*, not a human memory task: level-0
  key diffs (CDN), endpoint re-runs (API), and the armory probe catching new
  paths are the alarms."
- "The bright line stays: Wowhead is citation-only; the register records it as
  tier 4 with `never-pull`."

## How the register stays true

- Every row names the artifact that carries its verdict: a committed JSON, a
  capture, a PR, or a named refusal. A number without a source and an age is
  a finding, not a pass.
- The CDN row is a diff, not a snapshot: `testing/client_build_watch.py`
  flags build movement, and a new key (e.g. `hotfix`) is a first-class census
  diff surfaced by `manifests --check <previous>`.
- The armory probe re-runs per build and reports named refusals, not
  assumptions; the guild roster's absence at the probed paths is bounded to
  those paths.
- The addon row moved when t_b023a35b landed its import proof (PR #620,
  squash 04508b1031, merged 2026-12-16T17:39:56Z); #542's merge was only
  the v1 surface, not the import verdict.

This is an internal document: no new gate, no crawler, no Wowhead pull. The
precedence gate stays as shipped.