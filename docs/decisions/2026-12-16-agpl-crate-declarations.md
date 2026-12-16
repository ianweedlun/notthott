# Licence declarations: data/ and site/render/ are AGPL-3.0-or-later

**Date:** 2026-12-16
**Decided by:** Ian, in-session, 2026-12-16, answering the question
"what should `data/` and `site/render/` declare?" The options offered were
AGPL-3.0-or-later (recommended), AGPL-3.0-only, and keep MIT. He chose
**AGPL-3.0-or-later**.
**Recorded by the agent** from that answer.
**Status:** recorded owner decision.

## Context

- The repository `LICENSE` is AGPL-3.0.
- `data/Cargo.toml` (`workspace.package`) and `site/render/Cargo.toml`
  declared `license = "MIT"`. Those declarations came with the initial
  commit and were never ruled.
- The ask-engine ruling (`2026-12-14-ask-engine-vendoring-ruling.md`) and the
  client-oracle ruling (`2026-12-14-client-oracle-cdn-extraction-ruling.md`)
  already say GPL-3.0 carries in this AGPL tree.
- Because of the MIT stamp, the prior-art screen briefly treated GPL
  candidates such as forge-gamedata as blocked. That was wrong. The stamp
  was the obstacle, not the candidate's licence.

## Decision

- `notthott-data` (`data/`) declares `AGPL-3.0-or-later`.
- `notthott-site` (`site/render/`) declares `AGPL-3.0-or-later`.
- Consequence: GPL-3.0 and GPL-3.0-or-later code may be linked into these
  crates. forge-gamedata is the first candidate.
- `Cargo.lock` is unchanged. Both crates pass `cargo metadata --locked`.

## Not decided here

- WoWDBDefs is CC BY-SA 4.0. Its share-alike question is a data-licence
  question and stays open. See `2026-12-16-prior-art-licence-screen.md`.
- The vendor gate's `ALLOWED_LICENCES` must also admit `GPL-3.0-or-later`
  and `AGPL-3.0-or-later`. That gate fix is tracked on the board, not here.
