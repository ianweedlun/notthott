### Added

- **Ask engine & vendoring ruling (owner ruling).**
  `docs/decisions/2026-12-14-ask-engine-vendoring-ruling.md`:
  `/ask` and `/chat` return as no-model capabilities with **hassil**
  (Apache-2.0, template intent matcher) as the engine — re-recording the
  predecessor's proven verdict (spike `4678c90e`: all four gates green,
  10/10 probes vs the regex door's 4/10; hassil 3.13.1 vendored byte-exact
  at PR #455; 63-probe corpus as the acceptance bar). The vendoring
  doctrine is adopted: `vendor/` + `MANIFEST.json` pinned per file, a
  vendor gate in CI, licences the AGPL tree can carry. CAPABILITIES gains
  the `ask & chat (no model)` row; AGENTS.md carries the pointer.
