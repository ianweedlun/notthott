### Added

- **The lost quest inputs are rebuilt from their public upstream, and
  pinned.** `quest-entities.json` (names behind giver ids, plus the
  start/end links the merge leaves empty) and `quest-facts.json` (the
  client's own quest record: flavour text, completion log, flags, the
  handed item) were lost with the wow-leveling tree. Their upstream is
  public and live — Efficient Games' EG Link output for WoW: Forever
  (`JIVESCORP/eg-link-output-wowf`, CC BY 4.0, the same source the
  polestar `forever-db` NOTICE credits) — so `vendor/MANIFEST.json` now
  pins the clone at commit `cc1a3c7` and a new producer
  (`data/importer/scripts/eg_quest_inputs.py`) reduces it
  deterministically into both inputs, each with a
  `quest-*.source.json` manifest declaring the produced bytes' sha256,
  licence and upstream. The rebuild carries: 3,000 client quest records
  (2,731 merge quests with flavour text, 5,355 objective texts, 24
  quests with a handed item, 70 records keeping a displaced
  lower-build value in `stale` — 75 displaced values in all),
  746 NPC names, 4,279 object names,
  5,049 client-missing item names, and 648 quest start/end links —
  which names the giver or ender for 765 merge quests that previously
  rendered bare (from-unnamed-to-named; measured against the staged
  merge and KB). Quest 96335's custom-band givers stay an honest
  absence: no source at the pin carries ids 264770/264845.

- **A declared-sha refusal for both new inputs**, shared with the merge's
  (`_refuse_bad_input`): bytes that disagree with their manifest's
  declaration refuse the build before any row is imported. The quests
  group declares both manifests as inputs, so the stamp covers the
  reads (self-test canary; 15 checks, 5 planted defects die). The
  facts loader now names the *newest* client build as the client of
  record instead of the first file order happened to list.

Honest absences: drop-source rendering (the overlay is joined and
stamped; surfacing it on item pages is owned by follow-up card
t_f27308b2) and quest-page rendering itself (the flavour text now sits
in `r_quest_detail`; no quest page draws it yet). A giver no player has
walked up to inside EG Link's coverage is absent until a source carries
it — the index never invents one.
