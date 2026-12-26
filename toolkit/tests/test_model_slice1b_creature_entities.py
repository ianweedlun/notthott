"""Regression tests for per-display creature_model_data_id and display-texture counter."""

from __future__ import annotations

import hashlib
import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1] / "scripts"
sys.path.insert(0, str(SCRIPTS_DIR))

import count_model_display_textures as counter  # noqa: E402
import model_slice1b_batch as batch  # noqa: E402


class TestCreatureEntityModelDataID(unittest.TestCase):
    def test_per_display_creature_model_data_id(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            db_path = root / "client.sqlite"
            store = root / "store"
            store.mkdir()

            glb = b"glTF-synthetic-squirrel"
            glb_sha = hashlib.sha256(glb).hexdigest()
            (store / "126061.glb").write_bytes(glb)

            conn = sqlite3.connect(db_path)
            conn.executescript(
                """
                CREATE TABLE ItemModifiedAppearance (ID INTEGER, ItemID INTEGER, ItemAppearanceID INTEGER);
                CREATE TABLE ItemAppearance (ID INTEGER, ItemDisplayInfoID INTEGER);
                CREATE TABLE ItemDisplayInfo (ID INTEGER, ModelResourcesID_0 INTEGER, ModelResourcesID_1 INTEGER);
                CREATE TABLE ModelFileData (FileDataID INTEGER, LodCount INTEGER, ModelResourcesID INTEGER);
                CREATE TABLE CreatureModelData (ID INTEGER, FileDataID INTEGER);
                CREATE TABLE CreatureDisplayInfo (ID INTEGER, ModelID INTEGER, TextureVariationFileDataID_0 INTEGER);
                CREATE TABLE Creature (ID INTEGER, DisplayID_0 INTEGER, DisplayID_1 INTEGER, DisplayID_2 INTEGER, DisplayID_3 INTEGER);
                CREATE TABLE _meta (k TEXT, v TEXT);
                """
            )
            # Two distinct CreatureModelData rows sharing FileDataID 126061,
            # referenced by displays 7937 (ModelID 134) and 117367 (ModelID 14568).
            conn.executemany(
                "INSERT INTO CreatureModelData VALUES (?, ?)",
                [(134, 126061), (14568, 126061)],
            )
            conn.executemany(
                "INSERT INTO CreatureDisplayInfo VALUES (?, ?, ?)",
                [(7937, 134, 126062), (117367, 14568, 0)],
            )
            conn.executemany(
                "INSERT INTO Creature VALUES (?, ?, 0, 0, 0)",
                [(2671, 7937), (99999, 117367)],
            )
            conn.commit()

            (store / batch.RESULTS_NAME).write_text(
                json.dumps([{"fdid": 126061, "source_path": "creature/squirrel/squirrel.m2"}]),
                encoding="utf-8",
            )
            (store / batch.VALIDATION_NAME).write_text(
                json.dumps([{
                    "fdid": 126061,
                    "status": "exported",
                    "sha256": glb_sha,
                    "stats": {"triangles": 138, "materials": 0, "textures": 0},
                }]),
                encoding="utf-8",
            )

            wanted = {126061: "creature"}
            meta = {
                "item_first_set_sha256": "0" * 64,
                "creature_first_set_sha256": "0" * 64,
                "item_universe_lod0_fdids": 0,
                "item_universe_all_lod_fdids": 0,
                "creature_universe_fdids": 1,
            }
            res = batch.phase_manifest(conn, store, db_path, wanted, meta)
            conn.close()
            self.assertTrue(res["ok"])

            manifest = json.loads((store / "manifest.json").read_text(encoding="utf-8"))
            row = manifest["models"]["126061"]
            self.assertEqual(row["creature_model_data_ids"], [134, 14568])
            by_disp = {e["creature_display_info_id"]: e["creature_model_data_id"] for e in row["entities"]}
            self.assertEqual(by_disp, {7937: 134, 117367: 14568})

    def test_count_model_display_textures_synthetic(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            db_path = root / "client.sqlite"
            manifest_path = root / "manifest.json"

            conn = sqlite3.connect(db_path)
            conn.executescript(
                """
                CREATE TABLE ItemDisplayInfo (ID INTEGER, ModelMaterialResourcesID_0 INTEGER, ModelMaterialResourcesID_1 INTEGER);
                CREATE TABLE TextureFileData (MaterialResourcesID INTEGER, FileDataID INTEGER);
                CREATE TABLE CreatureDisplayInfo (
                    ID INTEGER,
                    TextureVariationFileDataID_0 INTEGER,
                    TextureVariationFileDataID_1 INTEGER,
                    TextureVariationFileDataID_2 INTEGER,
                    TextureVariationFileDataID_3 INTEGER
                );
                """
            )
            conn.execute("INSERT INTO ItemDisplayInfo VALUES (10, 500, 0), (11, 0, 0)")
            conn.execute("INSERT INTO TextureFileData VALUES (500, 9001)")
            conn.execute("INSERT INTO CreatureDisplayInfo VALUES (20, 8001, 0, 0, 0), (21, 0, 8002, 0, 0)")
            conn.commit()
            conn.close()

            manifest = {
                "build": "1.60.1.71542",
                "build_key": "8974db196b2e67b4609f41ce1a88f552",
                "models": {
                    "1": {
                        "status": "exported", "first_set_kind": "item",
                        "materials": 0, "textures": 0,
                        "entities": [{"item_display_info_id": 10}],
                    },
                    "2": {
                        "status": "exported", "first_set_kind": "item",
                        "materials": 0, "textures": 0,
                        "entities": [{"item_display_info_id": 11}],
                    },
                    "3": {
                        "status": "exported", "first_set_kind": "creature",
                        "materials": 0, "textures": 0,
                        "entities": [{"creature_display_info_id": 20}],
                    },
                    "4": {
                        "status": "exported", "first_set_kind": "creature",
                        "materials": 0, "textures": 0,
                        "entities": [{"creature_display_info_id": 21}],
                    },
                    "5": {
                        "status": "exported", "first_set_kind": "item",
                        "materials": 3, "textures": 3,
                        "entities": [],
                    },
                },
            }
            manifest_path.write_text(json.dumps(manifest), encoding="utf-8")

            res = counter.measure(manifest_path, db_path)
            self.assertEqual(res["exported_total"], 5)
            self.assertEqual(res["zero_material_total"], 4)
            self.assertEqual(res["zero_material_items"], 2)
            self.assertEqual(res["zero_material_creatures"], 2)
            self.assertEqual(res["item_display_texture_file_data_gt0"], 1)
            self.assertEqual(res["creature_display_texture_v0_gt0"], 1)
            self.assertEqual(res["creature_display_texture_v0_to_3_gt0"], 2)


if __name__ == "__main__":
    unittest.main()
