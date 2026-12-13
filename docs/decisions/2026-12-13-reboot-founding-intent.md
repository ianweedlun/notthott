# Reboot founding intent — the PoC goes to pasture

Date: 2026-12-13
Status: proposed (owner-approved intent, not yet executed)
Origin: owner interview, two rounds, all answers confirmed 2026-12-13.

> **Correction, 2026-12-13 post-liftoff.** This document's base section says
> the new home is `damnithermes/notthott`, "the public mirror repurposed",
> with the PoC remaining source of truth at `ianweedlun/notthott`. That
> premise was false: `damnithermes/notthott` does not exist and never did as
> a separate repository — GitHub redirects it to `ianweedlun/notthott`
> (same repo id; the `damnithermes` account owns no repositories). There was
> one repo, not two. The owner ruled 2026-12-13 to reset that one repo's
> `main` to the reboot tree; the PoC's full history is preserved under the
> `archive/poc-mirror` and `archive/poc-final` tags on the same repository.
> The reset is done (root commit `2c2a65d`); this note fixes the record.

## The decision

The notthott tree (8 days, 412 commits, ~206k own LOC) is a proof of concept,
and it stays one. The product — a Wowhead-class database site for WoW Forever
whose every answer carries a source and an age — is right. The implementation
was chosen for the harness era: stdlib-only Python, `http.server`, a nine-module
agent-boundary tree, 54 gates, no dependencies, hand-rolled everything. The
harness was retired on 2026-12-13; the constraints built to serve it retire
with it. The project reboots into a new repo, started in alignment with the
product goals instead of arriving at them.

## What survives (contracts, not code)

- **Determinism everywhere.** No clock, no random, no set iteration; the
  byte-comparable golden page discipline. This is the product's soul.
- **The capability manifest** (`CAPABILITIES.md`): every row answers a class
  of visitor questions, `not-yet` rows carry card ids, nothing in chat-only.
- **The data layer**: the SQLite databases, the dump importer's provenance
  rules (source + age on every number), the addon.
- **The honesty gates as a principle** — re-derived, not inherited: a gate
  exists where a visitor-facing claim needs enforcing, and only there.
  No count is promised up front; the new tree's claims decide.
- **The 2006 visual identity** (theme tokens), rebuilt, not ported.

## What dies

`http.server`, the stdlib-only rule, the nine-module tree and its portability
ceremony, the inherited gate suite, the server-rendered view layer. The
87k-line wow-leveling tree is mostly a vendored polestar clone — it is not
inherited weight, it is luggage.

## What the new thing is

- **A static-generated site.** Pages pre-rendered from the databases;
  search via a client-side index shipped with the static files
  (Pagefind-style). 1.0 self-hosts on this PC.
- **2-3 modules** (site / data / addon), contracts kept where data crosses.
- **1.0 feature spine**: item database + tooltips, quest database +
  turn-in answers, leveling guides/plans. NPCs, prices, character pages
  come after.
- **Pipeline language: undecided, decided by research.** Python is a
  candidate, not an incumbent. Criteria, written before any candidate is
  scored: SQLite/FTS access quality, data-provenance ergonomics, SSG
  tooling maturity, gate-parseability of the output. TS, Rust, Go score
  against the same sheet.
- **v0.10.0 Norgannon happens in the new tree.** The reboot replaces the
  release path; the old tree remains the reference and the data source
  **until the new tree absorbs the importer** — a waypoint, not a terminal
  state. Owner ruling (2026-12-13, recorded in the bake-off addendum): the
  old tree dies too; its terminal state is archive, not a standing twin.
- **The new tree's home is `damnithermes/notthott`** — the existing public
  mirror, repurposed (owner ruling, 2026-12-13: "Bingo, surprised you had
  to ask"). The mirror's job was showcasing a PoC ruled terminal this
  morning; the name the product keeps moves to the reboot. Reset it to a
  fresh initial commit when scaffolding begins.
- **The importer is absorbed early, not last** (owner ruling, 2026-12-13).
  As soon as the new tree has its data module, the Python importer moves in
  **as a move, not a rewrite** — the new tree is born self-sufficient
  instead of a consumer shell around a borrowed read model, and the
  waypoint above shrinks to the move itself. The move declares the
  importer's host-local staged dependencies (polestar's canonical quest DB,
  the recipe trees), it does not hide them; `docs/data-precedence.md`
  travels with it. The Rust question applies to the pipeline and site,
  decoupled from the importer's language.

## Success bar (testable)

The owner links the site publicly and strangers rely on it — a real
Wowhead-class site for Forever he is not ashamed of.
