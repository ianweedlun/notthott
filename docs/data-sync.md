# Data sync — the build-bump runbook

The oracle chain is CDN/forge extraction → pinned store (`source.json`
pins per table) → world-DB build → read model → render → gates. A
client-data sync is **pin-and-refuse**: nothing silently re-points, ever.
What used to be manual is now machine-checked —
`testing/data_sync_gate.py` (CI, with the other gates) compares the
store's `source.json` against every downstream reference and fails naming
each stale spot. This page is the recipe from a new live build to a green
gate, in the order the chain itself flows.

**When you run this:** `testing/client_build_watch.py --watch` exits 10
(`build-bump`) the day the live `wowf` product moves past the recorded
pin. That is a re-pin decision, not an emergency — the oracle is the live
client's own tables, and holding at a superseded build pins a client
Blizzard already replaced.

Steps marked **[STAGED]** need host-local staged data under `wow-sync/`
(gitignored; declared in `data/importer/README.md`) and the staged
checkouts that `db_paths.py` names. Everything else runs from a plain
checkout.

## 0. What must move together

The gate enforces all of these in one run — a bump that strands any of
them is red, by name:

- `BUILD` in `data/importer/scripts/wow_world_db_build.py`
- the `--build` default in `data/importer/scripts/cdn_assembler.py`
- the tracked per-build census files under `data/importer/client-oracle/`
  (`files-<build>.json`, `manifest-keys-<build>.json`,
  `census-<full-build>.json` — exactly one of each, at the new build)
- the row-count pins in `testing/` (today the wago cross-check gate's
  ItemSparse/Item pins)
- `docs/client-data-index.md` counts (regenerated from `source.json`,
  per that doc's own rule)
- the build strings in `data/AGENTS.md`, `docs/STATE.md` live-state
  lines, and `docs/wdb-harvest.md`

## 1. Fetch and assemble the new build [STAGED]

Blizzard's product CDN is unauthenticated; every fetch is hash-pinned
(the CDN's own content keys) and priced before its GET (parallelism ≤ 2,
~175 MB store at 71427). The committed tool is
`data/importer/scripts/cdn_assembler.py`; the oracle manifest's
`extraction`/`assembler` sections are the recipe of record.

```sh
python3 data/importer/scripts/cdn_assembler.py self-test
python3 data/importer/scripts/cdn_assembler.py manifest --raw <raw-dir>
python3 data/importer/scripts/cdn_assembler.py indices  --raw <raw-dir>
python3 data/importer/scripts/cdn_assembler.py store   --raw <raw-dir> --store <store-dir>
python3 data/importer/scripts/cdn_assembler.py tables  --raw <raw-dir> --store <store-dir> --plan   # priced, no GET
python3 data/importer/scripts/cdn_assembler.py tables  --raw <raw-dir> --store <store-dir>           # the fetch itself
```

## 2. Forge-extract the client tables [STAGED]

The extraction runs polestar's `forge gamedata` from the pinned clones
(`wow-sync/clones/polestar` at `07a8b86ba`, WoWDBDefs at `3408a807c8` —
vendored per `vendor/MANIFEST.json`); `defs_commit` and `forge_commit`
are recorded in the exported `source.json` automatically. The driver is
`data/importer/scripts/client_extract.py`:

```sh
python3 data/importer/scripts/client_extract.py --wow <store-dir> census
python3 data/importer/scripts/client_extract.py --wow <store-dir> manifests --build-dir <build-dir>
python3 data/importer/scripts/client_extract.py --wow <store-dir> files     --build-dir <build-dir> --root-ekey <root-ekey>
python3 data/importer/scripts/client_extract.py --wow <store-dir> export    # CSVs + source.json
python3 data/importer/scripts/client_extract.py --wow <store-dir> reconcile --wago <wago-cache> --export-dir <export-dir> --out <dir>
```

Encrypted-section notes: a table whose `source.json` notes name a TACT
key is a partial read — skipped rows are recorded, never guessed. The
wago cross-check tier stays hash-verified; the reconcile record is
committed beside the census.

## 3. Stage the new store and re-emit the committed pins [STAGED]

A new build means a **new folder** under
`wow-sync/databases/polestar/data/sources/client-tables/<build>/` — never
an in-place edit (`source.json`'s own rule). The repository commits pins
and records, never game data:

```sh
python3 data/importer/scripts/client_oracle_fetch.py --emit-manifest <wago-cache> --export <export-dir>
python3 data/importer/scripts/client_oracle_fetch.py --verify <wago-cache>
python3 data/importer/scripts/client_oracle_fetch.py --self-test
python3 testing/client_build_watch.py --check        # re-record the ledger at the new build
```

The per-build census files (`files-<build>.json`,
`manifest-keys-<build>.json`, `census-<full-build>.json`) are REgenerated
by the driver in step 2 — the old build's copies are deleted, not kept
beside the new ones (the gate demands exactly one of each family).

## 4. Build the world DB — the BUILD constant bump, by name

`BUILD = "…"` in `data/importer/scripts/wow_world_db_build.py` is the
constant the drift gate holds against the store. Bump it to the new
build, then [STAGED]:

```sh
python3 data/importer/scripts/wow_world_db_build.py --store <client-tables>/<build> --out <wow_forever.db>
```

The builder refuses a store whose `source.json` build is not its `BUILD`
— pin-and-refuse, not guess-and-build.

## 5. Rebuild the read model [STAGED]

```sh
python3 data/importer/scripts/wow_read_build.py
```

A real build points `NOTTHOTT_HOME` at the staged tree (or sets
`WOW_KB_TARGET` / `WOW_READ_DB` per `db_paths.py` — see
`data/importer/README.md`); it stamps `build` from the world DB it read.

## 6. Re-render — byte-equality gates decide the goldens

Determinism binds at the artifact boundary: render output is a pure
function of (data, design version), and the corpus render is a ship
event (`docs/decisions/2026-12-15-determinism-artifact-boundary-ruling.md`).
The bump changed data, so pages legitimately change; the goldens decide,
byte for byte — never a hand-wave:

```sh
python3 testing/make_fixture_golden.py --check    # the fixture baseline (unchanged by a build bump)
python3 testing/real_model_gate.py               # the real corpus, supplied mode
```

The fixture goldens only regenerate if the fixture itself changed (it
does not in a build bump). Where the real corpus changed, the render is
re-verified with the double render → `diff -rq` recipe in
`docs/STATE.md`'s deploy notes.

## 7. Run the drift gate and fix what it names

```sh
python3 testing/data_sync_gate.py --self-test
python3 testing/data_sync_gate.py
```

It names each stale spot — the constant, the census files, the count
pins, the docs. Fix everything it names **in the same change**:
regenerate `docs/client-data-index.md` counts from the new
`source.json` (that doc's own rule — it is the map, the store is the
territory), update the live-state lines in `docs/STATE.md`, the
`docs/wdb-harvest.md` commands, `data/AGENTS.md`, and the wago
cross-check fixture + pins in `testing/max_durability_wago_gate.py`
whenever Item/ItemSparse rows moved.

## 8. PR

Normal discipline: branch off `main`, evidence in the PR body — the
gate's self-test output (plants dead by name), the gate green on the new
tree, the watcher ledger re-recorded — and squash-merge when green.

---

**Cross-links:** `docs/client-data-index.md` (what the oracle can and
cannot answer — regenerate its counts in the same change);
`docs/decisions/2026-12-14-client-oracle-cdn-extraction-ruling.md` (tier
1 is our own extraction; wago is the cross-check);
`docs/decisions/2026-12-15-lab-only-rea-and-reproducible-sources-ruling.md`
(runtime cache captures are a private validation tier — they check the
oracle, they never publish); `docs/data-precedence.md` (the ladder);
`data/importer/README.md` (staged-dependency rules).
