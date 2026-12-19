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

/// The thirteen columns every `r_items` row must carry (shape is the
/// authority; `schema_version` alone is not). From `wow_read_build.py`, the
/// items group. `quality_id` is additive: a model built before it lacks the
/// column and is stale by shape, never silently read as a default quality.
const R_ITEMS_COLUMNS: [&str; 13] = [
    "id",
    "name",
    "item_class",
    "quality",
    "quality_id",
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

/// The sixteen columns every `r_quests` row must carry (the quest-row
/// provenance is the row's own source_db/source_table/source_id/built_at).
/// `place_area_id` is the UiMap-resolved roll-up place the zone pages and the
/// quest page's Zone link both read; a model that predates it fails the shape
/// probe at open rather than with a bare "no such column" at render.
const R_QUESTS_COLUMNS: [&str; 16] = [
    "id",
    "name",
    "quest_level",
    "required_level",
    "faction",
    "zone",
    "start_npc",
    "end_npc",
    "wowhead",
    "source_db",
    "source_table",
    "source_id",
    "built_at",
    "start_where",
    "end_where",
    "place_area_id",
];

/// The eighteen columns every `r_quest_detail` row must carry. The last
/// four are the ranked client record; `objective_text_source` names which
/// source supplied the stored objective wording (the client record's
/// source when it carries one, else `quests.json`).
const R_QUEST_DETAIL_COLUMNS: [&str; 18] = [
    "quest_id",
    "xp",
    "repeatable",
    "objective_text",
    "required_items",
    "reputation",
    "pre",
    "next",
    "source",
    "built_at",
    "description",
    "completion_text",
    "flags",
    "provided_items",
    "client_build",
    "stale",
    "facts_source",
    "objective_text_source",
];

/// The five columns every `r_quest_rewards` row must carry.
const R_QUEST_REWARDS_COLUMNS: [&str; 5] =
    ["quest_id", "item_id", "name", "effect", "built_at"];

/// Schema versions this reader accepts. A new version is a schema change,
/// not a string comparison.
const SUPPORTED_SCHEMA_VERSIONS: [&str; 4] = ["1", "2", "3", "4"];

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
    /// A JSON-shaped column a reader renders is not the JSON shape its
    /// reader requires — the row must not silently render as an empty list.
    MalformedField {
        table: &'static str,
        column: &'static str,
    },
    /// A key the market meta requires is absent (`market_capture.py`'s
    /// committed `meta.json` — the snapshot's provenance record).
    MarketMetaKeyMissing {
        file: &'static str,
        key: &'static str,
    },
    /// A market meta key is present but not the type/shape the reader
    /// requires — the meta and the reader disagree about the pin's shape.
    MarketMetaMalformed {
        file: &'static str,
        key: &'static str,
    },
    /// The market snapshot's body is not the shape its meta declares (an
    /// entry is missing a required key, or the top level is not an object,
    /// or the `auctions` key is absent — for the pinned non-empty house
    /// that is schema drift, never "an empty market": an empty house is an
    /// object without the key, and this pin does not key one).
    MarketSnapshotShape {
        detail: &'static str,
    },
    /// The meta's `market_key` does not match the `(region, house)` it
    /// declares alongside — the trap the discovery brief live-probed: the
    /// house id selects the book, and a key that names a different house
    /// than the pin's own fields would let two books pass as one.
    MarketHouseKeyMismatch {
        expected: String,
        found: String,
    },
    /// The meta's declared counts do not match the snapshot's bytes — the
    /// pin and its provenance record disagree, so neither is trustworthy.
    MarketCountDrift {
        what: &'static str,
        declared: i64,
        found: i64,
    },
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
            ReadError::MalformedField { table, column } => write!(
                f,
                "read model row is malformed: {table}.{column} is not the JSON \
                 shape its reader requires — an unreadable list never renders \
                 as an empty one"
            ),
            ReadError::MarketMetaKeyMissing { file, key } => write!(
                f,
                "market meta {file}: required key {key:?} is absent — a pin \
                 that cannot name itself is not a pin"
            ),
            ReadError::MarketMetaMalformed { file, key } => write!(
                f,
                "market meta {file}: key {key:?} is present but not the shape \
                 the market reader requires"
            ),
            ReadError::MarketSnapshotShape { detail } => write!(
                f,
                "market snapshot body is not the shape its meta declares: {detail} \
                 (an empty house is an object without the key; this pin does not key one)"
            ),
            ReadError::MarketHouseKeyMismatch { expected, found } => write!(
                f,
                "market meta: market_key {found:?} does not match the pin's own \
                 (region, house) — expected {expected:?} (the house id selects \
                 the book, so a mismatched key would pass two books as one)"
            ),
            ReadError::MarketCountDrift {
                what,
                declared,
                found,
            } => write!(
                f,
                "market snapshot: declared {what} {declared} but the snapshot's \
                 bytes hold {found} — the pin and its provenance disagree"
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
/// NULL in an NPC-surface row is the dataset's own absence — the sentence
/// names the npc, so a page can never pass the gap off as the KB's.
macro_rules! npc_absent {
    ($field:literal) => {
        Field::Absent {
            field: $field,
            reason: concat!("the overlay dataset records no ", $field, " for this npc"),
        }
    };
}
macro_rules! npc_field {
    ($field:literal, $value:expr, $stamp:expr, $built_at:expr, $answered:path) => {
        match $value {
            Some(v) => $answered(v, $stamp, $built_at),
            None => npc_absent!($field),
        }
    };
}
/// NULL in a vendor-stock row is the snapshot's own absence.
macro_rules! vendor_absent {
    ($field:literal) => {
        Field::Absent {
            field: $field,
            reason: concat!("the vendor snapshot records no ", $field, " for this entry"),
        }
    };
}
macro_rules! vendor_field {
    ($field:literal, $value:expr, $stamp:expr, $built_at:expr, $answered:path) => {
        match $value {
            Some(v) => $answered(v, $stamp, $built_at),
            None => vendor_absent!($field),
        }
    };
}
/// NULL in a KB npc row (roster rows the dataset does not name).
macro_rules! kb_npc_absent {
    ($field:literal) => {
        Field::Absent {
            field: $field,
            reason: concat!("the KB records no ", $field, " for this npc"),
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
    /// A dated client-cache snapshot of the same family (an older build,
    /// ranked directly below the installed client build — the ladder's
    /// tie-break rule 4). The EG Link quest records are this tier: they
    /// outrank the merge, and they are not the pinned oracle export.
    Snapshot,
    /// The Forever server's own dump / its derived extracts.
    Server,
    /// The pinned market snapshot: the Battle.net Game Data API's auction
    /// book as captured by a committed pinning event
    /// (`data/market/<market>/`, `market_capture.py`). Field-scoped, not a
    /// general authority (`docs/data-precedence.md`, the API paragraph): it
    /// answers only the live auction/market fields the matrix names, which
    /// no other tier carries — the AH book is not in the client tables, the
    /// world dump or the KB. `Stamp::Api` is its only stamp.
    Api,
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
    /// A row of the ruling-compliant world DB (`wow_forever.db`): the database
    /// and row identify it, and the file's sha256 pins it. Server tier — the
    /// DB is the ruling's 71427 oracle-derived read model, not KB construction
    /// and not a client export.
    WorldDb {
        db: String,
        table: String,
        id: i64,
        sha256: String,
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
    /// A dated client-cache snapshot record: `source` is the ranked source
    /// name verbatim (`snapshot/<clone>/<build>`), and the three pins are
    /// the reduced file's manifest pins from `read_model_meta` — never a
    /// literal and never a host path. Always `Tier::Snapshot`.
    Snapshot {
        source: String,
        sha256: String,
        licence: String,
        upstream: String,
    },
    /// A pinned market snapshot row (t_b7dd6e2e): the Battle.net Game Data
    /// API's auction book as committed by one pinning event. The five pins
    /// name the capture — host, endpoint path, namespace, house id, the
    /// API's own export stamp and the snapshot file's sha256 — all from the
    /// committed meta (`data/market/<market>/meta.json`), never a host
    /// path and never a clock. Always `Tier::Api`; the age is the meta's
    /// `fetched_at`, a captured stamp, never a runtime clock.
    Api {
        host: String,
        path: String,
        namespace: String,
        house: i64,
        export_last_modified: String,
        snapshot_sha256: String,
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
    /// The client's OverallQualityID (0 Poor … 7 Heirloom), NULL when the
    /// model names no quality. The renderer keys its colour lookup on this,
    /// never on the text designation.
    pub quality_id: Field<i64>,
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

/// The five additive columns `r_npcs` gains with schema 3 — the pinned
/// overlay's roster fields (CAPABILITIES row 4). `zone`/`faction` stay the
/// KB's own: the dataset does not carry them, and their absence is the
/// dataset's named absence, never a blank.
const R_NPCS_NPC_COLUMNS: [&str; 5] = [
    "subname",
    "level_min",
    "level_max",
    "rank",
    "faction_template",
];

/// The world-DB identity columns the npc page surfaces (schema 5). The
/// table is optional at open: a schema-4 model has no r_npc_world_db and
/// the roster reader answers world_db None rather than refusing.
const R_NPC_WORLD_DB_COLUMNS: [&str; 9] = [
    "present",
    "in_overlay",
    "world_db_only",
    "classification",
    "creature_type",
    "creature_family",
    "display_ids",
    "name_matches_overlay",
    "world_db_name",
];

/// The thirteen columns every `r_npc_spawns` row must carry (the pinned
/// dataset's spawn points; the reader needs `map`/`x`/`y`/`z` plus the
/// row's own stamp columns).
const R_NPC_SPAWNS_COLUMNS: [&str; 13] = [
    "npc_id",
    "ordinal",
    "map",
    "x",
    "y",
    "z",
    "dataset",
    "dataset_version",
    "dataset_release",
    "dataset_commit",
    "source_file",
    "source_sha256",
    "built_at",
];

/// The ten columns every `r_npc_drops` row must carry (the whole npc kind
/// of the dataset's `item_source`, the reverse of the item page's
/// quest-only scope).
const R_NPC_DROPS_COLUMNS: [&str; 10] = [
    "npc_id",
    "item_id",
    "chance",
    "dataset",
    "dataset_version",
    "dataset_release",
    "dataset_commit",
    "source_file",
    "source_sha256",
    "built_at",
];

/// The eleven columns every `r_npc_vendor` row must carry (the EG Link
/// vendor stock; the snapshot family's provenance, per row). The
/// per-standing prices, barter trades and cost items are separate tables,
/// probed with their parents.
const R_NPC_VENDOR_COLUMNS: [&str; 11] = [
    "npc_id",
    "item_id",
    "stack",
    "sources",
    "limited",
    "stock_max",
    "source",
    "sha256",
    "licence",
    "upstream",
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

/// One quest row (`r_quests`), every visitor-facing field provenance-typed.
/// The row's own `source_db/source_table/source_id/built_at` is the stamp:
/// a KB row names `wow_forever.db`/`quests`, a campaign-merge row names
/// `quests.json`/`quests`. NULL is an absence with a sentence; a recorded
/// zero is an answer.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Quest {
    pub id: i64,
    pub built_at: Age,
    pub stamp: Stamp,
    pub name: Field<String>,
    pub quest_level: Field<i64>,
    pub required_level: Field<i64>,
    pub faction: Field<String>,
    pub zone: Field<String>,
    pub start_npc: Field<String>,
    pub end_npc: Field<String>,
    pub start_where: Field<String>,
    pub end_where: Field<String>,
}

/// One quest-objective row (`r_quest_objectives`), ordered by ordinal.
/// The table carries `built_at` and no source identity (seam contract
/// §4.2): the stamp is `KbByConstruction{"quest_objectives"}` with the
/// row's own age. `target_route` is probed against `r_items` for kind
/// `item` — a link to a nameless/absent item is a 404, so the renderer
/// only links `ItemRoute::Page`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct QuestObjective {
    pub quest_id: i64,
    pub ordinal: i64,
    pub built_at: Age,
    pub stamp: Stamp,
    pub kind: Field<String>,
    pub target_id: Field<i64>,
    pub target_name: Field<String>,
    pub count: Field<i64>,
    pub text: Field<String>,
    pub target_route: ItemRoute,
}

/// One quest-reward row (`r_quest_rewards`): an item the KB's
/// `item_sources` says the quest hands out. Same `built_at`-only shape as
/// the objectives; `item_route` was probed against `r_items`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct QuestReward {
    pub quest_id: i64,
    pub item_id: Field<i64>,
    pub built_at: Age,
    pub stamp: Stamp,
    pub name: Field<String>,
    pub effect: Field<String>,
    pub item_route: ItemRoute,
}

/// One referenced quest or item from the merge's JSON columns
/// (`required_items`, `pre`, `next`): id, the merge's name claim (empty
/// when absent), and the model's route probe.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct QuestRef {
    pub id: i64,
    pub name: Option<String>,
    pub route: ItemRoute,
}

/// One row of a reverse relation on an item page: the store row's related
/// page (a vendor that sells the item, a recipe that makes or consumes it,
/// a quest that counts it), the store's own name claim for that page, and
/// the route probe that says whether a page exists to link to. Same
/// contract as [`QuestRef`]: a name with no page is never rendered as a
/// link to a 404.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RelationRef {
    pub id: i64,
    /// The store's name for the related entity, `None` when the row has
    /// none — never an invented label.
    pub name: Option<String>,
    pub route: ItemRoute,
}

/// One reputation row from the merge's `reputation` JSON column.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct QuestReputation {
    pub id: i64,
    pub faction: String,
    pub value: i64,
}

/// One quest's detail record (`r_quest_detail`), the ranked merge of the
/// campaign merge (quests.json) and the client snapshot (`quest-facts`).
/// Merge-derived values carry the merge stamp (`Kb{quests.json/quests/id}`);
/// client-record values carry `Stamp::Snapshot` built from the row's
/// `facts_source` and the reduced file's meta pins. Absence is always
/// answered with a sentence by the reader's `Absent` variants.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct QuestDetail {
    pub quest_id: i64,
    pub built_at: Age,
    pub merge_stamp: Stamp,
    pub snapshot_stamp: Option<Stamp>,
    pub xp: Field<i64>,
    pub repeatable: Field<i64>,
    pub objective_text: Field<String>,
    pub required_items: Vec<QuestRef>,
    pub reputation: Vec<QuestReputation>,
    pub pre: Vec<QuestRef>,
    pub next: Vec<QuestRef>,
    pub merge_sources: Vec<String>,
    pub description: Field<String>,
    pub completion_text: Field<String>,
    pub flags: Field<i64>,
    pub provided_items: Vec<i64>,
    pub client_build: Field<String>,
    pub facts_source: Option<String>,
    pub stale: Vec<(String, String)>,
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
/// two disagree in the wild (the discovery seat's M4 probe: 3 of 4 probe rows).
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
    Zone,
}

impl SuggestKind {
    /// The model's row table for this kind.
    pub fn r_table(self) -> &'static str {
        match self {
            SuggestKind::Item => "r_items",
            SuggestKind::Quest => "r_quests",
            SuggestKind::Npc => "r_npcs",
            SuggestKind::Spell => "r_spells",
            SuggestKind::Zone => "r_zones",
        }
    }

    /// The model's FTS index for this kind (contentless, trigram — seam §3).
    pub fn fts_table(self) -> &'static str {
        match self {
            SuggestKind::Item => "items_fts",
            SuggestKind::Quest => "quests_fts",
            SuggestKind::Npc => "npcs_fts",
            SuggestKind::Spell => "spells_fts",
            SuggestKind::Zone => "r_zones_fts",
        }
    }

    /// The read-model group this kind belongs to (for `GroupAbsent`).
    pub fn group(self) -> &'static str {
        match self {
            SuggestKind::Item => "items",
            SuggestKind::Quest => "quests",
            SuggestKind::Npc => "npcs",
            SuggestKind::Spell => "spells",
            SuggestKind::Zone => "quests",
        }
    }

    /// The index's JSON name for this kind.
    pub fn as_str(self) -> &'static str {
        match self {
            SuggestKind::Item => "item",
            SuggestKind::Quest => "quest",
            SuggestKind::Npc => "npc",
            SuggestKind::Spell => "spell",
            SuggestKind::Zone => "zone",
        }
    }

    /// The column that carries the row's identity in its table. Zones are the
    /// one kind whose primary key is `area_id` rather than `id`; the FTS rowid
    /// is that same number, so the join stays by construction.
    pub fn id_column(self) -> &'static str {
        match self {
            SuggestKind::Zone => "area_id",
            _ => "id",
        }
    }

    /// Every kind, in the index's fixed order.
    pub const ALL: [SuggestKind; 5] = [
        SuggestKind::Item,
        SuggestKind::Quest,
        SuggestKind::Npc,
        SuggestKind::Spell,
        SuggestKind::Zone,
    ];
}

/// One suggest index entry: a kind, an id, the name the KB carries, and —
/// for items — the client's quality id the preview colours by. Every other
/// kind has no quality; `None` is the named absence, not a default colour.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SuggestEntry {
    pub kind: SuggestKind,
    pub id: i64,
    pub name: String,
    pub quality: Option<i64>,
}

/// One zone, as `/zone/<id>/` renders it: the AreaTable row the read model
/// copied, plus the quest aggregate the build computed over the quests whose
/// own `area` resolved to this id. A NULL parent, continent, exploration
/// level or level range is a named absence on the page, never a guess.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Zone {
    pub id: i64,
    pub name: String,
    pub parent_area_id: Option<i64>,
    pub parent_name: Option<String>,
    pub continent_id: Option<i64>,
    pub continent_name: Option<String>,
    pub exploration_level: Option<i64>,
    pub quests: i64,
    pub quest_level_min: Option<i64>,
    pub quest_level_max: Option<i64>,
    pub built_at: String,
}

impl ReadModel {
    /// Every zone, ascending by area id — the renderer's `/zone/<id>/` loop
    /// and the index's zone rows read this. A build that names no zones
    /// returns an empty Vec, not an error: the absence is the answer.
    pub fn zones(&self) -> Result<Vec<Zone>, ReadError> {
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
        if !present("r_zones")? || !present("r_zones_fts")? {
            return Ok(Vec::new());
        }
        let mut stmt = self
            .conn
            .prepare(
                "SELECT area_id, name, parent_area_id, parent_name, continent_id, \
                 continent_name, exploration_level, quests, quest_level_min, \
                 quest_level_max, built_at FROM r_zones ORDER BY area_id ASC",
            )
            .map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                Ok(Zone {
                    id: row.get(0)?,
                    name: row.get(1)?,
                    parent_area_id: row.get(2)?,
                    parent_name: row.get(3)?,
                    continent_id: row.get(4)?,
                    continent_name: row.get(5)?,
                    exploration_level: row.get(6)?,
                    quests: row.get(7)?,
                    quest_level_min: row.get(8)?,
                    quest_level_max: row.get(9)?,
                    built_at: row.get(10)?,
                })
            })
            .map_err(query_failed)?;
        let mut zones = Vec::new();
        for row in rows {
            zones.push(row.map_err(query_failed)?);
        }
        Ok(zones)
    }

    /// The quests whose own client place is this zone, ordered by name
    /// then id (a fixed, deterministic order — never a map iteration). The
    /// place is `r_quests.place_area_id`: the merge's client UiMap zone
    /// resolved to an AreaTable area (or its own `area` rolled up the parent
    /// chain), so a sub-area quest lists on its zone page. These are the same
    /// rows the zone's `quests` count aggregates over, so the Identity row
    /// and the Quests table cannot disagree: one source, two views. Each row
    /// is a full `Quest`, so the name and level cells carry the same stamps
    /// the quest page renders.
    pub fn zone_quests(&self, area_id: i64) -> Result<Vec<Quest>, ReadError> {
        if !self.has_quests_group {
            return Err(self.group_absent("quests"));
        }
        let sql = "SELECT id, name, quest_level, required_level, faction, zone, \
                   start_npc, end_npc, source_db, source_table, source_id, \
                   built_at, start_where, end_where \
                   FROM r_quests WHERE place_area_id = ?1 ORDER BY name ASC, id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([area_id], map_quest_row)
            .map_err(query_failed)?;
        let mut quests = Vec::new();
        for row in rows {
            quests.push(row.map_err(query_failed)?);
        }
        Ok(quests)
    }

    /// The zone page a quest links back to: `(area_id, name)` from the same
    /// `r_quests.place_area_id` the zone's Quests table reads, joined to the
    /// zone vocabulary for the visible name. `Ok(None)` when the quest has no
    /// place, the place has no page in this build, or the model carries no
    /// zone vocabulary — the renderer prints a named absence rather than a
    /// dead `/zone/<id>/` click. Zone -> quest and quest -> zone are one
    /// column, so the two directions cannot drift.
    pub fn quest_place(&self, quest_id: i64) -> Result<Option<(i64, String)>, ReadError> {
        if !self.has_quests_group {
            return Err(self.group_absent("quests"));
        }
        let zones_present: i64 = self.conn
            .query_row(
                "SELECT count(*) FROM sqlite_master WHERE type='table' AND name = 'r_zones'",
                [],
                |row| row.get(0),
            )
            .map_err(query_failed)?;
        if zones_present == 0 {
            return Ok(None);
        }
        let sql = "SELECT z.area_id, z.name FROM r_quests q \
                   JOIN r_zones z ON z.area_id = q.place_area_id \
                   WHERE q.id = ?1";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        stmt.query_row([quest_id], |row| Ok((row.get(0)?, row.get(1)?)))
            .optional()
            .map_err(query_failed)
    }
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

/// The world DB's own NPC row (wow_forever.db/npcs/<id>), when the
/// dataset holds one. This is a different fact from the overlay roster:
/// classification/creature_type/creature_family/display_ids describe the
/// world DB's creature row, and world_db_name is its name when it differs
/// from the roster name. `present` false means the world DB has no row.
#[derive(Debug, Clone, PartialEq)]
pub struct NpcWorldDb {
    pub present: bool,
    pub in_overlay: bool,
    pub world_db_only: bool,
    pub classification: Option<i64>,
    pub creature_type: Option<i64>,
    pub creature_family: Option<i64>,
    pub display_ids: Vec<i64>,
    pub name_matches_overlay: bool,
    pub world_db_name: Option<String>,
}

/// One npc (`r_npcs`): the who of CAPABILITIES row 4. A roster row is the
/// pinned overlay dataset's (schema 3's additive columns, stamped
/// `Stamp::Overlay` with the meta pins) or, where the dataset is silent,
/// the KB's own (`Stamp::Kb`, tier Kb). `zone`/`faction` stay KB columns
/// the dataset does not carry — absent with a sentence naming which.
#[derive(Debug, Clone, PartialEq)]
pub struct Npc {
    pub id: i64,
    pub built_at: Age,
    pub stamp: Stamp,
    pub name: Field<String>,
    pub zone: Field<String>,
    pub faction: Field<String>,
    pub subname: Field<String>,
    pub level_min: Field<i64>,
    pub level_max: Field<i64>,
    pub rank: Field<i64>,
    pub faction_template: Field<i64>,
    /// The data file's own absence reason for each section, when it
    /// records one. `None` means the section has rows (or the dataset
    /// simply carries no reason); the page prints these sentences instead
    /// of inventing a blank.
    pub name_absent: Option<String>,
    pub spawn_absent: Option<String>,
    pub drop_absent: Option<String>,
    pub vendor_absent: Option<String>,
    /// The world DB's own row, when it has one (schema 5). None on a
    /// schema-4 model or an npc the world DB does not carry.
    pub world_db: Option<NpcWorldDb>,
}

/// One spawn point (`r_npc_spawns`): the pinned dataset's where, in world
/// yards on the client map id. Server tier (the client build carries no
/// spawn positions), stamped with the row's own overlay columns.
#[derive(Debug, Clone, PartialEq)]
pub struct NpcSpawn {
    pub npc_id: i64,
    pub ordinal: i64,
    pub built_at: Age,
    pub stamp: Stamp,
    pub map: Field<i64>,
    pub x: Field<f64>,
    pub y: Field<f64>,
    pub z: Field<f64>,
}

/// One npc drop (`r_npc_drops`): the dataset's whole npc kind of
/// `item_source` — the reverse index of the item page's quest-only scope,
/// not that scope. `item_route` is probed against `r_items`: a link to a
/// nameless item is a 404, so the renderer only links `ItemRoute::Page`.
#[derive(Debug, Clone, PartialEq)]
pub struct NpcDrop {
    pub npc_id: i64,
    pub item_id: i64,
    pub built_at: Age,
    pub stamp: Stamp,
    pub chance: Field<f64>,
    pub item_route: ItemRoute,
}

/// One per-standing copper price on a vendor entry: the standing id
/// (4 Neutral, 5 Friendly, 6 Honored, 7 Revered, 8 Exalted) and the
/// snapshot's copper price for it. A standing with no row is a named
/// absence for that standing, never 0c.
#[derive(Debug, Clone, PartialEq)]
pub struct VendorPrice {
    pub standing: i64,
    pub copper: i64,
}

/// One barter trade exactly as the snapshot recorded it —
/// `{"<key>": {"<standing>": <amount>}}` flattened to its key, standing
/// and amount. Rendered in its own form; never converted to copper.
#[derive(Debug, Clone, PartialEq)]
pub struct BarteredCost {
    pub key: String,
    pub standing: i64,
    pub amount: i64,
}

/// One non-copper cost item: an itemId trade, a currencyId trade, or
/// both (Honor Points and the like), with the snapshot's amount.
#[derive(Debug, Clone, PartialEq)]
pub struct VendorCostItem {
    pub amount: i64,
    pub item_id: Option<i64>,
    pub currency_id: Option<i64>,
    pub name: Option<String>,
}

/// One vendor-stock entry (`r_npc_vendor`): what the npc sells, in what
/// stack, at what per-standing prices, and with what barter, cost-item
/// and limited-stock forms. Snapshot tier — the EG Link caches are a
/// dated capture, ranked below the oracle build — and the row's own
/// source/sha256/licence/upstream are the stamp verbatim.
#[derive(Debug, Clone, PartialEq)]
pub struct NpcVendorEntry {
    pub npc_id: i64,
    pub item_id: i64,
    pub built_at: Age,
    pub stamp: Stamp,
    pub stack: Field<i64>,
    pub sources: Field<i64>,
    pub prices: Vec<VendorPrice>,
    pub bartered: Vec<BarteredCost>,
    pub cost_items: Vec<VendorCostItem>,
    pub limited: Field<bool>,
    pub stock_max: Field<i64>,
    pub item_route: ItemRoute,
}

/// The pinned polestar overlay's roster pins (`npc_overlay_version`,
/// `npc_overlay_commit`, `npc_overlay_npc_sha256` in meta): a roster row's
/// own columns name the dataset and the source file; these three make the
/// stamp reproducible — from meta, never a host path.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct NpcOverlayPins {
    pub version: String,
    pub commit: String,
    pub sha256: String,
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
    /// The quests group's row/detail/reward tables (shape-probed at open).
    has_quests_group: bool,
    has_quest_detail: bool,
    has_quest_rewards: bool,
    /// The reduced quest-facts file's manifest pins — the snapshot stamp's
    /// evidence (`quest_facts_sha256/licence/upstream` in meta). `None` for
    /// a model that never saw the file: snapshot fields then render an
    /// absence rather than an unattributed value.
    quest_facts_pins: Option<ExtractPins>,
    /// The quest merge's declared sha256 (`quests_json_sha256`), shown in
    /// the page's merge attribution line; empty when the model predates it.
    quests_json_sha256: String,
    /// The NPC surfaces (schema 3), shape-probed at open. `has_npc_roster`
    /// covers `r_npcs`' additive overlay columns; the other three are the
    /// surface tables. Absent is lawful — a model built before schema 3,
    /// or a partial rebuild that skipped the group — and the readers
    /// refuse by name (the quests group's rule).
    has_npc_roster: bool,
    has_npc_spawns: bool,
    has_npc_drops: bool,
    has_npc_vendor: bool,
    has_npc_world_db: bool,
    /// The pinned overlay's roster pins from meta — the roster stamp's
    /// evidence. `None` when the model never saw the dataset: roster rows
    /// from the dataset then cannot be stamped, and the reader says so
    /// rather than emitting an unattributed value.
    npc_overlay_pins: Option<NpcOverlayPins>,
    world_db_sha256: String,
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
        let has_quests_group = table_present("r_quests")?;
        if has_quests_group {
            probe_columns("r_quests", &R_QUESTS_COLUMNS)?;
        }
        let has_quest_detail = table_present("r_quest_detail")?;
        if has_quest_detail {
            probe_columns("r_quest_detail", &R_QUEST_DETAIL_COLUMNS)?;
        }
        let has_quest_rewards = table_present("r_quest_rewards")?;
        if has_quest_rewards {
            probe_columns("r_quest_rewards", &R_QUEST_REWARDS_COLUMNS)?;
        }
        // The NPC surfaces (schema 3): same probe discipline as the quests
        // group. `r_npcs` exists in every model, but its five additive
        // roster columns do not — a v1/v2 model is lawful to open, and the
        // roster reader refuses by name instead of guessing a shape.
        let has_column = |table: &'static str,
                          column: &'static str|
         -> Result<bool, ReadError> {
            let has: i64 = conn
                .query_row(
                    "SELECT count(*) FROM pragma_table_info(?1) WHERE name = ?2",
                    [table, column],
                    |row| row.get(0),
                )
                .map_err(|e| ReadError::QueryFailed {
                    cause: e.to_string(),
                })?;
            Ok(has > 0)
        };
        let has_npc_roster = table_present("r_npcs")?
            && R_NPCS_NPC_COLUMNS
                .iter()
                .all(|column| has_column("r_npcs", column).unwrap_or(false));
        let has_npc_spawns = table_present("r_npc_spawns")?;
        if has_npc_spawns {
            probe_columns("r_npc_spawns", &R_NPC_SPAWNS_COLUMNS)?;
        }
        let has_npc_drops = table_present("r_npc_drops")?;
        if has_npc_drops {
            probe_columns("r_npc_drops", &R_NPC_DROPS_COLUMNS)?;
        }
        let has_npc_vendor = table_present("r_npc_vendor")?;
        if has_npc_vendor {
            probe_columns("r_npc_vendor", &R_NPC_VENDOR_COLUMNS)?;
        }
        let has_npc_world_db = table_present("r_npc_world_db")?;
        if has_npc_world_db {
            probe_columns("r_npc_world_db", &R_NPC_WORLD_DB_COLUMNS)?;
        }
        let meta_optional = |key: &'static str| -> Result<String, ReadError> {
            Ok(conn
                .query_row(
                    "SELECT value FROM read_model_meta WHERE key = ?1",
                    [key],
                    |row| row.get::<_, String>(0),
                )
                .optional()
                .map_err(|e| ReadError::QueryFailed {
                    cause: e.to_string(),
                })?
                .unwrap_or_default())
        };
        let facts_sha = meta_optional("quest_facts_sha256")?;
        let facts_licence = meta_optional("quest_facts_licence")?;
        let facts_upstream = meta_optional("quest_facts_upstream")?;
        let quests_json_sha256 = meta_optional("quests_json_sha256")?;
        let quest_facts_pins = if !facts_sha.is_empty() {
            Some(ExtractPins {
                sha256: facts_sha,
                licence: facts_licence,
                upstream: facts_upstream,
            })
        } else {
            None
        };
        let npc_pins_sha = meta_optional("npc_overlay_npc_sha256")?;
        let npc_overlay_pins = if npc_pins_sha.is_empty() {
            None
        } else {
            Some(NpcOverlayPins {
                version: meta_optional("npc_overlay_version")?,
                commit: meta_optional("npc_overlay_commit")?,
                sha256: npc_pins_sha,
            })
        };
        let world_db_sha256 = meta_optional("npc_world_db_sha256")?;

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
            has_quests_group,
            has_quest_detail,
            has_quest_rewards,
            quest_facts_pins,
            quests_json_sha256,
            has_npc_roster,
            has_npc_spawns,
            has_npc_drops,
            has_npc_vendor,
            has_npc_world_db,
            npc_overlay_pins,
            world_db_sha256,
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

    /// One read-model meta value by key, or None when the key is absent.
    /// The NPC Drops scope is read through this so the page states the
    /// dataset counts the build actually counted, not a literal.
    pub fn meta_string(&self, key: &str) -> Option<String> {
        self.conn
            .query_row(
                "SELECT value FROM read_model_meta WHERE key = ?1",
                [key],
                |row| row.get(0),
            )
            .ok()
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
        let sql = "SELECT id, name, item_class, quality, quality_id, sell_price_copper, \
                   starts_quest, wowhead, source_db, source_table, source_id, \
                   built_at, max_durability \
                   FROM r_items WHERE id = ?1";
        let sell_price_pin = self.sell_price_pin().unwrap_or(None);
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let found = stmt
            .query_row([id], |row| {
                Ok(row_to_item(
                    &self.durability_pins,
                    sell_price_pin.as_ref(),
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<String>>(1)?,
                    row.get::<_, Option<String>>(2)?,
                    row.get::<_, Option<String>>(3)?,
                    row.get::<_, Option<i64>>(4)?,
                    row.get::<_, Option<i64>>(5)?,
                    row.get::<_, Option<i64>>(6)?,
                    row.get::<_, Option<String>>(7)?,
                    row.get::<_, String>(8)?,
                    row.get::<_, String>(9)?,
                    row.get::<_, i64>(10)?,
                    row.get::<_, String>(11)?,
                    row.get::<_, Option<i64>>(12)?,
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
        let sql = "SELECT id, name, item_class, quality, quality_id, sell_price_copper, \
                   starts_quest, wowhead, source_db, source_table, source_id, \
                   built_at, max_durability \
                   FROM r_items ORDER BY id ASC";
        let sell_price_pin = self.sell_price_pin().unwrap_or(None);
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                Ok(row_to_item(
                    &self.durability_pins,
                    sell_price_pin.as_ref(),
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<String>>(1)?,
                    row.get::<_, Option<String>>(2)?,
                    row.get::<_, Option<String>>(3)?,
                    row.get::<_, Option<i64>>(4)?,
                    row.get::<_, Option<i64>>(5)?,
                    row.get::<_, Option<i64>>(6)?,
                    row.get::<_, Option<String>>(7)?,
                    row.get::<_, String>(8)?,
                    row.get::<_, String>(9)?,
                    row.get::<_, i64>(10)?,
                    row.get::<_, String>(11)?,
                    row.get::<_, Option<i64>>(12)?,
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

    /// The quest merge's declared sha256 (`read_model_meta.quests_json_sha256`).
    /// The page's merge attribution line prints it; empty on a model whose
    /// quests group predates the merge pins.
    pub fn quests_json_sha256(&self) -> &str {
        &self.quests_json_sha256
    }

    /// The durability source's replacement-registry standing, when the build
    /// recorded one (`docs/durability-source-registry.json`). `None` on a
    /// model built before the registry existed: the page shows neither a
    /// note nor a claim, which is the honest old behaviour.
    pub fn durability_replacement(
        &self,
    ) -> Result<Option<DurabilityReplacement>, ReadError> {
        durability_replacement_from(&self.conn)
    }

    /// The named-item overlay's pinned historical sell-price source, when
    /// the build recorded one. `Ok(None)` on a model built before the pin
    /// existed (or one whose overlay is a named absence): its item pages
    /// keep the ordinary built-at age, never an invented historical one.
    pub fn sell_price_pin(&self) -> Result<Option<SellPricePin>, ReadError> {
        pinned_sell_price_from(&self.conn)
    }

    /// Every quest row, ascending by id. `GroupAbsent` when the model never
    /// built the quests group — an empty `r_quests` is `Ok(vec![])`.
    pub fn quests(&self) -> Result<Vec<Quest>, ReadError> {
        if !self.has_quests_group {
            return Err(self.group_absent("quests"));
        }
        let sql = "SELECT id, name, quest_level, required_level, faction, zone, \
                   start_npc, end_npc, source_db, source_table, source_id, \
                   built_at, start_where, end_where \
                   FROM r_quests ORDER BY id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt.query_map([], map_quest_row).map_err(query_failed)?;
        let mut quests = Vec::new();
        for row in rows {
            quests.push(row.map_err(query_failed)?);
        }
        Ok(quests)
    }

    /// One quest row by id, `Ok(None)` when the model holds no such id.
    pub fn quest(&self, id: i64) -> Result<Option<Quest>, ReadError> {
        if !self.has_quests_group {
            return Err(self.group_absent("quests"));
        }
        let sql = "SELECT id, name, quest_level, required_level, faction, zone, \
                   start_npc, end_npc, source_db, source_table, source_id, \
                   built_at, start_where, end_where \
                   FROM r_quests WHERE id = ?1";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        stmt.query_row([id], map_quest_row)
            .optional()
            .map_err(query_failed)
    }

    /// One quest's detail record, `Ok(None)` when the model holds none.
    pub fn quest_detail(&self, quest_id: i64) -> Result<Option<QuestDetail>, ReadError> {
        if !self.has_quest_detail {
            return Err(self.group_absent("quests"));
        }
        let sql = "SELECT quest_id, xp, repeatable, objective_text, required_items, \
                   reputation, pre, next, source, built_at, description, \
                   completion_text, flags, provided_items, client_build, stale, \
                   facts_source, objective_text_source \
                   FROM r_quest_detail WHERE quest_id = ?1";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let found = stmt
            .query_row([quest_id], map_quest_detail_row)
            .optional()
            .map_err(query_failed)?;
        match found {
            None => Ok(None),
            Some(raw) => Ok(Some(self.build_quest_detail(raw)?)),
        }
    }

    /// One quest's objective rows, ordered by ordinal. `GroupAbsent` when
    /// the model predates the quests group.
    pub fn quest_objectives(&self, quest_id: i64) -> Result<Vec<QuestObjective>, ReadError> {
        if !self.has_quest_objectives {
            return Err(self.group_absent("quests"));
        }
        let sql = "SELECT quest_id, ordinal, kind, target_id, target_name, count, \
                   text, built_at \
                   FROM r_quest_objectives WHERE quest_id = ?1 ORDER BY ordinal ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([quest_id], map_quest_objective_row)
            .map_err(query_failed)?;
        let mut objectives = Vec::new();
        for row in rows {
            let raw = row.map_err(query_failed)?;
            objectives.push(self.build_quest_objective(raw)?);
        }
        Ok(objectives)
    }

    /// One quest's reward rows, ordered by item id. `GroupAbsent` when the
    /// model predates the quests group.
    pub fn quest_rewards(&self, quest_id: i64) -> Result<Vec<QuestReward>, ReadError> {
        if !self.has_quest_rewards {
            return Err(self.group_absent("quests"));
        }
        let sql = "SELECT quest_id, item_id, name, effect, built_at \
                   FROM r_quest_rewards WHERE quest_id = ?1 ORDER BY item_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([quest_id], map_quest_reward_row)
            .map_err(query_failed)?;
        let mut rewards = Vec::new();
        for row in rows {
            let raw = row.map_err(query_failed)?;
            rewards.push(self.build_quest_reward(raw)?);
        }
        Ok(rewards)
    }

    /// The quests that hand `item_id` out — the item page's "Reward from"
    /// table, the reverse of [`ReadModel::quest_rewards`] over the same
    /// table. Ordered by quest id (deterministic, no set iteration). A quest
    /// whose name the model lacks is a `QuestRef` whose route says it has no
    /// page, never a link to a 404. `GroupAbsent` when the model predates the
    /// quests group.
    pub fn item_reward_quests(&self, item_id: i64) -> Result<Vec<QuestRef>, ReadError> {
        if !self.has_quest_rewards {
            return Err(self.group_absent("quests"));
        }
        let sql = "SELECT q.id, q.name FROM r_quest_rewards r \
                   JOIN r_quests q ON q.id = r.quest_id \
                   WHERE r.item_id = ?1 ORDER BY q.id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([item_id], |row| {
                Ok((row.get::<_, i64>(0)?, row.get::<_, Option<String>>(1)?))
            })
            .map_err(query_failed)?;
        let mut quests = Vec::new();
        for row in rows {
            let (id, name) = row.map_err(query_failed)?;
            let route = self.quest_route(Some(id))?;
            quests.push(QuestRef { id, name, route });
        }
        Ok(quests)
    }

    /// Every (item, quest) reward pair, ascending by `(item_id, quest id)` —
    /// one pass for a renderer that draws every item page. Empty (never a
    /// refusal) when the model predates the quests group: the reward table
    /// is empty there, and the page honestly shows no table.
    pub fn item_reward_quests_all(&self) -> Result<Vec<(i64, QuestRef)>, ReadError> {
        if !self.has_quest_rewards {
            return Ok(Vec::new());
        }
        let sql = "SELECT r.item_id, q.id, q.name FROM r_quest_rewards r \
                   JOIN r_quests q ON q.id = r.quest_id \
                   ORDER BY r.item_id ASC, q.id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                Ok((row.get::<_, i64>(0)?, row.get::<_, i64>(1)?,
                    row.get::<_, Option<String>>(2)?))
            })
            .map_err(query_failed)?;
        let mut pairs = Vec::new();
        for row in rows {
            let (item_id, id, name) = row.map_err(query_failed)?;
            let route = self.quest_route(Some(id))?;
            pairs.push((item_id, QuestRef { id, name, route }));
        }
        Ok(pairs)
    }

    /// The vendors that sell `item_id` — the item page's "Sold by" table,
    /// the reverse of [`ReadModel::npc_vendor`] over the persisted
    /// `r_npc_vendor` rows. Ordered by npc id; a vendor the roster does not
    /// name keeps its id and an absence, never an invented label. Empty
    /// (never a refusal) when the model predates the vendor group.
    pub fn item_vendors(&self, item_id: i64) -> Result<Vec<RelationRef>, ReadError> {
        if !self.has_npc_vendor {
            return Ok(Vec::new());
        }
        let sql = "SELECT v.npc_id, n.name FROM r_npc_vendor v \
                   LEFT JOIN r_npcs n ON n.id = v.npc_id \
                   WHERE v.item_id = ?1 ORDER BY v.npc_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([item_id], |row| {
                Ok((row.get::<_, i64>(0)?, row.get::<_, Option<String>>(1)?))
            })
            .map_err(query_failed)?;
        let mut out = Vec::new();
        for row in rows {
            let (id, name) = row.map_err(query_failed)?;
            let name = name.filter(|n| !n.is_empty());
            let route = if name.is_some() {
                ItemRoute::Page
            } else {
                ItemRoute::NoName
            };
            out.push(RelationRef { id, name, route });
        }
        Ok(out)
    }

    /// The recipes that produce `item_id` — the item page's "Created by"
    /// table. Joined to `r_spells` so the row knows whether its recipe page
    /// exists: a recipe whose spell the model does not carry stays visible
    /// by name with a named absence instead of a dead link. Ordered by
    /// spell id; empty when the model predates the recipes group.
    pub fn item_created_by(&self, item_id: i64) -> Result<Vec<RelationRef>, ReadError> {
        if !self.has_recipes_group {
            return Ok(Vec::new());
        }
        let sql = "SELECT r.spell_id, COALESCE(r.name, s.name), s.id \
                   FROM r_recipes r LEFT JOIN r_spells s ON s.id = r.spell_id \
                   WHERE r.output_item_id = ?1 ORDER BY r.spell_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([item_id], |row| {
                Ok((
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<String>>(1)?,
                    row.get::<_, Option<i64>>(2)?,
                ))
            })
            .map_err(query_failed)?;
        let mut out = Vec::new();
        for row in rows {
            let (id, name, spell_row) = row.map_err(query_failed)?;
            let name = name.filter(|n| !n.is_empty());
            let route = if spell_row.is_some() {
                ItemRoute::Page
            } else {
                ItemRoute::NoRow
            };
            out.push(RelationRef { id, name, route });
        }
        Ok(out)
    }

    /// The recipes that consume `item_id` as a reagent — the item page's
    /// "Reagent for" table, joined to `r_recipes` so an orphan reagent cost
    /// row (a spell no recipe teaches) never becomes a row of its own.
    /// One row per recipe, ordered by spell id; empty when the model
    /// predates the recipes group.
    pub fn item_reagent_for(&self, item_id: i64) -> Result<Vec<RelationRef>, ReadError> {
        if !self.has_recipes_group {
            return Ok(Vec::new());
        }
        let sql = "SELECT rr.spell_id, COALESCE(r.name, s.name), s.id \
                   FROM r_recipe_reagents rr \
                   JOIN r_recipes r ON r.spell_id = rr.spell_id \
                   LEFT JOIN r_spells s ON s.id = rr.spell_id \
                   WHERE rr.item_id = ?1 \
                   GROUP BY rr.spell_id ORDER BY rr.spell_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([item_id], |row| {
                Ok((
                    row.get::<_, i64>(0)?,
                    row.get::<_, Option<String>>(1)?,
                    row.get::<_, Option<i64>>(2)?,
                ))
            })
            .map_err(query_failed)?;
        let mut out = Vec::new();
        for row in rows {
            let (id, name, spell_row) = row.map_err(query_failed)?;
            let name = name.filter(|n| !n.is_empty());
            let route = if spell_row.is_some() {
                ItemRoute::Page
            } else {
                ItemRoute::NoRow
            };
            out.push(RelationRef { id, name, route });
        }
        Ok(out)
    }

    /// The quests that count `item_id` as an objective — the item page's
    /// "Objective of" table, the reverse of `r_quest_objectives` kind
    /// `item`. One row per quest, ordered by quest id; a quest whose row
    /// the model lacks keeps its id and an absence, never a dead link.
    /// Empty when the model predates the quest-objective rows.
    pub fn item_objective_quests(&self, item_id: i64) -> Result<Vec<QuestRef>, ReadError> {
        if !self.has_quest_objectives {
            return Ok(Vec::new());
        }
        let sql = "SELECT o.quest_id, q.name FROM r_quest_objectives o \
                   LEFT JOIN r_quests q ON q.id = o.quest_id \
                   WHERE o.kind = 'item' AND o.target_id = ?1 \
                   GROUP BY o.quest_id ORDER BY o.quest_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([item_id], |row| {
                Ok((row.get::<_, i64>(0)?, row.get::<_, Option<String>>(1)?))
            })
            .map_err(query_failed)?;
        let mut out = Vec::new();
        for row in rows {
            let (id, name) = row.map_err(query_failed)?;
            let name = name.filter(|n| !n.is_empty());
            let route = self.quest_route(Some(id))?;
            out.push(QuestRef { id, name, route });
        }
        Ok(out)
    }

    /// Where a link to quest `id` may go: a link to a nameless or absent
    /// quest is a 404, not a page — the same route contract as items.
    fn quest_route(&self, id: Option<i64>) -> Result<ItemRoute, ReadError> {
        let Some(id) = id else {
            return Ok(ItemRoute::NoId);
        };
        let name: Option<Option<String>> = self
            .conn
            .query_row("SELECT name FROM r_quests WHERE id = ?1", [id], |row| {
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

    /// Public route probe for a caller that must decide whether an id has
    /// a page to link to (the renderer's provided-items list); same rule as
    /// `item_route`, never a link to a 404.
    pub fn item_link_route(&self, id: i64) -> Result<ItemRoute, ReadError> {
        self.item_route(Some(id))
    }

    /// A model that carries overlay roster rows without the meta pins is a
    /// corrupt model: refuse by name before any row is mapped.
    fn refuse_unpinned_roster(&self) -> Result<(), ReadError> {
        if !self.has_npc_roster || self.npc_overlay_pins.is_some() {
            return Ok(());
        }
        let has_overlay_row: i64 = self
            .conn
            .query_row(
                "SELECT EXISTS(SELECT 1 FROM r_npcs WHERE source_db IS NOT NULL \
                 AND source_db != 'wow_forever.db')",
                [],
                |row| row.get(0),
            )
            .map_err(query_failed)?;
        if has_overlay_row != 0 {
            return Err(ReadError::MetaMissing {
                key: "npc_overlay_npc_sha256",
            });
        }
        Ok(())
    }

    /// The npc's roster row, `Ok(None)` when the model holds no such id —
    /// or when the model predates schema 3 (no additive roster columns),
    /// which is the lawful absence, not an error.
    pub fn npc(&self, id: i64) -> Result<Option<Npc>, ReadError> {
        if !self.has_npc_roster {
            return Ok(None);
        }
        self.refuse_unpinned_roster()?;
        let sql = "SELECT r_npcs.id, r_npcs.name, r_npcs.zone, r_npcs.faction, \
                   r_npcs.source_db, r_npcs.source_table, r_npcs.source_id, \
                   r_npcs.built_at, r_npcs.subname, r_npcs.level_min, \
                   r_npcs.level_max, r_npcs.rank, r_npcs.faction_template, \
                   absence.name, absence.spawns, absence.drops, absence.vendor \
                   FROM r_npcs \
                   LEFT JOIN r_npc_absence absence ON absence.npc_id = r_npcs.id \
                   WHERE r_npcs.id = ?1";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let found = stmt.query_row([id], |row| self.row_to_npc(row));
        match found {
            Ok(npc) => Ok(Some(npc)),
            Err(rusqlite::Error::QueryReturnedNoRows) => Ok(None),
            Err(e) => Err(ReadError::QueryFailed {
                cause: e.to_string(),
            }),
        }
    }

    /// Every roster row, ascending by id — the roster the renderer's
    /// `/npc/<id>/` loop walks. A nameless row still gets a page: it
    /// carries the data file's name absence, and the page must not skip
    /// it (the eight overlay rows with an empty name are roster rows).
    pub fn npcs(&self) -> Result<Vec<Npc>, ReadError> {
        if !self.has_npc_roster {
            return Ok(Vec::new());
        }
        self.refuse_unpinned_roster()?;
        let sql = "SELECT r_npcs.id, r_npcs.name, r_npcs.zone, r_npcs.faction, \
                   r_npcs.source_db, r_npcs.source_table, r_npcs.source_id, \
                   r_npcs.built_at, r_npcs.subname, r_npcs.level_min, \
                   r_npcs.level_max, r_npcs.rank, r_npcs.faction_template, \
                   absence.name, absence.spawns, absence.drops, absence.vendor \
                   FROM r_npcs \
                   LEFT JOIN r_npc_absence absence ON absence.npc_id = r_npcs.id \
                   ORDER BY r_npcs.id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt.query_map([], |row| self.row_to_npc(row)).map_err(query_failed)?;
        let mut npcs = Vec::new();
        for row in rows {
            npcs.push(row.map_err(query_failed)?);
        }
        if self.has_npc_world_db {
            let mut stmt = self.conn.prepare(
                "SELECT npc_id, present, in_overlay, world_db_only, classification, \
                 creature_type, creature_family, display_ids, name_matches_overlay, \
                 world_db_name FROM r_npc_world_db",
            )
            .map_err(query_failed)?;
            let rows = stmt
                .query_map([], |row| {
                    let display_ids: String = row.get(7)?;
                    Ok((
                        row.get::<_, i64>(0)?,
                        NpcWorldDb {
                            present: row.get::<_, i64>(1)? != 0,
                            in_overlay: row.get::<_, i64>(2)? != 0,
                            world_db_only: row.get::<_, i64>(3)? != 0,
                            classification: row.get(4)?,
                            creature_type: row.get(5)?,
                            creature_family: row.get(6)?,
                            display_ids: display_ids
                                .trim_start_matches('[')
                                .trim_end_matches(']')
                                .split(',')
                                .filter_map(|token| token.trim().parse::<i64>().ok())
                                .collect(),
                            name_matches_overlay: row.get::<_, i64>(8)? != 0,
                            world_db_name: row.get(9)?,
                        },
                    ))
                })
                .map_err(query_failed)?;
            for row in rows {
                let (id, world_db) = row.map_err(query_failed)?;
                if let Some(npc) = npcs.iter_mut().find(|npc| npc.id == id) {
                    npc.world_db = Some(world_db);
                }
            }
        }
        Ok(npcs)
    }

    /// How many named roster rows the model carries — the renderer's
    /// "do npc pages exist" linkability answer, without walking them.
    pub fn npc_named_count(&self) -> Result<i64, ReadError> {
        if !self.has_npc_roster {
            return Ok(0);
        }
        self.conn
            .query_row(
                "SELECT count(*) FROM r_npcs WHERE name IS NOT NULL AND name != ''",
                [],
                |row| row.get(0),
            )
            .map_err(query_failed)
    }

    /// The npc's spawn points, ordered by ordinal — the where.
    pub fn npc_spawns(&self, npc_id: i64) -> Result<Vec<NpcSpawn>, ReadError> {
        if !self.has_npc_spawns {
            return Ok(Vec::new());
        }
        let sql = "SELECT ordinal, map, x, y, z, dataset, dataset_version, \
                   dataset_release, dataset_commit, source_file, source_sha256, \
                   built_at \
                   FROM r_npc_spawns WHERE npc_id = ?1 ORDER BY ordinal ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt.query_map([npc_id], |row| {
            let stamp = Stamp::Overlay {
                dataset: row.get(5)?,
                source_file: row.get(9)?,
                sha256: row.get(10)?,
                version: row.get(6)?,
                commit: row.get(8)?,
            };
            let built_at = Age(row.get(11)?);
            Ok(NpcSpawn {
                npc_id,
                ordinal: row.get(0)?,
                built_at: built_at.clone(),
                stamp: stamp.clone(),
                map: npc_field!("map", row.get::<_, Option<i64>>(1)?, &stamp, &built_at, overlay_int),
                x: npc_field!("x", row.get::<_, Option<f64>>(2)?, &stamp, &built_at, overlay_float),
                y: npc_field!("y", row.get::<_, Option<f64>>(3)?, &stamp, &built_at, overlay_float),
                z: npc_field!("z", row.get::<_, Option<f64>>(4)?, &stamp, &built_at, overlay_float),
            })
        }).map_err(query_failed)?;
        let mut spawns = Vec::new();
        for row in rows {
            spawns.push(row.map_err(query_failed)?);
        }
        Ok(spawns)
    }

    /// The npc's drops, ordered by item id — the whole npc kind, not the
    /// item page's quest-only scope. Route-probed against `r_items`.
    pub fn npc_drops(&self, npc_id: i64) -> Result<Vec<NpcDrop>, ReadError> {
        if !self.has_npc_drops {
            return Ok(Vec::new());
        }
        let sql = "SELECT item_id, chance, dataset, dataset_version, \
                   dataset_release, dataset_commit, source_file, source_sha256, \
                   built_at \
                   FROM r_npc_drops WHERE npc_id = ?1 ORDER BY item_id ASC";
        let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
        let rows = stmt.query_map([npc_id], |row| {
            let stamp = Stamp::Overlay {
                dataset: row.get(2)?,
                source_file: row.get(6)?,
                sha256: row.get(7)?,
                version: row.get(3)?,
                commit: row.get(5)?,
            };
            let built_at = Age(row.get(8)?);
            let item_id: i64 = row.get(0)?;
            Ok(NpcDrop {
                npc_id,
                item_id,
                built_at: built_at.clone(),
                stamp: stamp.clone(),
                chance: npc_field!("chance", row.get::<_, Option<f64>>(1)?, &stamp, &built_at, overlay_float),
                item_route: ItemRoute::Page,
            })
        }).map_err(query_failed)?;
        let mut drops = Vec::new();
        for row in rows {
            let mut drop = row.map_err(query_failed)?;
            drop.item_route = self.item_route(Some(drop.item_id))?;
            drops.push(drop);
        }
        Ok(drops)
    }

    /// The entry's detail rows for one item, or an empty list when the
    /// snapshot records none for that section (a barter-only entry has no
    /// price rows; a copper-only entry has no barter rows).
    fn find_entry<T: Clone>(list: &[(i64, Vec<T>)], item_id: i64) -> Vec<T> {
        list.iter()
            .find(|(id, _)| *id == item_id)
            .map(|(_, values)| values.clone())
            .unwrap_or_default()
    }

    /// The npc's vendor stock, ordered by item id — what it sells, in
    /// what stack, at which per-standing prices, and with what barter,
    /// cost-item and limited-stock forms. Snapshot tier throughout (the
    /// EG Link caches), stamped per row. A price table row is the only
    /// price; a standing with no row is an absence for that standing, and
    /// an entry with no price row at all is a barter/cost-item trade,
    /// never 0c.
    pub fn npc_vendor(&self, npc_id: i64) -> Result<Vec<NpcVendorEntry>, ReadError> {
        if !self.has_npc_vendor {
            return Ok(Vec::new());
        }
        let base_sql = "SELECT item_id, stack, sources, limited, stock_max, \
                        source, sha256, licence, upstream, built_at \
                        FROM r_npc_vendor WHERE npc_id = ?1 ORDER BY item_id ASC";
        let mut stmt = self.conn.prepare(base_sql).map_err(query_failed)?;
        let rows = stmt.query_map([npc_id], |row| {
            let stamp = Stamp::Snapshot {
                source: row.get(5)?,
                sha256: row.get(6)?,
                licence: row.get(7)?,
                upstream: row.get(8)?,
            };
            let built_at = Age(row.get(9)?);
            Ok((row.get::<_, i64>(0)?, built_at, stamp,
                row.get::<_, Option<i64>>(1)?, row.get::<_, Option<i64>>(2)?,
                row.get::<_, Option<bool>>(3)?, row.get::<_, Option<i64>>(4)?))
        }).map_err(query_failed)?;
        let mut bases: Vec<(i64, Age, Stamp, Option<i64>, Option<i64>, Option<bool>, Option<i64>)> =
            Vec::new();
        for row in rows {
            bases.push(row.map_err(query_failed)?);
        }

        let mut prices: Vec<(i64, Vec<VendorPrice>)> = Vec::new();
        {
            let sql = "SELECT item_id, standing, cost_copper FROM r_npc_vendor_price \
                       WHERE npc_id = ?1 ORDER BY item_id ASC, standing ASC";
            let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
            let rows = stmt.query_map([npc_id], |row| {
                Ok((row.get::<_, i64>(0)?, VendorPrice {
                    standing: row.get(1)?,
                    copper: row.get(2)?,
                }))
            }).map_err(query_failed)?;
            for row in rows {
                let (item_id, price) = row.map_err(query_failed)?;
                match prices.iter_mut().find(|(id, _)| *id == item_id) {
                    Some((_, list)) => list.push(price),
                    None => prices.push((item_id, vec![price])),
                }
            }
        }

        let mut bartered: Vec<(i64, Vec<BarteredCost>)> = Vec::new();
        {
            let sql = "SELECT item_id, ordinal, key, standing, amount \
                       FROM r_npc_vendor_bartered WHERE npc_id = ?1 \
                       ORDER BY item_id ASC, ordinal ASC";
            let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
            let rows = stmt.query_map([npc_id], |row| {
                Ok((row.get::<_, i64>(0)?, BarteredCost {
                    key: row.get(2)?,
                    standing: row.get(3)?,
                    amount: row.get(4)?,
                }))
            }).map_err(query_failed)?;
            for row in rows {
                let (item_id, cost) = row.map_err(query_failed)?;
                match bartered.iter_mut().find(|(id, _)| *id == item_id) {
                    Some((_, list)) => list.push(cost),
                    None => bartered.push((item_id, vec![cost])),
                }
            }
        }

        let mut cost_items: Vec<(i64, Vec<VendorCostItem>)> = Vec::new();
        {
            let sql = "SELECT vendor_item_id, ordinal, amount, item_id, currency_id, name \
                       FROM r_npc_vendor_cost_item WHERE npc_id = ?1 \
                       ORDER BY vendor_item_id ASC, ordinal ASC";
            let mut stmt = self.conn.prepare(sql).map_err(query_failed)?;
            let rows = stmt.query_map([npc_id], |row| {
                Ok((row.get::<_, i64>(0)?, VendorCostItem {
                    amount: row.get(2)?,
                    item_id: row.get(3)?,
                    currency_id: row.get(4)?,
                    name: row.get(5)?,
                }))
            }).map_err(query_failed)?;
            for row in rows {
                let (item_id, cost) = row.map_err(query_failed)?;
                match cost_items.iter_mut().find(|(id, _)| *id == item_id) {
                    Some((_, list)) => list.push(cost),
                    None => cost_items.push((item_id, vec![cost])),
                }
            }
        }

        let mut entries = Vec::new();
        for (item_id, built_at, stamp, stack, sources, limited, stock_max) in bases {
            let prices = Self::find_entry(&prices, item_id);
            let bartered = Self::find_entry(&bartered, item_id);
            let cost_items = Self::find_entry(&cost_items, item_id);
            entries.push(NpcVendorEntry {
                npc_id,
                item_id,
                built_at: built_at.clone(),
                stamp: stamp.clone(),
                stack: vendor_field!("stack", stack, &stamp, &built_at, snapshot_int),
                sources: vendor_field!("sources", sources, &stamp, &built_at, snapshot_int),
                prices,
                bartered,
                cost_items,
                limited: vendor_field!("limited", limited, &stamp, &built_at, snapshot_bool),
                stock_max: vendor_field!("stock_max", stock_max, &stamp, &built_at, snapshot_int),
                item_route: ItemRoute::Page,
            });
        }
        for entry in &mut entries {
            entry.item_route = self.item_route(Some(entry.item_id))?;
        }
        Ok(entries)
    }

    /// Builds one `Npc` from a raw `r_npcs` row. The row's own
    /// source columns decide the family: the polestar overlay's rows stamp
    /// `Stamp::Overlay` with `pins`; the world DB's rows stamp
    /// `Stamp::WorldDb` with the DB file's sha256; a KB row stamps
    /// `Stamp::Kb`. The callers refuse a model that carries overlay rows
    /// without pins BEFORE this runs — an overlay row is never rendered
    /// unattributed.
    fn row_to_npc(&self, row: &rusqlite::Row<'_>) -> rusqlite::Result<Npc> {
        let source_db: String = row.get(4)?;
        let built_at = Age(row.get(7)?);
        let (stamp, is_kb): (Stamp, bool) = if source_db == "wow_forever.db" {
            (
                Stamp::WorldDb {
                    db: source_db,
                    table: row.get::<_, String>(5)?,
                    id: row.get::<_, i64>(6)?,
                    sha256: self.world_db_sha256.clone(),
                },
                false,
            )
        } else {
            // Unwrap safe: npc()/npcs() refuse overlay rows without pins.
            let pins = self.npc_overlay_pins.as_ref().expect(
                "overlay roster row present but npc_overlay pins absent",
            );
            (
                Stamp::Overlay {
                    dataset: source_db,
                    source_file: row.get::<_, String>(5)?,
                    sha256: pins.sha256.clone(),
                    version: pins.version.clone(),
                    commit: pins.commit.clone(),
                },
                false,
            )
        };
        let name = npc_field!("name", row.get::<_, Option<String>>(1)?, &stamp, &built_at, overlay_str);
        let zone: Option<String> = row.get(2)?;
        let faction: Option<String> = row.get(3)?;
        let zone_field = if is_kb {
            match zone {
                Some(v) => Field::Answered {
                    value: v,
                    stamp: stamp.clone(),
                    built_at: built_at.clone(),
                    tier: Tier::Kb,
                },
                None => kb_npc_absent!("zone"),
            }
        } else {
            match zone {
                Some(v) => Field::Answered {
                    value: v,
                    stamp: stamp.clone(),
                    built_at: built_at.clone(),
                    tier: Tier::Kb,
                },
                None => Field::Absent {
                    field: "zone",
                    reason: "the KB's zone column is empty for this npc, and the overlay dataset carries no zone",
                },
            }
        };
        let faction_field = if is_kb {
            match faction {
                Some(v) => Field::Answered {
                    value: v,
                    stamp: stamp.clone(),
                    built_at: built_at.clone(),
                    tier: Tier::Kb,
                },
                None => kb_npc_absent!("faction"),
            }
        } else {
            match faction {
                Some(v) => Field::Answered {
                    value: v,
                    stamp: stamp.clone(),
                    built_at: built_at.clone(),
                    tier: Tier::Kb,
                },
                None => Field::Absent {
                    field: "faction",
                    reason: "the KB's faction column is empty for this npc, and the overlay dataset carries no faction",
                },
            }
        };
        Ok(Npc {
            id: row.get(0)?,
            built_at: built_at.clone(),
            stamp: stamp.clone(),
            name,
            zone: zone_field,
            faction: faction_field,
            subname: npc_field!("subname", row.get::<_, Option<String>>(8)?, &stamp, &built_at, overlay_str),
            level_min: npc_field!("level_min", row.get::<_, Option<i64>>(9)?, &stamp, &built_at, overlay_int),
            level_max: npc_field!("level_max", row.get::<_, Option<i64>>(10)?, &stamp, &built_at, overlay_int),
            rank: npc_field!("rank", row.get::<_, Option<i64>>(11)?, &stamp, &built_at, overlay_int),
            faction_template: npc_field!("faction_template", row.get::<_, Option<i64>>(12)?, &stamp, &built_at, overlay_int),
            name_absent: row.get(13)?,
            spawn_absent: row.get(14)?,
            drop_absent: row.get(15)?,
            vendor_absent: row.get(16)?,
            world_db: None,
        })
    }

    /// The item's KB name for an id, `Ok(None)` when absent or nameless —
    /// used to resolve the client record's `provided_items` ids to names
    /// without inventing one.
    pub fn item_name(&self, id: i64) -> Result<Option<String>, ReadError> {
        let name: Option<Option<String>> = self
            .conn
            .query_row("SELECT name FROM r_items WHERE id = ?1", [id], |row| {
                row.get::<_, Option<String>>(0)
            })
            .optional()
            .map_err(query_failed)?;
        Ok(match name {
            Some(Some(name)) if !name.is_empty() => Some(name),
            _ => None,
        })
    }

    /// The item's client quality id (OverallQualityID: 0 Poor … 7 Heirloom)
    /// for an id, `Ok(None)` when the model carries no quality for that item
    /// or no such row. The renderer's colour lookup keys on this id, never
    /// on the text designation; a cross-page item mention holds only an id,
    /// so this is where it gets the tier to print. An id the quality table
    /// does not define is `Ok(Some(..))` here and a named absence in the
    /// renderer — this accessor reports what the model says, it does not
    /// police the client's tier list.
    pub fn item_quality(&self, id: i64) -> Result<Option<i64>, ReadError> {
        let quality: Option<Option<i64>> = self
            .conn
            .query_row(
                "SELECT quality_id FROM r_items WHERE id = ?1",
                [id],
                |row| row.get::<_, Option<i64>>(0),
            )
            .optional()
            .map_err(query_failed)?;
        Ok(quality.flatten())
    }

    /// Builds the provenance-typed quest detail from the raw row. The merge
    /// stamp names `quests.json/quests/<id>` — the campaign merge's entry
    /// that supplied the row; the client-record fields are `Tier::Snapshot`
    /// with the row's `facts_source` and the reduced file's meta pins.
    fn build_quest_detail(&self, raw: RawQuestDetail) -> Result<QuestDetail, ReadError> {
        let age = Age(raw.built_at);
        let merge_stamp = Stamp::Kb {
            db: "quests.json".to_string(),
            table: "quests".to_string(),
            id: raw.quest_id,
        };
        let kb_str = |value: String| Field::Answered {
            value,
            stamp: merge_stamp.clone(),
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        let kb_int = |value: i64| Field::Answered {
            value,
            stamp: merge_stamp.clone(),
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        macro_rules! merge_field {
            ($field:literal, $value:expr, $answered:expr) => {
                match $value {
                    Some(v) => $answered(v),
                    None => Field::Absent {
                        field: $field,
                        reason: concat!("the KB records no ", $field, " for this quest"),
                    },
                }
            };
        }
        let snapshot_stamp = match (&raw.facts_source, &self.quest_facts_pins) {
            (Some(src), Some(pins)) if !src.is_empty() => Some(Stamp::Snapshot {
                source: src.clone(),
                sha256: pins.sha256.clone(),
                licence: pins.licence.clone(),
                upstream: pins.upstream.clone(),
            }),
            _ => None,
        };
        let snap_str = |value: String| Field::Answered {
            value,
            stamp: snapshot_stamp.clone().expect("snapshot stamp checked"),
            built_at: age.clone(),
            tier: Tier::Snapshot,
        };
        let snap_int = |value: i64| Field::Answered {
            value,
            stamp: snapshot_stamp.clone().expect("snapshot stamp checked"),
            built_at: age.clone(),
            tier: Tier::Snapshot,
        };

        let objective_text = match (raw.objective_text, raw.objective_text_source) {
            (Some(text), Some(src)) if !text.trim().is_empty() => {
                if src.starts_with("snapshot/") || src.starts_with("client/") {
                    match &snapshot_stamp {
                        Some(_) => snap_str(text),
                        None => Field::Absent {
                            field: "objective_text",
                            reason: "the model carries no pins for the quest-facts record",
                        },
                    }
                } else {
                    kb_str(text)
                }
            }
            _ => Field::Absent {
                field: "objective_text",
                reason: "the KB records no objective_text for this quest",
            },
        };

        let description = match (&raw.description, &snapshot_stamp) {
            (Some(v), Some(_)) if !v.is_empty() => snap_str(v.clone()),
            _ => Field::Absent {
                field: "description",
                reason: "the client record records no description for this quest",
            },
        };
        let completion_text = match (&raw.completion_text, &snapshot_stamp) {
            (Some(v), Some(_)) if !v.is_empty() => snap_str(v.clone()),
            _ => Field::Absent {
                field: "completion_text",
                reason: "the client record records no completion_text for this quest",
            },
        };
        let flags = match (raw.flags, &snapshot_stamp) {
            (Some(v), Some(_)) => snap_int(v),
            _ => Field::Absent {
                field: "flags",
                reason: "the client record records no flags for this quest",
            },
        };
        let client_build = match (&raw.client_build, &snapshot_stamp) {
            (Some(v), Some(_)) if !v.is_empty() => snap_str(v.clone()),
            _ => Field::Absent {
                field: "client_build",
                reason: "the client record records no client_build for this quest",
            },
        };

        let required_items = self.parse_quest_refs(&raw.required_items, "required_items", false)?;
        let pre = self.parse_quest_refs(&raw.pre, "pre", true)?;
        let next = self.parse_quest_refs(&raw.next, "next", true)?;
        let reputation = parse_reputation(&raw.reputation)?;
        let merge_sources = parse_string_array(&raw.source, "source")?;
        let provided_items = if snapshot_stamp.is_some() {
            parse_int_array(&raw.provided_items, "provided_items")?
        } else {
            Vec::new()
        };
        let stale = match raw.stale {
            Some(text) if !text.trim().is_empty() => parse_stale(&text)?,
            _ => Vec::new(),
        };

        Ok(QuestDetail {
            quest_id: raw.quest_id,
            built_at: age.clone(),
            merge_stamp: merge_stamp.clone(),
            snapshot_stamp,
            xp: merge_field!("xp", raw.xp, kb_int),
            repeatable: merge_field!("repeatable", raw.repeatable, kb_int),
            objective_text,
            required_items,
            reputation,
            pre,
            next,
            merge_sources,
            description,
            completion_text,
            flags,
            provided_items,
            client_build,
            facts_source: raw.facts_source,
            stale,
        })
    }

    fn parse_quest_refs(
        &self,
        text: &str,
        column: &'static str,
        is_quest: bool,
    ) -> Result<Vec<QuestRef>, ReadError> {
        let value = parse_json(text).ok_or(ReadError::MalformedField {
            table: "r_quest_detail",
            column,
        })?;
        let JsonVal::Arr(items) = value else {
            return Err(ReadError::MalformedField {
                table: "r_quest_detail",
                column,
            });
        };
        let mut out = Vec::new();
        for item in &items {
            let id = json_get(item, "id")
                .and_then(json_as_int)
                .ok_or(ReadError::MalformedField {
                    table: "r_quest_detail",
                    column,
                })?;
            let name = json_get(item, "name")
                .and_then(json_as_str)
                .filter(|n| !n.is_empty())
                .map(|n| n.to_string());
            let route = if is_quest {
                self.quest_route(Some(id))?
            } else {
                self.item_route(Some(id))?
            };
            out.push(QuestRef { id, name, route });
        }
        Ok(out)
    }

    fn build_quest_objective(&self, raw: RawQuestObjective) -> Result<QuestObjective, ReadError> {
        let age = Age(raw.built_at);
        let stamp = Stamp::KbByConstruction {
            table: "quest_objectives",
        };
        let kb_str = |value: String| Field::Answered {
            value,
            stamp: stamp.clone(),
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        let kb_int = |value: i64| Field::Answered {
            value,
            stamp: stamp.clone(),
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        macro_rules! obj_field {
            ($field:literal, $value:expr, $answered:expr) => {
                match $value {
                    Some(v) => $answered(v),
                    None => Field::Absent {
                        field: $field,
                        reason: concat!(
                            "the KB records no ",
                            $field,
                            " for this quest objective"
                        ),
                    },
                }
            };
        }
        let target_route = match raw.kind.as_deref() {
            Some("item") => self.item_route(raw.target_id)?,
            _ => ItemRoute::NoId,
        };
        Ok(QuestObjective {
            quest_id: raw.quest_id,
            ordinal: raw.ordinal,
            built_at: age.clone(),
            stamp: stamp.clone(),
            kind: obj_field!("kind", raw.kind, kb_str),
            target_id: obj_field!("target_id", raw.target_id, kb_int),
            target_name: obj_field!("target_name", raw.target_name, kb_str),
            count: obj_field!("count", raw.count, kb_int),
            text: obj_field!("text", raw.text, kb_str),
            target_route,
        })
    }

    fn build_quest_reward(&self, raw: RawQuestReward) -> Result<QuestReward, ReadError> {
        let age = Age(raw.built_at);
        let stamp = Stamp::KbByConstruction {
            table: "quest_rewards",
        };
        let kb_str = |value: String| Field::Answered {
            value,
            stamp: stamp.clone(),
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        let kb_int = |value: i64| Field::Answered {
            value,
            stamp: stamp.clone(),
            built_at: age.clone(),
            tier: Tier::Kb,
        };
        macro_rules! reward_field {
            ($field:literal, $value:expr, $answered:expr) => {
                match $value {
                    Some(v) => $answered(v),
                    None => Field::Absent {
                        field: $field,
                        reason: concat!(
                            "the KB records no ",
                            $field,
                            " for this quest reward"
                        ),
                    },
                }
            };
        }
        let route = self.item_route(raw.item_id)?;
        Ok(QuestReward {
            quest_id: raw.quest_id,
            item_id: reward_field!("item_id", raw.item_id, kb_int),
            built_at: age.clone(),
            stamp: stamp.clone(),
            name: reward_field!("name", raw.name, kb_str),
            effect: reward_field!("effect", raw.effect, kb_str),
            item_route: route,
        })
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
        let quality_expr = if matches!(kind, SuggestKind::Item) {
            "x.quality_id"
        } else {
            "NULL"
        };
        let id_col = kind.id_column();
        let sql = format!(
            "SELECT x.{id_col}, x.name, {quality_expr} FROM {fts} f JOIN {table} x ON x.{id_col} = f.rowid \
             WHERE x.name IS NOT NULL AND x.name != '' ORDER BY x.{id_col} ASC"
        );
        let mut stmt = self.conn.prepare(&sql).map_err(query_failed)?;
        let rows = stmt
            .query_map([], |row| {
                Ok(SuggestEntry {
                    kind,
                    id: row.get(0)?,
                    name: row.get(1)?,
                    quality: row.get(2)?,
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

/// The durability source's replacement-registry standing, when the build
/// recorded one. `Ok(None)` on a model built before the registry existed —
/// the page then shows neither a note nor a claim.
pub fn durability_replacement_from(
    conn: &Connection,
) -> Result<Option<DurabilityReplacement>, ReadError> {
    let status: Option<String> = conn
        .query_row(
            "SELECT value FROM read_model_meta WHERE key = ?1",
            ["durability_replacement_status"],
            |row| row.get(0),
        )
        .optional()
        .map_err(|e| ReadError::QueryFailed { cause: e.to_string() })?;
    let status = status.unwrap_or_default();
    if status.is_empty() {
        return Ok(None);
    }
    Ok(Some(DurabilityReplacement {
        status,
        note: meta_optional_string(conn, "durability_replacement_note")?,
        claim: meta_optional_string(conn, "durability_replacement_claim")?,
    }))
}

fn meta_optional_string(conn: &Connection, key: &str) -> Result<String, ReadError> {
    Ok(conn
        .query_row(
            "SELECT value FROM read_model_meta WHERE key = ?1",
            [key],
            |row| row.get::<_, String>(0),
        )
        .optional()
        .map_err(|e| ReadError::QueryFailed { cause: e.to_string() })?
        .unwrap_or_default())
}

/// The historical source a named overlay's sell prices are pinned to. The
/// build records the overlay's dataset, that tree's KB build and its read-
/// model stamp in `read_model_meta`; a value from that tree carries THAT
/// age, not the assembly stamp of the model that backfilled it. `None`
/// when the model predates the pin or names no overlay at all.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SellPricePin {
    pub dataset: String,
    pub build: String,
    pub built_at: String,
}

pub fn pinned_sell_price_from(
    conn: &Connection,
) -> Result<Option<SellPricePin>, ReadError> {
    let dataset = meta_optional_string(conn, "item_name_overlay_dataset")?;
    let build = meta_optional_string(conn, "item_name_overlay_sell_price_build")?;
    let built_at = meta_optional_string(
        conn,
        "item_name_overlay_sell_price_built_at",
    )?;
    if dataset.is_empty() || build.is_empty() || built_at.is_empty() {
        return Ok(None);
    }
    Ok(Some(SellPricePin {
        dataset,
        build,
        built_at,
    }))
}

/// The durability extract's pins, read once at open — from meta, never a
/// host path.
#[derive(Debug, Clone)]
struct ExtractPins {
    sha256: String,
    licence: String,
    upstream: String,
}

/// The durability source's standing in the replacement registry
/// (docs/durability-source-registry.json), recorded by the build into
/// `read_model_meta`. `status` is `current` or `stale-pending-replacement`;
/// `note` travels with a known value that no current extract backs, and
/// `claim` is the landed wording a current source renders with `{value}`.
/// An empty status means the model predates the registry: no note and no
/// claim, which is the honest old behaviour, never a silent upgrade.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct DurabilityReplacement {
    pub status: String,
    pub note: String,
    pub claim: String,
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

/// Snapshot-tier answered fields (the vendor stock's family): same shape
/// as the overlay helpers, different rung of the ladder.
fn snapshot_bool(value: bool, stamp: &Stamp, built_at: &Age) -> Field<bool> {
    Field::Answered {
        value,
        stamp: stamp.clone(),
        built_at: built_at.clone(),
        tier: Tier::Snapshot,
    }
}

fn snapshot_int(value: i64, stamp: &Stamp, built_at: &Age) -> Field<i64> {
    Field::Answered {
        value,
        stamp: stamp.clone(),
        built_at: built_at.clone(),
        tier: Tier::Snapshot,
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
    sell_price_pin: Option<&SellPricePin>,
    id: i64,
    name: Option<String>,
    item_class: Option<String>,
    quality: Option<String>,
    quality_id: Option<i64>,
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
        db: source_db.clone(),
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
    // One named overlay pins its sell prices to a HISTORICAL tree. Only
    // that field carries that tree's stamp; every other field of the row
    // keeps the age of the read model that assembled it. The dataset name
    // comes from the build's own meta, never a hardcoded id or page.
    let sell_price_age = match sell_price_pin {
        Some(pin) if pin.dataset == source_db => Age(pin.built_at.clone()),
        _ => age.clone(),
    };
    let sell_price_val = |value: i64| Field::Answered {
        value,
        stamp: kb_stamp.clone(),
        built_at: sell_price_age.clone(),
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
        quality_id: kb_field!("quality_id", quality_id, kb_int_val),
        sell_price_copper: kb_field!("sell_price_copper", sell_price_copper,
                                    sell_price_val),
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



// --- quest rows: raw reads, provenance building, JSON list parsing ---------

/// The raw `r_quests` row, read positionally; the provenance-typed `Quest`
/// is built after. `wowhead` is shape-probed but never rendered (the
/// owner's citation ruling), so the reader ignores it.
#[allow(clippy::too_many_arguments)]
fn row_to_quest(
    id: i64,
    name: Option<String>,
    quest_level: Option<i64>,
    required_level: Option<i64>,
    faction: Option<String>,
    zone: Option<String>,
    start_npc: Option<String>,
    end_npc: Option<String>,
    source_db: String,
    source_table: String,
    source_id: i64,
    built_at: String,
    start_where: Option<String>,
    end_where: Option<String>,
) -> Quest {
    let stamp = Stamp::Kb {
        db: source_db,
        table: source_table,
        id: source_id,
    };
    let age = Age(built_at);
    let kb_str = |value: String| Field::Answered {
        value,
        stamp: stamp.clone(),
        built_at: age.clone(),
        tier: Tier::Kb,
    };
    let kb_int = |value: i64| Field::Answered {
        value,
        stamp: stamp.clone(),
        built_at: age.clone(),
        tier: Tier::Kb,
    };
    macro_rules! quest_field {
        ($field:literal, $value:expr, $answered:expr) => {
            match $value {
                Some(v) => $answered(v),
                None => Field::Absent {
                    field: $field,
                    reason: concat!("the KB records no ", $field, " for this quest"),
                },
            }
        };
    }
    Quest {
        id,
        built_at: age.clone(),
        stamp: stamp.clone(),
        name: match name {
            Some(v) if !v.is_empty() => kb_str(v),
            _ => Field::Absent {
                field: "name",
                reason: "the KB records no name for this quest",
            },
        },
        quest_level: quest_field!("quest_level", quest_level, kb_int),
        required_level: quest_field!("required_level", required_level, kb_int),
        faction: quest_field!("faction", faction, kb_str),
        zone: quest_field!("zone", zone, kb_str),
        start_npc: quest_field!("start_npc", start_npc, kb_str),
        end_npc: quest_field!("end_npc", end_npc, kb_str),
        start_where: quest_field!("start_where", start_where, kb_str),
        end_where: quest_field!("end_where", end_where, kb_str),
    }
}

fn map_quest_row(row: &rusqlite::Row<'_>) -> rusqlite::Result<Quest> {
    Ok(row_to_quest(
        row.get(0)?,
        row.get(1)?,
        row.get(2)?,
        row.get(3)?,
        row.get(4)?,
        row.get(5)?,
        row.get(6)?,
        row.get(7)?,
        row.get(8)?,
        row.get(9)?,
        row.get(10)?,
        row.get(11)?,
        row.get(12)?,
        row.get(13)?,
    ))
}

struct RawQuestDetail {
    quest_id: i64,
    xp: Option<i64>,
    repeatable: Option<i64>,
    objective_text: Option<String>,
    required_items: String,
    reputation: String,
    pre: String,
    next: String,
    source: String,
    built_at: String,
    description: Option<String>,
    completion_text: Option<String>,
    flags: Option<i64>,
    provided_items: String,
    client_build: Option<String>,
    stale: Option<String>,
    facts_source: Option<String>,
    objective_text_source: Option<String>,
}

fn map_quest_detail_row(row: &rusqlite::Row<'_>) -> rusqlite::Result<RawQuestDetail> {
    Ok(RawQuestDetail {
        quest_id: row.get(0)?,
        xp: row.get(1)?,
        repeatable: row.get(2)?,
        objective_text: row.get(3)?,
        required_items: row.get(4)?,
        reputation: row.get(5)?,
        pre: row.get(6)?,
        next: row.get(7)?,
        source: row.get(8)?,
        built_at: row.get(9)?,
        description: row.get(10)?,
        completion_text: row.get(11)?,
        flags: row.get(12)?,
        provided_items: row.get(13)?,
        client_build: row.get(14)?,
        stale: row.get(15)?,
        facts_source: row.get(16)?,
        objective_text_source: row.get(17)?,
    })
}

struct RawQuestObjective {
    quest_id: i64,
    ordinal: i64,
    kind: Option<String>,
    target_id: Option<i64>,
    target_name: Option<String>,
    count: Option<i64>,
    text: Option<String>,
    built_at: String,
}

fn map_quest_objective_row(row: &rusqlite::Row<'_>) -> rusqlite::Result<RawQuestObjective> {
    Ok(RawQuestObjective {
        quest_id: row.get(0)?,
        ordinal: row.get(1)?,
        kind: row.get(2)?,
        target_id: row.get(3)?,
        target_name: row.get(4)?,
        count: row.get(5)?,
        text: row.get(6)?,
        built_at: row.get(7)?,
    })
}

struct RawQuestReward {
    quest_id: i64,
    item_id: Option<i64>,
    name: Option<String>,
    effect: Option<String>,
    built_at: String,
}

fn map_quest_reward_row(row: &rusqlite::Row<'_>) -> rusqlite::Result<RawQuestReward> {
    Ok(RawQuestReward {
        quest_id: row.get(0)?,
        item_id: row.get(1)?,
        name: row.get(2)?,
        effect: row.get(3)?,
        built_at: row.get(4)?,
    })
}

/// A minimal JSON value — just enough for the read model's JSON columns
/// (`required_items`, `reputation`, `pre`, `next`, `source`,
/// `provided_items`, `stale`). Hand-rolled so the crate keeps its one
/// dependency (`rusqlite`); the parser is total over well-formed JSON and
/// returns `None` on anything else — the reader refuses with a named
/// `MalformedField`, never an empty list.
#[derive(Debug, Clone, PartialEq)]
enum JsonVal {
    Null,
    Bool(bool),
    Int(i64),
    Float(f64),
    Str(String),
    Arr(Vec<JsonVal>),
    Obj(Vec<(String, JsonVal)>),
}

struct JsonParser<'a> {
    bytes: &'a [u8],
    pos: usize,
}

impl<'a> JsonParser<'a> {
    fn new(text: &'a str) -> Self {
        JsonParser {
            bytes: text.as_bytes(),
            pos: 0,
        }
    }

    fn skip_ws(&mut self) {
        while self.pos < self.bytes.len()
            && matches!(self.bytes[self.pos], b' ' | b'\t' | b'\n' | b'\r')
        {
            self.pos += 1;
        }
    }

    fn peek(&self) -> Option<u8> {
        self.bytes.get(self.pos).copied()
    }

    fn parse_value(&mut self) -> Option<JsonVal> {
        self.skip_ws();
        match self.peek()? {
            b'{' => self.parse_object(),
            b'[' => self.parse_array(),
            b'"' => self.parse_string().map(JsonVal::Str),
            b't' => self.parse_literal("true", JsonVal::Bool(true)),
            b'f' => self.parse_literal("false", JsonVal::Bool(false)),
            b'n' => self.parse_literal("null", JsonVal::Null),
            b'-' | b'0'..=b'9' => self.parse_number(),
            _ => None,
        }
    }

    fn parse_literal(&mut self, word: &str, value: JsonVal) -> Option<JsonVal> {
        if self.bytes[self.pos..].starts_with(word.as_bytes()) {
            self.pos += word.len();
            Some(value)
        } else {
            None
        }
    }

    fn parse_number(&mut self) -> Option<JsonVal> {
        let start = self.pos;
        if self.peek() == Some(b'-') {
            self.pos += 1;
        }
        let digits_start = self.pos;
        while matches!(self.peek(), Some(b'0'..=b'9')) {
            self.pos += 1;
        }
        if self.pos == digits_start {
            return None;
        }
        let mut is_float = false;
        if matches!(self.peek(), Some(b'.')) {
            is_float = true;
            self.pos += 1;
            while matches!(self.peek(), Some(b'0'..=b'9')) {
                self.pos += 1;
            }
        }
        if matches!(self.peek(), Some(b'e' | b'E')) {
            is_float = true;
            self.pos += 1;
            if matches!(self.peek(), Some(b'+' | b'-')) {
                self.pos += 1;
            }
            while matches!(self.peek(), Some(b'0'..=b'9')) {
                self.pos += 1;
            }
        }
        let text = std::str::from_utf8(&self.bytes[start..self.pos]).ok()?;
        if is_float {
            text.parse::<f64>().ok().map(JsonVal::Float)
        } else {
            text.parse::<i64>().ok().map(JsonVal::Int)
        }
    }

    fn parse_string(&mut self) -> Option<String> {
        if self.peek() != Some(b'"') {
            return None;
        }
        self.pos += 1;
        let mut out = String::new();
        while let Some(byte) = self.peek() {
            self.pos += 1;
            match byte {
                b'"' => return Some(out),
                b'\\' => {
                    let esc = self.peek()?;
                    self.pos += 1;
                    match esc {
                        b'"' => out.push('"'),
                        b'\\' => out.push('\\'),
                        b'/' => out.push('/'),
                        b'b' => out.push('\u{0008}'),
                        b'f' => out.push('\u{000c}'),
                        b'n' => out.push('\n'),
                        b'r' => out.push('\r'),
                        b't' => out.push('\t'),
                        b'u' => {
                            let hi = self.parse_hex4()?;
                            if (0xD800..=0xDBFF).contains(&hi) {
                                // a surrogate pair: expect the low half
                                if self.peek() != Some(b'\\') {
                                    return None;
                                }
                                self.pos += 1;
                                if self.peek() != Some(b'u') {
                                    return None;
                                }
                                self.pos += 1;
                                let lo = self.parse_hex4()?;
                                if !(0xDC00..=0xDFFF).contains(&lo) {
                                    return None;
                                }
                                let code = 0x10000
                                    + ((hi - 0xD800) << 10)
                                    + (lo - 0xDC00);
                                out.push(char::from_u32(code)?);
                            } else {
                                out.push(char::from_u32(hi)?);
                            }
                        }
                        _ => return None,
                    }
                }
                _ => {
                    // Re-decode the UTF-8 scalar starting at the byte just read.
                    let start = self.pos - 1;
                    if byte < 0x80 {
                        out.push(byte as char);
                    } else {
                        let rest = std::str::from_utf8(&self.bytes[start..]).ok()?;
                        let ch = rest.chars().next()?;
                        out.push(ch);
                        self.pos = start + ch.len_utf8();
                    }
                }
            }
        }
        None
    }

    fn parse_hex4(&mut self) -> Option<u32> {
        if self.pos + 4 > self.bytes.len() {
            return None;
        }
        let text = std::str::from_utf8(&self.bytes[self.pos..self.pos + 4]).ok()?;
        let value = u32::from_str_radix(text, 16).ok()?;
        self.pos += 4;
        Some(value)
    }

    fn parse_array(&mut self) -> Option<JsonVal> {
        if self.peek() != Some(b'[') {
            return None;
        }
        self.pos += 1;
        let mut items = Vec::new();
        self.skip_ws();
        if self.peek() == Some(b']') {
            self.pos += 1;
            return Some(JsonVal::Arr(items));
        }
        loop {
            items.push(self.parse_value()?);
            self.skip_ws();
            match self.peek() {
                Some(b',') => self.pos += 1,
                Some(b']') => {
                    self.pos += 1;
                    return Some(JsonVal::Arr(items));
                }
                _ => return None,
            }
        }
    }

    fn parse_object(&mut self) -> Option<JsonVal> {
        if self.peek() != Some(b'{') {
            return None;
        }
        self.pos += 1;
        let mut pairs = Vec::new();
        self.skip_ws();
        if self.peek() == Some(b'}') {
            self.pos += 1;
            return Some(JsonVal::Obj(pairs));
        }
        loop {
            self.skip_ws();
            let key = self.parse_string()?;
            self.skip_ws();
            if self.peek() != Some(b':') {
                return None;
            }
            self.pos += 1;
            let value = self.parse_value()?;
            pairs.push((key, value));
            self.skip_ws();
            match self.peek() {
                Some(b',') => self.pos += 1,
                Some(b'}') => {
                    self.pos += 1;
                    return Some(JsonVal::Obj(pairs));
                }
                _ => return None,
            }
        }
    }
}

fn parse_json(text: &str) -> Option<JsonVal> {
    let mut parser = JsonParser::new(text);
    let value = parser.parse_value()?;
    parser.skip_ws();
    if parser.pos == parser.bytes.len() {
        Some(value)
    } else {
        None
    }
}

fn json_get<'a>(value: &'a JsonVal, key: &str) -> Option<&'a JsonVal> {
    match value {
        JsonVal::Obj(pairs) => pairs.iter().find(|(k, _)| k == key).map(|(_, v)| v),
        _ => None,
    }
}

fn json_as_int(value: &JsonVal) -> Option<i64> {
    match value {
        JsonVal::Int(v) => Some(*v),
        _ => None,
    }
}

fn json_as_str(value: &JsonVal) -> Option<&str> {
    match value {
        JsonVal::Str(v) => Some(v),
        _ => None,
    }
}

fn json_scalar_text(value: &JsonVal) -> Option<String> {
    match value {
        JsonVal::Str(v) => Some(v.clone()),
        JsonVal::Int(v) => Some(v.to_string()),
        JsonVal::Float(v) => Some(v.to_string()),
        JsonVal::Bool(v) => Some(v.to_string()),
        JsonVal::Null => None,
        _ => None,
    }
}

fn parse_string_array(text: &str, column: &'static str) -> Result<Vec<String>, ReadError> {
    let value = parse_json(text).ok_or(ReadError::MalformedField {
        table: "r_quest_detail",
        column,
    })?;
    let JsonVal::Arr(items) = value else {
        return Err(ReadError::MalformedField {
            table: "r_quest_detail",
            column,
        });
    };
    items
        .iter()
        .map(|item| {
            json_as_str(item)
                .map(|s| s.to_string())
                .ok_or(ReadError::MalformedField {
                    table: "r_quest_detail",
                    column,
                })
        })
        .collect()
}

fn parse_int_array(text: &str, column: &'static str) -> Result<Vec<i64>, ReadError> {
    let value = parse_json(text).ok_or(ReadError::MalformedField {
        table: "r_quest_detail",
        column,
    })?;
    let JsonVal::Arr(items) = value else {
        return Err(ReadError::MalformedField {
            table: "r_quest_detail",
            column,
        });
    };
    items
        .iter()
        .map(|item| {
            json_as_int(item).ok_or(ReadError::MalformedField {
                table: "r_quest_detail",
                column,
            })
        })
        .collect()
}

fn parse_reputation(text: &str) -> Result<Vec<QuestReputation>, ReadError> {
    let value = parse_json(text).ok_or(ReadError::MalformedField {
        table: "r_quest_detail",
        column: "reputation",
    })?;
    let JsonVal::Arr(items) = value else {
        return Err(ReadError::MalformedField {
            table: "r_quest_detail",
            column: "reputation",
        });
    };
    let mut out = Vec::new();
    for item in &items {
        let bad = || ReadError::MalformedField {
            table: "r_quest_detail",
            column: "reputation",
        };
        let id = json_get(item, "id").and_then(json_as_int).ok_or_else(bad)?;
        let faction = json_get(item, "faction")
            .and_then(json_as_str)
            .ok_or_else(bad)?
            .to_string();
        let value = json_get(item, "value")
            .and_then(json_as_int)
            .ok_or_else(bad)?;
        out.push(QuestReputation {
            id,
            faction,
            value,
        });
    }
    Ok(out)
}

fn parse_stale(text: &str) -> Result<Vec<(String, String)>, ReadError> {
    let value = parse_json(text).ok_or(ReadError::MalformedField {
        table: "r_quest_detail",
        column: "stale",
    })?;
    let JsonVal::Obj(pairs) = value else {
        return Err(ReadError::MalformedField {
            table: "r_quest_detail",
            column: "stale",
        });
    };
    let mut out: Vec<(String, String)> = Vec::new();
    for (key, value) in &pairs {
        let text = json_scalar_text(value).unwrap_or_default();
        out.push((key.clone(), text));
    }
    out.sort_by(|a, b| a.0.cmp(&b.0));
    Ok(out)
}

/// The committed meta's schema name — `market_capture.py` writes it; this
/// reader accepts exactly the shape it names.
const MARKET_META_SCHEMA: &str = "market-capture/1";
/// The only source a `Tier::Api` answer may carry. A market stamp naming
/// any other source is the tier lying about where the value came from.
const MARKET_SOURCE: &str = "Blizzard Battle.net Game Data API";

/// The pinned market snapshot's provenance record, read from the committed
/// `meta.json`. Every field is a captured stamp — written once by the
/// pinning event, never recomputed from a clock. Construction is private:
/// the only path is `MarketSnapshot::open` over a committed pair.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct MarketMeta {
    schema: String,
    source: String,
    host: String,
    endpoint_path: String,
    namespace: String,
    region: String,
    ruleset: i64,
    ruleset_name: String,
    house: i64,
    market_key: String,
    export_last_modified: String,
    fetched_at: String,
    snapshot_sha256: String,
    snapshot_bytes: i64,
    entry_count: i64,
    distinct_item_ids: i64,
}

impl MarketMeta {
    pub fn source(&self) -> &str {
        &self.source
    }
    pub fn host(&self) -> &str {
        &self.host
    }
    pub fn endpoint_path(&self) -> &str {
        &self.endpoint_path
    }
    pub fn namespace(&self) -> &str {
        &self.namespace
    }
    pub fn region(&self) -> &str {
        &self.region
    }
    pub fn ruleset(&self) -> i64 {
        self.ruleset
    }
    pub fn ruleset_name(&self) -> &str {
        &self.ruleset_name
    }
    pub fn house(&self) -> i64 {
        self.house
    }
    /// The market's identity, `region:house:<id>` — the house id selects
    /// the book; the ruleset id is only a routing key. Never summed across
    /// rulesets or houses.
    pub fn market_key(&self) -> &str {
        &self.market_key
    }
    /// The API's own export stamp (the response's Last-Modified header,
    /// normalised to ISO UTC by the capture): when Blizzard exported the
    /// book this pin froze.
    pub fn export_last_modified(&self) -> &str {
        &self.export_last_modified
    }
    /// The fetch stamp: when this host saw the export. The `Age` of every
    /// market answer — a captured stamp from this file, never a clock.
    pub fn fetched_at(&self) -> &str {
        &self.fetched_at
    }
    /// The snapshot file's declared sha256. Byte truth is gate-enforced
    /// (`market_capture.py --verify`, the precedence gate's api-stamp rule);
    /// this reader enforces shape truth.
    pub fn snapshot_sha256(&self) -> &str {
        &self.snapshot_sha256
    }
    pub fn snapshot_bytes(&self) -> i64 {
        self.snapshot_bytes
    }
    pub fn entry_count(&self) -> i64 {
        self.entry_count
    }
    pub fn distinct_item_ids(&self) -> i64 {
        self.distinct_item_ids
    }

    /// The `Stamp::Api` every quote of this snapshot carries — built once
    /// from the meta's own pins, never from a caller's arguments.
    fn stamp(&self) -> Stamp {
        Stamp::Api {
            host: self.host.clone(),
            path: self.endpoint_path.clone(),
            namespace: self.namespace.clone(),
            house: self.house,
            export_last_modified: self.export_last_modified.clone(),
            snapshot_sha256: self.snapshot_sha256.clone(),
        }
    }
}

/// One market entry from the pinned snapshot: the commodity's lowest
/// recorded facts, provenance-typed. An item absent from the snapshot has
/// no quote at all — `Field::Absent` with a sentence is the market page's
/// shape (card C), never a zero price.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct MarketQuote {
    item_id: i64,
    quantity: i64,
    unit_price: Field<i64>,
    time_left: Field<String>,
}

impl MarketQuote {
    /// The item id this quote prices.
    pub fn item_id(&self) -> i64 {
        self.item_id
    }
    /// The units listed at this price, as the snapshot recorded them.
    pub fn quantity(&self) -> i64 {
        self.quantity
    }
    /// The unit price in copper, stamped `Stamp::Api`/`Tier::Api` with the
    /// snapshot's fetch stamp. A missing price is an absence, never 0.
    pub fn unit_price(&self) -> &Field<i64> {
        &self.unit_price
    }
    /// The entry's own expiry bucket, verbatim from the snapshot.
    pub fn time_left(&self) -> &Field<String> {
        &self.time_left
    }
}

/// ```compile_fail
/// // A market answer without Stamp::Api provenance must not compile:
/// // MarketQuote's fields are private and the crate mints its
/// // Field::Answered values only inside `MarketSnapshot::open`, from the
/// // committed meta's Stamp::Api + Tier::Api + Age(fetched_at). No public
/// // constructor exists for a caller to hand a KB or Extract stamp to —
/// // this proof greets any widening of that surface.
/// let _ = notthott_data::MarketQuote {
///     item_id: 29741,
///     quantity: 20,
///     unit_price: notthott_data::Field::Answered {
///         value: 1_489_999,
///         stamp: notthott_data::Stamp::Kb {
///             db: "wow_forever.db".to_string(),
///             table: "items".to_string(),
///             id: 29741,
///         },
///         built_at: notthott_data::Age("2026-12-14T21:00:00Z".to_string()),
///         tier: notthott_data::Tier::Kb,
///     },
///     time_left: notthott_data::Field::Absent {
///         field: "time_left",
///         reason: "the snapshot records no time_left",
///     },
/// };
/// ```
///
/// A pinned market snapshot: one house, one endpoint family, one pinning
/// event. Opened read-only from the committed pair
/// (`data/market/<market>/meta.json` + the snapshot file); every market
/// answer minted here carries `Stamp::Api` + `Tier::Api` and ages by the
/// meta's `fetched_at` — a captured stamp, never a clock. The API fetch is
/// a pinning event like the oracle re-pin: nothing here fetches, and
/// nothing that renders may either (`site/render` has no network import).
pub struct MarketSnapshot {
    meta: MarketMeta,
    quotes: Vec<MarketQuote>,
}

impl fmt::Debug for MarketSnapshot {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("MarketSnapshot")
            .field("market_key", &self.meta.market_key)
            .field("quotes", &self.quotes.len())
            .finish()
    }
}

impl MarketSnapshot {
    /// Opens the committed pair. Every refusal is a named `ReadError`;
    /// nothing panics. The meta is read first (the pin names the snapshot),
    /// then the snapshot's shape is held against it.
    pub fn open<P: AsRef<Path>, Q: AsRef<Path>>(
        meta_path: P,
        snapshot_path: Q,
    ) -> Result<Self, ReadError> {
        let meta_path = meta_path.as_ref();
        let snapshot_path = snapshot_path.as_ref();
        if !meta_path.exists() {
            return Err(ReadError::ModelAbsent {
                path: meta_path.to_path_buf(),
            });
        }
        if !snapshot_path.exists() {
            return Err(ReadError::ModelAbsent {
                path: snapshot_path.to_path_buf(),
            });
        }
        let meta_text = std::fs::read_to_string(meta_path).map_err(|e| ReadError::OpenFailed {
            path: meta_path.to_path_buf(),
            cause: e.to_string(),
        })?;
        let snapshot_text =
            std::fs::read_to_string(snapshot_path).map_err(|e| ReadError::OpenFailed {
                path: snapshot_path.to_path_buf(),
                cause: e.to_string(),
            })?;
        let meta = Self::parse_meta(&meta_text)?;
        let quotes = Self::parse_snapshot(&snapshot_text, &meta)?;
        Ok(MarketSnapshot { meta, quotes })
    }

    /// The pin's provenance record.
    pub fn meta(&self) -> &MarketMeta {
        &self.meta
    }

    /// Every quote, in the snapshot's own byte order — the committed order
    /// IS the deterministic order; nothing here re-sorts or re-groups. The
    /// reader never collapses entries per item: the per-item market value
    /// is a product decision with its own card, and this type must not
    /// preempt it with a formula.
    pub fn quotes(&self) -> &[MarketQuote] {
        &self.quotes
    }

    fn parse_meta(text: &str) -> Result<MarketMeta, ReadError> {
        const FILE: &str = "meta.json";
        let bad = |key: &'static str| ReadError::MarketMetaMalformed { file: FILE, key };
        let missing = |key: &'static str| ReadError::MarketMetaKeyMissing { file: FILE, key };
        let value = parse_json(text).ok_or(bad("schema"))?;
        let JsonVal::Obj(_) = value else {
            return Err(bad("schema"));
        };
        let str_field = |key: &'static str| -> Result<String, ReadError> {
            match json_get(&value, key) {
                None => Err(missing(key)),
                Some(JsonVal::Str(s)) if !s.is_empty() => Ok(s.clone()),
                Some(_) => Err(bad(key)),
            }
        };
        let int_field = |key: &'static str| -> Result<i64, ReadError> {
            match json_get(&value, key) {
                None => Err(missing(key)),
                Some(v @ JsonVal::Int(_)) => Ok(json_as_int(v).unwrap_or_default()),
                Some(_) => Err(bad(key)),
            }
        };
        let schema = str_field("schema")?;
        if schema != MARKET_META_SCHEMA {
            return Err(bad("schema"));
        }
        let source = str_field("source")?;
        if source != MARKET_SOURCE {
            return Err(bad("source"));
        }
        let host = str_field("host")?;
        let endpoint_path = str_field("endpoint_path")?;
        let namespace = str_field("namespace")?;
        let region = str_field("region")?;
        let ruleset = int_field("ruleset")?;
        let ruleset_name = str_field("ruleset_name")?;
        let house = int_field("house")?;
        if house <= 0 {
            return Err(bad("house"));
        }
        let market_key = str_field("market_key")?;
        let export_last_modified = str_field("export_last_modified")?;
        let fetched_at = str_field("fetched_at")?;
        let snapshot_sha256 = str_field("snapshot_sha256")?;
        // Pin truth starts as shape truth: a sha256 that is not 64 hex
        // characters is not a pin, and the stamp would quote nothing.
        if snapshot_sha256.len() != 64
            || !snapshot_sha256
                .bytes()
                .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
        {
            return Err(bad("snapshot_sha256"));
        }
        let snapshot_bytes = int_field("snapshot_bytes")?;
        if snapshot_bytes <= 0 {
            return Err(bad("snapshot_bytes"));
        }
        let entry_count = int_field("entry_count")?;
        let distinct_item_ids = int_field("distinct_item_ids")?;
        if entry_count < 0 || distinct_item_ids < 0 {
            return Err(bad("entry_count"));
        }
        // The trap, held at the type level: the key names the house that
        // selects the book, and must agree with the pin's own fields.
        let expected = format!("{region}:house:{house}");
        if market_key != expected {
            return Err(ReadError::MarketHouseKeyMismatch { expected, found: market_key });
        }
        Ok(MarketMeta {
            schema,
            source,
            host,
            endpoint_path,
            namespace,
            region,
            ruleset,
            ruleset_name,
            house,
            market_key,
            export_last_modified,
            fetched_at,
            snapshot_sha256,
            snapshot_bytes,
            entry_count,
            distinct_item_ids,
        })
    }

    fn parse_snapshot(text: &str, meta: &MarketMeta) -> Result<Vec<MarketQuote>, ReadError> {
        let value = parse_json(text)
            .ok_or(ReadError::MarketSnapshotShape { detail: "not JSON" })?;
        let JsonVal::Obj(_) = value else {
            return Err(ReadError::MarketSnapshotShape {
                detail: "top level is not an object",
            });
        };
        // The empty-house shape is an object WITHOUT the key. This pin
        // keys a non-empty house (the capture refuses an empty one), so a
        // missing key here is drift, never "an empty market".
        let Some(entries) = json_get(&value, "auctions") else {
            return Err(ReadError::MarketSnapshotShape {
                detail: "the auctions key is absent",
            });
        };
        let JsonVal::Arr(entries) = entries else {
            return Err(ReadError::MarketSnapshotShape {
                detail: "auctions is not an array",
            });
        };
        let stamp = meta.stamp();
        let age = Age(meta.fetched_at().to_string());
        let mut quotes = Vec::with_capacity(entries.len());
        let mut item_ids: Vec<i64> = Vec::with_capacity(entries.len());
        for entry in entries {
            let bad = || ReadError::MarketSnapshotShape {
                detail: "an entry is missing a required field or is the wrong type",
            };
            let JsonVal::Obj(_) = entry else {
                return Err(ReadError::MarketSnapshotShape {
                    detail: "an entry is not an object",
                });
            };
            let item = json_get(entry, "item").ok_or_else(bad)?;
            let item_id = json_get(item, "id").and_then(json_as_int).ok_or_else(bad)?;
            let quantity = json_get(entry, "quantity")
                .and_then(json_as_int)
                .ok_or_else(bad)?;
            let unit_price = json_get(entry, "unit_price")
                .and_then(json_as_int)
                .ok_or_else(bad)?;
            let time_left = json_get(entry, "time_left")
                .and_then(json_as_str)
                .ok_or_else(bad)?
                .to_string();
            item_ids.push(item_id);
            quotes.push(MarketQuote {
                item_id,
                quantity,
                unit_price: Field::Answered {
                    value: unit_price,
                    stamp: stamp.clone(),
                    built_at: age.clone(),
                    tier: Tier::Api,
                },
                time_left: Field::Answered {
                    value: time_left,
                    stamp: stamp.clone(),
                    built_at: age.clone(),
                    tier: Tier::Api,
                },
            });
        }
        // The pin and its provenance record must agree about what the
        // bytes hold, or neither is trustworthy.
        if quotes.len() as i64 != meta.entry_count {
            return Err(ReadError::MarketCountDrift {
                what: "entry_count",
                declared: meta.entry_count,
                found: quotes.len() as i64,
            });
        }
        item_ids.sort_unstable();
        item_ids.dedup();
        if item_ids.len() as i64 != meta.distinct_item_ids {
            return Err(ReadError::MarketCountDrift {
                what: "distinct_item_ids",
                declared: meta.distinct_item_ids,
                found: item_ids.len() as i64,
            });
        }
        Ok(quotes)
    }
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
        // The zone kind was added by t_1c9aa4bc: /zone/<area_id>/ pages ride
        // the index only when the model copies area rows, and the kind sits
        // last so every existing kind's byte offsets stay put.
        assert_eq!(
            kinds.map(|k| k.as_str()),
            ["item", "quest", "npc", "spell", "zone"]
        );
        assert_eq!(kinds.map(|k| k.fts_table()),
                   ["items_fts", "quests_fts", "npcs_fts", "spells_fts", "r_zones_fts"]);
        assert_eq!(kinds.map(|k| k.r_table()),
                   ["r_items", "r_quests", "r_npcs", "r_spells", "r_zones"]);
        assert_eq!(kinds.map(|k| k.group()),
                   ["items", "quests", "npcs", "spells", "quests"]);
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

    #[test]
    fn the_quest_json_parser_reads_the_reader_columns_and_refuses_junk() {
        // required_items / pre / next / reputation / provided_items / stale
        // all arrive as JSON text; the reader must parse them without a
        // second dependency and must never mistake junk for an empty list.
        let value = parse_json(r#"[{"id": 870, "name": "Null Fields Item"}]"#).unwrap();
        let JsonVal::Arr(items) = value else {
            panic!("an array expected");
        };
        assert_eq!(items.len(), 1);
        assert_eq!(json_get(&items[0], "id").and_then(json_as_int), Some(870));
        assert_eq!(
            json_get(&items[0], "name").and_then(json_as_str),
            Some("Null Fields Item")
        );
        let stale = parse_stale(
            r#"{"objective_text": "Kill \"a\" & <b>b</b>", "flags": 8}"#,
        )
        .unwrap();
        assert_eq!(
            stale,
            vec![
                ("flags".to_string(), "8".to_string()),
                (
                    "objective_text".to_string(),
                    "Kill \"a\" & <b>b</b>".to_string()
                ),
            ]
        );
        assert_eq!(parse_json("not json"), None);
        assert_eq!(parse_json(r#"{"a": }"#), None);
        assert!(matches!(
            parse_string_array("oops", "source"),
            Err(ReadError::MalformedField { column: "source", .. })
        ));
        assert!(matches!(
            parse_int_array(r#"["x"]"#, "provided_items"),
            Err(ReadError::MalformedField { column: "provided_items", .. })
        ));
    }

    #[test]
    fn a_snapshot_stamp_is_tier_snapshot_and_carries_the_three_pins() {
        // The quest client record is a dated client-cache snapshot: it is
        // neither the pinned oracle export (client) nor the server (extract
        // pins). Its stamp shape is its own tier.
        let snap = Field::Answered {
            value: "A different client wording of the objective.".to_string(),
            stamp: Stamp::Snapshot {
                source: "snapshot/eg-link-output-wowf/1.60.1.70170".to_string(),
                sha256: "s".repeat(64),
                licence: "CC BY 4.0".to_string(),
                upstream: "https://github.com/JIVESCORP/eg-link-output-wowf".to_string(),
            },
            built_at: Age("2026-11-18T11:06:40Z".to_string()),
            tier: Tier::Snapshot,
        };
        match snap {
            Field::Answered { stamp, tier, .. } => {
                assert!(matches!(stamp, Stamp::Snapshot { .. }));
                assert_eq!(tier, Tier::Snapshot);
            }
            _ => panic!("the snapshot answer constructed as an absence"),
        }
    }

    #[test]
    fn an_api_stamp_is_tier_api_and_carries_the_capture_pins() {
        // t_b7dd6e2e: the market pin's evidence shape. A market answer
        // carries Stamp::Api (host, path, namespace, house, the API's own
        // export stamp, the snapshot's sha256) and is Tier::Api — the age
        // is the committed meta's fetched_at, never a clock.
        let quote = Field::Answered {
            value: 1_489_999,
            stamp: Stamp::Api {
                host: "us.api.blizzard.com".to_string(),
                path: "/data/wow/ruleset/2/auctions/111/commodities".to_string(),
                namespace: "dynamic-forever-us".to_string(),
                house: 111,
                export_last_modified: "2026-12-14T19:29:51Z".to_string(),
                snapshot_sha256: "a".repeat(64),
            },
            built_at: Age("2026-12-14T21:40:00Z".to_string()),
            tier: Tier::Api,
        };
        match quote {
            Field::Answered { stamp, tier, built_at, .. } => {
                assert!(matches!(stamp, Stamp::Api { .. }));
                assert_eq!(tier, Tier::Api);
                assert_eq!(built_at.0, "2026-12-14T21:40:00Z");
            }
            _ => panic!("the market answer constructed as an absence"),
        }
    }

    /// Writes the two files of a market pair and returns their paths. The
    /// names are fixed per test (no clock, no random in anything that
    /// verifies); cargo runs tests in one process, so collisions are
    /// avoided by construction.
    fn write_market_pair(tag: &str, meta: &str, snapshot: &str) -> (std::path::PathBuf, std::path::PathBuf) {
        let dir = std::env::temp_dir();
        let meta_path = dir.join(format!("notthott-market-{tag}-meta.json"));
        let snap_path = dir.join(format!("notthott-market-{tag}-snapshot.json"));
        std::fs::write(&meta_path, meta).unwrap();
        std::fs::write(&snap_path, snapshot).unwrap();
        (meta_path, snap_path)
    }

    const MARKET_FIXTURE_SNAPSHOT: &str = r#"{"_links":{"self":{"href":"x"}},"auctions":[{"id":1,"item":{"id":29741},"quantity":20,"unit_price":1489999,"time_left":"LONG"},{"id":2,"item":{"id":720},"quantity":5,"unit_price":12000,"time_left":"SHORT"},{"id":3,"item":{"id":29741},"quantity":1,"unit_price":1500000,"time_left":"VERY_LONG"}]}"#;
    const MARKET_FIXTURE_SHA: &str = "ab12cd34ab12cd34ab12cd34ab12cd34ab12cd34ab12cd34ab12cd34ab12cd34";

    fn market_fixture_meta() -> String {
        format!(
            r#"{{"schema":"market-capture/1","source":"Blizzard Battle.net Game Data API","host":"us.api.blizzard.com","endpoint_path":"/data/wow/ruleset/2/auctions/111/commodities","namespace":"dynamic-forever-us","region":"us","ruleset":2,"ruleset_name":"Normal","house":111,"market_key":"us:house:111","export_last_modified":"2026-12-14T19:29:51Z","fetched_at":"2026-12-14T21:40:00Z","snapshot_sha256":"{sha}","snapshot_bytes":300,"entry_count":3,"distinct_item_ids":2,"http_status":200,"locale":"en_US"}}"#,
            sha = MARKET_FIXTURE_SHA
        )
    }

    #[test]
    fn the_market_reader_answers_with_stamp_api_tier_api_and_the_meta_age() {
        let (meta_path, snap_path) = write_market_pair(
            "happy",
            &market_fixture_meta(),
            MARKET_FIXTURE_SNAPSHOT,
        );
        let snapshot = MarketSnapshot::open(&meta_path, &snap_path).unwrap();
        assert_eq!(snapshot.meta().market_key(), "us:house:111");
        assert_eq!(snapshot.meta().house(), 111);
        assert_eq!(snapshot.meta().ruleset(), 2);
        assert_eq!(snapshot.meta().export_last_modified(), "2026-12-14T19:29:51Z");
        assert_eq!(snapshot.quotes().len(), 3);
        // Item 29741 appears twice: the reader never collapses entries —
        // the per-item market value is a product decision, not a formula
        // this type may preempt.
        let item_29741: Vec<_> = snapshot
            .quotes()
            .iter()
            .filter(|q| q.item_id() == 29741)
            .collect();
        assert_eq!(item_29741.len(), 2);
        for quote in &item_29741 {
            match quote.unit_price() {
                Field::Answered { stamp, built_at, tier, .. } => {
                    assert!(matches!(stamp, Stamp::Api { host, path, namespace, house, export_last_modified, snapshot_sha256 }
                        if host == "us.api.blizzard.com"
                            && path == "/data/wow/ruleset/2/auctions/111/commodities"
                            && namespace == "dynamic-forever-us"
                            && *house == 111
                            && export_last_modified == "2026-12-14T19:29:51Z"
                            && snapshot_sha256 == MARKET_FIXTURE_SHA));
                    assert_eq!(built_at.0, "2026-12-14T21:40:00Z");
                    assert_eq!(*tier, Tier::Api);
                }
                _ => panic!("a snapshot entry rendered as an absence"),
            }
            assert!(quote.time_left().answered().is_some());
        }
        std::fs::remove_file(&meta_path).ok();
        std::fs::remove_file(&snap_path).ok();
    }

    #[test]
    fn the_market_reader_refuses_by_name() {
        // The empty-house shape: an object WITHOUT the auctions key. This
        // pin keys a non-empty house, so the absence is drift, never an
        // empty market — and never an empty list that would render as zero.
        let (_, snap_path) = write_market_pair(
            "empty",
            &market_fixture_meta(),
            r#"{"_links":{}}"#,
        );
        let (meta_path, _) = write_market_pair("empty-meta", &market_fixture_meta(), "");
        match MarketSnapshot::open(&meta_path, &snap_path) {
            Err(ReadError::MarketSnapshotShape { detail }) => {
                assert_eq!(detail, "the auctions key is absent")
            }
            other => panic!("an empty-house body passed: {other:?}"),
        }

        // The trap: a market_key that does not match the pin's own
        // (region, house) — the house id selects the book.
        let mismatched = market_fixture_meta().replace("us:house:111", "eu:house:111");
        let (meta_path, snap_path) =
            write_market_pair("keymismatch", &mismatched, MARKET_FIXTURE_SNAPSHOT);
        match MarketSnapshot::open(&meta_path, &snap_path) {
            Err(ReadError::MarketHouseKeyMismatch { expected, found }) => {
                assert_eq!(expected, "us:house:111");
                assert_eq!(found, "eu:house:111");
            }
            other => panic!("a mismatched market key passed: {other:?}"),
        }

        // Count drift: the meta declares what the bytes must hold.
        let drifted = market_fixture_meta().replace("\"entry_count\":3", "\"entry_count\":4");
        let (meta_path, snap_path) = write_market_pair("drift", &drifted, MARKET_FIXTURE_SNAPSHOT);
        match MarketSnapshot::open(&meta_path, &snap_path) {
            Err(ReadError::MarketCountDrift { what, declared, found }) => {
                assert_eq!(what, "entry_count");
                assert_eq!(declared, 4);
                assert_eq!(found, 3);
            }
            other => panic!("count drift passed: {other:?}"),
        }

        // A sha256 that is not 64 hex characters is not a pin.
        let forged = market_fixture_meta().replace(MARKET_FIXTURE_SHA, &"z".repeat(64));
        let (meta_path, snap_path) = write_market_pair("forgedsha", &forged, MARKET_FIXTURE_SNAPSHOT);
        assert!(matches!(
            MarketSnapshot::open(&meta_path, &snap_path),
            Err(ReadError::MarketMetaMalformed { key: "snapshot_sha256", .. })
        ));

        // A meta whose fetched_at is empty is a stamp that says nothing.
        let ageless = market_fixture_meta().replace(
            "\"fetched_at\":\"2026-12-14T21:40:00Z\"",
            "\"fetched_at\":\"\"",
        );
        let (meta_path, snap_path) = write_market_pair("ageless", &ageless, MARKET_FIXTURE_SNAPSHOT);
        assert!(matches!(
            MarketSnapshot::open(&meta_path, &snap_path),
            Err(ReadError::MarketMetaMalformed { key: "fetched_at", .. })
        ));

        // A meta naming any other source is the tier lying about provenance.
        let mislabelled = market_fixture_meta().replace(
            "Blizzard Battle.net Game Data API",
            "Some Crawler",
        );
        let (meta_path, snap_path) = write_market_pair("source", &mislabelled, MARKET_FIXTURE_SNAPSHOT);
        assert!(matches!(
            MarketSnapshot::open(&meta_path, &snap_path),
            Err(ReadError::MarketMetaMalformed { key: "source", .. })
        ));

        for tag in ["empty", "empty-meta", "keymismatch", "drift", "forgedsha", "ageless", "source"] {
            std::fs::remove_file(std::env::temp_dir().join(format!("notthott-market-{tag}-meta.json"))).ok();
            std::fs::remove_file(std::env::temp_dir().join(format!("notthott-market-{tag}-snapshot.json"))).ok();
        }
    }

    #[test]
    fn item_quality_reports_the_models_tier_and_its_absence() {
        // The accessor a cross-page mention calls when it holds only an id.
        // Its two answers must stay distinct: the model's tier, and no tier.
        // A NULL quality and a missing row both read as None — an absence is
        // not a tier, and neither is a guess. The Artifact row is the tier
        // the pre-existing six-value lookups could not colour at all.
        let path = std::env::temp_dir().join("notthott-quality-model.db");
        std::fs::remove_file(&path).ok();
        {
            let conn = Connection::open(&path).expect("create fixture model");
            let columns: Vec<String> = R_ITEMS_COLUMNS
                .iter()
                .skip(1)
                .map(|column| {
                    // The one column the accessor reads as an integer: a
                    // TEXT-affinity declaration would store `5` as text and
                    // the typed read would refuse it.
                    let affinity = if *column == "quality_id" { "INTEGER" } else { "TEXT" };
                    format!("{column} {affinity}")
                })
                .collect();
            conn.execute_batch(&format!(
                "CREATE TABLE read_model_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
                 CREATE TABLE r_items (id INTEGER PRIMARY KEY, {});
                 INSERT INTO read_model_meta (key, value) VALUES
                   ('schema_version', '3'), ('built_at', '2026-12-17T00:00:00Z'),
                   ('durability_sha256', '{}'), ('durability_licence', 'fixture'),
                   ('durability_upstream', 'fixture'), ('build', '1.60.1.71427');
                 INSERT INTO r_items (id, name, quality, quality_id) VALUES
                   (1, 'Thunderfury, Blessed Blade of the Windseeker', 'Legendary', 5),
                   (2, 'Unqualified Item', NULL, NULL),
                   (3, 'Sulfuras, Hand of Ragnaros', 'Artifact', 6);",
                columns.join(", "),
                "0".repeat(64),
            ))
            .expect("seed fixture model");
        }
        let model = ReadModel::open(&path).expect("the fixture model opens");
        assert_eq!(model.item_quality(1).unwrap(), Some(5));
        assert_eq!(model.item_quality(3).unwrap(), Some(6));
        assert_eq!(model.item_quality(2).unwrap(), None);
        assert_eq!(model.item_quality(404).unwrap(), None);
        std::fs::remove_file(&path).ok();
    }
}
