# WDB harvest: capturing the client's Cache/WDB runtime caches

The receive-side capture route (recon t_13f91124, verdict FEASIBLE): the
71427 client writes its server-answer caches to disk itself —
`Cache/WDB/<locale>/{questcache,creaturecache,gameobjectcache,npccache,
pagetextcache,petitioncache}.wdb` — and `data/importer/scripts/
wdb_parse.py` reads them with no unpack, no debugger, no hook. This
document is the procedure: where the files land, how a capture is
stamped, and what may never happen.

**Tier line: captures validate, they do not publish.** A runtime cache
is a private validation tier, not a publishable source (owner ruling
2026-12-15,
`docs/decisions/2026-12-15-lab-only-rea-and-reproducible-sources-ruling.md`,
decision 2): another person's cache holds whatever they happened to
encounter, so an artifact built on it is not reproducible. Decoded
values are checked against the oracle-derived world DB to confirm the
oracle is right — they feed nothing to the public site unless the value
is independently re-derivable.

## The coverage rule (binding, from the card and the recon)

We do NOT run the Forever server; it is Blizzard's live product
(`wowf`). Coverage grows only by:

1. **Real, supervised play sessions** — the owner plays; the client
   caches what that session actually encountered. This is the addon
   path's twin, no addon needed. Owner-consented capture.
2. **Vendored community datasets** (pfQuest/Questie) for breadth,
   cross-validated per the fit + independent validation doctrine.

A scripted headless client mass-querying the live server is botting
(ToS) and is out of scope absent an explicit owner ruling. The
"headless runs" below mean running the already-installed client to
reach login/char-select for harness work — never a query farm.

## Where the cache lands

The client writes `Cache/WDB/<locale>/` under its **install root** —
the folder containing `Wow.exe` (`DBCache_GetLocalizedWdbDir` builds
(locale; recon ported to `docs/lab-boot.md`). `<locale>` is the client
locale, e.g. `enUS`.

- **Supervised sessions:** the machine the owner plays on, under that
  install's root. Same rule everywhere; the path follows the install.
- **Headless Wine runs (the lab):** the install root is the drive path
  the Wine prefix maps. Today's lab store is host-local at
  `/home/ian/notthott/wow-client` (`.build.info` + `Data/`; the game
  install itself is the successor card's lever — the bootable-store
  lane stopped at the CAS wall, t_8fca9135; the harness itself is
`docs/lab-boot.md`). **Verification step
  before the first parse, never an assumption:** after the first run
  that reaches a server, confirm where the files landed —

      find <install root> -name '*.wdb' -path '*Cache/WDB*'

  If the prefix mapped the install differently, the found path is the
  answer; update this line with the measured path in the same change
  that parses the first real capture.

The client keeps these files between sessions and appends/rewrites per
locale — a cache on disk is *running evidence*, not a stable dataset.
That is why the stamping step below copies before anything parses.

## Stamping a capture (before any parse)

Never parse a cache in place; never let two sessions share a capture
dir; never let a clock pick the stamps. For each capture:

    python3 data/importer/scripts/wdb_harvest.py --stamp \
        <install root>/Cache/WDB/enUS \
        <wow-sync-home>/databases/client-cache/enUS-71427-<session-date> \
        --build 71427 --locale enUS --session-date <session-date> \
        --origin supervised --now <ISO-8601 instant> \
        --note "what the session did"

- `--session-date` is the play session's date, given explicitly.
- `--origin` is `supervised` (owner played) or `headless` (harness
  run reached a server). A `headless` capture is admissible only from
  a run that respects the coverage rule above.
- `--now` is the stamping instant, injected — the tool never reads a
  clock (the market-pin rule).
- The capture id (`<locale>-<build>-<session-date>`) is the directory
  name; a second session that day is `-2`, `-3`, … — `wdb_harvest.py`
  refuses to overwrite an existing capture (`capture-exists`).

Verify byte-truth any time later:

    python3 data/importer/scripts/wdb_harvest.py --verify <capture dir>

which recomputes every sha256 against the pinned `meta.json` and
refuses drift by name (`capture-drift`). The data homes are host-local
and pinned, never committed (the tooling/data split, skill
`wow-data-mining` § Reproducible work).

## Parsing a stamped capture

    python3 data/importer/scripts/wdb_parse.py \
        <capture dir>/questcache.wdb --expect-build 71427

The parser refuses, by name, a capture whose header build disagrees
(`build-mismatch`), an unknown signature, a zero-length marker
mid-file, a truncated record, or a payload that does not decode
exactly. Any refusal exits 1 and names itself; nothing is silently
accepted.

## The decode-validation gate (armed, not yet fired)

The record layouts (quest v12, creature v4, gameobject v4) are ported
from the pinned polestar clone and round-trip through the plant gate
(`testing/wdb_parse_gate.py`), but 71427's exact layout is UNCONFIRMED
until the first real flush exists. When it does: decode WQST/WMOB
payloads and validate the extracted ids and shared fields against the
oracle-derived world DB (t_dd6d2d18) — every disagreement is named,
never silently accepted, and the client-cached values enter
`docs/data-precedence.md` as a validation-only tier (see the
runtime-cache capture section there). Until that gate passes, decoded
values are provisional and answer nothing.
