### Added

- **The bleeding edge redeploys itself.** `site/serve/deploy_bleeding_edge.py`
  is a deterministic, stamp-gated watchdog: it compares the served tree's
  provenance stamp to `origin/main`, is silent when they match, and on a
  landing rebuilds the read model (`--force`) and renderer, renders a
  candidate, gates it, then swaps. A red gate or a failed live verify leaves
  the previous tree serving and reports a named refusal. No model in the loop.
- Shipped `notthott-deploy.service` and `notthott-deploy.timer` systemd user
  units; the timer only supplies a 15-minute wake, the script owns the
  decision.
- `site/AGENTS.md` describes the deploy lane and the sidecar stamp.
