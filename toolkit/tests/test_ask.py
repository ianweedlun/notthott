"""Tests for the deterministic ask-engine spike scaffold (synthetic fixture)."""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from test_notthott import make_db  # noqa: E402

from notthott import ask, schema  # noqa: E402


class AskEngineTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_item_by_id_and_field(self):
        result = ask.ask(self.conn, "What is the item level of item 25?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "item.fact")
        self.assertEqual(result["entity"]["id"], 25)
        self.assertEqual(result["fields"]["item_level"], 2)
        self.assertEqual(result["missing"], [])

    def test_item_by_name_and_field(self):
        result = ask.ask(self.conn, "What is the item level of Worn Shortsword?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 25)
        self.assertEqual(result["fields"]["item_level"], 2)

    def test_spell_do(self):
        result = ask.ask(self.conn, "What does spell 2 do?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "spell.fact")
        self.assertEqual(result["fields"]["description"], "Desc")
        self.assertEqual(result["fields"]["aura_description"], "Aura")

    def test_spell_missing_text_is_partial(self):
        result = ask.ask(self.conn, "What does spell 3 do?")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(result["entity"]["id"], 3)
        self.assertEqual(set(result["missing"]), {"description", "aura_description"})

    def test_spell_about_missing_text_is_partial(self):
        result = ask.ask(self.conn, "Tell me about spell 3.")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(set(result["missing"]), {"subtext", "description", "aura_description"})

    def test_compare_items(self):
        result = ask.ask(self.conn, "Compare item 18 and item 25.")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "compare.items")
        self.assertEqual([entity["id"] for entity in result["entities"]], [18, 25])
        self.assertEqual(result["comparison"][0]["name"], "Test Sword")
        self.assertEqual(result["comparison"][1]["item_level"], 2)

    def test_compare_with_missing_field_is_partial(self):
        result = ask.ask(self.conn, "Compare item 17 and item 25.")
        self.assertEqual(result["status"], "partial")
        self.assertIn("name", result["missing"])
        self.assertIn("item_level", result["missing"])

    def test_not_found(self):
        result = ask.ask(self.conn, "What is item 999?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "item_999_not_found")

    def test_ambiguous_name_returns_candidates(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (26, 2, 7, 1, 21, 1)"
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (26, 'Worn Shortsword', '', 3, 1, 1, 21)"
        )
        conn.commit()
        conn.close()

        result = ask.ask(self.conn, "What is the item level of Worn Shortsword?")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual({candidate["id"] for candidate in result["candidates"]}, {25, 26})

    def test_empty_text_all_is_partial(self):
        from notthott.ask import _status

        rec = {"fields": {"name": "X", "subtext": "", "description": "", "aura_description": ""}}
        fields = ("name", "subtext", "description", "aura_description")
        text_fields = ("subtext", "description", "aura_description")
        self.assertEqual(_status(rec, fields, [], text_fields), "partial")
        rec["fields"]["description"] = "Text"
        self.assertEqual(_status(rec, fields, [], text_fields), "answered")

    def test_cli_ask_json(self):
        from notthott.cli import main

        # The CLI opens its own connection; use the same fixture path.
        import io
        from contextlib import redirect_stdout

        buffer = io.StringIO()
        with redirect_stdout(buffer):
            rc = main(["ask", "--db", self.db, "What is the item level of item 25?"])
        self.assertEqual(rc, 0)
        payload = json.loads(buffer.getvalue())
        self.assertEqual(payload["status"], "answered")
        self.assertEqual(payload["fields"]["item_level"], 2)

    def _session(self, query: str) -> dict:
        return ask.ask(self.conn, query, state=ask._new_session())["session"]

    def test_followup_reuses_entity_and_adjusts_field(self):
        state = self._session("What is the item level of item 25?")
        result = ask.ask(self.conn, "What is the required level?", state=state)
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["session_event"], "followup")
        self.assertEqual(result["entity"]["id"], 25)
        self.assertEqual(result["fields"]["required_level"], 1)
        self.assertEqual(result["session"]["entity"]["id"], 25)

    def test_correction_updates_session_not_export(self):
        import hashlib
        from pathlib import Path

        before = hashlib.sha256(Path(self.db).read_bytes()).hexdigest()
        state = self._session("What is the item level of item 25?")
        result = ask.ask(self.conn, "Actually, I meant item 18.", state=state)
        after = hashlib.sha256(Path(self.db).read_bytes()).hexdigest()
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["session_event"], "correction")
        self.assertEqual(result["entity"]["id"], 18)
        self.assertEqual(result["session"]["entity"]["id"], 18)
        self.assertEqual(before, after, "correction must not write the export")

    def test_ambiguous_does_not_commit_session(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (26, 2, 7, 1, 21, 1)"
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (26, 'Worn Shortsword', '', 3, 1, 1, 21)"
        )
        conn.commit()
        conn.close()

        state = self._session("What is the item level of item 25?")
        ambiguous = ask.ask(self.conn, "What is the item level of Worn Shortsword?", state=state)
        self.assertEqual(ambiguous["status"], "ambiguous")
        self.assertEqual({c["id"] for c in ambiguous["candidates"]}, {25, 26})
        self.assertEqual(ambiguous["session"]["entity"]["id"], 25)

        followup = ask.ask(self.conn, "What about the required level?", state=ambiguous["session"])
        self.assertEqual(followup["status"], "answered")
        self.assertEqual(followup["entity"]["id"], 25)
        self.assertEqual(followup["fields"]["required_level"], 1)

    def test_compare_followup_reuses_session_entity(self):
        state = self._session("What is the item level of item 25?")
        result = ask.ask(self.conn, "compare with item 18", state=state)
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["session_event"], "followup")
        self.assertEqual([e["id"] for e in result["entities"]], [25, 18])
        self.assertEqual(result["session"]["compare_pair"], [25, 18])

    def test_correction_without_entity_updates_field(self):
        state = self._session("What is the item level of item 25?")
        result = ask.ask(self.conn, "Actually, what about the required level?", state=state)
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["session_event"], "correction")
        self.assertEqual(result["entity"]["id"], 25)
        self.assertEqual(result["fields"]["required_level"], 1)

    def test_mixed_type_compare_is_explicit(self):
        result = ask.ask(self.conn, "Compare item 25 and spell 2.")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "mixed_entity_types_not_supported")

    def test_spell_compare_records_differing_fields_and_empty_side(self):
        result = ask.ask(self.conn, "Compare spell 2 and spell 1.")
        self.assertEqual(result["intent"], "compare.spells")
        self.assertEqual([e["id"] for e in result["entities"]], [2, 1])
        self.assertEqual([e["kind"] for e in result["entities"]], ["spell", "spell"])
        # Spell 1 carries "" everywhere: valid empty text, no missing field,
        # but a side with no content at all makes the comparison partial.
        self.assertEqual(result["status"], "partial")
        self.assertEqual(result["missing_by_side"], [[], []])
        self.assertIn("description", result["empty_text_by_side"][1])
        self.assertEqual(result["empty_text_by_side"][0], [])
        self.assertEqual(
            set(result["differing_fields"]),
            {"name", "subtext", "description", "aura_description"},
        )

    def test_spell_compare_missing_side_is_partial(self):
        result = ask.ask(self.conn, "Compare spell 2 and spell 3.")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(result["missing_by_side"][0], [])
        self.assertEqual(
            set(result["missing_by_side"][1]),
            {"subtext", "description", "aura_description"},
        )
        self.assertEqual(set(result["missing"]), set(result["missing_by_side"][1]))

    def test_spell_compare_not_found_is_explicit(self):
        result = ask.ask(self.conn, "Compare spell 999 and spell 2.")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["intent"], "compare.spells")
        self.assertEqual(result["reason"], "compare_entity_not_resolved")
        self.assertEqual(result["suggestions"], [])

    def test_spell_compare_ambiguous_never_guesses(self):
        conn = sqlite3.connect(self.db)
        conn.execute("INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) VALUES (4, 'Sub2', 'Desc2', 'Aura2')")
        conn.execute("INSERT INTO SpellName(ID, Name_lang) VALUES (4, 'Spark')")
        conn.commit()
        conn.close()
        result = ask.ask(self.conn, "Compare spell Spark and spell 2.")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual(result["reason"], "compare_entity_not_resolved")
        self.assertIn(4, {c["id"] for c in result["candidates"]})

    def test_item_compare_records_differing_fields(self):
        result = ask.ask(self.conn, "Compare item 18 and item 25.")
        self.assertEqual(result["status"], "answered")
        self.assertIn("item_level", result["differing_fields"])
        self.assertNotIn("inventory_type", result["differing_fields"])
        self.assertEqual(result["missing_by_side"], [[], []])

    def test_rank_weapons_cap_tie_break_and_total(self):
        for ident in range(40, 46):
            self._insert_item(ident, f"Ranky {ident}", 10)
        result = ask.ask(self.conn, "Highest item level weapons.")
        self.assertEqual(result["intent"], "rank.items")
        self.assertEqual(result["status"], "answered")
        self.assertEqual([e["id"] for e in result["entities"]], [40, 41, 42, 43, 44])
        rank = result["rank"]
        self.assertEqual(rank["metric"], "item_level")
        self.assertEqual(rank["cap"], 5)
        self.assertEqual(rank["total_matching"], 8)
        self.assertTrue(rank["tied_at_boundary"])
        self.assertEqual(rank["rows"][0]["item_level"], 10)
        self.assertEqual(rank["filters"]["class_id"], 2)

    def test_rank_level_cap_filters_plate_chest(self):
        conn = sqlite3.connect(self.db)
        for ident, ilvl, req in ((30, 9, 50), (31, 7, 10)):
            conn.execute(
                "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) VALUES (?, 4, 4, 0, 5, 1)",
                (ident,),
            )
            conn.execute(
                "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, OverallQualityID, InventoryType) VALUES (?, ?, '', ?, ?, 1, 5)",
                (ident, f"Plate Chest {ident}", ilvl, req),
            )
        conn.commit()
        conn.close()
        result = ask.ask(self.conn, "Best plate chest for level 40.")
        self.assertEqual(result["status"], "answered")
        self.assertEqual([e["id"] for e in result["entities"]], [31])
        self.assertEqual(result["rank"]["filters"]["subclass_id"], 4)
        self.assertEqual(result["rank"]["filters"]["inventory_type"], 5)
        self.assertEqual(result["rank"]["filters"]["max_required_level"], 40)
        self.assertEqual(result["rank"]["metric_label"], "highest item level")

    def test_rank_no_matches_is_explicit(self):
        result = ask.ask(self.conn, "Best plate ring for level 40.")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "rank_no_matches")
        self.assertEqual(result["rank"]["total_matching"], 0)

    def test_rank_unsupported_metric_filter_and_spells_clarify(self):
        metric = ask.ask(self.conn, "Highest DPS weapons.")
        self.assertEqual((metric["status"], metric["reason"]), ("clarify", "rank_metric_not_available"))
        spells = ask.ask(self.conn, "Best spell for level 40.")
        self.assertEqual((spells["status"], spells["reason"]), ("clarify", "rank_spells_not_supported"))
        swords = ask.ask(self.conn, "Highest item level swords.")
        self.assertEqual((swords["status"], swords["reason"]), ("clarify", "rank_filter_not_supported"))

    def test_rank_does_not_commit_session_entity(self):
        state = self._session("What is the item level of item 25?")
        result = ask.ask(self.conn, "Highest item level weapons.", state=state)
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["session"]["entity"]["id"], 25)
        self.assertIsNone(result["session"]["compare_pair"])

    def test_hyphenated_top_name_is_not_a_rank_query(self):
        result = ask.ask(self.conn, "What is the item level of Top-Right Map Piece?")
        self.assertEqual(result["intent"], "item.fact")

    def test_untyped_what_does_defaults_to_spell(self):
        result = ask.ask(self.conn, "What does the Flying Pig do?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["intent"], "spell.fact")

    def test_stateless_has_no_session(self):
        result = ask.ask(self.conn, "What is the item level of item 25?")
        self.assertEqual(result["status"], "answered")
        self.assertNotIn("session", result)
        self.assertNotIn("session_event", result)

    def _insert_item(self, ident: int, name: str, item_level: int) -> None:
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (?, 2, 7, 1, 21, 1)",
            (ident,),
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (?, ?, '', ?, 1, 1, 21)",
            (ident, name, item_level),
        )
        conn.commit()
        conn.close()

    def test_typo_fallback_resolves_unique_entity(self):
        result = ask.ask(self.conn, "What is the item level of Test Swords?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 18)
        self.assertEqual(result["fields"]["item_level"], 5)

    def test_typo_fallback_uses_name_without_annotation(self):
        # "(TEST)" is a presentation label, not part of the name a user types.
        self._insert_item(29, "Blazing Ruby (TEST)", 7)
        result = ask.ask(self.conn, "What is the item level of Blazing Rubi?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 29)
        self.assertEqual(result["fields"]["item_level"], 7)

    def test_typo_tie_returns_ambiguous_with_candidates(self):
        self._insert_item(27, "Test Swordx", 6)
        result = ask.ask(self.conn, "What is the item level of Test Swor?")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual({candidate["id"] for candidate in result["candidates"]}, {18, 27})

    def test_ambiguous_name_is_not_resolved_by_typo_fallback(self):
        self._insert_item(26, "Worn Shortsword", 3)
        result = ask.ask(self.conn, "What is the item level of Worn Shortswor?")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual({candidate["id"] for candidate in result["candidates"]}, {25, 26})

    def test_leading_entity_with_trailing_field(self):
        result = ask.ask(self.conn, "Test Sword item level?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 18)
        self.assertEqual(result["fields"]["item_level"], 5)

    def test_leading_entity_ambiguous_reports_candidates(self):
        self._insert_item(26, "Worn Shortsword", 3)
        result = ask.ask(self.conn, "Worn Shortsword item level?")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual({candidate["id"] for candidate in result["candidates"]}, {25, 26})

    def test_literal_name_beats_leading_entity_split(self):
        # An item literally named "Foo item level" must win over splitting the
        # trailing field off and resolving "Foo".
        self._insert_item(30, "Foo item level", 7)
        self._insert_item(31, "Foo", 3)
        result = ask.ask(self.conn, "What is the item level of Foo item level?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 30)
        self.assertEqual(result["fields"]["item_level"], 7)

    def test_unknown_name_is_not_guessed(self):
        result = ask.ask(self.conn, "What is the item level of Flying Pig?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "item_not_found")

    def test_bare_numeric_item_id_in_question_frame(self):
        # "of 19019" is how an ID-keyed database's heaviest users ask.
        result = ask.ask(self.conn, "What is the item level of 25?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "item.fact")
        self.assertEqual(result["entity"]["id"], 25)
        self.assertEqual(result["fields"]["item_level"], 2)

    def test_bare_numeric_id_with_trailing_field(self):
        result = ask.ask(self.conn, "25 item level?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 25)

    def test_bare_numeric_spell_id_in_question_frame(self):
        result = ask.ask(self.conn, "What does 2 do?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "spell.fact")
        self.assertEqual(result["entity"]["id"], 2)
        self.assertEqual(result["fields"]["description"], "Desc")

    def test_bare_numeric_id_missing_is_not_found(self):
        result = ask.ask(self.conn, "What is the item level of 999?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "item_999_not_found")

    def test_ambiguous_candidates_demote_deprecated_record(self):
        # The export's own DEPRECATED clone must read after the live record.
        self._insert_item(26, "Worn Shortsword DEPRECATED", 3)
        result = ask.ask(self.conn, "What is the item level of Worn Shortsword?")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual([c["id"] for c in result["candidates"]], [25, 26])
        self.assertEqual(result["candidates"][0]["fields"]["item_level"], 2)
        self.assertTrue(result["candidates"][1]["fields"]["name"].endswith("DEPRECATED"))

    def test_render_placeholders_inlines_only_resolvable_values(self):
        text, unresolved = ask.render_placeholders(
            "Attack speed increased by $s1%; movement speed increased by $s2% over $d.",
            {"$s1": "50", "$s2": "25"},
        )
        self.assertEqual(
            text,
            "Attack speed increased by 50%; movement speed increased by 25% over $d.",
        )
        self.assertEqual(unresolved, ["$d"])

    def test_spell_effect_values_without_table_resolve_nothing(self):
        # The synthetic fixture has no SpellEffect table: nothing may be guessed.
        self.assertEqual(ask.spell_effect_values(self.conn, 2), {})

    def test_spell_effect_values_skip_ambiguous_slots(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "CREATE TABLE SpellEffect(SpellID INTEGER, EffectIndex INTEGER, "
            "EffectBasePointsF REAL, ScalingClass INTEGER)"
        )
        conn.executemany(
            "INSERT INTO SpellEffect(SpellID, EffectIndex, EffectBasePointsF, ScalingClass) "
            "VALUES (?,?,?,?)",
            [
                (2, 0, 50.0, 0),
                (2, 0, 50.0, 0),  # two difficulty rows that agree
                (2, 1, 25.0, 0),
                (2, 1, 30.0, 0),  # disagreement: never pick one
                (2, 2, 10.0, 1),  # scales per level: not a flat value
            ],
        )
        conn.commit()
        conn.close()
        self.assertEqual(ask.spell_effect_values(self.conn, 2), {"$s1": "50"})


    def test_fuzzy_index_is_per_database_file(self):
        # Two files with identical row counts but different names must not share
        # a fuzzy index; the cache key includes the database file.
        other = tempfile.TemporaryDirectory()
        self.addCleanup(other.cleanup)
        db2 = str(Path(other.name) / "export2.sqlite")
        make_db(db2)
        raw = sqlite3.connect(db2)
        raw.execute("UPDATE ItemSparse SET Display_lang = 'Test Blord' WHERE ID = 18")
        raw.commit()
        raw.close()
        conn_b = schema.connect(db2)
        self.addCleanup(conn_b.close)

        self.assertEqual(ask.ask(self.conn, "What is the item level of Test Swords?")["entity"]["id"], 18)
        self.assertEqual(ask.ask(conn_b, "What is the item level of Test Blords?")["entity"]["id"], 18)
        self.assertEqual(ask.ask(conn_b, "What is the item level of Test Swords?")["status"], "not_found")

    def test_miss_recovery_suggests_unique_item_from_natural_phrasing(self):
        # "how do I get X?" has no field cue, so the turn stays not_found; the
        # unique near-match is offered as a tappable suggestion, never an answer.
        result = ask.ask(self.conn, "how do I get Test Swords?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["suggestions"], [{"kind": "item", "id": 18, "name": "Test Sword"}])
        self.assertNotIn("entity", result)

    def test_miss_recovery_suggests_spell_variant(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Spell(ID, NameSubtext_lang, Description_lang, AuraDescription_lang) "
            "VALUES (4, '', 'Desc', 'Aura')"
        )
        conn.execute("INSERT INTO SpellName(ID, Name_lang) VALUES (4, 'Ember Bolt')")
        conn.commit()
        conn.close()
        result = ask.ask(self.conn, "how do I get spell Ember Bolx?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["intent"], "spell.fact")
        self.assertEqual(result["suggestions"], [{"kind": "spell", "id": 4, "name": "Ember Bolt"}])

    def test_suggestions_are_capped_at_three(self):
        for ident in (40, 41, 42, 43, 44):
            self._insert_item(ident, "Capped Blade", 5)
        result = ask.ask(self.conn, "how do I get Capped Blades?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual([s["id"] for s in result["suggestions"]], [40, 41, 42])
        self.assertTrue(all(set(s) == {"kind", "id", "name"} for s in result["suggestions"]))

    def test_suggestion_tie_yields_no_suggestion(self):
        # "Test Swordx" is equidistant (1) from "Test Sword" and "Test Swords":
        # a best-distance tie between distinct names must suggest nothing.
        self._insert_item(27, "Test Swords", 6)
        result = ask.ask(self.conn, "how do I get Test Swordx?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["suggestions"], [])

    def test_unknown_term_yields_no_suggestions(self):
        result = ask.ask(self.conn, "how do I get Flying Pig?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["suggestions"], [])

    def test_partial_name_suggestion_never_offers_deprecated(self):
        self._insert_item(29, "Moonfury Blade", 7)
        self._insert_item(30, "Moonfury Blade DEPRECATED", 7)
        result = ask.ask(self.conn, "how do I get Moonfury?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["suggestions"], [{"kind": "item", "id": 29, "name": "Moonfury Blade"}])

    def test_suggestion_does_not_commit_session(self):
        state = self._session("What is the item level of item 25?")
        result = ask.ask(self.conn, "how do I get Test Swords?", state=state)
        self.assertEqual(result["status"], "not_found")
        self.assertEqual([s["id"] for s in result["suggestions"]], [18])
        self.assertEqual(result["session"]["entity"]["id"], 25)

    def test_answered_response_carries_no_suggestions(self):
        result = ask.ask(self.conn, "What is the item level of item 25?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["suggestions"], [])


class SpellPowerCostTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        raw = sqlite3.connect(self.db)
        raw.executescript(
            """
            CREATE TABLE PowerType(
                NameGlobalStringTag TEXT, CostGlobalStringTag TEXT,
                ID INTEGER, PowerTypeEnum INTEGER, MinPower INTEGER,
                MaxBasePower INTEGER, CenterPower INTEGER, DefaultPower INTEGER,
                DisplayModifier INTEGER, RegenInterruptTimeMS INTEGER,
                RegenPeace REAL, RegenCombat REAL, Flags INTEGER
            );
            CREATE TABLE SpellPower(
                ID INTEGER, OrderIndex INTEGER, ManaCost INTEGER,
                ManaCostPerLevel INTEGER, ManaPerSecond INTEGER,
                PowerDisplayID INTEGER, AltPowerBarID INTEGER,
                PowerCostPct REAL, PowerCostMaxPct REAL,
                OptionalCostPct REAL, PowerPctPerSecond REAL,
                PowerType INTEGER, RequiredAuraSpellID INTEGER,
                OptionalCost INTEGER, SpellID INTEGER
            );
            INSERT INTO PowerType VALUES ('MANA','MANA_COST',1,0,0,0,0,0,1,0,0.0,0.0,0);
            INSERT INTO PowerType VALUES ('RAGE','RAGE_COST',2,1,0,1000,0,0,10,0,0.0,0.0,0);
            INSERT INTO PowerType VALUES ('ENERGY','ENERGY_COST',4,3,0,100,0,100,1,0,0.0,0.0,0);
            INSERT INTO PowerType VALUES ('COMBO_POINTS','COMBO_POINTS_COST',5,4,0,5,0,0,1,0,0.0,0.0,0);

            INSERT INTO Spell VALUES (116, 'Rank 1', 'Launches a bolt of frost.', '');
            INSERT INTO SpellName VALUES (116, 'Frostbolt');
            INSERT INTO SpellPower VALUES (1, 0, 25, 0, 0, 0, 0, 0.0, 0.0, 0.0, 0.0, 0, 0, 0, 116);

            INSERT INTO Spell VALUES (78, 'Rank 1', 'A strong attack.', '');
            INSERT INTO SpellName VALUES (78, 'Heroic Strike');
            INSERT INTO SpellPower VALUES (2, 0, 150, 0, 0, 0, 0, 0.0, 0.0, 0.0, 0.0, 1, 0, 0, 78);

            INSERT INTO Spell VALUES (408, 'Rank 1', 'Stuns the target.', '');
            INSERT INTO SpellName VALUES (408, 'Kidney Shot');
            INSERT INTO SpellPower VALUES (3, 0, 25, 0, 0, 0, 0, 0.0, 0.0, 0.0, 0.0, 3, 0, 0, 408);
            INSERT INTO SpellPower VALUES (4, 1, 1, 0, 0, 0, 0, 0.0, 0.0, 0.0, 0.0, 4, 0, 4, 408);

            INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID)
            VALUES (9000, 9, 0, 0, 0, 0);
            INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, OverallQualityID, InventoryType)
            VALUES (9000, 'Tome of Frostbolt', '', 1, 1, 1, 0);
            """
        )
        raw.commit()
        raw.close()
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_mana_cost_routes_to_spell_not_item_tome(self):
        result = ask.ask(self.conn, "What is the mana cost of Frostbolt?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "spell.fact")
        self.assertEqual(result["entity"]["id"], 116)
        self.assertEqual(result["fields"]["power_cost"], "25 Mana")
        self.assertEqual(result["provenance"]["power_cost"]["source"], "client:SpellPower")
        self.assertEqual(result["provenance"]["power_cost"]["status"], "available")

    def test_rage_display_modifier(self):
        result = ask.ask(self.conn, "What is the rage cost of Heroic Strike?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "spell.fact")
        self.assertEqual(result["fields"]["power_cost"], "15 Rage")

    def test_how_much_and_trailing_cost_phrasings(self):
        r1 = ask.ask(self.conn, "How much mana does Frostbolt cost?")
        self.assertEqual(r1["status"], "answered")
        self.assertEqual(r1["fields"]["power_cost"], "25 Mana")
        r2 = ask.ask(self.conn, "Frostbolt mana cost")
        self.assertEqual(r2["status"], "answered")
        self.assertEqual(r2["fields"]["power_cost"], "25 Mana")

    def test_multi_power_row_and_missing_row_honesty(self):
        r_multi = ask.ask(self.conn, "What is the cost of Kidney Shot?")
        self.assertEqual(r_multi["status"], "answered")
        self.assertEqual(r_multi["fields"]["power_cost"], "25 Energy, 1 Combo Point")

        r_miss = ask.ask(self.conn, "What is the mana cost of spell 2?")
        self.assertEqual(r_miss["status"], "partial")
        self.assertIsNone(r_miss["fields"]["power_cost"])
        self.assertEqual(r_miss["missing"], ["power_cost"])
        self.assertEqual(r_miss["provenance"]["power_cost"]["status"], "not_available")

    def test_http_ask_view_includes_power_cost_and_provenance(self):
        from notthott.server import _ask_view
        view = _ask_view(self.conn, "What is the mana cost of Frostbolt?")
        self.assertEqual(view["status"], "answered")
        self.assertEqual(view["intent"], "spell.fact")
        self.assertEqual(view["main"], "Power cost 25 Mana")
        self.assertIn("field · power_cost ← client:SpellPower", view["trace"])


if __name__ == "__main__":
    unittest.main()