package developers

// Verbatim third-party credit blocks for the sources ingested by the
// lifted-Wikidata milestone. Embedded as constants so the served page needs
// no runtime file reads. Text matches THIRD-PARTY-CREDITS-SPEC.md verbatim
// (the ProfessionDB block's final standard MIT line completes the spec's
// truncated closing sentence).

const cmangosAttributionLine = "Map NPC spawn positions: data from CMaNGOS classic-db (https://github.com/cmangos/classic-db, GPL-3.0), commit c68b2b7a3a97381fc28310549fcd1949fffc32a9."

const cmangosPinnedCommit = "c68b2b7a3a97381fc28310549fcd1949fffc32a9"

const pfQuestPinnedCommit = "104f35678ca39ab1fb78b655f815cc7016f5e0c8"

const pfQuestMITLicense = `MIT License

Copyright (c) 2017-2021 Eric Mauser (Shagu)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

const whatItDropsPinnedCommit = "c57f44bf9a47983972a80bf13f4d543580f7940d"

const whatItDropsLicenseData = `WoW: Forever data in WhatItDrops: credits and licences
========================================================

The WoW: Forever loot data (WhatItDrops_*/WhatItDrops_*_Vanilla.lua and WhatItDrops/Data/Forever/)
is the CMaNGOS classic-db (https://github.com/cmangos/classic-db, GNU GPL v3) resolved into drop
chances, with the following laid over it. WhatItDrops as a whole is distributed under the GNU GPL v3.

1. Drop Tables (https://github.com/valcheffnet/DropTables): kill, loot and skinning counts recorded
   by players on WoW: Forever. Data under CC BY-SA 4.0 (https://creativecommons.org/licenses/by-sa/4.0/).
   Credit: "Forever Drop Tables contributors, https://github.com/valcheffnet/DropTables".
   Changed by WhatItDrops: the counts were turned into drop chances per kill (lootable/kills x
   drops/opened) for creatures with at least 20 opened corpses (skinning: 10 skinned corpses), and
   merged with the CMaNGOS chances as described in tools/forever_overlay.py.
   CC BY-SA 4.0 material may be adapted under the GNU GPL v3 (Creative Commons' compatible-licence
   list); the Drop Tables data itself stays under CC BY-SA 4.0.

   The Drop Tables data includes counts imported from these sources, whose notices follow:

   - Blackthornes Farmer, harvested on the WoW Forever beta (https://github.com/Blackthornes/Blackthornes_Farmer/blob/43bc5ee7dada13896b358b33e6533182c36dbff0/Data/Data_Harvested.lua), MIT
     Copyright (c) 2026 Blackthornes
     MIT License

     Copyright (c) 2026 Blackthornes

     Permission is hereby granted, free of charge, to any person obtaining a copy
     of this software and associated documentation files (the "Software"), to deal
     in the Software without restriction, including without limitation the rights
     to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
     copies of the Software, and to permit persons to whom the Software is
     furnished to do so, subject to the following conditions:

     The above copyright notice and this permission notice shall be included in all
     copies or substantial portions of the Software.

     THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
     IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
     FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
     AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
     LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
     OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
     SOFTWARE.

   - EG Link output, recorded by players on WoW Forever (https://github.com/JIVESCORP/eg-link-output-wowf/tree/ced12408f51b219f3a26536b97b88e49bf97fe59/data/wowf), CC BY 4.0
     Efficient Games, https://efficient.games
     Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0
     (https://creativecommons.org/licenses/by/4.0/). Drop Tables changed it: only corpses looted solo and
     corpses skinned without the Bountiful Harvest perk on the live servers, without quest items and items
     the server doesn't show, summed over the builds and turned into Drop Tables counts.

   - Everloot's public corpus, recorded by players on WoW Forever (https://everloot.app/database), CC BY-SA 4.0
     Everloot contributors, https://everloot.app
     Data from Everloot (https://everloot.app), CC BY-SA 4.0. Drop Tables changed it: only the loot and
     skinning windows of creatures, without quest items, counted per install and turned into Drop Tables
     counts, with names, levels and places from the NPC sightings.

2. ForeverDB (https://github.com/foreverfraddons/forever-db), GNU GPL v3: the names of items and
   creatures only WoW: Forever has, the item objectives of Forever's quests and which faction
   each quest is for, the names of objects in each client language, and the list of items and
   quests Forever never implemented (build 2026-12-26).

3. LibForeverLoot (https://github.com/Danpiel/LibForeverLoot, build 1.60.1.71619), MIT licence, copyright (c) 2026
   Danpiel: the bosses of WoW: Forever's dungeons and raids and what players saw them drop.
   Its counts come from these sources:
   - Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0
     (https://creativecommons.org/licenses/by/4.0/): EG Link output for WoW Forever
     (https://github.com/JIVESCORP/eg-link-output-wowf).
   - The players of the guild Chain Reaction (https://cr.danpiel.net), MIT licence.
   Changed by WhatItDrops: used only for drops the sources above give no chance for, and merged with
   the Drop Tables counts as described in tools/forever_bosses.py. Drops LibForeverLoot lists without
   a chance are used only where ForeverDB or Drop Tables lists them too.

   MIT License (LibForeverLoot, Copyright (c) 2026 Danpiel; and AllTheThings, Copyright (c) 2026
   AllTheThings WoW Addon, https://github.com/ATTWoWAddon/AllTheThings, whose boss loot lists reach
   this data through ForeverDB and LibForeverLoot)

   Permission is hereby granted, free of charge, to any person obtaining a copy of this software and
   associated documentation files (the "Software"), to deal in the Software without restriction,
   including without limitation the rights to use, copy, modify, merge, publish, distribute,
   sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is
   furnished to do so, subject to the following conditions:

   The above copyright notice and this permission notice shall be included in all copies or
   substantial portions of the Software.

   THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT
   NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
   NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
   DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT
   OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
World of Warcraft and related names are trademarks of Blizzard Entertainment. WhatItDrops is not
affiliated with Blizzard Entertainment or with any of the projects above.
`

const foreverDBCreditBlock = "(No NOTICE file found in dondata tree; verbatim required credit string from Quest_Rates.lua lines 1-3 is retained: `\"Data from ForeverDB.net (https://foreverdb.net)\"` and `\"Data: ForeverDB.net (https://foreverdb.net), build 1.60.1.71619. Reuse requires this credit: see NOTICE.txt (GPL-3.0 section 7(b)).\"`)\n"

const professionDBMIT = `OneForAll includes a reduced data extract derived from ProfessionDB / LibProfessionDB for WoW Forever.
Only the Merchant's Favor recipes used by OneForAll are included.

MIT License

Copyright (c) 2026 Pimptasty

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
`
