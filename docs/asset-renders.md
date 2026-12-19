# Model renders on a detail page

A detail page shows an entity's 3D model as a **pre-generated static PNG**, not
an embedded viewer: a bake resolves an entity's model out of the client's own
tables, draws it once with the shipped rasteriser and leaves the bytes in a
cache; the page just points at them. There is no WebGL, no vendored 3D runtime
and no client-side code in the path — the same posture the comment avatars
(`wow-sync/router/scripts/archive_avatars.py`) already take, for the same
reason: the draws are deterministic, so a rebuild is a diff.

Two halves, one key. The key is `(kind, entity id)`: `item` or `npc` plus the
item or NPC id the page is about. The same number is an item and an NPC in this
domain, so the kind is half the key and never inferred from the number.

## The component: drop it on any detail page

`site/render/src/renders.rs` is the read half. One call, entity id in, block
out:

```rust
use crate::renders::{self, Kind};

// inside render_item_page / render_npc_page, where the page shows the entity.
// `item.name` is a `Field<String>`: the page already resolves the title; the
// component takes that same string as the image's alt text.
let title = item.name.answered().cloned()
    .unwrap_or_else(|| format!("Item {}", item.id));
let block = renders::figure(Kind::Item, &item.id.to_string(), &title);
```

`figure` returns exactly one of two things, and never anything else:

* a warm cache (or a served copy) has the PNG:
  `<figure class="render"><img class="render-img" src="/renders/item/25.png"
  alt="Worn Shortsword model" width="320" height="320" loading="lazy"
  decoding="async"></figure>`
* nothing is baked for that entity: a named absence whose sentence is derived
  from the resolver's terminal reason. Only an explicit report verdict that no
  appearance / creature-display row exists says the client records no model —
  `<p class="render render-none" data-render="absent">The client records no
  model for this item, so the page shows none.</p>` A chain that resolved but
  could not be textured, or whose bytes could not be fetched or drawn, gets
  its own honest wording instead of blaming the client for a model it does
  record. A display row that exists but carries no `ModelResourcesID_0` gets
  its own sentence — `This item has no world model, so the page shows none.`
  — because the client may still record an icon; the page names the missing
  world model rather than blaming the client for a model it does record. A
  missing appearance row gets `This item has no appearance row, so the page
  shows none.` and a blank/zero-coverage model gets `This item's model is
  blank, so the bake refused to draw it and the page shows none.` — 12,732
  corpus pages carry a client icon and one of these whys, and the page must
  name the resolver's refusal instead of the client. When the client's own
  `Creature` table has no row for the NPC — a measured client-data fact, not
  an encrypted residue — the page names that table rather than claiming the
  client records no model: `The client's Creature table has no row for this
  NPC, so the page shows none.` The full decrypted export carries 189 rows
  (sha256 `545d7964…`); 15,123 of the 15,314 overlay ids have no row in it.
  A build with no report has NO terminal reason, so it names the missing
  source: `<p class="render render-none" data-render="absent">This build has
  no baked render for this item and no bake report naming why, so the page
  shows none.</p>`

The absence is a **sentence, not a placeholder**: no broken `<img>`, no grey
box, no silhouette standing in for a model the client does not record. The
entity's own name is escaped into the `alt` attribute (it is data out of the
read model), an id that is not digits is refused before any path is built, and
an empty file is not a render.

The reason is data, not a guess: `renders::Reason` classifies the bake report's
`why` (the resolver's own words), and `renders::Reasons` loads those reasons
once from the run report. A build with no report (CI, the fixture build) has no
terminal reason for any entity: `Reason::Unknown` names the missing baked
render and report, so a cold tree never converts that ignorance into a claim
about what the client does or does not record. `testing/page_gate.py` holds the
copy of every terminal-reason sentence per kind and refuses by name when
"the client records no model" appears on a page carrying a client-recorded
display/appearance id (or any sentence outside that table). With
`--report <bake-report.json>` it also cross-checks every page against the
report's own `why` for that page: the page must read that reason's sentence,
so a no-Creature-row why can never print the client sentence and any other
report/page disagreement is refused by name.

The wording distinguishes three no-model cases, because they are different
facts and must never be collapsed into "the client records no model":

1. **No row in the baked asset table** (the pinned `asset-tables-71427`
   subset). A row missing here but present in the full client table is a
   subset gap; the 10 such ids in the 15,314-id join resolve against the full
   tables (8 `model rendered`, 2 `no texture`).
2. **No row in the client table**: the full decrypted `Creature` export (189
   rows, sha256 `545d7964…`, `notes: []`) genuinely has no row naming the
   NPC — 15,123 ids. The page says `The client's Creature table has no row
   for this NPC, so the page shows none.` This is a client-data fact, never
   an "encrypted" or "zero-filled" chunk.
3. **Row exists but the model file is missing or could not be drawn**: the
   chain resolves through `CreatureDisplayInfo` / `CreatureModelData` to an
   M2, but the texture could not be bound or the bytes could not be fetched —
   42 `no texture` ids, plus the resolver's `texture-refusal` / `missing-bytes`
   sentences, which name the failure instead of the client.

Counts are the measured per-class classification of the 15,314 `r_npcs` ids
(`join-diagnostic.json`, attached to `t_92ce5fb6`): 147 `model rendered` /
42 `no texture` / 2 `non-creature` / 15,123 `no Creature row`, against the
full `Creature` (189 rows, sha256 `545d7964…`) and `CreatureDisplayInfo`
(14,237 rows, sha256 `f3d6be2f…`) exports. The `841,631` / `1,108,759` /
`1,365,368` "census counts" are fdids comma-formatted, not row counts.

Variants, for a page that needs them:

* `renders::has(kind, id) -> bool` — the same warm check without the markup
  (cache first, then the served copy);
* `renders::source(kind, id) -> Option<PathBuf>` — the file those bytes are in,
  which is how the build copies exactly what the pages draw into the tree;
* `renders::figure_in(cache_root, kind, id, alt, reason)` — the same block
  against an explicit cache root and terminal reason, which is how the gate
  and the unit tests drive it;
* `renders::src_for(kind, id)` and `renders::SIZE` — the URL and the size the
  bake writes, if a page needs to place the image itself.

The reader carries no default of its own. A tree with no bake is **byte-
identical** to the committed goldens: every page falls to the named absence
rather than inventing a render, which is the contract `avatars.rs` keeps and
`site/golden/` is gated against.

### Serving it

`/renders/<kind>/<id>.png` is an ordinary static path. A build copies the
render for every entity whose page draws one out of the cache into the tree
(`renders/<kind>/<id>.png`, beside `/icon/<fdid>.png`), for both kinds, so
the tree ships exactly the bytes its pages link — the same rule
the stamped icons follow. A build-time assertion then checks BOTH kinds: every
figure `src` a rendered page names must resolve to a non-empty file inside the
tree, and the build is refused by name otherwise. The static server answers it
like any other file. No route, no handler, nothing to register.

A bake run with `--serve-dir` also writes the path straight into
`site/dist/renders/`, but that copy lives in the tree the next build replaces:
the build's own copy is what keeps a fresh tree from linking 404s, so a bake
may run before or after a build without the pages going dark.

## The bake: one render for a given entity id

`wow-sync/router/scripts/asset_renders.py` is the write half. Host-local, like
the avatar bake — the CDN store, the client-tables CSVs and the forge binary
are not in a clean checkout.

```
# item: ItemModifiedAppearance -> ItemAppearance.ItemDisplayInfoID
#       -> ItemDisplayInfo.ModelResourcesID_0 -> ModelFileData.FileDataID (M2)
#       -> ModelMaterialResourcesID_0/1 -> TextureFileData.FileDataID (BLP)
# npc:  Creature.DisplayID_0 -> CreatureDisplayInfo.ModelID
#       -> CreatureModelData.FileDataID (M2)
#       -> CreatureDisplayInfo.TextureVariationFileDataID_0..3 (BLP)

FORGE=<polestar>/rust/target/release/forge \
DEFS=<WoWDBDefs checkout> \
python3 wow-sync/router/scripts/asset_renders.py --kind item --id 25
python3 wow-sync/router/scripts/asset_renders.py --kind npc  --id 2671
```

### Host precondition: the decode bins

`render_bust.js` shells out to two Rust bins for the geometry and textures:
`m2-geometry` (the M2/SKIN parse) and `blp-decode` (the BLP decoder). Both
must be on `PATH`, or pointed at by `NOTTHOTT_M2_GEOMETRY` and
`NOTTHOTT_BLP_DECODE` respectively (the same env vars the `contract` job in
`.github/workflows/ci.yml` sets to `data/target/debug/m2-geometry` and
`data/target/debug/blp-decode`). Build them with `cargo build` in `data/`, or
set the env vars, before a bake: when a bin is missing `spawnSync` fails with
`ENOENT` and the bake names the real reason (`m2-geometry failed for X:
spawn m2-geometry ENOENT`) instead of an empty string.

| flag | what it does |
|---|---|
| `--id N` (repeatable) | the entity to bake; several ids in one run share the store |
| `--plan` | resolve the chain and price the fetch, draw nothing |
| `--force` | re-render even when the PNG is cached |
| `--verify` | re-read the report and re-hash the cache, draw nothing |
| `--tables DIR` (repeatable) | client-tables CSV dirs, searched in order |
| `--cache` / `--serve-dir` | where the PNG and its served copy land |
| `--self-test` | both chains and every refusal, over fixture tables |

Where things land:

| path | tracked? |
|---|---|
| `wow-sync/databases/asset-renders/<kind>/<id>.png` | no — gitignored cache |
| `site/dist/renders/<kind>/<id>.png` | no — gitignored served tree |
| `wow-sync/router/data/asset-renders.json` | no — the run report (fdids, refusal reasons, bake receipts, sha256 per entity) |

**The tables the pinned directory does not carry.** `ItemDisplayInfo` and
`ModelFileData` are not in the pinned `1.60.1.71427` client-tables dir, but the
client has them. Export them next to it and pass both roots:

```
forge gamedata export --table ItemDisplayInfo --wow <client install> --out <dir>/ItemDisplayInfo.csv
forge gamedata export --table ModelFileData   --wow <client install> --out <dir>/ModelFileData.csv
python3 wow-sync/router/scripts/asset_renders.py --kind item --id 25 --tables <pinned dir> --tables <dir> --plan
```

Every step the tables cannot answer is a **named refusal**, not a guess: no
display, no `ModelResourcesID`, no texture row, no `SFID` chunk in the M2, or a
job that sampled a texture slot with nothing bound. A refused entity records
its reason in the report and the run exits non-zero; that is the input the page
turns into the absence sentence.

A draw also has to clear an opaque-coverage bar: a PNG with fewer than 1% of
its frame opaque (a fully transparent 477-byte 320x320, as items 18876 and
279246 produced) is refused by name rather than published as an empty model,
and a blank PNG already in the cache is evicted and re-baked so a cache hit
can never re-serve it. A rendered entry carries its bake receipt (geometry,
surfaces, triangle count) keyed by the draw's out path.

The draw itself is unchanged maths in `render_bust.js`, driven with
`camera: whole` — a silhouette frame that fits every drawn vertex on the
camera's own axes, so a sword comes out as a whole sword instead of the hilt a
head-band crop keeps. A bust (`camera: portrait`, the default) still frames a
character as a character, so the avatar bake is unaffected.

## The gate

```
python3 testing/asset_render_gate.py
python3 testing/asset_render_gate.py --self-test
```

Four rules, each refused by name: the renderer and the bake's self-tests, the
reader's own `cargo test` (a zero-test pass is refused — `cargo build` never
runs one), no generated render pixel is tracked while both cache paths stay
gitignored, and the bake's self-test must report its blank-refusal and receipt
checks (D2/D5). Wired into the `contract` job in `.github/workflows/ci.yml`.

## Corpus receipt (2026-12-18)

The full read-model corpus was baked at head `fb8011dc27` with the shipped
`asset_renders.py`: 34,699 entities, of which 2,593 rendered
(2,485 item / 108 NPC) and 32,106 refused by name — 31,675 NoAppearance,
279 TextureRefusal, 152 MissingBytes. The report is
`wow-sync/router/data/asset-renders.json` (5,984,184 bytes, sha256
`3ae47559af8fbaeeecb4dc2fbcbdc61ccc79fc3ea95b250acd2b5decc61a1178`);
the cache and the served copy are host-local and gitignored, and the build
copies each drawn render into the tree it builds (`renders::source`), so a
deploy with the cache present ships exactly the bytes its pages link.

A cold build with no report shows the honest missing-bake reason — never a
claim about the client (PR #694). To serve renders, run the bake and publish
the report + cache on the deploy host before the next build; without them
the pages correctly lead with named absences.
