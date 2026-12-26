# doc-lint — documentation cleanup workflow

Classify every `.md` in the repo into one of four states, then act by class. Living docs stay at the repo root; dated evidence lives in `docs/evidence/` (this split landed 2026-12-24, PR with 111 moves).

## The four states

- **living** — standing reference (GOAL, PLAN, FEATURES, PAGES, ORACLE, DECISIONS-LOG, AGENTS, SKILLS-LOOP, ledgers, policies). Kept current; stale markers inside them are defects to fix.
- **live-stale** — a living doc whose content no longer matches reality (e.g. a FEATURES row not flipped after a QA-signed landing). Fix in a docs PR.
- **live-open** — a living doc describing work not yet done (forward references are allowed; mark them).
- **historical** — dated evidence records (QA rounds, briefs, spikes, sweeps, build reports). **Immutable:** never edited to change a verdict; a changed verdict gets a NEW dated record. Live in `docs/evidence/`.

## Rules

- **RULED / partial label:** a brief or plan whose decisions have been ruled or superseded carries a status line at the top (`RULED — see DECISIONS-LOG <date>`); the body is otherwise untouched.
- **Landing doc fixes:** docs-only PR, no binding verifier; content check = `git show --stat` names exactly the entry files and the diff is append-only for evidence records.
- **Adding a new dated record:** write it to `docs/evidence/` with the date in the filename, never at the root.
- **Machine-read enums are additive:** relabeling a surface never renames the enum its probes key on (see AGENTS.md).
- **Resolve check before landing a doc reorganization:** every `[A-Z]*.md` token mentioned in tracked files must resolve to an existing tracked path (diff the unresolved set before/after — zero new).

## Hygiene checker

Run the deterministic, stdlib-only Markdown hygiene checker against the explicit classification manifest:

```sh
python3 scripts/doc_lint.py
```

- **Manifest & classification (`references/doc-lint-manifest.json`):** every checked path is explicitly classified under the four-state model (`living`, `live-stale`, `live-open`, `historical`). The checker never discovers arbitrary `.md` files and assumes they are editable; only `living`, `live-stale`, and `live-open` entries are checked.
- **Rules checked (report-only, nonzero exit on findings, never auto-fixes):**
  - `missing-final-newline` — non-empty file does not end with `\n`
  - `duplicate-blank-lines` — two or more consecutive blank lines outside fenced code blocks
  - `unclosed-fenced-code-block` — fenced code block (` ``` ` or `~~~`) opened without a matching closing fence
  - `broken-relative-link` — relative Markdown link target does not resolve to an existing path (supports `..` and strips `#fragment`/`?query`)
- **Preserved formatting:** intentional Markdown two-space hard breaks (`  \n`) are never flagged or stripped.
- **Immutable exclusions:** `docs/evidence/**` and all `historical` entries wherever stored — including dated QA, validation-run, scorecard, sweep, closure, and research-brief records in `toolkit/validation/` and `CLIENT-DISCOVERY-2.md` — are excluded from default checking and must never be rewritten.
