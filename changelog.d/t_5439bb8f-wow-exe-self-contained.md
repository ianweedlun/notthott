### Fixed

- **`wow-exe` is self-contained again: it no longer loads the gitignored
  `wowdbdefs` manifest.** That manifest is an input to `store`/`tables` only
  (`fetch_wow_exe` unpacked `defs` and never read it), so the clean-worktree
  build died with an uncaught `FileNotFoundError` before any fetch. `load_raw`
  now takes a `need_defs` flag; `wow-exe` passes `False`, and a missing defs
  manifest for `store`/`tables` is a named refusal (exit 2) checked before any
  network work instead of a traceback. No `--defs` option is needed: the
  undocumented `CDN_ASSEMBLER_DEFS` override still works for `store`/`tables`.
- **The default output path carries the variant**: `wow-sync/client/<build>/
  Wow-big.exe` and `Wow-small.exe` (or `Wow.exe` when the manifest has a
  single match, or `Wow-<content key>.exe` when the entry is named by key),
  so both PEs coexist instead of overwriting each other. The pin path
  (`<build>-<variant>.json`) is unchanged and still deterministic.
- **Pins are bound to the manifest bytes.** `pin_problems()` now compares
  `manifest_sha256` when it is supplied, and `wow-exe` passes it on every
  check — so a manifest swap with identical entry fields is refused before
  any fetch (exit 2, named). A new self-test plant 13 covers this.
- **`--variant` accepts a content key by value.** The old check only accepted
  64-hex (SHA-256) keys, but this manifest's content keys are 32-hex MD5, so
  the documented `--variant <content key>` refused a valid choice. Keys are
  matched by value now; plants 14-15 cover the positive and negative cases.