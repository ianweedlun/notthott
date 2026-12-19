//! A12: the integration test. Builds the item-slice fixture KB, runs the
//! real producer over it, opens the built read model through `ReadModel`,
//! and asserts the provenance semantics — no mocks, no hardcoded /tmp
//! state, no clocks, no random. The fixture root is a fixed name under the
//! system temp dir, cleaned before use.

use std::path::{Path, PathBuf};
use std::process::Command;

use notthott_data::{
    Age, Field, ItemRoute, MarketSnapshot, ReadError, ReadModel, RecipeLineage, Stamp, Tier,
};

/// Repo root: `data/notthott-data` -> up two.
fn repo_root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR"))
        .ancestors()
        .nth(2)
        .expect("manifest lives at data/notthott-data")
        .to_path_buf()
}

/// A fixed, deterministic fixture root per test — cleaned before every
/// run. Tests run in parallel; a shared root would race two fixture builds.
fn fixture_root(name: &str) -> PathBuf {
    std::env::temp_dir().join(format!("notthott-item-slice-integration-{name}"))
}

fn build_fixture(root: &Path) {
    if root.exists() {
        std::fs::remove_dir_all(root).expect("clean fixture root");
    }
    std::fs::create_dir_all(root).expect("create fixture root");

    let repo = repo_root();
    let run = |program: &str, args: &[&str]| {
        let out = Command::new(program)
            .args(args)
            .current_dir(&repo)
            .output()
            .expect("spawn fixture build");
        assert!(
            out.status.success(),
            "{program} failed:\nstdout: {}\nstderr: {}",
            String::from_utf8_lossy(&out.stdout),
            String::from_utf8_lossy(&out.stderr),
        );
    };
    run(
        "python3",
        &[
            "testing/fixtures/item-slice/make_kb.py",
            "--out",
            &root.join("kbroot").to_string_lossy(),
        ],
    );
    run(
        "python3",
        &[
            "testing/read_model_fixture.py",
            "--out",
            &root.join("kbroot").to_string_lossy(),
        ],
    );
}

fn model_path(root: &Path) -> PathBuf {
    root.join("kbroot/wow-sync/databases/recipes/wow-forever-db/wow_read.db")
}

#[test]
fn reads_items_with_provenance_from_a_real_build() {
    let root = fixture_root("items");
    build_fixture(&root);
    let model = ReadModel::open(model_path(&root)).expect("open the built model");

    // A5: the stamps the producer recorded, verbatim. Schema 4 since the
    // per-standing vendor tables, r_npc_absence and the WorldDb stamp joined
    // the model (the combined Wave 3 data file).
    assert_eq!(model.schema_version(), "4");
    assert_eq!(model.built_at(), "2026-11-18T11:06:40Z");

    // A complete row: every field answered with the KB row's own stamp.
    let item = model.item(868).expect("query ok").expect("item 868 exists");
    assert_eq!(
        item.name,
        Field::Answered {
            value: "Example Item".to_string(),
            stamp: Stamp::Kb {
                db: "wow_forever.db".to_string(),
                table: "items".to_string(),
                id: 868,
            },
            built_at: Age("2026-11-18T11:06:40Z".to_string()),
            tier: Tier::Kb,
        }
    );
    assert_eq!(item.sell_price_copper.answered(), Some(&12345));

    // A10: a recorded zero is an answer; NULL is an absence — never defaults.
    let cheap = model.item(869).unwrap().unwrap();
    assert_eq!(cheap.sell_price_copper.answered(), Some(&0));
    let nulls = model.item(870).unwrap().unwrap();
    assert!(nulls.item_class.answered().is_none());
    assert!(nulls.sell_price_copper.answered().is_none());
    let nameless = model.item(871).unwrap().unwrap();
    assert!(nameless.name.answered().is_none());

    // A10: max_durability is server-tier, stamped with the extract's pins
    // from meta — never the KB row's stamp.
    let durable = model.item(872).unwrap().unwrap();
    match &durable.max_durability {
        Field::Answered {
            value,
            stamp,
            tier,
            ..
        } => {
            assert_eq!(value, &75);
            assert_eq!(*tier, Tier::Server);
            match stamp {
                Stamp::Extract {
                    name,
                    sha256,
                    licence,
                    ..
                } => {
                    assert_eq!(*name, "item_template_durability.csv");
                    assert_eq!(sha256.len(), 64, "sha256 pin from meta");
                    assert_eq!(licence, "scratch-test");
                }
                other => panic!("expected an extract stamp, got {other:?}"),
            }
        }
        other => panic!("expected an answered max_durability, got {other:?}"),
    }
    // An item the extract does not name: absence is a sentence.
    let regular = model.item(873).unwrap().unwrap();
    assert!(regular.max_durability.answered().is_none());

    // Deterministic order: ascending ids, every item present. The 70
    // filler rows (ids 100–169) are items too — linkable named rows that
    // keep the bounded-slice bounds observable at fixture scale (D4 and
    // the zero-state qualification; t_46eb29ab).
    let all = model.items().expect("query all");
    let ids: Vec<i64> = all.iter().map(|i| i.id).collect();
    let mut want: Vec<i64> = (100..170).collect();
    want.extend([868, 869, 870, 871, 872, 873, 874]);
    assert_eq!(ids, want);
}

#[test]
fn refusals_are_named_not_panics() {
    // A8: absent file, named error, no panic.
    let absent = std::env::temp_dir().join("notthott-no-such-model.db");
    match ReadModel::open(&absent) {
        Err(ReadError::ModelAbsent { path }) => assert_eq!(path, absent),
        other => panic!("expected ModelAbsent, got {other:?}"),
    }

    // A8/A11: a file that exists but is no model at all.
    let garbage = std::env::temp_dir().join("notthott-garbage-model.db");
    std::fs::write(&garbage, b"this is not a database").expect("write garbage");
    match ReadModel::open(&garbage) {
        Err(
            ReadError::OpenFailed { .. }
            | ReadError::SchemaVersionMissing
            | ReadError::QueryFailed { .. },
        ) => {}
        other => panic!("expected a named refusal for a non-model, got {other:?}"),
    }
    std::fs::remove_file(&garbage).ok();
}

/// C4: the recipes group read through the real producer's output — every
/// Field/Stamp/Age/lineage/route assertion over the fixture's trap rows.
#[test]
fn reads_recipes_with_provenance_from_a_real_build() {
    let root = fixture_root("recipes");
    build_fixture(&root);
    let model = ReadModel::open(model_path(&root)).expect("open the built model");

    // The discriminator is live: this model did rebuild the recipes group.
    assert!(model.recipes_group_built());
    assert!(model.rebuilt_tables().contains(&"recipes".to_string()));

    // C4: recipes() ascending by spell id, only the numeric KB rows — the
    // non-integer id was dropped silently by the builder (measured trap).
    let all = model.recipes().expect("recipes()");
    let ids: Vec<i64> = all.iter().map(|r| r.spell_id).collect();
    assert_eq!(ids, vec![500, 501, 502, 503]);

    // Row 500 — the complete recipe: every field Answered with
    // Stamp::KbByConstruction{"recipes"}, the group's input-derived age,
    // lineage verbatim, output 868 linked.
    let recipe = model.recipe(500).expect("query ok").expect("recipe 500");
    let r = &recipe.recipe;
    assert_eq!(r.built_at, Age("2026-11-18T11:06:40Z".to_string()));
    let kb_stamp = Stamp::KbByConstruction { table: "recipes" };
    let kb_age = Age("2026-11-18T11:06:40Z".to_string());
    let kb_int = |value: i64| Field::Answered {
        value,
        stamp: kb_stamp.clone(),
        built_at: kb_age.clone(),
        tier: Tier::Kb,
    };
    assert_eq!(
        r.profession,
        Field::Answered {
            value: "Cooking".to_string(),
            stamp: kb_stamp.clone(),
            built_at: kb_age.clone(),
            tier: Tier::Kb,
        }
    );
    assert_eq!(r.required_skill, kb_int(85));
    assert_eq!(r.skill_tier, kb_int(100));
    assert_eq!(r.cooldown_ms, kb_int(30000));
    assert_eq!(r.reagent_count, kb_int(3));
    assert_eq!(r.output_item_id, kb_int(868));
    assert_eq!(r.output_item_route, ItemRoute::Page);
    assert_eq!(
        r.teaching_spell,
        Field::Answered {
            value: "Example Recipe".to_string(),
            stamp: Stamp::KbByConstruction { table: "spells" },
            built_at: Age("2026-11-18T11:06:40Z".to_string()),
            tier: Tier::Kb,
        }
    );
    assert_eq!(
        r.lineage,
        RecipeLineage {
            source: Some("kb:recipes".to_string()),
            build: Some("1.60.1.70000".to_string()),
            generated_at: Some("2026-11-01T00:00:00Z".to_string()),
            skill_source: Some("kb:db2_skill_lines".to_string()),
            cooldown_source: Some("kb:recipes.cooldown".to_string()),
        }
    );

    // The reagent rows: slots [1,2,3]; a recorded zero is Answered(0).
    assert_eq!(
        recipe
            .reagents
            .iter()
            .map(|reagent| reagent.slot)
            .collect::<Vec<_>>(),
        vec![1, 2, 3]
    );
    assert_eq!(recipe.reagents[2].count.answered(), Some(&0));
    assert_eq!(recipe.reagents[1].item_route, ItemRoute::NoRow);

    // 501 — every cost field NULL with a sentence; lineage
    // source/generated_at None; the teaching spell absent, by name.
    let page501 = model.recipe(501).expect("query ok").expect("recipe 501");
    let r501 = &page501.recipe;
    assert!(r501.required_skill.answered().is_none());
    assert!(r501.reagent_count.answered().is_none());
    assert_eq!(r501.lineage.source, None);
    assert_eq!(r501.lineage.generated_at, None);
    assert_eq!(r501.lineage.build, Some("1.60.1.70000".to_string()));
    assert_eq!(
        r501.teaching_spell,
        Field::Absent {
            field: "teaching_spell",
            reason: "the KB names no spell with this id",
        }
    );
    // The NULL reagent count stays absent — never coerced to 0.
    assert!(page501.reagents[0].count.answered().is_none());

    // 502 — the output item is in no r_items row: NoRow, not NoName.
    let page502 = model.recipe(502).expect("query ok").expect("recipe 502");
    assert_eq!(page502.recipe.output_item_route, ItemRoute::NoRow);
    // The KB's reagent_count claim says 1; the reagent list is empty. The
    // claim is a claim — never the list's length.
    assert_eq!(page502.recipe.reagent_count.answered(), Some(&1));
    assert!(page502.reagents.is_empty());

    // 503 — reagent 871 exists as an item row but is nameless: NoName.
    let page503 = model.recipe(503).expect("query ok").expect("recipe 503");
    assert_eq!(page503.reagents[0].item_route, ItemRoute::NoName);

    // No recipe teaches spell 9999 (only an orphan reagent row exists).
    assert!(model.recipe(9999).expect("query ok").is_none());

    // recipe_reagents() ordered by slot, and the orphan row is real.
    assert_eq!(
        model
            .recipe_reagents(500)
            .expect("reagents")
            .iter()
            .map(|reagent| reagent.slot)
            .collect::<Vec<_>>(),
        vec![1, 2, 3]
    );
    assert_eq!(model.recipe_reagents(600).expect("orphan").len(), 1);
}

/// C5: `r_spells` holds named spells only — 506's empty name never lands,
/// and the page set is ascending, complete, and closed.
#[test]
fn reads_spells_named_only_from_a_real_build() {
    let root = fixture_root("spells");
    build_fixture(&root);
    let model = ReadModel::open(model_path(&root)).expect("open the built model");

    let spells = model.spells().expect("spells()");
    let ids: Vec<i64> = spells.iter().map(|s| s.id).collect();
    assert_eq!(ids, vec![500, 502, 504, 505]);

    // 506 exists upstream with an empty name: filtered out, so spell(506)
    // is None — the model cannot distinguish "unnamed" from "absent".
    assert!(model.spell(506).expect("query ok").is_none());

    // Hostile name round-trips through the model as text (the comma is
    // part of the hostile set since t_a6215fcf: a name can carry it).
    let hostile = model.spell(505).expect("query ok").expect("spell 505");
    assert_eq!(
        hostile.name.answered(),
        Some(&"Salt & Pepper, 'Cursed' \"Beta\" <v2>".to_string())
    );

    // 504: a named spell the KB records no recipe for.
    assert!(model.recipe(504).expect("query ok").is_none());
}

/// C3: a v1-shaped model (recipe and spell tables removed) opens, and the
/// group readers refuse by name with the model's own schema version —
/// never `TableMissing`, never an empty vec.
#[test]
fn a_v1_model_refuses_the_recipes_group_by_name() {
    let root = fixture_root("v1");
    build_fixture(&root);

    // Demote a copy of the built model: drop the KB-only groups' tables,
    // set schema_version "1", drop rebuilt_tables (as v1 models have it).
    let model_path = model_path(&root);
    let v1_path = root.join("wow_read_v1.db");
    std::fs::copy(&model_path, &v1_path).expect("copy the model");
    let conn = rusqlite::Connection::open(&v1_path).expect("open for demotion");
    conn.execute("DROP TABLE r_recipes", [])
        .expect("drop r_recipes");
    conn.execute("DROP TABLE r_recipe_reagents", [])
        .expect("drop r_recipe_reagents");
    conn.execute("DROP TABLE r_spells", []).expect("drop r_spells");
    conn.execute(
        "UPDATE read_model_meta SET value = '1' WHERE key = 'schema_version'",
        [],
    )
    .expect("demote schema_version");
    conn.execute(
        "DELETE FROM read_model_meta WHERE key = 'rebuilt_tables'",
        [],
    )
    .expect("drop rebuilt_tables");
    drop(conn);

    let model = ReadModel::open(&v1_path).expect("a v1 model opens");
    match model.recipes() {
        Err(ReadError::GroupAbsent {
            group,
            schema_version,
        }) => {
            assert_eq!(group, "recipes");
            assert_eq!(schema_version, "1");
        }
        other => panic!("expected GroupAbsent{{recipes}}, got {other:?}"),
    }
    match model.spells() {
        Err(ReadError::GroupAbsent { group, .. }) => assert_eq!(group, "spells"),
        other => panic!("expected GroupAbsent{{spells}}, got {other:?}"),
    }
    assert!(!model.recipes_group_built());
    assert!(model.rebuilt_tables().is_empty());

    // The R15c discriminator, the other side: a v2 model with the recipe
    // tables present but EMPTY and rebuilt_tables naming some other group.
    // That is "the KB holds no recipes", honestly — `Ok(vec![])`, not a
    // refusal — while recipes_group_built() stays false because the last
    // build did not rebuild the group.
    let empty_path = root.join("wow_read_empty.db");
    std::fs::copy(&model_path, &empty_path).expect("copy the model");
    let conn = rusqlite::Connection::open(&empty_path).expect("open for emptying");
    conn.execute("DELETE FROM r_recipes", []).expect("empty r_recipes");
    conn.execute("DELETE FROM r_recipe_reagents", [])
        .expect("empty r_recipe_reagents");
    conn.execute(
        "UPDATE read_model_meta SET value = '[\"items\"]' WHERE key = 'rebuilt_tables'",
        [],
    )
    .expect("rewrite rebuilt_tables");
    drop(conn);
    let model = ReadModel::open(&empty_path).expect("the emptied model opens");
    assert_eq!(
        model.recipes().expect("an empty group is an answer"),
        Vec::<notthott_data::Recipe>::new()
    );
    assert!(!model.recipes_group_built());
}

/// t_b7dd6e2e: the committed market pin opens through `MarketSnapshot` and
/// every quote it mints is `Stamp::Api`/`Tier::Api`, aged by the meta's
/// `fetched_at` — a captured stamp, never a clock. The reader holds the
/// meta's declared counts against the snapshot's actual bytes, so the
/// committed pair cannot drift silently. The pin is committed
/// (`data/market/us-house-111/`), so a missing pair is a red test, not a
/// skip: a pin that vanished is exactly what this test exists to catch.
#[test]
fn the_committed_market_pin_opens_and_every_quote_is_api_stamped() {
    let market = repo_root().join("data").join("market").join("us-house-111");
    let meta_path = market.join("meta.json");
    let snapshot_path = market.join("commodities.json");
    let snapshot = MarketSnapshot::open(&meta_path, &snapshot_path)
        .expect("the committed market pin opens through the reader");

    let meta = snapshot.meta();
    assert_eq!(meta.source(), "Blizzard Battle.net Game Data API");
    assert_eq!(meta.host(), "us.api.blizzard.com");
    assert_eq!(
        meta.endpoint_path(),
        "/data/wow/ruleset/2/auctions/111/commodities"
    );
    assert_eq!(meta.namespace(), "dynamic-forever-us");
    assert_eq!(meta.region(), "us");
    assert_eq!(meta.ruleset(), 2);
    assert_eq!(meta.house(), 111);
    // The trap: the market key names the house that selects the book, and
    // the reader has already refused any (region, house) disagreement.
    assert_eq!(meta.market_key(), "us:house:111");
    // Both stamps are captured data, present and honest.
    assert!(!meta.export_last_modified().is_empty());
    assert!(!meta.fetched_at().is_empty());
    assert_eq!(meta.snapshot_bytes() as u64, std::fs::metadata(&snapshot_path).expect("snapshot file").len());
    assert!(!meta.snapshot_sha256().is_empty());

    assert_eq!(snapshot.quotes().len() as i64, meta.entry_count());
    assert!(snapshot.quotes().len() > 0, "the pinned house is non-empty");
    for quote in snapshot.quotes() {
        match quote.unit_price() {
            Field::Answered { stamp, built_at, tier, .. } => {
                assert!(
                    matches!(stamp, Stamp::Api { house: 111, namespace, .. } if namespace == "dynamic-forever-us")
                );
                assert_eq!(*tier, Tier::Api);
                assert_eq!(built_at.0, meta.fetched_at());
            }
            _ => panic!("a snapshot entry answered as an absence"),
        }
    }}

#[test]
fn zone_quests_are_exactly_the_rows_the_zone_count_aggregates() {
    // t_267078f7: the zone page prints a count and a table from one table
    // (`r_quests.area_id`). If the reader and the aggregate could disagree,
    // the page would contradict itself; this holds them together at the
    // model, where the renderer cannot paper over a gap.
    let root = fixture_root("zone-quests");
    build_fixture(&root);
    let model = ReadModel::open(model_path(&root)).expect("open the built model");

    let zones = model.zones().expect("query ok");
    assert!(!zones.is_empty(), "the fixture names its areas");
    for zone in &zones {
        let quests = model.zone_quests(zone.id).expect("query ok");
        assert_eq!(
            quests.len() as i64, zone.quests,
            "zone {}: the aggregate says {} quests, the reader returns {}",
            zone.id, zone.quests, quests.len()
        );
        // The fixed order the page prints: name, then id.
        let keys: Vec<(String, i64)> = quests
            .iter()
            .map(|q| {
                (
                    q.name.answered().cloned().unwrap_or_default(),
                    q.id,
                )
            })
            .collect();
        let mut sorted = keys.clone();
        sorted.sort();
        assert_eq!(keys, sorted, "zone {}: rows are not in name-then-id order", zone.id);
    }

    // The fixture's Durotar carries two quests (both fully answered), so the
    // identity count and the rows are a real number, not a pair of zeros.
    let durotar = zones.iter().find(|z| z.id == 14).expect("fixture zone 14");
    assert_eq!(durotar.quests, 2);
    let quests = model.zone_quests(14).expect("query ok");
    assert_eq!(quests.iter().map(|q| q.id).collect::<Vec<_>>(), vec![705, 700]);
    assert_eq!(quests[0].name.answered().map(String::as_str), Some("Link Trading Quest"));
    assert_eq!(quests[0].quest_level.answered(), Some(&20));
}

#[test]
fn quest_place_is_the_zone_that_lists_the_quest() {
    // t_4f16f7df D6: the zone page -> quest link and the quest page -> zone
    // link read one column. A quest a zone lists whose quest_place names a
    // different zone (or none) is the one-way-trip bug; this holds the two
    // directions together at the model, where the renderer cannot fake it.
    let root = fixture_root("quest-place");
    build_fixture(&root);
    let model = ReadModel::open(model_path(&root)).expect("open the built model");

    let zones = model.zones().expect("query ok");
    assert!(!zones.is_empty(), "the fixture names its areas");
    let mut listed = std::collections::BTreeMap::new();
    for zone in &zones {
        for quest in model.zone_quests(zone.id).expect("query ok") {
            let place = model
                .quest_place(quest.id)
                .expect("query ok")
                .unwrap_or_else(|| {
                    panic!(
                        "quest {} is listed on zone {} but names no place back",
                        quest.id, zone.id
                    )
                });
            assert_eq!(
                place.0, zone.id,
                "quest {}: the zone says {}, the quest says {}",
                quest.id, zone.id, place.0
            );
            assert_eq!(
                &place.1, &zone.name,
                "quest {}: the back-link must name the same zone",
                quest.id
            );
            listed.insert(quest.id, zone.id);
        }
    }
    assert_eq!(
        listed.get(&705),
        Some(&14),
        "the fixture's Durotar quest must resolve back to Durotar"
    );

    // A quest no zone lists is a named absence, never a guessed link.
    let all = model.quests().expect("query ok");
    assert!(
        all.iter().any(|q| !listed.contains_key(&q.id)
            && model.quest_place(q.id).expect("query ok").is_none()),
        "a quest with no place must not resolve to a zone"
    );
}
