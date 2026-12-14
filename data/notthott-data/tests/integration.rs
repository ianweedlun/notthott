//! A12: the integration test. Builds the item-slice fixture KB, runs the
//! real producer over it, opens the built read model through `ReadModel`,
//! and asserts the provenance semantics — no mocks, no hardcoded /tmp
//! state, no clocks, no random. The fixture root is a fixed name under the
//! system temp dir, cleaned before use.

use std::path::{Path, PathBuf};
use std::process::Command;

use notthott_data::{Age, Field, ReadError, ReadModel, Stamp, Tier};

/// Repo root: `data/notthott-data` -> up two.
fn repo_root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR"))
        .ancestors()
        .nth(2)
        .expect("manifest lives at data/notthott-data")
        .to_path_buf()
}

/// A fixed, deterministic fixture root — cleaned before every run.
fn fixture_root() -> PathBuf {
    std::env::temp_dir().join("notthott-item-slice-integration")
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
    let root = fixture_root();
    build_fixture(&root);
    let model = ReadModel::open(model_path(&root)).expect("open the built model");

    // A5: the stamps the producer recorded, verbatim.
    assert_eq!(model.schema_version(), "2");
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

    // Deterministic order: ascending ids, every item present.
    let all = model.items().expect("query all");
    let ids: Vec<i64> = all.iter().map(|i| i.id).collect();
    assert_eq!(ids, vec![868, 869, 870, 871, 872, 873, 874]);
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
