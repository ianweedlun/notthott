# Ask-engine card 4: question gate + no-model gate + CI + CAPABILITIES flip (t_4a8213a7)

Added:

- `testing/question_gate.py` (plain + `--self-test`) — the ask & chat
  capability's enforcing gate. Plain mode: the 63-probe corpus classifies
  pass=1.000 through the same engine/fixture the eval harness runs (no
  second corpus); three full-corpus runs byte-identical BEFORE the
  expectation diff, so a nondeterministic parse dies as `determinism` and
  not as a pass-rate mismatch; every refuse-missing refusal carries a
  missing-input reason and a non-root route (`refusal-reason`,
  `refusal-route`), checked before the expectation diff for the same
  by-name reason; an unresolvable name is a named absence — `resolved:
  false` and the route stays the unfilled pattern, never a concrete
  guessed id (`no-guess`). `--self-test` plants seven defect classes
  (wrong intent, wrong slots, truncated corpus, guessed answer, dropped
  refusal reason, emptied refusal route, nondeterministic slot reader)
  and requires each to die BY NAME, then restores fixture and engine
  byte-exact (sha-verified) and re-runs clean.
- `testing/no_model_gate.py` (plain + `--self-test`) — the no-model
  hard line over every Python file the tree ships (tracked or
  untracked-not-ignored): `model-import` (known LLM SDK roots),
  `non-allowlisted-import` (an import allowlist of exactly the roots the
  tree uses — stdlib, vendored hassil deps and first-party modules; a new
  root in any diff refuses until a card extends the list),
  `random-import` (the determinism hard line, project-wide), and
  `model-url` (a literal model-API endpoint). Imports are parsed by AST,
  never by prose-matching regex. `--self-test` plants all four classes,
  requires refusal by name, plants a clean control that must pass, and
  leaves no residue.
- CI: both gates run plain + `--self-test` in the contract job, directly
  after the ask-engine corpus eval step.

Changed:

- `CAPABILITIES.md`: ask & chat flips `not-yet` → `shipped`, naming
  `/ask/?q=`. The flip is gate-proven: PR #546 merged the served surface,
  `/ask/?q=where+do+i+go+at+34+to+quest&level=35` returns 200 on the live
  :8765 tree with byte-identical repeats, and the question gate's
  pass=1.000 + no-guess output is the enforced form of "a menu, never a
  guess" (standing authority R2: cite the gate, not the claim).
