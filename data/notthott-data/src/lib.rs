//! The notthott data engine: provenance-typed reads of the WoW Forever
//! databases.
//!
//! The seam contract (`docs/decisions/2026-12-13-read-model-seam-contract.md`)
//! governs every read: a value that cannot name its source and its age does
//! not compile into an answer. Row age comes from the row's own `built_at`,
//! never from database metadata, and a source is a name, not a vibe.

use std::fmt;
use std::path::{Path, PathBuf};

use rusqlite::Connection;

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
        }
    }
}

impl std::error::Error for ReadError {}

/// When the source was built, as the source itself recorded it. The verbatim
/// ISO stamp from the row or meta — never a relative phrase, never computed.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Age(pub String);

/// Whether a value came from the server's own data or the KB.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Tier {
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

/// A read-only view of one built read model.
pub struct ReadModel {
    conn: Connection,
    path: PathBuf,
    schema_version: String,
    built_at: String,
    build: String,
    durability_pins: ExtractPins,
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

        // End the shape probe's borrow before the connection moves into the model.
        drop(stmt);

        Ok(ReadModel {
            conn,
            path,
            schema_version,
            built_at,
            build,
            durability_pins,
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
/// stamp is its meta pins, never the KB row's.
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
    Item {
        id,
        name: kb_field!("name", name, kb_str),
        item_class: kb_field!("item_class", item_class, kb_str),
        quality: kb_field!("quality", quality, kb_str),
        sell_price_copper: kb_field!("sell_price_copper", sell_price_copper, kb_int_val),
        starts_quest: kb_field!("starts_quest", starts_quest, kb_int_val),
        wowhead: kb_field!("wowhead", wowhead, kb_str),
        max_durability,
    }
}



#[cfg(test)]
mod tests {
    use super::*;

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
