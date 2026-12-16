# The Rust spike verdict — PASS, verified by re-run

Date: 2026-12-13
Status: recorded; the language decision is settled.
Card: `t_22c7dc63` (the then-discovery seat). Evidence: the card's attachments
(`README.md`, `importer-slice-spike.tar.gz`, sha256 `a13327e1…`).

## The verdict

**PASS at 78% confidence.** The addendum's disproof spike ran on 2026-12-13:
the dump-parse importer slice — LuaParser, normalize, name resolution, slug,
folder-per-character, stamp ledger, rusqlite FTS — rebuilt in Rust with
provenance newtypes, against the real committed fixtures. The pass condition
was threefold, and all three held:

- **The slice compiles and the contract holds.** 65/65 contract assertions
  pass (exit codes by name, no traceback, no panic, one folder per
  character, manifest stamps equal the ledger).
- **An unstamped row is unrepresentable.** Five planted compile failures —
  row literal, forged digest, default stamp, JSON injection, unstamped row —
  all refused by rustc (E0451/E0423/E0599/E0277/E0308), living behind a
  cargo feature so the green build stays green.
- **The ceremony was proportionate.** Two genuine borrow-checker rejections
  (one E0502, one E0597) and one design decision — own the strings that
  cross the file boundary — across 1,368 lines, zero `unsafe`, 5 lifetime
  params. The 4.1x line count against Python is explicit types plus new
  surface (CLI, ledger, DB), not checker fights.

**Independently verified, not just trusted:** the card's workspace was
re-entered after completion and the evidence re-run — `cargo build --offline`
clean, 4/4 tests, `contract_run.py` 65/65, `planted_errors.sh` 5/5, parity
identical on all three fixtures, and rusqlite (bundled SQLite 3.50.2)
reproduces the bake-off's 65-hit `match 'thunder'` FTS query exactly as
Python's 3.53.1.

## What this settles

- **Rust is the data engine's language.** The addendum's 70% recommendation
  is now evidence-backed; the TypeScript fallback is closed.
- The founding doc's ruling stands: the Python importer still *moves* into
  the new tree's data module as-is — the spike proves a Rust rewrite of the
  reader is viable when that day comes, it does not pull it forward.

## What it names for the next slices

From the spike's own findings, for whoever builds the real thing:

- A digest read back off disk must still validate: `serde(try_from)` costs
  eight lines. Budget it.
- Rust error details carry byte offsets, Python carries character offsets
  (117 vs 119 on a multibyte probe). The contract must pick one.
- No float table keys in any committed fixture, so `str(float)` parity is
  untested — a real dump may carry one.
- The importer's shared item resolver (`client_items.try_default`) is the
  `Rc<RefCell>` risk the next slice must test before the rewrite extends.

## What is still open

The site generator (Zola vs Astro) is unchanged by this verdict, and the
new repo's home and early absorption are already ruled in the founding
intent: `damnithermes/notthott`, reset at scaffolding, importer moved in
the moment the data module exists.
