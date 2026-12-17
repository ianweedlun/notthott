# Contributing data: the derivation quickstart

The one path from a fresh clone to a gated change, with no host-side
knowledge assumed. The oracle for everything the client can answer is
the game data itself, assembled from Blizzard's unauthenticated CDN
(`docs/decisions/2026-12-14-client-oracle-cdn-extraction-ruling.md`);
the precedence ladder that decides who answers what is
`docs/data-precedence.md` — never re-derived here.

## What the repo pins vs. what is staged

The repository commits **pins and tools, never game bytes** (the client
art gate and the `.gitignore` enforce this):

| committed (pins) | host-local (staged, gitignored) |
|---|---|
| `data/importer/client-oracle/manifest.json` — per-table sha256, rows, bytes, the wago cross-check pins | `wow-sync/` — the staged data home: the KB, the polestar clone and its `client-tables/` extraction, the wago caches, the CASC store |
| `census-1.60.1.71427.json`, `files-71427.json`, the reconcile record, `wow-exe-pins/`, `listfile-pins/` | `wow-client/` — the lab's client install store |
| every producer/gate script under `data/importer/scripts/` and `testing/` | `db_paths.py` — host paths beside the staged KB (see `data/importer/README.md`) |

Anything host-local below is marked **[STAGED]**: the step is real and
documented, but it reads data that does not travel with the clone. Every
hermetic step runs on a fresh clone with `git`, `python3` (stdlib only)
and `cargo` — nothing else.

## 1. Clone

    git clone https://github.com/ianweedlun/notthott.git
    cd notthott

## 2. Assemble the oracle from the CDN (no auth, hash-pinned)

`data/importer/scripts/cdn_assembler.py` builds a forge-readable CASC
store straight from the CDN — no installer, no credentials. Every slot
is priced before its GET, parallelism is capped, and any unpriced or
missing slot is a named refusal, never a silent skip. Pick a raw dir
and a store dir outside the tree or under `wow-sync/` (gitignored);
every command takes them explicitly:

    python3 data/importer/scripts/cdn_assembler.py self-test
    python3 data/importer/scripts/cdn_assembler.py manifest  --raw "$RAW"
    python3 data/importer/scripts/cdn_assembler.py indices    --raw "$RAW"
    python3 data/importer/scripts/cdn_assembler.py store      --raw "$RAW" --store "$STORE"
    python3 data/importer/scripts/cdn_assembler.py tables     --raw "$RAW" --store "$STORE"
    python3 data/importer/scripts/cdn_assembler.py wow-exe    --build 71427 --variant big|small

(`all` runs the chain; `--plan` on any step prints the priced plan with
no GET.) `store` assembles the CASC store and `tables` extends it with
the manifest's pinned DB2 slots — the result is readable by a forge
like an installed client. The build key is pinned:
`testing/client_build_watch.py --check` refuses a census or pin that
names another build, and `--watch` (manual probe, not a gate) exits 10
by name the day the product moves.

Both steps decode names through the WoWDBDefs manifest — a **[STAGED]**
pinned checkout; point the assembler at it (inside the staged checkout
the default just works):

    export CDN_ASSEMBLER_DEFS="<staged>/wow-sync/clones/polestar/data/sources/wowdbdefs/manifest.json"

Measured at build 1.60.1.71427 (2026-12-15, fresh clone): 1,425
archive indices (127 MB); encoding 141 MB + root 39 MB + the pinned
AreaTable slot → a 180 MB store; `tables` then priced the manifest's 34
DB2 slots at ~2.6 MB and extended the store to ~183 MB.

The CSV export the ladder cites is the forge route — same store, tables
decoded to `client-tables/<build>/` with a per-table `source.json`:

    python3 data/importer/scripts/client_extract.py \
        --forge <forge binary from the pinned polestar clone> \
        --wow "$STORE" --defs <WoWDBDefs checkout> \
        export --out "$TABLES"

`--forge` and `--defs` are **[STAGED]** dependencies (the pinned
polestar clone under `wow-sync/clones/polestar` and the WoWDBDefs
checkout, both recorded in staged manifests); the export itself is
deterministic and re-verifiable against the committed pins. The pin
verifier's defaults are repo-relative, so a fresh clone points it at
the staged trees explicitly (all three of these are **[STAGED]**
paths; inside the staged checkout the defaults just work):

    STAGED=<the staged checkout that owns wow-sync/>
    python3 data/importer/scripts/client_oracle_fetch.py --verify-pins \
        data/importer/client-oracle/manifest.json \
        --export   "$STAGED/wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427" \
        --host-root "$STAGED" \
        --wago-cache     "$STAGED/wow-sync/databases/client-oracle/wago-cache/1.60.1.71427" \
        --recipes-cache  "$STAGED/wow-sync/databases/recipes/wago-cache/1.60.1.71346"

The reconcile record
(`data/importer/client-oracle/reconcile-forge-vs-wago-1.60.1.71427.json`)
holds the measured difference map against the wago cross-check tier.

## 3. Build the read model

Two producers, both deterministic (same inputs → identical bytes):

    # the world DB, derived purely from the 71427 client-tables export:
    python3 data/importer/scripts/wow_world_db_build.py \
        --store "$TABLES" --out wow_forever.db

    # the read model the renderer consumes (real build — needs the
    # staged KB; hermetic modes self-test without it):
    python3 data/importer/scripts/wow_read_build.py --self-test

`--store` is the client-tables build dir from step 2; the staged tree
keeps it **[STAGED]** at
`wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/`.
A **real** `wow_read_build.py` build reads the staged KB and its
`db_paths.py` (host paths, by design): point `NOTTHOTT_HOME` at the
staged checkout. That is the [STAGED] boundary `data/importer/README.md`
declares — it is a documented stage step, never an assumption. Fields
no client table can answer stay NULL by rule (the server-only tiers of
`docs/data-precedence.md`), so a derived model is honestly smaller than
a complete one.

## 4. Render

- **Fixture (fresh clone, CI parity):** the committed fixture baseline
  `site/golden/` is checked by a gate that builds the fixture model and
  renders it through `site/render` itself —

      python3 testing/item_page_gate.py

  `model.json` in the baseline pins the fixture build; the golden-split
  check refuses any drift between fixture and real modes.
- **Real (needs the staged read model):**

      cd site/render && cargo build --locked
      cargo run --quiet --locked -- --read-model "$READ_MODEL" --dist "$DIST"

  then gate the rendered tree against the model it came from:

      python3 testing/item_page_gate.py --model "$READ_MODEL" --dist "$DIST"

  after the swap and the serve unit restart (`notthott-site`), prove the
  process a visitor reaches is the tree that was gated — the deploy smoke
  asks the serving process, not the directory:

      python3 testing/zone_live_smoke.py --base-url http://127.0.0.1:8765

## 5. Run the gate battery

The battery of record is `.github/workflows/ci.yml` — it runs on your
PR. Locally, the hermetic battery a fresh clone can run end to end:

    python3 testing/check_modules.py
    python3 testing/check_capabilities.py
    (cd data && cargo test --workspace --locked)
    (cd site/render && cargo build --locked)
    python3 testing/item_page_gate.py && python3 testing/item_page_gate.py --self-test
    python3 testing/golden_split_check.py
    python3 testing/precedence_gate.py && python3 testing/precedence_gate.py --self-test
    python3 data/importer/scripts/client_oracle_fetch.py --self-test
    python3 testing/client_build_watch.py --self-test && python3 testing/client_build_watch.py --check
    python3 testing/data_policy_gate.py --self-test && python3 testing/data_policy_gate.py
    python3 testing/vendor_gate.py && python3 testing/vendor_gate.py --self-test
    python3 testing/client_art_gate.py && python3 testing/client_art_gate.py --self-test
    python3 data/importer/scripts/client_icons.py --self-test
    python3 -S -E testing/vendor_isolated_proof.py
    python3 testing/ask_eval.py --self-test
    python3 testing/question_gate.py && python3 testing/question_gate.py --self-test
    python3 testing/no_model_gate.py && python3 testing/no_model_gate.py --self-test
    python3 testing/max_durability_gate.py
    python3 testing/page_gate.py --also-supplied && python3 testing/page_gate.py --self-test
    python3 testing/importer_suite.py
    python3 testing/wdb_parse_gate.py
    python3 testing/wdb_harvest_gate.py
    python3 testing/byte_equality.py
    python3 data/importer/scripts/armory_probe.py --self-test
    python3 data/importer/scripts/armory_probe.py --check

Host-only gates that stay manual (they need staged data or a live
probe): `byte_equality.py --mode read-model` (`NOTHOTT_STAGED`),
`max_durability_wago_gate.py --full`, `testing/real_model_gate.py`,
`client_build_watch.py --watch`. The data-policy bright lines
(`docs/data-policy.md`) bind every step above — most simply: no
Wowhead crawler, ever; citation-only.

## Related

- `docs/wdb-harvest.md` — capturing the client's runtime caches; the
  coverage rule that governs any headless lab run (`docs/lab-boot.md`).
- `docs/data-precedence.md` — the ladder of record for every field.
- `data/importer/README.md` — the importer's move provenance and its
  declared staged dependencies.
