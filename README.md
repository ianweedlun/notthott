# Notthott

Notthott is a provenance-first, open-source reference for WoW: Forever —
items, spells, quests, and NPCs shown with the build, locale, hotfix, and
source they came from — plus a deterministic ask interface that answers from
that data rather than generating freeform text. It is at a private spike
stage: it is not a Wowhead replacement and does not claim completeness, and
any value it cannot source is reported as missing rather than filled in.

## Disclaimer

Notthott is an independent, non-commercial fan project. It is not affiliated with, endorsed by, or sponsored by Blizzard Entertainment, Inc., Wowhead, or Thottbot. World of Warcraft and Blizzard Entertainment are trademarks or registered trademarks of Blizzard Entertainment, Inc. in the U.S. and/or other countries. Game data and other marks are the property of their respective owners. Values are shown with per-record build/locale/hotfix/source provenance; missing data is reported as missing.

## Licensing and data boundary

- **Code:** AGPL-3.0-only (see `LICENSE`). If you host a modified version
  for others to use over a network, you must make its source available to
  those users.
- **Blizzard client data:** display-only, and **not in git**. The project
  reads a private client export at runtime; no Blizzard data is committed
  to this repository, and there is no bulk export and no asset pack.
- **World-layer data (quests, NPCs, objects):** sourced from QuestieDB
  (the Questie team's Forever flavor), imported into a private SQLite
  database outside the repo. See `THIRD_PARTY-NOTICES.md` for the exact
  upstream commit and licensing status — note in particular that QuestieDB's
  historic contributions are unlicensed, which is one reason that data is
  never redistributed from here.
- **Client art** (icons and the like) lives outside the repo, in a private
  sidecar directory, and is not committed either.

## Running it

The toolkit serves the reference from a private SQLite export that lives
outside the repo:

```sh
cd toolkit
notthott serve --db <private sqlite>
```

See `toolkit/README.md` for full CLI/serve usage, and `docs/evidence/SELF-HOST.md` for
the self-host runbook (deployment, backups, upgrades).

## Repository layout

- `PLAN.md` — plan of record: current build pin, phase status, and the
  verification evidence behind each claim.
- `DESIGN.md` — the site's design language (look, tokens, interaction
  model).
- `docs/evidence/SELF-HOST.md` — how to run and operate your own instance.
- `docs/evidence/QUEST-SLICE-BRIEF.md` — the quest vertical slice: scope and acceptance.
- `toolkit/` — the `notthott` CLI/SDK, server, and validation harness;
  start with `toolkit/README.md`.
- `THIRD_PARTY-NOTICES.md` — upstream sources and their licensing status.
- `NAME-CLEARANCE.md` — name screening and the disclaimer above (§4).

## Honest limits

- **Pinned build:** data is pinned to Forever build `1.60.1.71542`, enUS,
  single-locale. Other builds and locales are not covered.
- **Private data:** the PostgreSQL databases the server needs live outside the
  repo and are not distributed; you need your own export to run an instance.
- **No bulk export, no asset pack:** the interface is read-only and
  per-record by design; there is no way to dump the dataset or the client
  art from this project.
- **Spike stage:** coverage is whatever the pinned export and the imported
  world layer actually contain. Gaps are shown as gaps.
