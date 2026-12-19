### Added

- **Recorded the owner's Forever-parity URL order as a decision doc**
  (`docs/decisions/2026-12-15-wowhead-forever-parity-urls.md`). Wowhead pages
  used as Forever parity must live under `https://www.wowhead.com/forever/...`;
  bare `/items` or `/item=NNN` paths are retail data — a different game — and
  must never be cited or compared as Forever parity. Provenance for the
  ruling and its boundary against the no-citations directive are in the doc.
