# The HermesAddon saved-variables dump — the format contract

This document is the in-tree authority on the dump format the site's
visitor surface reads (`/character/`). It is transcribed from the
predecessor snapshot's `wow-character/router/hermes-addon/DUMP-FORMAT.md`
(written off addon `0.23.1`, client build 71139) and grounded against the
57 real captures in the operator's attachments — 175 characters, section
presence measured, not assumed. `addon/` owns this format; the importer
(`data/importer/scripts/wow_character_sync.py`) and the visitor page's
reader (`site/render` → `/character/`) both obey it.

## The file

`World of Warcraft/_forever_/WTF/Account/<ACCOUNT>/SavedVariables/HermesAddon.lua`.
One file per account; there are no per-character files. Shape:

```
HermesAddonDB = { ["schema"]=2, ["characters"]={ ["<Name>-<realmId>"]={...}, ... },
                  ["last"]="<Name>-<realmId>", ["settings"]={...},
                  ["export"]={ ["schema"]=3, ["<Name>-<realmId>"]={...} },
                  ["NotthottInstall"]="<32 lowercase hex>" }
```

### The root global name — settled

The dump opens `HermesAddonDB = {`. The reboot fixture
(`testing/fixtures/dumps/Notthott-fixture.lua`) opens `NotthottDB = {` —
the fork renamed the variable, and the predecessor's Python parser never
checked the name at all (`parse_dump` only required a top-level table with
a non-empty `characters`). The settled contract:

- **`HermesAddonDB` is the root name** and stays the fork-time name in the
  addon's TOC and SavedVariables key.
- **Readers accept `NotthottDB` as well** — the fixture name, so the
  committed fixture exercises the same code path a real dump does.
- **Any other root global is refused by name**: `dump_unknown_root`. The
  refusal names what it saw. The importer adopts the same rule.

### `characters` and `last`

- `characters` is the only required root key. Every key under it is one
  character's block; a reader iterates ALL of them.
- `last` is a pointer to the most recently dumped character, nothing more.
  Real evidence: `HermesAddon-57.lua` holds 5 characters and `last` names
  only `Douglas-6796` — a reader that takes only `last` drops 4 of 5.

## Absence semantics — verbatim, never negotiated

| observation | meaning | a reader/renderer must say |
|---|---|---|
| section absent | not captured | "not captured" — **never zero, never "none"** |
| section present, empty table | captured, none | "none" |
| `dumpedAt` absent | capture age unknown | no age shown — never the import time |
| `clientUnloaded` = true | the block is stale | a stale flag/warning |
| `errors` non-empty | that section is suspect | suspect listing; the dump stays usable |
| `export` absent | addon < 0.22.0 | use the full-dump block |
| `disabledSections` absent | nothing disabled | — |

Measured presence across the 175 real characters: the always-collected
sections (`bags`, `equipment`, `professions`, `quests`, `completedQuests`,
`reputation`) are present 175/175; `recipes` (captured only while the
profession window is open) is present 49/175; `export` is present 121/175;
`nameFull` 123/175; `disabledSections` 0/175.

## The export block (schema 3, additive, addon ≥ 0.22.0)

`Export.lua` writes a lean, id-only projection beside the full blocks:

- **The schema on the envelope is part of the contract.** A reader that
  honours export-first accepts an export block ONLY when it declares
  `schema = 3` — the one schema this contract names. Any other value
  (a missing one included) is a named refusal
  (`export-schema-unsupported: <value>`), never a silent render of the
  block's contents: a fabricated export block would otherwise paint its
  own header over the real full-dump character. An `export` block that is
  absent entirely is the addon < 0.22.0 case — full-dump fallback, no
  refusal.

- `character` — 19 keys: `name, nameFull?, level, classToken, raceToken,
  faction, zone, subZone, mapID, x, y, moneyCopper, xp, xpMax, restedXp,
  bindLocation, maxQuests, realmId, clientBuild, addonVersion`.
- `professions` `[{id, rank, maxRank}]` — ids join against the pinned
  `SkillLine` export (171 → Alchemy, 333 → Enchanting).
- `equipment` `[{slot, id, durability, maxDurability, transmog}]`,
  `bags` `[{index, items: [{slot, id, count}]}]` — ids join against
  `ItemSparse`/`r_items` names at render time.
- `questsCompleted` — sorted quest ids, **delta-varint, base64** (a
  string, not a list). `questsOpen` `[{id, complete, objectives}]`.
- `reputation` `[{name, standing, value}]`.
- envelope: `capturedAt`, `clientBuild`, `addonVersion` per character.

The full-dump blocks carry the same facts in fatter shapes (dicts keyed
`"1".."k"`, item names baked in). Both shapes normalize to the same
projection; export-first when present, full-dump fallback otherwise.

### Empty tables — settled

An empty Lua table parses to `{}` (a dict), not a list — real evidence:
`export["Elan-6796"].questsOpen` is `{}` in `HermesAddon-57.lua` while the
other characters carry lists. The settled rule: **an empty table
normalizes to an empty LIST** in the projection. It is "none", never
"not captured", and never a malformed dump.

## Parser caps and refusal codes

The browser reader (`/character/`) and the importer's reader
(`wow_character_sync.py:128-153`) obey one cap table and one refusal
vocabulary. Every failure is refused by name, never a crash:

| cap | value | refusal |
|---|---|---|
| file size | 16 MiB | `dump_too_large` |
| nesting depth | 64 | `dump_too_deep` |
| table nodes | 750,000 | `dump_too_deep` |
| entries | 500,000 | `dump_too_deep` |
| characters | 200 | `dump_too_many_characters` |
| wall clock | 30 s | `dump_too_slow` |
| unparseable / not UTF-8 | — | `dump_unparseable` |
| top level not a table | — | `dump_not_a_table` |
| `characters` missing/empty | — | `dump_no_characters` |
| root global not accepted | — | `dump_unknown_root` (this contract) |
| export block declares any schema but 3 | — | `export-schema-unsupported` — refused by name, never a silent render of the block's contents |
| projected character > 256 KB, or total > 1 MB | — | `projection_too_large` — refused, never truncated |
| browser storage refuses the write | — | `storage_quota_exceeded`; the previously stored state is preserved |

No eval, anywhere: the browser reader is a bounded recursive-descent
reader over the SavedVariables subset.

## The visitor storage contract (zero user data server-side)

- Key: `notthott.character.v1` (namespaced, versioned; bump on shape change).
- Value: the normalized projection only — never the raw dump text.
- Mechanism: `localStorage`, proved against the real static server
  (quota measured 5,100 KB; a 578 KB string round-trips). **Cookies are
  rejected**: a cookie is transmitted to the static server and the
  owner's NPM on every request, violating the owner's hard rule —
  proved, not assumed (`t_08285491`).
- The page performs no network write (the static server is GET/HEAD
  only; a conjured POST dies by name in the page gate), touches no
  `document.cookie`, and stamps nothing as game data: visitor values
  carry `data-origin="visitor"` and their own provenance label, never
  `data-tier`/`data-source`. Game-data answers always win conflicts.
- Delete path: the page's clear button removes the key. That is the
  whole delete story — there is no server-side copy to delete.
