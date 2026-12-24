# design/ — frozen design record

Nothing here is live code. This directory exists so the design decisions made
in the sketch rounds survive outside one machine's untracked working folder.

- `../DESIGN.md` — the locked design language (tokens, dual-mode omnibar
  spec, tooltip grammar, polish rules, record-page patterns), copied
  2026-12-22 from the canonical skill reference
  (`~/.hermes/skills/software-development/notthott/references/site-design.md`).
  If the two ever diverge, the skill reference is the live copy and this file
  is the snapshot.
- `sketches-snapshot-2026-12-22/` — frozen copy of the untracked `sketches/`
  exploration area as it stood after the round-03 fixes (commits `3d9a0bd`,
  `56c02e6` + sketch edits of 2026-12-22): 001–003 (discarded home-page
  variants), 004 dark ask omnibar, 005 item detail, 006 spell detail, 007
  search results, 008 ask history, 009 corrections, `compare.html`. Pure
  HTML/CSS/JS, no binary assets; API/icon base URLs point at the LAN demo
  host and are historical.

The live working area stays `sketches/` (untracked, may change). The built-in
server design port (`t_fd83c9c0`) is the point where this language becomes
server-rendered HTML.

Evidence trail (tracked in the repo root):

- `docs/evidence/QA-UX-ROUND-01.md` — power-user review (7 RED).
- `docs/evidence/QA-UX-ROUND-02.md` — re-attack, REDs dead + 2 new.
- `docs/evidence/QA-UX-ROUND-03.md` — grandma round (6 RED, YELLOW batch, WHITE notes).
- `docs/evidence/QA-UX-ROUND-04.md` — re-attack of round-03 (in flight at snapshot time).
- `docs/evidence/QUEST-SLICE-BRIEF.md` — design-language citations for the quest/NPC/object slice.

QA round-03 screenshots (evidence paths cited in the report, not committed
because they show client-art icons) are preserved outside the repo at
`/home/ian/notthott-design/screenshots/qa3-/`.
