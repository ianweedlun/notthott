---
name: notthott-contracts
description: Router for notthott's founding contracts — which governing document answers which question, plus the determinism and provenance test patterns. Use when working anywhere in the notthott tree.
---

# notthott contracts — router, not restatement

The contracts live in the repo's own documents. This skill only tells you
which one to open. It never overrides them.

| Question | Open |
|---|---|
| What may I write, where? | `AGENTS.md` — module table |
| What is non-negotiable? | `CONSTITUTION.md` — the sole home of current law (law 19) |
| Is capability X shipped? | `CAPABILITIES.md` — the row is the truth |
| What changed recently? | `changelog.d/` fragments |
| What does this gate enforce? | The gate's own source — read it, don't assume |

## Documentation skills (vendored, in `.hermes/skills/`)

Use these for any documentation work — they are vendored from the ECC
project (MIT, NOTICE in each) per the vendoring doctrine:

- **`docs-governance`** — router + read-only integrity audit (also wired
  into CI as the docs gate; mapping in `.governance/docs-map.json`).
- **`living-docs-governance`** — the constitution/map/status/history spine
  this repo runs on; load before restructuring docs.
- **`architecture-decision-records`** — retired as a law-writing format
  (constitution law 19: no new decision documents); kept for reading the
  historical ruling format.
- **`notthott-contracts`** (this skill) — the router; project rules win
  where they add to the vendored skills' general procedure.

## The contracts in one breath (then go read the real ones)

- Determinism everywhere: byte-comparable outputs, no clock/random/set
  iteration in anything that renders or verifies.
- No model in the loop: an LLM never fills a data gap.
- Every number carries a source and an age: provenance is a type in
  `data/`, not a comment. No provenance, no render.
- Attribution is a deliverable, before landing, not after.

## Test patterns

- **Determinism:** run the renderer twice on the same inputs; `cmp` the
  outputs. Any diff is a bug, not a flake.
- **Goldens:** committed under `site/golden`. Regenerate only with intent,
  and say why in the commit body. A golden diff you cannot explain is a
  regression you have not found yet.
- **Provenance:** construct values through the provenance types (`Field<T>`,
  named refusals). If you are casting around the type, the data is wrong,
  not the type.
- **Output size:** byte-identity says nothing about size. Before shipping a
  rendered corpus, measure per-kind page bytes and cross-page duplication
  (diff two pages of the same kind; any identical block beyond content is a
  dedup candidate). A contiguous block repeating on many pages must be
  externalized (link/file/icon) or carry a recorded reason. Born 2026-12-15:
  11.8 KB of style inlined in every page = ~400 MB of duplicated CSS that
  every gate called healthy because no gate ever asked "how big?".
- **Gates catch what is measured.** A recurring defect class (size, dup,
  freshness drift) is prevented by turning it into a gate assertion with a
  budget, not by vigilance in review.

## Vendoring research method (owner directive 2026-12-15)

Ian caught the crew dismissing candidates by README/wiki reputation ("in
development", "stale", "planned") instead of reading code. Vendor research is
a first-class practice — the WoW community ecosystem is full of wheels we
should not reinvent, and crediting them drives eyeballs to the site.

Before judging any candidate as "not worth it":

0. **Skills are vendorable too.** Before authoring any new skill, script or
   procedure: search the installed skills (`skills_list` / `hermes skills
   list`) and the hub (`hermes skills search`). Install battle-tested
   (install counts, active repo) and configure it to our doctrine instead of
   rolling our own. Ian has called this out twice — code AND skills.
1. **Clone and read the code.** `git clone --depth 50` into scratch. A
   missing DeepWiki index, a stale wiki, or a README "planned" section is
   not evidence. grep the actual source for the capability in question.
2. **Run the doctrine tests on the code, not the docs:** missing-key /
   undecryptable handling (named error vs silent zero-fill), local-install
   support, license (MIT/Apache vendors cleanly), pinability as one tree.
3. **Check maintenance via API, not README:** `api.github.com/repos/<o>/<r>`
   `pushed_at` beats project-page claims; note open issues and maintainer
   count / bus factor.
4. **Separate the three verdicts:** drop-in replacement (rare), vendorable
   layer/component (common — the big opportunity), lab cross-check receipt
   (cheap, do it). Partial coverage is not disqualification; it scopes
   which layer to vendor.
5. **Record evidence with file:line** from the clone, and credit upstream
   before anything lands (vendor/MANIFEST.json + NOTICE discipline).

**Boundary check (owner ruling 2026-12-15, artifact-boundary):** determinism
binds at the artifact boundary — rendered corpus = f(data, design version) —
never the design layer itself. "Deterministic CSS/templates/markup" is the
named conflation; do not use determinism to argue against vendoring a
framework, a template engine, or a design asset. Argue those on size, fit
and build-step cost (the B15 size-gate lesson), or concede the wheel.

## Design & parity rules (owner directives, 2026-12-15)

- **No CSS frameworks — Pico included.** Debated and rejected in the
  predecessor project (mockups `lab/chat/mockups/framework/pico-*` lost to
  `theme-2006.css`). Design direction: bespoke 2006-Thottbot pastiche with
  Wowhead-style dynamic elements (hover tooltips), minimal and fast — no
  interstitials/modals, one nav band, typed search over dropdown walls,
  receipts above the fold. Determinism binds the artifact boundary, never
  the design layer's implementation.
- **Wowhead parity URLs are ALWAYS under `https://www.wowhead.com/forever/...`**
  (root `wowhead.com/forever`). Bare `wowhead.com/items` or `/item=NNN` is
  RETAIL data — wrong game; never cite it as Forever parity.
- **Parity evidence:** `~/bin/parity-shot URL OUTBASE` (headed chromium +
  chromedriver on the Bot Desktop) reaches Wowhead from this host; feed the
  PNG to vision. `jury` skill scores/roasts sites — use it on Wowhead *and*
  on our own rendered pages. Browser-session evidence only; never a crawler.

## Standing owner directive (2026-12-14)

The board runs UNATTENDED — never ask whether to keep it going; only
spend, security, or credentials reach Ian. Model choice is Ian's alone;
never track or raise it.
