# Pipeline-language bake-off — owner addendum: the old tree dies too

Date: 2026-12-13
Status: owner ruling recorded; supersedes the recommendation in
`2026-12-13-pipeline-language-bakeoff.md` §6.
Card: `t_b6e3dafd` (docs lane).

## The ruling

In session (2026-12-13, immediately after §7 was read), the owner answered the
fat-engine question:

> "I do want the old tree as the data source until the new tree is ready to
> absorb the importer. Or in other words, the old tree has to die too."

This breaks the bake-off's load-bearing assumption. §6 recommended TypeScript
*because* "the importer does not move" (§6 point 5, C5 = 5 for Python) — the
new tree consumes stamped SQLite behind a contract and the 25,111-line importer
stays where it is. That was a waypoint description, not the terminal state.
The importer's terminal home is the new tree, and the new tree is eventually a
fat data engine, not a thin consumer.

## What the ruling changes on the sheet

- **C5 (rewrite cost) is no longer a free win for Python.** With the old tree
  archived, the importer either *moves* into the new tree's data module
  unchanged (Python, C5 = 5 preserved by moving rather than by staying) or is
  *rewritten* in the new tree's language (C5 = 2 for everyone, and the
  language is then chosen by C2 and C4, not C5).
- **C2 (provenance ergonomics) becomes the decider.** The owner's stated
  instinct across the session is the §7 steelman: provenance as a **type**
  rather than schema-plus-gate — "doesn't Rust having its own provenance in
  the language keep us sane and prevents a lot of effort?" Rust is the only
  candidate that scores 5 there.
- **Rust's one-point sheet lead (27 vs 26) stops being noise** the moment C5
  stops suppressing it. What the sheet could not carry — §6's judgement that
  the borrow-checker weeks outweigh the typed contract — was priced against a
  *thin* consumer. A fat engine pays that price once and holds the guarantee
  in the language forever.

## Revised recommendation

**Rust for the data engine** (importer rewrite + pipeline + build), confidence
70% — raised, not lowered, because the deciding criterion is now the owner's
own stated priority.

- **Provenance is a type.** Newtypes over the stamp fields make an unstamped
  row unrepresentable at every point in the engine, not just at the schema.
  The dump reader, the armory refresh, and the read-model build carry
  `built_at`/`source_*` as types; `serde` makes the same struct the JSON
  surface where a renderer needs it.
- **The site half is the one open choice:** Zola (one language for the whole
  build, dump-first data surface, `zola` not installed on this host today) or
  Astro (maturity where the product lives, a second language joined by a
  typed JSON contract — the contract §7 warned about, now guarded by the
  types it said would justify it).
- **Python's remaining role shrinks to a transition**: the old tree keeps
  producing the read model until the Rust importer reaches parity, then the
  old tree is archived, not maintained.

**Disproof spike, redefined (two days, new tree, this host):** rewrite one
real importer slice in Rust — the dump-parse path — with provenance newtypes,
asserting the `import_stress.py` contract shape (exit codes, no traceback, one
folder per character, manifest stamp count equals ledger). Pass: the slice
compiles, the contract holds, and the borrow checker did not cost
disproportionate ceremony on the string-heavy path. Fail: the ceremony
outweighs the types, and the fallback is **TypeScript + moved Python
importer** — the §6 recommendation, restorable by *moving* rather than
rewriting, which the ruling leaves open and which keeps C5 = 5.

**What is explicitly NOT decided here:** the site generator (Zola vs Astro)
and the new repo's name and home (the `damnithermes/notthott` mirror
collision is still parked with the owner).

## Provenance of this reversal

§6 recommended TypeScript at 60% and named its own switch condition: *"Rust is
only worth its rewrite cost if the owner decides provenance should be a type
rather than a schema-plus-gate, which is a product decision, not a tooling
one."* The owner made that decision on 2026-12-13, in the direction the
steelman described. The sheet always said Rust (§5); the recommendation
differed only by the judgement call the owner has now settled.
