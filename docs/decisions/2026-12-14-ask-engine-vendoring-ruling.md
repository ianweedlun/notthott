# Ask engine & vendoring ruling — chat without a model, third-party code in-tree

**Date:** 2026-12-14
**Ruling by:** the owner (Ian), stated in conversation this date:
*"I wanted chat and ask to use something like Hassil. We've talked about
vendoring opportunities — let's find all those and make sure they are
incorporated."*
**Status:** recorded owner decision; merges on green checks.

## R1 — Ask & chat are capabilities, and hassil is the engine

`/ask` and `/chat` return to the capability ladder as **deterministic
surfaces: no model anywhere in the path** (the founding contract's
bright line, now with a named engine). The engine is **hassil**
(OHF-Voice/pipline, Apache-2.0) — a template-sentence intent matcher:
free text → `(intent, slots)`, pure Python, zero inference.

This is not a new hope; it is a re-recorded verdict. The predecessor
proved it end to end:

- Spike `spike/hassil-engine` @ `4678c90e`, verdict card "PROVE: hassil
  is the ask engine" — all four gates green: vendor gate (153 vendored
  files pinned), question gate pass=1.000, no-model gate over 32
  modules, output byte-identical across 3 runs.
- hassil routed 10/10 distilled probes; the regex door it replaced
  routed 4/10.
- hassil 3.13.1 was vendored byte-exact on the predecessor main
  (PR #455) with the manifest pinned.
- The 1.0 bar the owner approved there: vendored hassil templates +
  slot readers, all 63 question-corpus probes answered or full-rule
  refused (missing input + route), never a guess.

The reboot re-derives this in `site/` (the renderer/serve seam): the
omnibar's dispatch IS the ask engine — unmatched text is the menu,
follow-ups are slot overrides on the last turn ("a spreadsheet with a
chat skin", `lab/chat/DESIGN.md` in the predecessor snapshot, consult
source). The 63-probe question corpus
(`testing/fixtures/question-corpus/questions.json` in the snapshot) is
the acceptance bar; a question gate with planted defects enforces it.

## R2 — The vendoring doctrine is part of the constitution's consequences

"Attribution is a deliverable" (founding intent) implies the
predecessor's vendor discipline, which this ruling adopts:

- **`vendor/` + `MANIFEST.json`**: every third-party file the project
  ships, pinned with version, licence, upstream, and sha256 per file;
  a `python_module` allowance makes a vendored package importable.
- **A vendor gate in CI**: fails a missing file, a bad hash, an
  unversioned entry, or a licence the AGPL tree cannot carry
  (this tree is AGPL-3.0; Apache-2.0 and GPL-3.0 carry, nothing
  proprietary does).
- Nothing is installed: a clone runs with no package manager, no
  lockfile, no network. Stdlib-first stands; vendored code is the
  exception this mechanism polices.

## R3 — The vendoring inventory (all opportunities discussed to date)

| What | Licence | Role | State |
|---|---|---|---|
| **hassil 3.13.1** | Apache-2.0 | the ask engine (R1) | proven; re-vendor byte-exact |
| **Bootstrap 5.3.3** | MIT | the one shipped stylesheet, behaviour layer under the 2006 skin ruling (Pico 2.1.1 the recorded CSS fallback, mockup-only) | ruling recorded; lands with the first styled surface |
| **the addon fork** (upstream Piekario/wow-mcp v0.20.0) | GPL-3.0 | the base of `addon/` when it starts (standing authority R6) | consult source in the snapshot |
| **pywowlib** | (verify at vendor time) | preferred mature solution for client-data parsing over hand-rolled DB2 readers | owner preference recorded; vendor when the importer needs it |
| **question corpus** | — | 63-probe acceptance bar for the ask engine | consult source, re-derived in-tree |

A new vendoring opportunity follows the same table: one PR that adds
the pinned copy, the manifest entry, and the gate coverage at once.

## What this ruling does not do

It does not import predecessor code into this tree (the #511 ruling
stands: consult-only; the vendored copies are re-fetched from upstream
and pinned here). It does not start the ask-engine card — CAPABILITIES
gains the row; the card that ships it arrives with the design and the
gates, per the CAPABILITIES discipline.
