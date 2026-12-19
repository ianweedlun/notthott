# site/

The rendered product. Static pages pre-generated from the databases: a
visitor with no agent and no context reaches every answer at a URL.

This module owns: page templates, static assets, the pre-render pipeline,
the URL structure. It does not own data truth — it renders what `data/`
builds, and it never fills a gap from memory: a missing value renders as a
named absence, with the reason.

## What is here

- `render/` — the Rust static renderer, crate `notthott-site`: the
  pre-render pipeline over a `ReadModel` (`main.rs`, ~3.6k lines) plus the
  `design`, `avatars`, and `comments` render modules. Its outputs are
  committed byte-exact under `golden/` — the goldens are the CI fixture
  baseline; regenerated output must match them.
- `ask/` — the ask engine: free text -> (intent, slots) -> answer or named
  refusal, on the vendored hassil matcher per the ruling
  (`docs/decisions/2026-12-14-ask-engine-vendoring-ruling.md`). Loaded by
  path, not as a package (the stdlib owns the name `site`); see the module
  header before touching the import seam.
- `comments/` — the comment voice corpus (`cast.json` and per-domain
  voice JSON), `make_cast.py`, and committed goldens.
- `serve/` — the serve unit: `notthott_site_server.py` plus the systemd
  unit on :8765 (the owner's NPM fronts it), and the deterministic
  bleeding-edge deploy lane (`deploy_bleeding_edge.py`,
  `notthott-deploy.service`, `notthott-deploy.timer`). The corpus it serves is
  generated: render -> gate -> serve, host-local under `dist/` (ignored).
  The deploy script keeps a sidecar provenance stamp in
  `~/.hermes/cache/notthott-deploy/served.json` (which `origin/main` sha the
  served tree was built from), gates a candidate before swapping, and never
  stops or restarts the serve unit.

## Not yet

Market pages (from the pinned snapshots in `data/market/`) are not
rendered here yet.

A first card touching rendered fields declares its tiers in the same
change (which source owns each rendered field), per the surviving
precedence discipline.
