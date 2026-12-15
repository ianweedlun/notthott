# Item icons: the client's own icons from CASC to the item pages — forge→BLP→PNG cache with provenance and a --check gate (t_d051900b)

Added:

- `data/importer/scripts/client_icons.py` — the icon exporter: `--stats`
  (what the tables and cache hold), `--export` (resumable, parallel forge
  extraction of every icon `Item.csv` names, batched BLP→PNG decode),
  `--check` (exit 1 when a readable icon is missing; TACT-encrypted icons
  ride the ledger, never reported missing forever), and `--self-test`
  (the check, the ledger merge, the zero-icon refusal and index.tsv
  determinism, proven in temp dirs). Writes three artifacts per build:
  `<fdid>.png` (atomic `.part`+rename), `source.json` (provenance and
  counts, a pure function of the extraction — no clock) and `index.tsv`
  (the renderer's input: item→fdid rows sorted by id, the encrypted
  ledger, the build pin).
- `data/importer/icons/` — the BLP2→PNG decoder (`decode_blp.js`), one
  Node process per batch, on the measured winner `@wowserhq/format`
  0.28.0 (MIT, pinned in `package.json`); README carries the attribution
  (the decoder's dependency, and Blizzard's art as display-only, never
  committed, never redistributed).
- `testing/client_art_gate.py` (plain + `--self-test`) — the licence
  posture as rules: no tracked `.blp`, no tracked PNG under
  `client-tables/`, the icons cache gitignored, the decoder attributed.
  Self-test plants four defects in a scratch git repo, never the live
  index.
- Item pages stamp the client tier: an item whose icon is on the host
  renders `<img src="/icon/<fdid>.png" data-tier="client"
  data-build="1.60.1.71427">`, and the render copies exactly the stamped
  fdids into `dist/icon/`; an icon the client serves TACT-encrypted (or
  one not yet extracted) renders a named sentence, never broken art; an
  item the client records no icon for (`IconFileDataID 0`) says so. With
  no `--icons`/`NOTTHOTT_ICONS`, pages render exactly as before — the
  committed goldens are unchanged.
- `item_page_gate.py` grows the client tier's rules: `icon-provenance`
  (data-tier=client AND the build pin on every icon stamp) and
  `icon-served` (every linked icon exists in the rendered tree); the
  B15 external-resources rule now distinguishes an in-tree icon path
  from anything off-page. `--self-test` renders a second tree WITH an
  icons fixture and plants four icon defects (both rules refuse by
  name); the committed goldens are never touched.
- `site/serve` content types follow the suffix — `.png` serves as
  `image/png` (everything non-HTML served as `application/json` before;
  icons would have been un-drawable), other unknown suffixes name
  themselves `application/octet-stream`.
- CI: the client art gate (plain + self-test) and the icon exporter's
  offline self-test. `no_model_gate.py`'s import allowlist gains
  `concurrent` (concurrent.futures — the exporter's parallel forge
  calls), the extension this card exists to make.
