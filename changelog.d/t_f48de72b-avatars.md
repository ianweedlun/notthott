### Added

- **The cast's faces come from the client's own models again.** The producer
  (`wow-sync/router/scripts/avatars/looks.py`) resolves each of the hundred
  cast members' skin, face, hair and class armour from the live build's
  `ChrCustomization*`/`ChrModel`/item tables at 1.60.1.71427 and writes
  `site/comments/character_looks.json`; the embedder (`site/comments/make_cast.py`)
  copies that record onto each member as `look` and nothing else; the renderer
  (`wow-sync/router/scripts/archive_avatars.py` + `avatars/avatar_look.py`,
  `avatar_armour.py`, `render_bust.js`) draws the busts the look names. A member
  the tables cannot resolve carries `look: null` and a reason, and the Archive
  card shows an initial rather than a substituted face.
- **The Archive card embeds the bust.** `site/render/src/avatars.rs` is the
  read side: a warm cache serves `/avatars/<id>.png`, a cold cache or a refused
  member serves the class-coloured initial (neutral grey when no look was
  resolved). It never reads a character database, armory output or addon dump.
- **The bake verifies itself.** `archive_avatars.py` writes a committed
  per-member report, refuses a member whose armour did not fully resolve (no
  PNG, stale PNG removed), and `--verify` re-reads the report against the cast
  and the cache. A bake also copies the PNGs into `site/dist/avatars/` for the
  static build.
- **The golden item block is bake-independent.** The item-12 golden test
  renders against a pinned avatar cache root (`block_in`), cold and warm, so
  which PNGs a bake has left on disk never decides the verdict — a golden
  that flips after a bake is not a verification.
- **The cast has hair.** Block 0 of the HD models is the hair-style
  alternatives (id 0 is the bald cap), but the render job always named 0,
  and the renderer's one-variant-per-group rule kept the lowest id — so
  every haircut lost to the bald cap and all hundred busts rendered bald.
  `0` is now only the default when no customisation choice names a hair
  section; the owner's re-bake shows purple night-elf styles, human hair
  with beards, and horn-and-fur tauren unchanged.

Deterministic from the live build's tables: `looks.py --check` exits 0 against
the committed record, and the producer's 18 rule/refusal tests pass. The
read-side's warm/cold/no-look/slug tests pass. The client's M2/`.skin`/BLP
storage is assembled from Blizzard's CDN by `cdn_assembler.py` into
`wow-sync/client/71427` (models + cast textures, ~1.8 GB, single-writer
locked, resume-by-truncated-key), and the full 100-bust bake ran from it:
200 PNGs, `--verify` PASS, demo page 100 busts / 0 cold discs.