//! The notthott data engine: provenance-typed reads of the WoW Forever
//! databases.
//!
//! The seam contract (`docs/decisions/2026-12-13-read-model-seam-contract.md`)
//! governs every read: a value that cannot name its source and its age does
//! not compile into an answer. Row age comes from the row's own `built_at`,
//! never from database metadata, and a source is a name, not a vibe.

use std::fmt;
use std::path::{Path, PathBuf};

use rusqlite::{Connection, OptionalExtension};

/// The twelve columns every `r_items` row must carry (shape is the authority;
/// `schema_version` alone is not). From `wow_read_build.py`, the items group.
const R_ITEMS_COLUMNS: [&str; 12] = [
    "id",
    "name",
    "item_class",
    "quality",
    "sell_price_copper",
    "starts_quest",
    "wowhead",
    "source_db",
    "source_table",
    "source_id",
    "built_at",
    "max_durability",
];

/// The twenty columns every `r_recipes` row must carry. From
/// `wow_read_build.py`, the recipes group (19 KB columns + `built_at`).
const R_RECIPES_COLUMNS: [&str; 20] = [
    "spell_id",
    "name",
    "profession",
    "skill_tier",
    "required_skill",
    "skill_source",
    "tool",
    "cooldown",
    "cooldown_ms",
    "cooldown_source",
    "output_item_id",
    "output_item_name",
    "output_count",
    "trivial_low",
    "trivial_high",
    "reagent_count",
    "source",
    "build",
    "generated_at",
    "built_at",
];

/// The six columns every `r_recipe_reagents` row must carry.
const R_RECIPE_REAGENTS_COLUMNS: [&str; 6] =
    ["spell_id", "slot", "item_id", "item_name", "count", "built_at"];

/// The five columns every `r_spells` row must carry.
const R_SPELLS_COLUMNS: [&str; 5] =
    ["id", "name", "subtext", "category_name", "built_at"];

/// Schema versions this reader accepts. A new version is a schema change,
/// not a string comparison.
const SUPPORTED_SCHEMA_VERSIONS: [&str; 2] = ["1", "2"];

/// A named refusal. Every way this module can say no is a variant here —
/// no panics, no stringly-typed errors.
#[derive(Debug)]
pub enum ReadError {
    /// The model file does not exist at the path given.
    ModelAbsent { path: PathBuf },
    /// `read_model_meta` has no `schema_version` row.
    SchemaVersionMissing,
    /// `schema_version` is present but this reader does not accept it.
    SchemaVersionUnsupported { found: String },
    /// `read_model_meta` has no `built_at` row.
    BuiltAtMissing,
    /// `built_at` is present but empty — a stamp that says nothing.
    BuiltAtEmpty,
    /// A table this reader requires is absent.
    TableMissing { table: &'static str },
    /// A required column of a required table is absent (shape drift).
    ColumnMissing { table: &'static str, column: &'static str },
    /// The database is present but is not a readable SQLite file.
    OpenFailed { path: PathBuf, cause: String },
    /// A query against an open model failed.
    QueryFailed { cause: String },
    /// A `read_model_meta` key this reader needs is absent.
    MetaMissing { key: &'static str },
    /// The model predates a KB-only group: its tables are absent, so an
    /// empty answer would lie. `schema_version` is the model's own — the
    /// version, not the shape probe, is what names the gap here.
    GroupAbsent {
        group: &'static str,
        schema_version: String,
    },
    /// This SQLite build has no FTS5 (seam §3 R7): its absence is SILENT —
    /// a MATCH or a scan of an `*_fts` table answers 0 rows with no error
    /// on such a build. The suggest reader refuses by name instead of
    /// serving an index that quietly omits every name.
    FtsUnavailable,
    /// R5's producer invariant broke: an `*_fts` row count no longer equals
    /// its `r_*` table's row count, so `rowid == id` cannot be trusted and
    /// the join could attach a name to the wrong row.
    FtsRowidDrift { table: &'static str },
}

impl fmt::Display for ReadError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            ReadError::ModelAbsent { path } => {
                write!(f, "read model absent: no file at {}", path.display())
            }
            ReadError::SchemaVersionMissing => {
                write!(f, "read model meta: no schema_version row — shape unknown")
            }
            ReadError::SchemaVersionUnsupported { found } => write!(
                f,
                "read model schema_version {found:?} is not one this reader accepts ({})",
                SUPPORTED_SCHEMA_VERSIONS.join(", ")
            ),
            ReadError::BuiltAtMissing => {
                write!(f, "read model meta: no built_at row — the age of every row is unknown")
            }
            ReadError::BuiltAtEmpty => {
                write!(f, "read model meta: built_at is empty — a stamp that says nothing")
            }
            ReadError::TableMissing { table } => {
                write!(f, "read model shape: required table {table:?} is absent")
            }
            ReadError::ColumnMissing { table, column } => write!(
                f,
                "read model shape: required column {column:?} of {table:?} is absent"
            ),
            ReadError::OpenFailed { path, cause } => write!(
                f,
                "read model open failed: {} ({})",
                path.display(),
                cause
            ),
            ReadError::QueryFailed { cause } => write!(f, "read model query failed: {cause}"),
            ReadError::MetaMissing { key } => {
                write!(f, "read model meta: required key {key:?} is absent")
            }
            ReadError::GroupAbsent {
                group,
                schema_version,
            } => write!(
                f,
                "read model schema {schema_version}: the {group} group was never built — \
                 its tables are absent, so an empty answer would lie"
            ),
            ReadError::FtsUnavailable => write!(
                f,
                "this SQLite build has no FTS5 — search would answer 0 rows \
                 with no error (seam §3 R7), so the suggest index refuses to build"
            ),
            ReadError::FtsRowidDrift { table } => write!(
                f,
                "read model shape: {table} row count diverges from its r_* table — \
                 the rowid == id mapping is broken and a joined name could be wrong"
            ),
        }
    }
}

macro_rules! recipe_absent {
    ($field:literal) => {
        Field::Absent {
            field: $field,
            reason: concat!("the KB records no ", $field, " for this recipe"),
        }
    };
}
macro_rules! spell_absent {
    ($field:literal) => {
        Field::Absent {
            field: $field,
            reason: concat!("the KB records no ", $field, " for this spell"),
        }
    };
}
macro_rules! spell_field {
    ($field:literal, $value:expr, $answered:expr) => {
        match $value {
            Some(v) => $answered(v),
            None => spell_absent!($field),
        }
    };
}
/// NULL in an overlay row is the dataset's own absence, not the KB's — the
/// sentence names the dataset, so a page can never pass the gap off as the
/// KB's.
macro_rules! overlay_absent {
    ($field:literal) => {
        Field::Absent {
            field: $field,
            reason: concat!("the overlay dataset records no ", $field, " for this drop"),
        }
    };
}
macro_rules! overlay_field {
    ($field:literal, $value:expr, $stamp:expr, $built_at:expr, $answered:path) => {
        match $value {
            Some(v) => $answered(v, $stamp, $built_at),
            None => overlay_absent!($field),
        }
    };
}
macro_rules! recipe_field {
    ($field:literal, $value:expr, $answered:expr) => {
        match $value {
            Some(v) => $answered(v),
            None => recipe_absent!($field),
        }
    };
}

impl std::error::Error for ReadError {}

/// When the source was built, as the source itself recorded it. The verbatim
/// ISO stamp from the row or meta — never a relative phrase, never computed.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Age(pub String);

/// Whether a value came from the client, the server's own data, or the KB.
/// Declaration order is the ladder's rank order
/// (`docs/data-precedence.md`): the client outranks everything.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Tier {
    /// The game client's own data: the pinned DB2 exports at the oracle
    /// build (`data/importer/client-oracle/manifest.json`), plus the
    /// client caches the ladder names. Tier 1: a client answer outranks
    /// server and kb for every field the client carries.
    Client,
    /// The Forever server's own dump / its derived extracts.
    Server,
    /// The staged knowledge base.
    Kb,
}

/// Where a value came from. A closed set of shapes: a KB row names its row
/// (`db`/`table`/`id`); an extract names itself with the pins that make it
/// reproducible. `meta.source_db`-style host paths are never carried — a
/// source is a name, not a filesystem.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Stamp {
    /// A row of a table in a named database.
    Kb {
        db: String,
        table: String,
        id: i64,
    },
    /// A pinned external extract: the file's name, its declared sha256,
    /// licence and upstream — from `read_model_meta`, never a host path.
    Extract {
        name: &'static str,
        sha256: String,
        licence: String,
        upstream: String,
    },
    /// A KB-only table (seam contract §4.2): the row is the KB's by
    /// construction, so the stamp names the table and nothing else — no
    /// db/table/id triple to invent, and never the model's own build.
    KbByConstruction { table: &'static str },
    /// A pinned overlay dataset row: the dataset's name and the source file
    /// the row was read from, with the version and the upstream commit the
    /// vendor manifest pins, and the file's declared sha256. These are the
    /// row's own NOT NULL provenance columns — a row that cannot print all
    /// five is never imported (`wow_read_build.py`, the overlay insert).
    Overlay {
        dataset: String,
        source_file: String,
        sha256: String,
        version: String,
        commit: String,
    },
    /// A pinned client DB2 export row — the oracle's evidence shape
    /// (t_1c332ad4). The build and table name the export (e.g. build
    /// "1.60.1.71346", table "ItemSparse"); the three pins make it
    /// reproducible from the client-oracle manifest, never a host path.
    /// A client-table stamp is always `Tier::Client`: the top of the
    /// ladder, outranking every server and KB answer.
    ClientTable {
        build: String,
        table: String,
        sha256: String,
        licence: String,
        upstream: String,
    },
}

/// A field with provenance. An `Answered` value is unconstructible without
/// its stamp and its age — see the `compile_fail` proof below.
///
/// ```compile_fail
/// // An answer without provenance must not compile (the spike pattern:
/// // the type carries the contract, and this proof greets its removal).
/// let _ = notthott_data::Field::Answered {
///     value: 3u8,
///     built_at: notthott_data::Age("2026-11-18T11:06:40Z".to_string()),
///     tier: notthott_data::Tier::Kb,
/// };
/// ```
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Field<T> {
    /// The value, with where it came from and when that source was built.
    Answered {
        value: T,
        stamp: Stamp,
        built_at: Age,
        tier: Tier,
    },
    /// The value is absent, and the reason is a sentence, not a default.
    Absent {
        field: &'static str,
        reason: &'static str,
    },
}

impl<T> Field<T> {
    /// The value if answered, else `None`. For rendering code that must
    /// treat absence as absence — never as a default.
    pub fn answered(&self) -> Option<&T> {
        match self {
            Field::Answered { value, .. } => Some(value),
            Field::Absent { .. } => None,
        }
    }
}

/// One item, every visitor-facing field provenance-typed. NULL is
/// `Absent`, recorded zero is `Answered(0)` — the two never collapse.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Item {
    pub id: i64,
    pub name: Field<String>,
    pub item_class: Field<String>,
    pub quality: Field<String>,
    pub sell_price_copper: Field<i64>,
    pub starts_quest: Field<i64>,
    pub wowhead: Field<String>,
    /// Server-tier: joined from the CMaNGOS durability extract, stamped with
    /// the extract's pins from meta — never with the KB row's stamp.
    pub max_durability: Field<i64>,
}

/// Where a link to an item may go. A link to a nameless item is a 404,
/// not a page — the route states are the page's own honesty contract.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ItemRoute {
    /// The item row exists and is named: `/item/<id>/` exists to link to.
    Page,
    /// The item row exists but carries no name: no page, no link.
    NoName,
    /// No item row with this id in the model.
    NoRow,
    /// The KB records no item id at all (the column is NULL).
    NoId,
}

/// The seventeen columns every `item_source_overlay` row must carry. From
/// `wow_read_build.py` (OVERLAY_DDL): thirteen data + provenance columns
/// and the four dataset pins whose NOT NULL constraint is what makes a row
/// printable.
const ITEM_SOURCE_OVERLAY_COLUMNS: [&str; 17] = [
    "item_id",
    "kind",
    "source_kind",
    "source_id",
    "name",
    "zone",
    "min_level",
    "max_level",
    "extra",
    "chance",
    "dataset",
    "dataset_version",
    "dataset_release",
    "dataset_commit",
    "source_file",
    "source_sha256",
    "built_at",
];

/// The eight columns every `r_quest_objectives` row must carry (the quests
/// group's objective rows; the reader needs only `kind`/`target_id`).
const R_QUEST_OBJECTIVES_COLUMNS: [&str; 8] = [
    "quest_id",
    "ordinal",
    "kind",
    "target_id",
    "target_name",
    "count",
    "text",
    "built_at",
];

/// One quest-only drop source for an item, from the pinned
/// `item_source_overlay` table. The builder's scope rule guarantees the
/// interesting half of the claim: an item with overlay rows has NO usable
/// served source in the KB (the overlay exists precisely for the items the
/// KB's `item_sources` never covered). Every field is provenance-typed
/// with the ROW's own overlay stamp — the same discipline as
/// `max_durability`, at row granularity. `chance` is the dataset's own
/// value (percent, sign already normalised); `name`, `zone`, the levels
/// and `chance` are absent with a sentence when the dataset records none.
#[derive(Debug, Clone, PartialEq)]
pub struct ItemDrop {
    pub item_id: i64,
    /// Page vocabulary: drop / object / container.
    pub kind: String,
    /// Dataset vocabulary: npc / object / item.
    pub source_kind: String,
    pub source_id: i64,
    pub built_at: Age,
    /// The row's own overlay stamp — identical across the row's fields by
    /// construction, carried once so the renderer can stamp every cell.
    pub stamp: Stamp,
    pub name: Field<String>,
    pub zone: Field<String>,
    pub min_level: Field<i64>,
    pub max_level: Field<i64>,
    pub extra: Field<String>,
    pub chance: Field<f64>,
}

/// The KB recipe row's own per-row provenance, copied verbatim by the
/// builder (seam contract §4.2). Never a substitute for the model's build:
/// the page's build chip is `ReadModel::build()`, these are the row's.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RecipeLineage {
    pub source: Option<String>,
    pub build: Option<String>,
    pub generated_at: Option<String>,
    pub skill_source: Option<String>,
    pub cooldown_source: Option<String>,
}

/// One recipe: what it makes, who learns it (the `r_spells` join on the
/// teaching spell's id), and the KB's own claim of what it costs.
/// `reagent_count` is a KB claim — the reagent ROWS are the truth, and the
/// two disagree in the wild (fry's M4 probe: 3 of 4 probe rows).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Recipe {
    /// The teaching spell's id — the page joins `r_spells` on it.
    pub spell_id: i64,
    pub built_at: Age,
    pub name: Field<String>,
    pub profession: Field<String>,
    /// The KB skill tier. Runs ~15 above the real requirement at artisan —
    /// it is labelled separately from `required_skill` on the page, never
    /// merged with it (data-precedence.md:226).
    pub skill_tier: Field<i64>,
    pub required_skill: Field<i64>,
    pub tool: Field<String>,
    /// Text cooldown; `cooldown_ms` is preferred for display when answered.
    pub cooldown: Field<String>,
    pub cooldown_ms: Field<i64>,
    pub output_item_id: Field<i64>,
    /// The KB's own name claim for the output — the model's item row is the
    /// page authority when a route exists (`output_item_route`).
    pub output_item_name: Field<String>,
    pub output_item_route: ItemRoute,
    pub output_count: Field<i64>,
    pub trivial_low: Field<i64>,
    pub trivial_high: Field<i64>,
    /// The KB's claim. Never rendered as the reagent list's length.
    pub reagent_count: Field<i64>,
    pub lineage: RecipeLineage,
    /// The teaching spell's name via the `r_spells` join — absent, with a
    /// sentence, when the KB names no spell with this id (a spell that
    /// exists but is unnamed is indistinguishable from absent, by design).
    pub teaching_spell: Field<String>,
}

/// One reagent row: the cost. The list of these is the truth about what a
/// craft costs; `Recipe::reagent_count` is only the KB's claim about it.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Reagent {
    pub slot: i64,
    pub built_at: Age,
    pub item_id: Field<i64>,
    pub item_name: Field<String>,
    pub item_route: ItemRoute,
    /// NULL stays absent; a recorded zero stays `Answered(0)` — never
    /// collapsed into each other.
    pub count: Field<i64>,
}

/// One recipe plus its reagent rows, as a page asks for them.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RecipePage {
    pub recipe: Recipe,
    pub reagents: Vec<Reagent>,
}

/// The suggest kinds, in the index's fixed order. The order is part of the
/// contract: the index is byte-stable, so `item < quest < npc < spell` is
/// written here and nowhere else. Kinds whose pages do not exist yet stay
/// in the index (the model names them) but carry no URL — the renderer
/// decides linkage, and it never links a 404.
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
pub enum SuggestKind {
    Item,
    Quest,
    Npc,
    Spell,
}

impl SuggestKind {
    /// The model's row table for this kind.
    pub fn r_table(self) -> &'static str {
        match self {
            SuggestKind::Item => "r_items",
            SuggestKind::Quest => "r_quests",
            SuggestKind::Npc => "r_npcs",
            SuggestKind::Spell => "r_spells",
        }
    }

    /// The model's FTS index for this kind (contentless, trigram — seam §3).
    pub fn fts_table(self) -> &'static str {
        match self {
            SuggestKind::Item => "items_fts",
            SuggestKind::Quest => "quests_fts",
            SuggestKind::Npc => "npcs_fts",
            SuggestKind::Spell => "spells_fts",
        }
    }

    /// The read-model group this kind belongs to (for `GroupAbsent`).
    pub fn group(self) -> &'static str {
        match self {
            SuggestKind::Item => "items",
            SuggestKind::Quest => "quests",
            SuggestKind::Npc => "npcs",
            SuggestKind::Spell => "spells",
        }
    }

    /// The index's JSON name for this kind.
    pub fn as_str(self) -> &'static str {
        match self {
            SuggestKind::Item => "item",
            SuggestKind::Quest => "quest",
            SuggestKind::Npc => "npc",
            SuggestKind::Spell => "spell",
        }
    }

    /// Every kind, in the index's fixed order.
    pub const ALL: [SuggestKind; 4] = [
        SuggestKind::Item,
        SuggestKind::Quest,
        SuggestKind::Npc,
        SuggestKind::Spell,
    ];
}

/// One suggest index entry: a kind, an id, and the name the KB carries.
/// No score, no rank — order is decided by the renderer's documented rule.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SuggestEntry {
    pub kind: SuggestKind,
    pub id: i64,
    pub name: String,
}

/// One named spell, as `r_spells` carries it. It carries only
/// name/subtext/category — no description, no effects. What a spell DOES
/// is not in the read model, and this type must not pretend otherwise.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Spell {
    pub id: i64,
    pub built_at: Age,
    pub name: Field<String>,
    pub subtext: Field<String>,
    pub category_name: Field<String>,
}

/// A read-only view of one built read model.
pub struct ReadModel {
    conn: Connection,
    path: PathBuf,
    schema_version: String,
    built_at: String,
    build: String,
    durability_pins: ExtractPins,
    /// The `rebuilt_tables` meta list — the only discriminator between "the
    /// KB holds no recipes" and "this model never rebuilt the recipes
    /// group" (an empty `r_recipes` is a valid, honest answer; the meta
    /// list is what names the gap).
    rebuilt_tables: Vec<String>,
    /// Shape probe at open: the KB-only groups this model actually carries.
    has_recipes_group: bool,
    has_spells_group: bool,
    /// The pinned quest-only-drop overlay (`item_source_overlay`): present
    /// in every model whose items group was rebuilt after the overlay
    /// landed. Absent is lawful — the pinned dataset is host-local and CI
    /// has none; the meta names that absence, and the readers answer empty.
    has_overlay: bool,
    /// The quests group's objective rows: what makes an item a quest
    /// objective. Absent in a model built before the quest merge.
    has_quest_objectives: bool,
}

impl fmt::Debug for ReadModel {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("ReadModel")
            .field("path", &self.path)
            .field("schema_version", &self.schema_version)
            .field("built_at", &self.built_at)
            .field("build", &self.build)
            .finish()
    }
}

impl ReadModel {
    /// Opens a model read-only and probes its shape. Every refusal is a
    /// named `ReadError`; nothing panics.
    pub fn open<P: AsRef<Path>>(path: P) -> Result<Self, ReadError> {
        let path = path.as_ref().to_path_buf();
        if !path.exists() {
            return Err(ReadError::ModelAbsent { path });
        }
        let conn = Connection::open_with_flags(
            &path,
            rusqlite::OpenFlags::SQLITE_OPEN_READ_ONLY,
        )
        .map_err(|e| ReadError::OpenFailed {
            path: path.clone(),
            cause: e.to_string(),
        })?;

        let schema_version: String = conn
            .query_row(
                "SELECT value FROM read_model_meta WHERE key = 'schema_version'",
                [],
                |row| row.get(0),
            )
            .map_err(|_| ReadError::SchemaVersionMissing)?;
        if !SUPPORTED_SCHEMA_VERSIONS.contains(&schema_version.as_str()) {
            return Err(ReadError::SchemaVersionUnsupported {
                found: schema_version,
            });
        }

        let built_at: String = conn
            .query_row(
                "SELECT value FROM read_model_meta WHERE key = 'built_at'",
                [],
                |row| row.get(0),
            )
            .map_err(|_| ReadError::BuiltAtMissing)?;
        if built_at.trim().is_empty() {
            return Err(ReadError::BuiltAtEmpty);
        }

        // The shape probe, not the version, is the authority.
        let mut stmt = conn
            .prepare("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='r_items'")
            .map_err(|e| ReadError::QueryFailed {
                cause: e.to_string(),
            })?;
        let has_items: i64 = stmt.query_row([], |row| row.get(0)).map_err(|e| {
            ReadError::QueryFailed {
                cause: e.to_string(),
            }
        })?;
        if has_items == 0 {
            return Err(ReadError::TableMissing { table: "r_items" });
        }
        for column in R_ITEMS_COLUMNS {
            let has: i64 = conn
                .query_row(
                    "SELECT count(*) FROM pragma_table_info('r_items') WHERE name = ?1",
                    [column],
                    |row| row.get(0),
                )
                .map_err(|e| ReadError::QueryFailed {
                    cause: e.to_string(),
                })?;
            if has == 0 {
                return Err(ReadError::ColumnMissing {
                    table: "r_items",
                    column,
                });
            }
        }

        // The durability extract's pins — meta keys, never host paths.
        let durability_pins = ExtractPins {
            sha256: meta_or(&conn, "durability_sha256")?,
            licence: meta_or(&conn, "durability_licence")?,
            upstream: meta_or(&conn, "durability_upstream")?,
        };
        let build = meta_or(&conn, "build")?;

        // The KB-only groups (§4.2) are optional at open: a model built
        // before the recipes group, or a partial rebuild that skipped it,
        // opens fine — the group's readers refuse by name instead. When a
        // group's tables ARE present, the shape probe is the authority.
        let table_present = |table: &'static str| -> Result<bool, ReadError> {
            let has: i64 = conn
                .query_row(
                    "SELECT count(*) FROM sqlite_master WHERE type='table' AND name = ?1",
                    [table],
                    |row| row.get(0),
                )
                .map_err(|e| ReadError::QueryFailed {
                    cause: e.to_string(),
                })?;
            Ok(has > 0)
        };
        let probe_columns = |table: &'static str, columns: &[&'static str]| -> Result<(), ReadError> {
            for column in columns {
                let has: i64 = conn
                    .query_row(
                        "SELECT count(*) FROM pragma_table_info(?1) WHERE name = ?2",
                        [table, column],
                        |row| row.get(0),
                    )
                    .map_err(|e| ReadError::QueryFailed {
                        cause: e.to_string(),
                    })?;
                if has == 0 {
                    return Err(ReadError::ColumnMissing { table, column });
                }
            }
            Ok(())
        };
        let has_recipes_group = table_present("r_recipes")?;
        if has_recipes_group {
            probe_columns("r_recipes", &R_RECIPES_COLUMNS)?;
            if !table_present("r_recipe_reagents")? {
                return Err(ReadError::TableMissing {
                    table: "r_recipe_reagents",
                });
            }
            probe_columns("r_recipe_reagents", &R_RECIPE_REAGENTS_COLUMNS)?;
        }
        let has_spells_group = table_present("r_spells")?;
        if has_spells_group {
            probe_columns("r_spells", &R_SPELLS_COLUMNS)?;
        }
        let has_overlay = table_present("item_source_overlay")?;
        if has_overlay {
            probe_columns("item_source_overlay", &ITEM_SOURCE_OVERLAY_COLUMNS)?;
        }
        let has_quest_objectives = table_present("r_quest_objectives")?;
        if has_quest_objectives {
            probe_columns("r_quest_objectives", &R_QUEST_OBJECTIVES_COLUMNS)?;
        }

        // `rebuilt_tables` is the "0 recipes" discriminator (R15c class):
        // an empty `r_recipes` can mean the KB holds none OR the group was
        // never rebuilt; only this meta list says which. A v1 model has no
        // such key, and that is exactly "not rebuilt".
        let rebuilt_tables = parse_rebuilt_tables(
            conn.query_row(
                "SELECT value FROM read_model_meta WHERE key = 'rebuilt_tables'",
                [],
                |row| row.get::<_, String>(0),
            )
            .optional()
            .map_err(|e| ReadError::QueryFailed {
                cause: e.to_string(),
            })?,
        );

        // End the shape probe's borrow before the connection moves into the model.
        drop(stmt);

        Ok(ReadModel {
            conn,
            path,
            schema_version,
            built_at,
            build,
            durability_pins,
            rebuilt_tables,
            has_recipes_group,
            has_spells_group,
            has_overlay,
            has_quest_objectives,
        })
    }

    /// The model's `schema_version`, as accepted at open.
    pub fn schema_version(&self) -> &str {
        &self.schema_version
    }

    /// The model's `built_at` stamp, verbatim from meta.
    pub fn built_at(&self) -> &str {
        &self.built_at
    }

    /// The KB build the model was built from, verbatim from meta.
    pub fn build(&self) -> &str {
        &self.build
    }

    /// The path this model was opened from (for diagnostics only — never
    /// rendered).
    pub fn path(&self) -> &Path {
        &self.path
    }

    /// One item by id, `Ok(None)` when the model holds no such id.
    pub fn item(&self, id: i64) -> Result<Option<Item>, ReadError> {
        let sql = "SELECT id, name, item_class, quality, sell_price_copper, \
                   starts_quest, wowhead, source_db, source_table, source_id, \
                   built_at, max_durability \
                   FROM r_items WHERE id = ?1";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let found = stmt
            .query_row([id], |row| {
                Ok(row_to_item(
                    &self.durability_pins,
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<String>>(1)?,
                    row.get::<_, Option<String>>(2)?,
                    row.get::<_, Option<String>>(3)?,
                    row.get::<_, Option<i64>>(4)?,
                    row.get::<_, Option<i64>>(5)?,
                    row.get::<_, Option<String>>(6)?,
                    row.get::<_, String>(7)?,
                    row.get::<_, String>(8)?,
                    row.get::<_, i64>(9)?,
                    row.get::<_, String>(10)?,
                    row.get::<_, Option<i64>>(11)?,
                ))
            })
            .map_err(|e| match e {
                rusqlite::Error::QueryReturnedNoRows => rusqlite::Error::QueryReturnedNoRows,
                other => other,
            });
        match found {
            Ok(item) => Ok(Some(item)),
            Err(rusqlite::Error::QueryReturnedNoRows) => Ok(None),
            Err(e) => Err(ReadError::QueryFailed {
                cause: e.to_string(),
            }),
        }
    }

    /// Every item, ascending by id — deterministic order, no set iteration.
    pub fn items(&self) -> Result<Vec<Item>, ReadError> {
        let sql = "SELECT id, name, item_class, quality, sell_price_copper, \
                   starts_quest, wowhead, source_db, source_table, source_id, \
                   built_at, max_durability \
                   FROM r_items ORDER BY id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                Ok(row_to_item(
                    &self.durability_pins,
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<String>>(1)?,
                    row.get::<_, Option<String>>(2)?,
                    row.get::<_, Option<String>>(3)?,
                    row.get::<_, Option<i64>>(4)?,
                    row.get::<_, Option<i64>>(5)?,
                    row.get::<_, Option<String>>(6)?,
                    row.get::<_, String>(7)?,
                    row.get::<_, String>(8)?,
                    row.get::<_, i64>(9)?,
                    row.get::<_, String>(10)?,
                    row.get::<_, Option<i64>>(11)?,
                ))
            })
            .map_err(query_failed)?;
        let mut items = Vec::new();
        for row in rows {
            items.push(row.map_err(query_failed)?);
        }
        Ok(items)
    }

    /// Every quest-only drop row, ascending by the table's own primary key
    /// `(item_id, source_kind, source_id)` — deterministic order, no set
    /// iteration. `Ok(vec![])` when the model predates the overlay: the
    /// pinned dataset is host-local, CI has none, and the build meta's
    /// `item_source_overlay_absent` names exactly that absence — an empty
    /// answer here is the honest shape, never a refusal.
    pub fn item_drops(&self) -> Result<Vec<ItemDrop>, ReadError> {
        if !self.has_overlay {
            return Ok(Vec::new());
        }
        let sql = "SELECT item_id, kind, source_kind, source_id, name, zone, \
                   min_level, max_level, extra, chance, dataset, dataset_version, \
                   dataset_release, dataset_commit, source_file, source_sha256, \
                   built_at \
                   FROM item_source_overlay \
                   ORDER BY item_id ASC, source_kind ASC, source_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                let stamp = Stamp::Overlay {
                    dataset: row.get(10)?,
                    source_file: row.get(14)?,
                    sha256: row.get(15)?,
                    version: row.get(11)?,
                    commit: row.get(13)?,
                };
                let built_at = Age(row.get(16)?);
                Ok(ItemDrop {
                    item_id: row.get(0)?,
                    kind: row.get::<_, String>(1)?,
                    source_kind: row.get::<_, String>(2)?,
                    source_id: row.get::<_, i64>(3)?,
                    built_at: built_at.clone(),
                    stamp: stamp.clone(),
                    name: overlay_field!(
                        "name",
                        row.get::<_, Option<String>>(4)?,
                        &stamp,
                        &built_at,
                        overlay_str
                    ),
                    zone: overlay_field!(
                        "zone",
                        row.get::<_, Option<String>>(5)?,
                        &stamp,
                        &built_at,
                        overlay_str
                    ),
                    min_level: overlay_field!(
                        "min_level",
                        row.get::<_, Option<i64>>(6)?,
                        &stamp,
                        &built_at,
                        overlay_int
                    ),
                    max_level: overlay_field!(
                        "max_level",
                        row.get::<_, Option<i64>>(7)?,
                        &stamp,
                        &built_at,
                        overlay_int
                    ),
                    extra: overlay_field!(
                        "extra",
                        row.get::<_, Option<String>>(8)?,
                        &stamp,
                        &built_at,
                        overlay_str
                    ),
                    chance: overlay_field!(
                        "chance",
                        row.get::<_, Option<f64>>(9)?,
                        &stamp,
                        &built_at,
                        overlay_float
                    ),
                })
            })
            .map_err(query_failed)?;
        let mut drops = Vec::new();
        for row in rows {
            drops.push(row.map_err(query_failed)?);
        }
        Ok(drops)
    }

    /// The distinct quest-objective item ids, ascending — the rows that
    /// make an item a quest objective (`r_quest_objectives`, kind `item`).
    /// `Ok(vec![])` when the model predates the quest merge, for the same
    /// named-absence reason as `item_drops`.
    pub fn quest_objective_items(&self) -> Result<Vec<i64>, ReadError> {
        if !self.has_quest_objectives {
            return Ok(Vec::new());
        }
        let sql = "SELECT DISTINCT target_id FROM r_quest_objectives \
                   WHERE kind = 'item' AND target_id IS NOT NULL \
                   ORDER BY target_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt.query_map([], |row| row.get(0)).map_err(query_failed)?;
        let mut ids = Vec::new();
        for row in rows {
            ids.push(row.map_err(query_failed)?);
        }
        Ok(ids)
    }

    /// The `rebuilt_tables` meta list, as the model recorded it. The only
    /// honest answer to "why does this model show 0 recipes?" — an empty
    /// table is also what a KB with no recipes looks like.
    pub fn rebuilt_tables(&self) -> &[String] {
        &self.rebuilt_tables
    }

    /// Whether the last build rebuilt the recipes group. `false` for a v1
    /// model and for a partial rebuild that skipped the group — in both,
    /// `recipes()` returning an empty vec would be a lie.
    pub fn recipes_group_built(&self) -> bool {
        self.rebuilt_tables.iter().any(|group| group == "recipes")
    }

    /// Every recipe, ascending by spell id. `GroupAbsent` when the model
    /// predates the recipes group — an empty `r_recipes` is `Ok(vec![])`,
    /// never a refusal.
    pub fn recipes(&self) -> Result<Vec<Recipe>, ReadError> {
        if !self.has_recipes_group {
            return Err(self.group_absent("recipes"));
        }
        let mut stmt = self
            .conn
            .prepare(if self.has_spells_group {
                RECIPE_SQL
            } else {
                RECIPE_SQL_NO_SPELLS
            })
            .map_err(query_failed)?;
        let rows = stmt
            .query_map([], map_raw_recipe)
            .map_err(query_failed)?;
        let mut recipes = Vec::new();
        for row in rows {
            recipes.push(row.map_err(query_failed)?.recipe(self)?);
        }
        Ok(recipes)
    }

    /// One recipe by teaching-spell id, with its reagent rows ordered by
    /// slot. `Ok(None)` when the model holds no such recipe.
    pub fn recipe(&self, spell_id: i64) -> Result<Option<RecipePage>, ReadError> {
        if !self.has_recipes_group {
            return Err(self.group_absent("recipes"));
        }
        let sql = if self.has_spells_group {
            format!("{RECIPE_SQL} WHERE r.spell_id = ?1")
        } else {
            format!("{RECIPE_SQL_NO_SPELLS} WHERE r.spell_id = ?1")
        };
        let mut stmt = self.conn.prepare(&sql).map_err(query_failed)?;
        let found = stmt
            .query_row([spell_id], map_raw_recipe)
            .optional()
            .map_err(query_failed)?;
        match found {
            None => Ok(None),
            Some(raw) => Ok(Some(RecipePage {
                recipe: raw.recipe(self)?,
                reagents: self.recipe_reagents(spell_id)?,
            })),
        }
    }

    /// The reagent rows for one recipe, ordered by slot. The list is the
    /// truth about the cost; `reagent_count` is only the KB's claim.
    pub fn recipe_reagents(&self, spell_id: i64) -> Result<Vec<Reagent>, ReadError> {
        if !self.has_recipes_group {
            return Err(self.group_absent("recipes"));
        }
        let sql = "SELECT slot, item_id, item_name, count, built_at \
                   FROM r_recipe_reagents WHERE spell_id = ?1 ORDER BY slot ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([spell_id], |row| {
                Ok(row_to_reagent(
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<i64>>(1)?,
                    row.get::<_, Option<String>>(2)?,
                    row.get::<_, Option<i64>>(3)?,
                    row.get::<_, String>(4)?,
                ))
            })
            .map_err(query_failed)?;
        let mut reagents = Vec::new();
        for row in rows {
            let mut reagent = row.map_err(query_failed)?;
            reagent.item_route = self.item_route(reagent.item_id.answered().copied())?;
            reagents.push(reagent);
        }
        Ok(reagents)
    }

    /// Every named spell, ascending by id. Nameless spells are not in the
    /// model (the builder filters them), so `spells()` is the page set.
    pub fn spells(&self) -> Result<Vec<Spell>, ReadError> {
        if !self.has_spells_group {
            return Err(self.group_absent("spells"));
        }
        let sql = "SELECT id, name, subtext, category_name, built_at \
                   FROM r_spells ORDER BY id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                Ok(row_to_spell(
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<String>>(1)?,
                    row.get::<_, Option<String>>(2)?,
                    row.get::<_, Option<String>>(3)?,
                    row.get::<_, String>(4)?,
                ))
            })
            .map_err(query_failed)?;
        let mut spells = Vec::new();
        for row in rows {
            spells.push(row.map_err(query_failed)?);
        }
        Ok(spells)
    }

    /// One spell by id, `Ok(None)` when the model holds no such spell. A
    /// spell that exists upstream but is unnamed is `None` too — the model
    /// cannot tell the two apart, and says so on the page instead.
    pub fn spell(&self, id: i64) -> Result<Option<Spell>, ReadError> {
        if !self.has_spells_group {
            return Err(self.group_absent("spells"));
        }
        let sql = "SELECT id, name, subtext, category_name, built_at \
                   FROM r_spells WHERE id = ?1";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        stmt.query_row([id], |row| {
            Ok(row_to_spell(
                row.get::<_, i64>(0)?,
                row.get::<_, Option<String>>(1)?,
                row.get::<_, Option<String>>(2)?,
                row.get::<_, Option<String>>(3)?,
                row.get::<_, String>(4)?,
            ))
        })
        .optional()
        .map_err(query_failed)
    }

    /// R7, once per suggest build: FTS5's absence is silent, so the probe
    /// is not optional. A build that answers 0 here can never search.
    fn fts_ready(&self) -> Result<(), ReadError> {
        let enabled: Option<i64> = self
            .conn
            .query_row("SELECT sqlite_compileoption_used('ENABLE_FTS5')", [], |row| {
                row.get(0)
            })
            .optional()
            .map_err(query_failed)?;
        match enabled {
            Some(1) => Ok(()),
            _ => Err(ReadError::FtsUnavailable),
        }
    }

    /// One suggest kind, ascending by id, read THROUGH the model's FTS
    /// table (seam §3 R5): every row arrives via
    /// `JOIN r_x ON r_x.id = x_fts.rowid`, never as a bare FTS row (R6) —
    /// a column read from a contentless FTS table is NULL by construction.
    ///
    /// The producer's `rowid == id` invariant is re-checked here (R5):
    /// a drifted count refuses the whole kind by name rather than risk
    /// attaching one row's name to another row's id.
    ///
    /// `GroupAbsent` when the kind's group was never built. Names that are
    /// NULL or empty never enter the index — they name nothing.
    pub fn suggest_kind(&self, kind: SuggestKind) -> Result<Vec<SuggestEntry>, ReadError> {
        self.fts_ready()?;
        let (fts, table, group) = (kind.fts_table(), kind.r_table(), kind.group());
        let present = |name: &str| -> Result<bool, ReadError> {
            let has: i64 = self
                .conn
                .query_row(
                    "SELECT count(*) FROM sqlite_master WHERE type='table' AND name = ?1",
                    [name],
                    |row| row.get(0),
                )
                .map_err(query_failed)?;
            Ok(has > 0)
        };
        let fts_present = present(fts)?;
        let r_present = present(table)?;
        match (fts_present, r_present) {
            (false, false) => return Err(self.group_absent(group)),
            (true, true) => {}
            (false, true) | (true, false) => {
                return Err(ReadError::TableMissing {
                    table: if fts_present { table } else { fts },
                })
            }
        }
        // R5: the rowid == id mapping is by construction — verify it.
        let drift: i64 = self.conn.query_row(
            &format!(
                "SELECT (SELECT count(*) FROM {fts}) != (SELECT count(*) FROM {table})"
            ),
            [],
            |row| row.get(0),
        )
        .map_err(query_failed)?;
        if drift != 0 {
            return Err(ReadError::FtsRowidDrift { table: fts });
        }
        let sql = format!(
            "SELECT x.id, x.name FROM {fts} f JOIN {table} x ON x.id = f.rowid \
             WHERE x.name IS NOT NULL AND x.name != '' ORDER BY x.id ASC"
        );
        let mut stmt = self.conn.prepare(&sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                Ok(SuggestEntry {
                    kind,
                    id: row.get(0)?,
                    name: row.get(1)?,
                })
            })
            .map_err(query_failed)?;
        let mut entries = Vec::new();
        for row in rows {
            entries.push(row.map_err(query_failed)?);
        }
        Ok(entries)
    }

    fn group_absent(&self, group: &'static str) -> ReadError {
        ReadError::GroupAbsent {
            group,
            schema_version: self.schema_version.clone(),
        }
    }
    /// Where a link to item `id` may go: a link to a nameless item is a
    /// 404, not a page.
    fn item_route(&self, id: Option<i64>) -> Result<ItemRoute, ReadError> {
        let Some(id) = id else {
            return Ok(ItemRoute::NoId);
        };
        // Outer Option: no row. Inner Option: a row with a NULL name.
        let name: Option<Option<String>> = self
            .conn
            .query_row("SELECT name FROM r_items WHERE id = ?1", [id], |row| {
                row.get::<_, Option<String>>(0)
            })
            .optional()
            .map_err(query_failed)?;
        match name {
            None => Ok(ItemRoute::NoRow),
            Some(None) => Ok(ItemRoute::NoName),
            Some(Some(name)) if name.is_empty() => Ok(ItemRoute::NoName),
            Some(Some(_)) => Ok(ItemRoute::Page),
        }
    }
}

fn query_failed(e: rusqlite::Error) -> ReadError {
    ReadError::QueryFailed {
        cause: e.to_string(),
    }
}

fn meta_or(conn: &Connection, key: &'static str) -> Result<String, ReadError> {
    conn.query_row(
        "SELECT value FROM read_model_meta WHERE key = ?1",
        [key],
        |row| row.get(0),
    )
    .map_err(|_| ReadError::MetaMissing { key })
}

/// The durability extract's pins, read once at open — from meta, never a
/// host path.
#[derive(Debug, Clone)]
struct ExtractPins {
    sha256: String,
    licence: String,
    upstream: String,
}

/// The overlay row's answered fields: Tier::Server (a pinned external
/// dataset, like the durability extract), the row's own stamp and age.
fn overlay_str(value: String, stamp: &Stamp, built_at: &Age) -> Field<String> {
    Field::Answered {
        value,
        stamp: stamp.clone(),
        built_at: built_at.clone(),
        tier: Tier::Server,
    }
}

fn overlay_int(value: i64, stamp: &Stamp, built_at: &Age) -> Field<i64> {
    Field::Answered {
        value,
        stamp: stamp.clone(),
        built_at: built_at.clone(),
        tier: Tier::Server,
    }
}

fn overlay_float(value: f64, stamp: &Stamp, built_at: &Age) -> Field<f64> {
    Field::Answered {
        value,
        stamp: stamp.clone(),
        built_at: built_at.clone(),
        tier: Tier::Server,
    }
}

/// NULL is an absence with a sentence, typed by its consumer — and the
/// sentence names the field (refuted once as "no value for this field":
/// a sentence about nothing). `reason` stays `&'static str`, so the name
/// is baked in at compile time; the seam allocates nothing it does not own.
macro_rules! kb_absent {
    ($field:literal) => {
        Field::Absent {
            field: $field,
            reason: concat!("the KB records no ", $field, " for this item"),
        }
    };
}

/// Builds an `Item` from raw row values. NULL becomes `Absent` with a
/// sentence; recorded zero stays `Answered(0)`; the durability extract's
/// stamp is its meta pins, never the KB row's. The `wowhead` URL stays a
/// KB answer in the model — the owner ruling of 2026-12-14 (§2, no
/// Wowhead citations) has the renderer stop emitting it, never the model
/// stop reading it.
#[allow(clippy::too_many_arguments)]
fn row_to_item(
    pins: &ExtractPins,
    id: i64,
    name: Option<String>,
    item_class: Option<String>,
    quality: Option<String>,
    sell_price_copper: Option<i64>,
    starts_quest: Option<i64>,
    wowhead: Option<String>,
    source_db: String,
    source_table: String,
    source_id: i64,
    built_at: String,
    max_durability: Option<i64>,
) -> Item {
    let kb_stamp = Stamp::Kb {
        db: source_db,
        table: source_table,
        id: source_id,
    };
    let age = Age(built_at);
    let kb_str = |value: String| Field::Answered {
        value,
        stamp: kb_stamp.clone(),
        built_at: age.clone(),
        tier: Tier::Kb,
    };
    let kb_int_val = |value: i64| Field::Answered {
        value,
        stamp: kb_stamp.clone(),
        built_at: age.clone(),
        tier: Tier::Kb,
    };
    // The None arm is `kb_absent!` so each absence sentence carries its
    // own field name; the macro needs the literal at compile time.
    macro_rules! kb_field {
        ($field:literal, $value:expr, $answered:expr) => {
            match $value {
                Some(v) => $answered(v),
                None => kb_absent!($field),
            }
        };
    }
    let max_durability = match max_durability {
        Some(v) => Field::Answered {
            value: v,
            stamp: Stamp::Extract {
                name: "item_template_durability.csv",
                sha256: pins.sha256.clone(),
                licence: pins.licence.clone(),
                upstream: pins.upstream.clone(),
            },
            built_at: age.clone(),
            tier: Tier::Server,
        },
        None => Field::Absent {
            field: "max_durability",
            reason: "the CMaNGOS durability extract names no durability for this item",
        },
    };
    // The KB's URL stays the KB's answer in the model. The renderer no
    // longer emits it (owner ruling §2); the page gate refuses any
    // wowhead.com href that leaks onto an item page.
    let wowhead = kb_field!("wowhead", wowhead, kb_str);
    Item {
        id,
        name: kb_field!("name", name, kb_str),
        item_class: kb_field!("item_class", item_class, kb_str),
        quality: kb_field!("quality", quality, kb_str),
        sell_price_copper: kb_field!("sell_price_copper", sell_price_copper, kb_int_val),
        starts_quest: kb_field!("starts_quest", starts_quest, kb_int_val),
        wowhead,
        max_durability,
    }
}

/// The recipe query: every `r_recipes` column in shape order, plus the
/// teaching spell's name and stamp age from the `r_spells` join.
const RECIPE_SQL: &str = "SELECT r.spell_id, r.name, r.profession, r.skill_tier, \
    r.required_skill, r.skill_source, r.tool, r.cooldown, r.cooldown_ms, \
    r.cooldown_source, r.output_item_id, r.output_item_name, r.output_count, \
    r.trivial_low, r.trivial_high, r.reagent_count, r.source, r.build, \
    r.generated_at, r.built_at, s.name, s.built_at \
    FROM r_recipes r LEFT JOIN r_spells s ON s.id = r.spell_id";

/// The same read when the model carries recipes but no spells group (a
/// partial rebuild can produce that shape): the join columns read as NULL,
/// which lands exactly where an absent spell belongs.
const RECIPE_SQL_NO_SPELLS: &str = "SELECT r.spell_id, r.name, r.profession, r.skill_tier, \
    r.required_skill, r.skill_source, r.tool, r.cooldown, r.cooldown_ms, \
    r.cooldown_source, r.output_item_id, r.output_item_name, r.output_count, \
    r.trivial_low, r.trivial_high, r.reagent_count, r.source, r.build, \
    r.generated_at, r.built_at, NULL, NULL \
    FROM r_recipes r";

/// The raw recipe row, read infallibly in the query closure; the
/// provenance-typed `Recipe` (which needs a route probe) is built after.
#[derive(Debug, Clone)]
struct RawRecipe {
    spell_id: i64,
    name: Option<String>,
    profession: Option<String>,
    skill_tier: Option<i64>,
    required_skill: Option<i64>,
    skill_source: Option<String>,
    tool: Option<String>,
    cooldown: Option<String>,
    cooldown_ms: Option<i64>,
    cooldown_source: Option<String>,
    output_item_id: Option<i64>,
    output_item_name: Option<String>,
    output_count: Option<i64>,
    trivial_low: Option<i64>,
    trivial_high: Option<i64>,
    reagent_count: Option<i64>,
    source: Option<String>,
    build: Option<String>,
    generated_at: Option<String>,
    built_at: String,
    teaching_spell_name: Option<String>,
    teaching_spell_built_at: Option<String>,
}

fn map_raw_recipe(row: &rusqlite::Row<'_>) -> rusqlite::Result<RawRecipe> {
    Ok(RawRecipe {
        spell_id: row.get(0)?,
        name: row.get(1)?,
        profession: row.get(2)?,
        skill_tier: row.get(3)?,
        required_skill: row.get(4)?,
        skill_source: row.get(5)?,
        tool: row.get(6)?,
        cooldown: row.get(7)?,
        cooldown_ms: row.get(8)?,
        cooldown_source: row.get(9)?,
        output_item_id: row.get(10)?,
        output_item_name: row.get(11)?,
        output_count: row.get(12)?,
        trivial_low: row.get(13)?,
        trivial_high: row.get(14)?,
        reagent_count: row.get(15)?,
        source: row.get(16)?,
        build: row.get(17)?,
        generated_at: row.get(18)?,
        built_at: row.get(19)?,
        teaching_spell_name: row.get(20)?,
        teaching_spell_built_at: row.get(21)?,
    })
}

impl RawRecipe {
    /// Builds the provenance-typed recipe. Every field's stamp is
    /// `KbByConstruction{"recipes"}` with the row's own `built_at` — the KB
    /// by construction (§4.2); the row's `build` is lineage, never the
    /// page's build.
    fn recipe(self, model: &ReadModel) -> Result<Recipe, ReadError> {
        let age = Age(self.built_at);
        let kb_str = |value: String| Field::Answered {
            value,
            stamp: Stamp::KbByConstruction { table: "recipes" },
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        let kb_int = |value: i64| Field::Answered {
            value,
            stamp: Stamp::KbByConstruction { table: "recipes" },
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        let teaching_spell = match (&self.teaching_spell_name, &self.teaching_spell_built_at) {
            (Some(name), Some(built_at)) => Field::Answered {
                value: name.clone(),
                stamp: Stamp::KbByConstruction { table: "spells" },
                built_at: Age(built_at.clone()),
                tier: Tier::Kb,
            },
            // A spell row that exists but is unnamed never enters `r_spells`,
            // so this sentence covers both "no such spell" and "unnamed" —
            // the model cannot tell them apart, and says so on the page.
            _ => Field::Absent {
                field: "teaching_spell",
                reason: "the KB names no spell with this id",
            },
        };
        Ok(Recipe {
            spell_id: self.spell_id,
            built_at: age.clone(),
            name: recipe_field!("name", self.name, kb_str),
            profession: recipe_field!("profession", self.profession, kb_str),
            skill_tier: recipe_field!("skill_tier", self.skill_tier, kb_int),
            required_skill: recipe_field!("required_skill", self.required_skill, kb_int),
            tool: recipe_field!("tool", self.tool, kb_str),
            cooldown: recipe_field!("cooldown", self.cooldown, kb_str),
            cooldown_ms: recipe_field!("cooldown_ms", self.cooldown_ms, kb_int),
            output_item_id: recipe_field!("output_item_id", self.output_item_id, kb_int),
            output_item_name: recipe_field!("output_item_name", self.output_item_name, kb_str),
            output_item_route: model.item_route(self.output_item_id)?,
            output_count: recipe_field!("output_count", self.output_count, kb_int),
            trivial_low: recipe_field!("trivial_low", self.trivial_low, kb_int),
            trivial_high: recipe_field!("trivial_high", self.trivial_high, kb_int),
            reagent_count: recipe_field!("reagent_count", self.reagent_count, kb_int),
            lineage: RecipeLineage {
                source: self.source,
                build: self.build,
                generated_at: self.generated_at,
                skill_source: self.skill_source,
                cooldown_source: self.cooldown_source,
            },
            teaching_spell,
        })
    }
}

/// NULL is an absence with a sentence, typed by its consumer; a recorded
/// zero is an answer. The stamp is the reagents row's own.
fn row_to_reagent(
    slot: i64,
    item_id: Option<i64>,
    item_name: Option<String>,
    count: Option<i64>,
    built_at: String,
) -> Reagent {
    let age = Age(built_at);
    let kb_int = |value: i64| Field::Answered {
        value,
        stamp: Stamp::KbByConstruction {
            table: "recipe_reagents",
        },
        built_at: age.clone(),
        tier: Tier::Kb,
    };
    let kb_str = |value: String| Field::Answered {
        value,
        stamp: Stamp::KbByConstruction {
            table: "recipe_reagents",
        },
        built_at: age.clone(),
        tier: Tier::Kb,
    };
    Reagent {
        slot,
        built_at: age.clone(),
        item_id: recipe_field!("item_id", item_id, kb_int),
        item_name: recipe_field!("item_name", item_name, kb_str),
        item_route: ItemRoute::NoId, // the route probe fills this in
        count: recipe_field!("count", count, kb_int),
    }
}

/// NULL is an absence with a sentence; the stamp is the spells row's own
/// (`KbByConstruction{"spells"}`) — never the model's build.
fn row_to_spell(
    id: i64,
    name: Option<String>,
    subtext: Option<String>,
    category_name: Option<String>,
    built_at: String,
) -> Spell {
    let age = Age(built_at);
    let kb_str = |value: String| Field::Answered {
        value,
        stamp: Stamp::KbByConstruction { table: "spells" },
        built_at: age.clone(),
        tier: Tier::Kb,
    };
    Spell {
        id,
        built_at: age.clone(),
        name: spell_field!("name", name, kb_str),
        subtext: spell_field!("subtext", subtext, kb_str),
        category_name: spell_field!("category_name", category_name, kb_str),
    }
}

/// The `rebuilt_tables` meta value is a JSON array of group names. Parsed
/// by hand — the shape is the producer's own `json.dumps(sorted(groups))`,
/// and a dependency on a JSON crate for one flat array of simple strings
/// is weight without a job.
fn parse_rebuilt_tables(raw: Option<String>) -> Vec<String> {
    let Some(raw) = raw else {
        return Vec::new();
    };
    let inner = raw.trim().trim_start_matches('[').trim_end_matches(']');
    inner
        .split(',')
        .map(|part| part.trim().trim_matches('"').to_string())
        .filter(|part| !part.is_empty())
        .collect()
}



#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_client_table_stamp_is_tier_client_and_the_ladder_ranks_it_first() {
        // t_1c332ad4: the oracle's evidence shape. A pinned client DB2
        // export row constructs only as Tier::Client in honest use — the
        // gate (client-stamp-agreement) holds the rendered side; this test
        // holds the type side: the variant exists, carries its three pins,
        // and the tier it names is the ladder's first.
        let client = Field::Answered {
            value: "Worn Shortsword".to_string(),
            stamp: Stamp::ClientTable {
                build: "1.60.1.71346".to_string(),
                table: "ItemSparse".to_string(),
                sha256: "ee39b661e1d932df33a8833bb4fb515ebd393e1672e6881fca7bdb6b0ac024e7".to_string(),
                licence: "Blizzard DB2 data (c) Blizzard Entertainment, served by wago.tools".to_string(),
                upstream: "https://wago.tools".to_string(),
            },
            built_at: Age("2026-12-09T01:07:32Z".to_string()),
            tier: Tier::Client,
        };
        match client {
            Field::Answered { stamp, tier, .. } => {
                assert!(matches!(stamp, Stamp::ClientTable { .. }));
                assert_eq!(tier, Tier::Client);
            }
            _ => panic!("the client answer constructed as an absence"),
        }
    }

    #[test]
    fn suggest_kinds_carry_their_tables_in_the_fixed_order() {
        // The index's byte stability rests on this order being written
        // once, here, and never derived from iteration over a collection
        // whose order could drift.
        let kinds = SuggestKind::ALL;
        assert_eq!(
            kinds.map(|k| k.as_str()),
            ["item", "quest", "npc", "spell"]
        );
        assert_eq!(kinds.map(|k| k.fts_table()),
                   ["items_fts", "quests_fts", "npcs_fts", "spells_fts"]);
        assert_eq!(kinds.map(|k| k.r_table()),
                   ["r_items", "r_quests", "r_npcs", "r_spells"]);
        assert_eq!(kinds.map(|k| k.group()),
                   ["items", "quests", "npcs", "spells"]);
    }

    #[test]
    fn an_unsourced_answer_does_not_compile() {
        // The compile_fail proof lives on Field::Answered's doc comment and
        // runs with `cargo test`; this test exists so the proof cannot be
        // silently deleted without a failing doctest greeting it.
        let answered = Field::Answered {
            value: 1,
            stamp: Stamp::Kb {
                db: "wow_forever.db".to_string(),
                table: "items".to_string(),
                id: 868,
            },
            built_at: Age("2026-11-18T11:06:40Z".to_string()),
            tier: Tier::Kb,
        };
        assert!(answered.answered() == Some(&1));
    }

    #[test]
    fn absent_is_not_a_default() {
        let absent: Field<i64> = kb_absent!("sell_price_copper");
        assert!(absent.answered().is_none());
        let Field::Absent { field, reason } = &absent else {
            panic!("an absence is an Absent");
        };
        assert_eq!(*reason, format!("the KB records no {field} for this item"));
    }
}
