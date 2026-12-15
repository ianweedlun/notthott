# addon/

The in-game collector. The WoW Forever addon that gathers structured
observations from play — the community's own data, with collection
mechanics the client can verify.

This module owns: the Lua addon, its TOC, its saved-data format, and the
export path into `data/`. It does not own any interpretation of the data it
collects — collection and interpretation are different modules with
different failure modes.

The Lua addon source is not vendored here: it stands alone in
[NotthottAddon](https://github.com/ianweedlun/notthott-addon) (v0.25.0), born
renamed — folder `NotthottAddon`, TOC `NotthottAddon.toc`, main
`NotthottAddon.lua`, SavedVariables root `NotthottAddonDB`, dump
`NotthottAddon.lua`. The old roots (`HermesAddonDB`, `NotthottDB`) and the old
file name (`HermesAddon.lua`) are permanent accepted reader history; the addon
copy-migrates the old root into the new one on load and never deletes the old
file. This module owns the notthott-side contract: which roots readers accept,
the dump format pointer, and the importer/export path into `data/`. It does not
own any interpretation of the data it collects — collection and interpretation
are different modules with different failure modes.
