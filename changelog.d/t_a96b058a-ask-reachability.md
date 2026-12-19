# Ask: shipped NPC/zone/character questions are reachable by plain words (t_a96b058a)

### Fixed

- Six player-voice questions (`who is Marshal McBride`, `what does Flesh Eater
  sell`, `who sells Linen Cloth`, `what level is the Barrens`, `where is
  Elwynn Forest`, `what professions should my character take`) no longer all
  fall through to the honest-but-useless menu. The menu advertised the shipped
  `NPC & vendor page — /npc/<id>/` row and `ROUTE_TABLE` declared the shipped
  `npc` intent, but `templates.yaml` produced no `npc` intent and
  `_RESOLVABLE` had no `npc` entry — the register → reachable direction was
  unchecked. A new `npc` intent (`who is {item}`, `what does {item} sell`),
  three `item-search` plain-words sentences (`who sells {item}`, `where is
  {item}`, `what level is {item}`) and one `profession` sentence now route
  these questions to a shipped page, a named absence, or a named refusal.
- `_RESOLVABLE["npc"] = ("item", "npc")`: an NPC name resolves to `/npc/<id>/`
  (or a named absence pointing at search when unknown). It rides the same open
  `item` wildcard slot the recipe templates use, so no server-side
  `_resolve_slot_name` change is needed and no placeholder link is rendered.

### Added

- `testing/ask_reachability_gate.py` (plain + `--self-test`) — the register →
  reachable half of the cap-drift guard. Plain mode: runs the 68-probe corpus
  plus a player-voice NPC/zone/character set through `recognize()` and dies by
  name on `reachable` (every shipped `ROUTE_TABLE` intent needs a matching
  template sentence), `player-voice` (every such question must produce an
  intent, not the menu), and `answer-route` (every shipped row answerable from
  a plain-words question, with a whole route — no half-formed `{field}`).
  `--self-test` plants all three classes, requires each refusal BY NAME,
  restores `templates.yaml` and `engine.py` byte-exact (sha256-verified) and
  re-runs clean. On the pre-fix `templates.yaml` the gate refuses with
  `ASK_REACHABILITY FAIL reachable: ... ['npc']`.
- CI: the gate runs plain + `--self-test` in the `contract` job, site-scoped,
  beside the corpus eval and question gate.

The 68-probe corpus, `CAPABILITIES.md`, `check_capabilities.py`,
`ask_eval.py`, `question_gate.py` and the serve unit are untouched: this card
adds the reachability direction, not a second corpus or a register rewrite.
