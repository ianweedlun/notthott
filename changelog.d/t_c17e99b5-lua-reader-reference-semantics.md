### Fixed

- **The /character/ Lua reader matches the reference semantics — all 57
  real captures import.** The discovery seat's verify (t_a8f97447, PR #542 at d1e8ae7)
  refused 4 of the 57 real captures (8 of 175 characters, including the
  addon-0.23.0 `HermesAddon-34.lua`): the reader's bare-identifier branch
  consumed the word and then parsed the value *after* it, so
  `true`/`false`/`nil` at element position (real dumps carry exactly that
  shape — `legacy.discovery.readings = {0,{},false,}`) died
  `dump_unparseable` on the following `,` or `}`. The element branch now
  uses the reference's lookahead (`wow_character_sync.py`): a bare word
  is a key only when `=` follows, never consumed first, so booleans and
  nil parse as array values. Acceptance is the full corpus, not the
  fixture: **57/57 captures import, 175 characters, 0 refusals** — now
  enforced by name (`visitor-corpus`) in the page gate's self-test
  wherever the host corpus (~/.hermes/attachments, overridable via
  `NOTTHOTT_CAPTURE_CORPUS`) exists, and pinned as a committed fixture
  (`testing/fixtures/dumps/HermesAddon-boolean-array.lua`, the real
  21 KB addon-0.20.0 capture) everywhere else.

- **The export block's schema is validated.** A capture with a
  fabricated `export.schema = 99` used to import silently and paint its
  fake header over the real full-dump character. The reader now accepts
  an export block only when it declares the one schema the format
  contract names (3 — `addon/DUMP-FORMAT.md`); any other value, a
  missing one included, refuses by name (`export-schema-unsupported:
  <value>`), and an absent export block stays the addon < 0.22.0
  full-dump fallback. The tampered capture is pinned as a fixture
  (`testing/fixtures/dumps/Notthott-fixture-schema-99.lua`, the committed
  fixture plus a fabricated schema-99 export block) and the gate plants
  the exact regressions: dropping the schema gate and dropping the
  boolean-element parse each die `visitor-refusals` by name (63 plants,
  up from 61).

- **The stored projection no longer generates a clock value.**
  `savedAt` (`Date.now()` into localStorage on every import) is removed —
  nothing read it, and a runtime clock generating a stored value is the
  determinism rule's literal violation (the discovery seat's F3). The empty-state
  sentence is now asserted by execution in the behaviour harness, not
  only as source bytes (the discovery seat's F4).

### Verified

- Page gate plain + `--also-supplied` + `--self-test`: 63 plants die by
  name; positive corpus 57/57 captures, 175 characters, 0 refusals.
  Item gate plain + self-test (17), precedence gate plain + self-test,
  data policy, vendor gate, client-build watch self-test + `--check`,
  module/capability checks, `cargo test --workspace` (12), importer
  suite (8), fixture byte equality — all green on this head.
- Real-scale supplied render (24,511 item + 32,532 spell + 6,167 quest
  pages, 63,210 suggest rows) passes the supplied-tree gate with the
  visitor rules.
