# Constitution

One page. The need-to-knows. Everything else is history in
[`docs/decisions/`](docs/decisions/) (current law) or
[`docs/decisions/archive/`](docs/decisions/archive/) (decided and executed —
kept for the paper trail, consulted, never re-litigated).

When this file and an archived document disagree, this file wins. When this
file and a current decision document disagree, the document wins and this
file gets fixed.

## The receipts contract (what we promise a visitor)

1. **Every number carries its source and its age.** A value that cannot name
   where it came from and when does not render. Provenance is a type in
   `data/`, not a comment.
2. **Every page can be recomputed by anyone.** A rendered corpus is a pure
   function of two inputs — the data and the design version. Same inputs,
   same bytes. Run the render twice and `cmp`: any diff is a bug, not a
   flake. This is what makes our receipts worth something: they are
   verifiable independent of the agent's say-so.
3. **When we don't know, the page says so — by name, with the reason.**
   Named refusals, never guesses. A missing value renders as a named
   absence, never a blank dressed up as an answer.
4. **No model in the loop.** Nothing between a source and a rendered answer
   may be an LLM's judgment. Models may draft prose that is committed and
   reviewed like any other source; they never fill a data gap.
5. **Attribution is a deliverable.** Every third-party artefact is credited
   before it lands (`vendor/MANIFEST.json` + NOTICE discipline). Every upstream
   tool a cookbook runs is credited in that cookbook.

This is the moat: Wowhead can copy features overnight; it cannot cheaply
copy reproducible, first-party-sourced, community-verifiable answers.

## Terminology (owner ruling 2026-12-15)

The word "determinism" retires from crew vocabulary — it lost its meaning
through misuse (see the boundary rule below). The contract above is **the
receipts contract**. Old term → new term:

| retired | current |
|---|---|
| the determinism contract | the receipts contract |
| determinism check (render twice, cmp) | reproducibility check |
| deterministic 404 | receipted 404 |
| deterministic build/output | reproducible build/output |

The tests did not change — only the name. "Provenance," "receipts," and
"reproducible" are the working words.

## Boundaries

- **The artifact boundary (owner ruling 2026-12-15).** The receipts contract
  binds outputs, not implementation styles. "Deterministic CSS" was the
  named conflation: byte-comparable outputs never required monolithic pages.
  The data layer and the design layer iterate independently; a design change
  is a new design-version input, not a re-litigation of the contract. Never
  invoke the receipts contract to argue against a framework, a template
  engine, or a design asset — argue those on size, fit and build-step cost.
- **Vendoring (owner directive 2026-12-15).** Never build what exists; never
  import what dwarfs the need. Research candidates by reading their code,
  not their README. Partial coverage scopes which layer to vendor; it does
  not disqualify.
- **Prior art before build (owner directive 2026-12-16, slimmed 2026-12-18).**
  Reach for existing wheels — vendoring, forking, pinning — before writing
  new code; name what you found in the PR body. A licence check and one
  register row are required only when a third-party artefact lands in the
  tree under `vendor/` or as ingested data; ordinary dependencies are not
  gate events. The rules:
  [`2026-12-16-prior-art-licence-screen.md`](docs/decisions/2026-12-16-prior-art-licence-screen.md).
- **Cookbooks, not pipelines (owner directive 2026-12-16).** The oracle is
  built by cookbooks that drive pre-existing upstream tools. A library we
  compile into our code is vendored here; a tool we run is cloned at a
  pinned commit and its code never lands in this tree. Patches are a pinned
  series applied at fetch time, sent upstream first. A receipt names the
  pin and every patch. The rule and its lanes:
  [`2026-12-16-cookbooks-over-vendoring.md`](docs/decisions/2026-12-16-cookbooks-over-vendoring.md);
  the format: [`docs/cookbooks/`](docs/cookbooks/).
- **Release stage names (owner directive 2026-12-17).** Alpha means features
  are unfinished; beta means feature complete and still discovering bugs.
  Nothing is presented to the owner labelled beta until the in-scope feature
  set is complete, a QA coverage sweep has passed at the exact candidate
  head, and the owner's own test has passed. An unfinished build is named an
  alpha, never dressed up as a beta. The rule:
  [`2026-12-17-beta-means-feature-complete.md`](docs/decisions/2026-12-17-beta-means-feature-complete.md).
- **Gates.** A gate exists where a visitor-facing claim needs enforcing, and
  only there — re-derived from product needs as capabilities ship. A gate
  names its unblock path. Gates catch what is measured; a recurring defect
  class becomes a gate assertion with a budget.
- **Premises before merge (owner directive 2026-12-16).** Every crew PR
  names the decisions and receipts it relies on in its Premises block. The
  premise-check workflow re-checks them against main: a cited doc that
  changed or was superseded pulls the PR's auto-merge arm and marks it
  premise/stale; a PR that names no premise, or that adds a Cargo dependency
  or a vendored file without recording its prior-art row, gets
  premise/review. A verified PR that still matches the new head carries its
  verify forward as carry/forward. The rule:
  [`2026-12-16-pr-labelling-policy.md`](docs/decisions/2026-12-16-pr-labelling-policy.md).

## Current law, in order

1. [`2026-12-13-reboot-founding-intent.md`](docs/decisions/2026-12-13-reboot-founding-intent.md) —
   what survives the reboot (contracts, not code).
2. [`2026-12-13-read-model-seam-contract.md`](docs/decisions/2026-12-13-read-model-seam-contract.md) —
   how any consumer reads the databases without lying about what it read.
3. [`2026-12-14-standing-owner-authority.md`](docs/decisions/2026-12-14-standing-owner-authority.md) —
   standing pre-approvals for recurring decision points.
4. [`2026-12-14-strategy-enters-through-decisions.md`](docs/decisions/2026-12-14-strategy-enters-through-decisions.md) —
   strategy enters only through `docs/decisions/`.
5. [`2026-12-15-determinism-artifact-boundary-ruling.md`](docs/decisions/2026-12-15-determinism-artifact-boundary-ruling.md) —
   the artifact boundary, owner's words verbatim.
6. Source laws: [`2026-12-14-client-oracle-cdn-extraction-ruling.md`](docs/decisions/2026-12-14-client-oracle-cdn-extraction-ruling.md),
   [`2026-12-15-client-data-oracle-and-receipts-ruling.md`](docs/decisions/2026-12-15-client-data-oracle-and-receipts-ruling.md),
   [`2026-12-15-blizzard-source-ruling.md`](docs/decisions/2026-12-15-blizzard-source-ruling.md),
   [`2026-12-15-lab-only-rea-and-reproducible-sources-ruling.md`](docs/decisions/2026-12-15-lab-only-rea-and-reproducible-sources-ruling.md),
   [`2026-12-14-market-data-blizzard-api-ruling.md`](docs/decisions/2026-12-14-market-data-blizzard-api-ruling.md),
   [`2026-12-14-ask-engine-vendoring-ruling.md`](docs/decisions/2026-12-14-ask-engine-vendoring-ruling.md),
   [`2026-12-14-b15-external-resources-ruling.md`](docs/decisions/2026-12-14-b15-external-resources-ruling.md),
   [`2026-12-14-predecessor-snapshot-reference-ruling.md`](docs/decisions/2026-12-14-predecessor-snapshot-reference-ruling.md),
   [`2026-12-14-owner-directives-late.md`](docs/decisions/2026-12-14-owner-directives-late.md),
   [`2026-12-15-wowhead-forever-parity-urls.md`](docs/decisions/2026-12-15-wowhead-forever-parity-urls.md)
   — Forever parity URLs live under the forever namespace on wowhead.com;
   bare item paths are retail data.
7. Upstream tools: [`2026-12-16-cookbooks-over-vendoring.md`](docs/decisions/2026-12-16-cookbooks-over-vendoring.md) —
   the oracle is built by cookbooks over pinned upstream tools; link or run lane.
8. Prior art screen: [`2026-12-16-prior-art-licence-screen.md`](docs/decisions/2026-12-16-prior-art-licence-screen.md) —
   reach for existing art first; licence check and register row only for
   `vendor/` and third-party data (owner slimming, 2026-12-18).
9. Licence declarations: [`2026-12-16-agpl-crate-declarations.md`](docs/decisions/2026-12-16-agpl-crate-declarations.md) —
   `data/` and `site/render/` are AGPL-3.0-or-later (owner choice, 2026-12-16).
10. PR labelling policy: [`2026-12-16-pr-labelling-policy.md`](docs/decisions/2026-12-16-pr-labelling-policy.md) —
    wave, verify, scope, hold, cull, carry/forward and premise labels gate
    every PR's merge; premises are named in the PR body and re-checked by
    machine.
11. Release stage names: [`2026-12-17-beta-means-feature-complete.md`](docs/decisions/2026-12-17-beta-means-feature-complete.md) —
    beta = feature complete and still discovering bugs; alpha = features
    unfinished.
12. Exact-head CI enforcement: [`2026-12-18-exact-head-ci-enforcement.md`](docs/decisions/2026-12-18-exact-head-ci-enforcement.md) —
    no PR is green unless every check-run is pinned to the PR head and every
    check-run the tree's workflows owe at that head exists; a required CI job
    refuses a stale head or a missing run by name (owner order, 2026-12-18).
13. Quality tiers marked by brackets: [`2026-12-18-quality-tiers-marked-by-brackets.md`](docs/decisions/2026-12-18-quality-tiers-marked-by-brackets.md) —
    the bracket syntax and tier class signal an item; the ≥3:1-vs-ink colour
    bar is retired and the night ink dims to `#8a8f9e` (owner decision,
    2026-12-18).
14. The Kanban 1.0 contract: [`2026-12-18-kanban-1-0-contract.md`](docs/decisions/2026-12-18-kanban-1-0-contract.md) —
    the board drives the work and machines enforce the contract: cards cut
    from evidence, PR completion contracts bound to the canonical repo,
    label-armed merges, honest CI, the served tree as proof, deterministic
    drivers.
15. CI event-heal lane: [`2026-12-18-ci-event-heal-lane.md`](docs/decisions/2026-12-18-ci-event-heal-lane.md) —
    dropped GitHub push/pull_request events are healed by a real
    `workflow_dispatch` at the exact head; `testing/ci_event_heal.py`
    sweeps open PR heads and a systemd user timer wakes the sweep, with
    no event delay bypass and no fake evidence.

Everything else in `docs/decisions/archive/` is history: the bake-off and
its addendum (decided by the Rust spike verdict), the spike verdict itself
(executed), the keep/cut and importer-built-at rulings (executed), the
durability rulings (executed), the idea inventory and the roadmap (stale).

## Amending this file

Owner edits only. A rule change edits this file and, where precedent-setting,
is recorded in a decision document (which then gets archived when its content
is fully folded here). New decision documents only for genuinely new
decisions — never as amendments that shadow an old document.

Decisions are recorded as **project rules, not owner rulings** (owner order
2026-12-18): the rule is the body, stated so it stands on its own; the
authority is a one-line provenance receipt (`Source: recorded owner
decision, <date>`), never the opening framing. Verbatim chat quotes are
history — git keeps them; current law does not enshrine them.
