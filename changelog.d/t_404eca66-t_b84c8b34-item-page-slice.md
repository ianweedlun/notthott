### Added

- **The first visitor-facing pages exist: a typed read over the read model,
  and the static site it renders.** `data/notthott-data` gains
  `ReadModel`: opens the built model read-only, refuses by name (absent
  file, missing/unsupported `schema_version`, missing/empty `built_at`,
  missing table/column — the shape probe is the authority), and returns
  every visitor-facing field as `Field<T>`: `Answered` carries value,
  stamp, age and tier and is unconstructible without them — proven by a
  `compile_fail` doctest that runs in plain `cargo test`; NULL is
  `Absent` with a sentence, a recorded zero is `Answered(0)`, and
  `max_durability` is server-tier, stamped with the CMaNGOS durability
  extract's meta pins (`sha256`/`licence`/`upstream`), never the KB row's
  stamp. The item-slice fixture (`testing/fixtures/item-slice/`) makes the
  whole pipeline hermetic: pinned mtimes so `built_at` stamps
  `2026-11-18T11:06:40Z`, a computed sha256 for the durability extract (a
  hardcoded hash is how a fixture lies), `db_paths.py` with `KB_DB`/
  `READ_DB` as `Path`s, and an integration test that builds the fixture,
  runs the real producer, and reads items through `ReadModel` — no mocks.
  Item 874's name carries every HTML-hostile character so escaping is
  proven on real data.
- **The site renderer** (`site/render`, `notthott-site`, sole dependency
  `notthott-data`): one page per named item (ascending id, nameless rows
  skipped and counted), an omnibar landing page with the suggest index
  inlined (a sandboxed pane kills `fetch()` silently — the search box
  must never depend on it), money as `25g 53s 55c` with recorded zero as
  `0c`, per-field provenance in the bytes
  (`data-value`/`data-source`/`data-built-at`/`data-tier`), absences as
  sentences, refusal before any page is written, staging-then-swap so a
  failed render leaves the old tree intact. Goldens committed
  (`site/golden`), byte-compared with zero normalization.
- **The item-page gate** (`testing/item_page_gate.py`): checks a fresh
  fixture render against every rule (provenance completeness, absence
  sentences, server-tier pins, no host paths, no clock, escaping,
  visible source) plus the goldens; `--self-test` plants each rule's lie
  and requires the gate to refuse it by name — all 7 die. CI runs the
  renderer build and the gate.
- **Strict serve on :8765** (`site/serve/`): a stdlib handler serving
  the committed goldens — files only, 404 for everything else, no
  directory listings, no redirects (bare `/item/<id>` serves
  `index.html` directly), path escapes refused — and a systemd user
  unit shipped from the repo (production is the gate-verified bytes;
  served sha256 == golden sha256). The owner's NPM is the only front
  door. CAPABILITIES row 1 stays `not-yet` until a visitor reaches a
  page at a URL.
- **The idea inventory** (`docs/decisions/2026-12-14-idea-inventory.md`):
  every good idea discussed for notthott.bot, harvested and cited —
  the mission, provenance-as-differentiator, the data-sourcing ladder
  with the no-crawler bright lines, the addon collection rules, the
  feature candidates, and the gaps that became cards.
