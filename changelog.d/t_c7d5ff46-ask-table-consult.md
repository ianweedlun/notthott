# Added

- The ask door (`wow-site/ask.py`) consults the pinned read model for lines
  no template matched: bare names resolve on exact table identity (unique
  item/quest answers, tied or contained tokens go to search with the term
  preserved, unknown names keep the signed-off ambiguity), and a known name
  inside a sentence answers only under an ask or travel frame. Numbers,
  past-tense narration and character-state lines never consult. A checkout
  without the gitignored databases tree answers exactly as before.
- Four new template shapes from the truth family: `quests ... level N`
  (both orders, same sentence), the `were do i go at 49` typo, a gold verb
  (`printing/making/... gold`) to the flip scan, and `craft price` to
  per-craft margins, plus the `what is it worth` tie that makes
  two-intent lines ambiguous instead of silently search.
- ask.py self-test gains the `read-model consult` check against a
  synthetic mini read model, and the shape-world pins (slot cases,
  candidate cases, acceptance) run under `NO_TABLE` so every machine
  asserts the same verdicts.

# Measured

- `python3 testing/question_gate.py --json`: adversarial family 2/7 ->
  7/7 right; truth family 5 -> 12 right, 14 refusals remaining, each with
  a named why in the card handoff; realism 22 -> 32 right, 50 -> 40 wrong;
  zero regressions on any family.
