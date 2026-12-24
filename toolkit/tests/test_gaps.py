"""Gaps registry tests: loads clean and carries the ruled gap entries."""

from __future__ import annotations

import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import gaps  # noqa: E402

# MEDIA-NA-DISPOSITION-BRIEF §5 proposed JSON, applied verbatim
# (ruled D6 ADOPT, DECISIONS-LOG 2026-12-24).
DUNGEON_ICON_ABSENT = {
    "id": "dungeon_icon_absent",
    "title": "Dungeon/encounter record icon is 0-populated in client DB2",
    "layer": "client",
    "scope": "dungeon",
    "status": "open",
    "evidence": "Build 1.60.1.71619 (serving export wowf-1.60.1.71619.sqlite, 1,161 DB2 tables scanned): LFGDungeons.IconTextureFileID > 0 on 0/76 rows; DungeonEncounter.SpellIconFileID > 0 on 0/403 rows. Same 0/N on base cdn dump 71619, previous pin 71542, and Classic Era 1.15.9.71313 (0/67 and 0/307). No other per-dungeon icon column in the 1,161-table install-wide DB2 scan (AreaPOI/AreaPOIState icons are per-POI; Map has no icon; GroupFinderActivity has no icon). CASC/Lua/XML not enumerated — install-scope verdict unverified (PLAN §19).",
    "impact": "Dungeon pages and the kind×surface coverage matrix cannot show a per-dungeon record icon; media_icon is n-a for dungeon. Record media remain map + encounters + level/group.",
    "workaround": "Render the dungeon record from Map/DungeonEncounter (name, level range, group size, encounters, map where available from the community layer); never synthesize an icon or present a 0-populated field as available.",
    "next_step": "If a per-dungeon icon is required, run a CASC/Lua/UI-atlas check on the installed 1.60.1.71619 build (wow.tools/wago.tools DBDefs + client Lua/XML) and reopen only with a per-dungeon source; otherwise keep this gap open and re-measure on the next build pin.",
}
ENTRY_KEYS = ("id", "title", "layer", "scope", "status", "evidence",
              "impact", "workaround", "next_step")


class GapsRegistryTests(unittest.TestCase):
    def test_registry_loads_with_unique_ids(self):
        entries = gaps.load_gaps()
        self.assertIsInstance(entries, list)
        self.assertEqual(len(entries), 14)
        ids = [g["id"] for g in entries]
        self.assertEqual(len(ids), len(set(ids)))
        self.assertEqual(len(gaps.ids()), 14)
        for entry in entries:
            for key in ENTRY_KEYS:
                self.assertIn(key, entry)

    def test_dungeon_icon_absent_present_verbatim(self):
        matches = [g for g in gaps.load_gaps()
                   if g["id"] == "dungeon_icon_absent"]
        self.assertEqual(len(matches), 1)
        self.assertEqual(matches[0], DUNGEON_ICON_ABSENT)

    def test_counts_after_d6_apply(self):
        # 13 entries / 6 open before D6; +1 open entry now.
        self.assertEqual(len(gaps.by_status("open")), 7)


if __name__ == "__main__":
    unittest.main()
