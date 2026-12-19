//! renders.rs — the read side: which baked model render a detail page shows.
//!
//! The render is generated, not drawn at request time: a host-local bake
//! (`wow-sync/router/scripts/asset_renders.py`) resolves an entity's model,
//! draws it once with the shipped rasteriser and leaves the PNG in
//! `wow-sync/databases/asset-renders/<kind>/<entity-id>.png`, with a copy in
//! the served root as `renders/<kind>/<entity-id>.png`. This module makes no
//! choice of its own and carries no default:
//!
//! * an entity with a baked render gets `<img src=\"/renders/<kind>/<id>.png\">`;
//! * an entity with no baked render gets a named absence — a sentence derived
//!   from the resolver's terminal reason, never a placeholder image, never a
//!   broken `<img>`, and never a fabricated model. A build with no bake report
//!   has NO terminal reason, so it names that missing source instead of
//!   guessing that the client records no model;
//! * a build over a checkout whose cache is absent is byte-identical to the
//!   committed goldens, which is the same contract `avatars.rs` keeps.
//!
//! Keying is by entity id, not by display id: a page knows the item or NPC it
//! is about, and the bake resolves that id's chain itself. Two entities that
//! share a display therefore carry byte-identical PNGs, which the bake's
//! determinism makes a rebuild-diff rather than a judgement call.
//! `NOTTHOTT_RENDERS` repoints the reader at a throwaway cache so a gate can
//! prove the absence; the writer never honours it.

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};
use std::sync::OnceLock;

/// The gitignored render cache, relative to this crate (`site/render`).
const CACHE_REL: &str = "../../wow-sync/databases/asset-renders";
/// The copy a bake leaves inside the served root (`site/dist`).
const SERVED_REL: &str = "../../site/dist/renders";
/// The bake's run report, relative to this crate (`site/render`): the
/// resolver's terminal reason (`why`) for every refused entity lives here.
const REPORT_REL: &str = "../../wow-sync/router/data/asset-renders.json";
/// The size the bake writes, in pixels (square).
pub const SIZE: u32 = 320;

/// Which register a page is asking about. The kind is half the key: the same
/// number is an item and an NPC in this domain.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Kind {
    Item,
    Npc,
}

/// The resolver's terminal reason: why a bake produced no PNG for an entity.
///
/// This is the read side's classification of the bake report's `why` — the
/// `BakeError`'s own words, carried as data, never guessed from the entity id
/// or from the fact that the cache is cold. Three no-model shapes are distinct
/// facts and each carries its own wording: no row in the baked asset table
/// (the pinned subset), no row in the client's `Creature` table (the full
/// decrypted export), and a row whose model file could not be bound or drawn
/// in this build. Only `NoAppearance` (no appearance / creature-display row
/// exists) may say "the client records no model": a chain that resolved but
/// could not be textured, or whose bytes could not be fetched, has its own
/// honest wording, so the page cannot blame the client for a model it does
/// record. `NoWorldModel` is the display-row-exists / no-`ModelResourcesID_0`
/// case: the client may carry an icon, but there is no world model, so the
/// page names that instead of blaming the client. `NoCreatureRow` names a
/// no-row-in-the-client-table gap: the full decrypted `Creature` export (189
/// rows, sha256 `545d7964…`) has no row naming this NPC, so the page names
/// that table rather than claim the client records no model.
/// `NoAppearanceRow` names a missing appearance row and
/// `BlankModel` a zero-coverage model; neither blames the client.
/// `Unknown` is the absence of a terminal reason —
/// no bake report for this entity — and names the missing source rather than
/// turning that ignorance into a claim about the client.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Reason {
    /// No appearance / creature-display row exists: the client records no model.
    NoAppearance,
    /// The client's own `Creature` table has no row naming this NPC: the full
    /// decrypted export (189 rows) does not carry the entity. A measured
    /// client-data fact, not a claim that the client records no model for it
    /// and not an encrypted or zero-filled residue.
    NoCreatureRow,
    /// The display / creature-display row exists but carries no
    /// `ModelResourcesID_0`, so there is no world model to draw. The client
    /// may still record an icon for the item; the page must not blame the
    /// client for a model it does record, and must not claim a world model
    /// it does not have.
    NoWorldModel,
    /// The display row exists but the item/creature appearance row is
    /// missing (or no appearance matches the display id). The client may
    /// still record an icon; the page must name the missing row rather
    /// than blame the client for a model it does record.
    NoAppearanceRow,
    /// The model chain resolved but the model is blank (zero opaque
    /// coverage), so the bake refused to publish it. The client may still
    /// record an icon; the page must name the blank model, not the client.
    BlankModel,
    /// A model chain resolved but the bake refused an untextured / no-material
    /// object rather than ship a silhouette.
    TextureRefusal,
    /// The chain resolved but its model bytes could not be fetched or drawn.
    MissingBytes,
    /// No bake report names a terminal reason for this entity. The build has
    /// no source for any claim about what the client does or does not record.
    Unknown,
}

impl Reason {
    /// Classify the resolver's terminal reason (`why`) by explicit markers in
    /// its own words. Deterministic, no model in the loop: the same `why`
    /// always maps to the same reason. Three no-model shapes stay distinct:
    /// no row in the baked asset table (the pinned subset), no row in the
    /// client's `Creature` table (the full decrypted export), and a row whose
    /// model file could not be bound or drawn in this build. A "no Creature
    /// row" why names the client-table case; only a bare "no appearance /
    /// creature-display row" why earns "the client records no model".
    pub fn from_why(why: &str) -> Reason {
        let w = why.to_ascii_lowercase();
        // Texture refusals: the object resolved but a sampled slot had no
        // material bound, or the material/texture rows cannot be served.
        const TEXTURE: &[&str] = &[
            "no material bound", "untextured", "no texture", "silhouette",
            "texturefiledata", "materialresourcesid", "texturevariation",
            "no material", "texture slot",
        ];
        if TEXTURE.iter().any(|marker| w.contains(marker)) {
            return Reason::TextureRefusal;
        }
        // Missing bytes: the chain resolved but a file, fetch or draw could
        // not deliver the model's bytes in this build.
        const BYTES: &[&str] = &[
            "no bytes", "cannot read", "failed", "no renderer", "no summary",
            "did not render", "no filedataids", "sfid", "no filedata",
            "wrote no bytes", "modelfiledata", "creaturemodeldata",
            "no model file", "empty", "non-integer", "no column", "column",
            "no .csv", ".csv under",
        ];
        if BYTES.iter().any(|marker| w.contains(marker)) {
            return Reason::MissingBytes;
        }
        // The display row exists but names no world model: a distinct
        // refusal from a missing display row. The client can carry an icon
        // for such an item, so this must not print the client-has-no-model
        // sentence (3,789 corpus entries are this shape).
        const WORLD_MODEL: &[&str] = &[
            "no modelresourcesid", "no world model", "no model resources",
        ];
        if WORLD_MODEL.iter().any(|marker| w.contains(marker)) {
            return Reason::NoWorldModel;
        }
        // The client's full `Creature` table (189 rows, decrypted export
        // sha256 545d7964...) has no row naming this NPC: a measured
        // client-data fact, never "encrypted" or "zero-filled". The bake
        // records the miss either as "no Creature row names NPC N" or as an
        // explicit scoped-extract miss ("no row in extract"); both name the
        // same table and never claim the client records no model. The
        // authoritative classification counts 15,123 such ids of 15,314
        // (join-diagnostic.json, t_92ce5fb6).
        const CREATURE_ROW: &[&str] = &["no creature row", "no row in extract"];
        if CREATURE_ROW.iter().any(|marker| w.contains(marker)) {
            return Reason::NoCreatureRow;
        }
        // The display row exists but the appearance row is missing, or the
        // model resolved to a blank/zero-coverage model. Both are resolver
        // refusals that must not print the client-has-no-model sentence
        // (12,732 corpus pages carry a client icon and one of these whys).
        const APPEARANCE_ROW: &[&str] = &["appearance row", "itemappearance with a display id"];
        if APPEARANCE_ROW.iter().any(|marker| w.contains(marker)) {
            return Reason::NoAppearanceRow;
        }
        const BLANK_MODEL: &[&str] = &["blank model", "opaque pixels"];
        if BLANK_MODEL.iter().any(|marker| w.contains(marker)) {
            return Reason::BlankModel;
        }
        Reason::NoAppearance
    }
}

/// The reason a built page's absence must name, keyed by `kind/id`.
///
/// Loaded once from the bake's run report. A checkout with no bake (CI, the
/// fixture build, a cold corpus) has no report and therefore no terminal
/// reason for any entity: every cold page is `Unknown`, an honest refusal that
/// names the missing baked render and report rather than claiming the client
/// records no model. When a report exists, only its `refused` entities carry a
/// reason; a rendered entity has a PNG and never needs one.
pub struct Reasons {
    /// The resolver's terminal reason and the report's own words for it.
    /// The words are kept because a refusal that names the chosen
    /// display/model must print those ids; the fixed sentence is the fallback
    /// for a why that names no ids (or carries a host path, which is never
    /// quoted).
    by_key: BTreeMap<String, (Reason, String)>,
}

/// The bake report the renderer classified from, for the build to ship.
///
/// The build copies this exact file into the tree it builds and records its
/// sha256: the pages name the resolver's terminal reason, and a reader must
/// be able to resolve it. A cold build (no report at `report_path()`) has no
/// source, ships none, and every page carries the honest `Unknown` sentence.
/// The sha is captured when the report is loaded, so the copy cannot drift
/// from the report the pages were rendered from; the build re-hashes the
/// copied bytes and refuses if they differ.
pub struct ReportSource {
    pub path: PathBuf,
    pub sha256: String,
    pub entities: usize,
}

struct ReportBlob {
    reasons: Reasons,
    source: ReportSource,
}

static REPORT_BLOB: OnceLock<Option<ReportBlob>> = OnceLock::new();

fn load_report() -> Option<ReportBlob> {
    let path = report_path();
    let strict = report_is_strict();
    let bytes = match std::fs::read(&path) {
        Ok(bytes) => bytes,
        // A missing report is a normal cold tree (no reasons, nothing to ship).
        Err(_) => return None,
    };
    let sha256 = crate::sha256::sha256_hex(&bytes);
    let value: serde_json::Value = match serde_json::from_slice(&bytes) {
        Ok(value) => value,
        Err(e) => {
            refuse_or_empty(&path, &format!("renders report is not JSON: {e}"), strict);
            return None;
        }
    };
    let Some(entities) = value.get("entities").and_then(|v| v.as_object()) else {
        refuse_or_empty(&path, "renders report carries no entities object", strict);
        return None;
    };
    let mut by_key = BTreeMap::new();
    for (key, record) in entities {
        if record.get("state").and_then(|v| v.as_str()) != Some("refused") {
            continue;
        }
        let why = record.get("why").and_then(|v| v.as_str()).unwrap_or("");
        by_key.insert(key.clone(), (Reason::from_why(why), why.to_string()));
    }
    Some(ReportBlob {
        reasons: Reasons { by_key },
        source: ReportSource { path, sha256, entities: entities.len() },
    })
}

/// The report this process classified from, for the build to ship. `None`
/// on a cold tree (no report): there is no exact file to ship, and every
/// page carries the honest "no report naming why" sentence.
pub fn report_source() -> Option<&'static ReportSource> {
    REPORT_BLOB.get_or_init(load_report).as_ref().map(|blob| &blob.source)
}

impl Reasons {
    /// The terminal reason for one entity. With no report entry there is no
    /// resolver verdict to repeat: `Unknown`, never a claim about a model we
    /// cannot see. "The client records no model" is reserved for an explicit
    /// `NoAppearance` verdict carried by the bake's own report.
    pub fn get(&self, kind: Kind, id: &str) -> Reason {
        self.by_key
            .get(&format!("{}/{id}", kind.dir()))
            .map(|(reason, _)| *reason)
            .unwrap_or(Reason::Unknown)
    }

    /// The report's own `why` for one entity, when it has one. The page uses
    /// it only to expand a texture refusal that names the chosen
    /// display/model; it is never printed verbatim (host paths and forge
    /// errors live in some whys).
    pub fn why(&self, kind: Kind, id: &str) -> Option<&str> {
        self.by_key
            .get(&format!("{}/{id}", kind.dir()))
            .map(|(_, why)| why.as_str())
    }
}

/// The process-wide reasons: the report is read once, before any page is
/// written, so a broken provenance source fails early and by name. The same
/// blob carries the source the build ships, so the reasons and the shipped
/// report cannot come from two different reads.
pub fn reasons() -> &'static Reasons {
    static REASONS: OnceLock<&'static Reasons> = OnceLock::new();
    REASONS.get_or_init(|| match REPORT_BLOB.get_or_init(load_report) {
        Some(blob) => &blob.reasons,
        // Cold tree: one leaked empty map, so the return stays 'static.
        None => Box::leak(Box::new(Reasons { by_key: BTreeMap::new() })),
    })
}

impl Kind {
    pub fn dir(self) -> &'static str {
        match self {
            Kind::Item => "item",
            Kind::Npc => "npc",
        }
    }

    fn noun(self) -> &'static str {
        match self {
            Kind::Item => "item",
            Kind::Npc => "creature",
        }
    }

    /// The sentence an entity with no render earns, derived from the
    /// resolver's terminal reason. Three no-model shapes carry their own
    /// data-specific sentence: a missing row in the baked asset table, a
    /// missing row in the client's `Creature` table, and a row whose model
    /// file could not be bound or drawn in this build. Only `NoAppearance`
    /// names the client's missing appearance/creature-display row, and
    /// `Unknown` names the missing baked render and report. No arm guesses.
    pub fn absence(self, reason: Reason) -> &'static str {
        match (self, reason) {
            (Kind::Item, Reason::NoAppearance) => {
                "The client records no model for this item, so the page shows none."
            }
            (Kind::Npc, Reason::NoAppearance) => {
                "The client records no model for this creature, so the page shows none."
            }
            (Kind::Item, Reason::NoWorldModel) => {
                "This item has no world model, so the page shows none."
            }
            (Kind::Npc, Reason::NoWorldModel) => {
                "This creature has no world model, so the page shows none."
            }
            (Kind::Item, Reason::NoCreatureRow) => {
                // The marker is NPC-shaped: a Creature row cannot name an
                // item. If the report ever carries it for an item, the
                // build has no honest world-model sentence for that
                // combination, so it names the missing render rather than
                // guessing.
                "This build has no baked render for this item and no bake report naming why, so the page shows none."
            }
            (Kind::Npc, Reason::NoCreatureRow) => {
                "The client's Creature table has no row for this NPC, so the page shows none."
            }
            (Kind::Item, Reason::NoAppearanceRow) => {
                "This item has no appearance row, so the page shows none."
            }
            (Kind::Npc, Reason::NoAppearanceRow) => {
                "This creature has no appearance row, so the page shows none."
            }
            (Kind::Item, Reason::BlankModel) => {
                "This item's model is blank, so the bake refused to draw it and the page shows none."
            }
            (Kind::Npc, Reason::BlankModel) => {
                "This creature's model is blank, so the bake refused to draw it and the page shows none."
            }
            (Kind::Item, Reason::TextureRefusal) => {
                "The client records a model for this item, but its textures could not all be bound, so the bake refused to draw it and the page shows none."
            }
            (Kind::Npc, Reason::TextureRefusal) => {
                "The client records a model for this creature, but its textures could not all be bound, so the bake refused to draw it and the page shows none."
            }
            (Kind::Item, Reason::MissingBytes) => {
                "The client records a model for this item, but its model bytes could not be fetched or drawn in this build, so the page shows none."
            }
            (Kind::Npc, Reason::MissingBytes) => {
                "The client records a model for this creature, but its model bytes could not be fetched or drawn in this build, so the page shows none."
            }
            (Kind::Item, Reason::Unknown) => {
                "This build has no baked render for this item and no bake report naming why, so the page shows none."
            }
            (Kind::Npc, Reason::Unknown) => {
                "This build has no baked render for this creature and no bake report naming why, so the page shows none."
            }
        }
    }
}

pub fn cache_dir() -> PathBuf {
    if let Some(dir) = std::env::var_os("NOTTHOTT_RENDERS") {
        if !dir.is_empty() {
            return PathBuf::from(dir);
        }
    }
    Path::new(env!("CARGO_MANIFEST_DIR")).join(CACHE_REL)
}

pub fn served_dir() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join(SERVED_REL)
}

/// The bake's run report. An explicit `NOTTHOTT_RENDER_REPORT` wins; then a
/// report beside a repointed cache (`NOTTHOTT_RENDERS=<dir>` leaves the report
/// at `<dir>/../report.json`, the bake's own layout); else the fixed host path
/// the bake writes by default.
pub fn report_path() -> PathBuf {
    if let Some(path) = std::env::var_os("NOTTHOTT_RENDER_REPORT") {
        if !path.is_empty() {
            return PathBuf::from(path);
        }
    }
    if let Some(dir) = std::env::var_os("NOTTHOTT_RENDERS") {
        if !dir.is_empty() {
            return PathBuf::from(dir)
                .parent()
                .unwrap_or(Path::new("."))
                .join("report.json");
        }
    }
    Path::new(env!("CARGO_MANIFEST_DIR")).join(REPORT_REL)
}

/// Whether the report at `report_path()` is authoritative. An explicitly
/// named report, or the default host report (no cache override), is strict;
/// a report merely discovered beside a repointed cache is best-effort.
fn report_is_strict() -> bool {
    if std::env::var_os("NOTTHOTT_RENDER_REPORT")
        .map(|v| !v.is_empty())
        .unwrap_or(false)
    {
        return true;
    }
    // Strict when NOTTHOTT_RENDERS is unset or empty (the default host path).
    std::env::var_os("NOTTHOTT_RENDERS")
        .map(|v| v.is_empty())
        .unwrap_or(true)
}

/// A broken authoritative report refuses the build by name; a broken
/// best-effort one is ignored (with a named warning) so an unrelated file
/// beside a repointed cache cannot stop a render.
fn refuse_or_empty(path: &Path, detail: &str, strict: bool) -> Reasons {
    if strict {
        eprintln!("NOTTHOTT-SITE FAIL: {}: {detail}", path.display());
        std::process::exit(1);
    }
    eprintln!("NOTTHOTT-SITE WARN: {} {detail}; no terminal reasons loaded", path.display());
    Reasons { by_key: BTreeMap::new() }
}

/// An entity id is digits: the bake writes `<digits>.png` and nothing else, so
/// a path-shaped id is not an id this reader will look up.
fn is_entity_id(id: &str) -> bool {
    !id.is_empty() && id.bytes().all(|b| b.is_ascii_digit())
}

fn has_png_in(root: &Path, kind: Kind, id: &str) -> bool {
    png_in(root, kind, id).is_some()
}

/// The file a page's render is drawn from: the bake's cache first, then the
/// copy it published into the served tree. `None` when neither holds a
/// non-empty file for this kind/id — the one definition of "this entity has a
/// render", so the warm check and a build that ships the bytes cannot drift.
pub fn png_in(root: &Path, kind: Kind, id: &str) -> Option<PathBuf> {
    if !is_entity_id(id) {
        return None;
    }
    let path = root.join(kind.dir()).join(format!("{id}.png"));
    match path.metadata() {
        Ok(m) if m.is_file() && m.len() > 0 => Some(path),
        _ => None,
    }
}

/// [`png_in`] over the two real roots: the cache the bake writes, then the
/// served copy a `--serve` run leaves beside the site.
pub fn source(kind: Kind, id: &str) -> Option<PathBuf> {
    png_in(&cache_dir(), kind, id).or_else(|| png_in(&served_dir(), kind, id))
}

pub fn has(kind: Kind, id: &str) -> bool {
    source(kind, id).is_some()
}

pub fn src_for(kind: Kind, id: &str) -> String {
    format!("/renders/{}/{id}.png", kind.dir())
}

/// Escape the characters that would end an HTML attribute.
///
/// The alt text is the entity's own name out of the read model, so it is data:
/// a name with a quote or an ampersand in it must not close the attribute or
/// open an entity. The id and the src path are digits by `is_entity_id`, and
/// the absence sentence is one of the component's fixed sentences; only the
/// name is unescaped data.
fn escape_attr(s: &str) -> String {
    let mut out = String::with_capacity(s.len());
    for ch in s.chars() {
        match ch {
            '&' => out.push_str("&amp;"),
            '<' => out.push_str("&lt;"),
            '>' => out.push_str("&gt;"),
            '"' => out.push_str("&quot;"),
            '\'' => out.push_str("&#39;"),
            _ => out.push(ch),
        }
    }
    out
}

/// The render block for one entity, cache-first: the `<figure>` a detail page
/// drops in, or the named absence derived from the resolver's terminal reason.
/// `alt` is the entity's own name, so the image reads as what it is to anyone
/// who cannot see it.
pub fn figure_in(root: &Path, kind: Kind, id: &str, alt: &str, reason: Reason) -> String {
    figure_in_why(root, kind, id, alt, reason, None)
}

/// The same block with the report's own `why` for the entity, so a texture
/// refusal that names the chosen display/model can print those ids. A why
/// that names no ids, or carries a host path or forge error, keeps the fixed
/// terminal-reason sentence.
pub fn figure_in_why(
    root: &Path,
    kind: Kind,
    id: &str,
    alt: &str,
    reason: Reason,
    why: Option<&str>,
) -> String {
    if has_png_in(root, kind, id) {
        let src = src_for(kind, id);
        let alt = escape_attr(alt);
        format!(
            r#"<figure class="render"><img class="render-img" src="{src}" alt="{alt} model" width="{SIZE}" height="{SIZE}" loading="lazy" decoding="async"></figure>"#
        )
    } else {
        format!(
            r#"<p class="render render-none" data-render="absent">{}</p>"#,
            named_absence(kind, id, reason, why)
        )
    }
}

/// The sentence for a refused entity. A texture refusal whose report why
/// names this exact entity as `display N, model M` leads with those ids;
/// every other reason keeps the fixed terminal-reason sentence. The why is
/// parsed, never interpolated wholesale, so a host path or forge error in
/// another entry cannot reach a page.
fn named_absence(kind: Kind, id: &str, reason: Reason, why: Option<&str>) -> String {
    if reason == Reason::TextureRefusal {
        if let Some(why) = why {
            if let Some((display, model)) = named_ids(kind, id, why) {
                return format!(
                    "The client records a model for this {} (display {display}, model {model}), but its textures could not all be bound, so the bake refused to draw it and the page shows none.",
                    kind.noun()
                );
            }
        }
    }
    kind.absence(reason).to_string()
}

/// The chosen display/model when the report's why names this exact entity in
/// the resolver's `<kind>/<id> (display D, model M)` form. The id is
/// anchored so a why for another entity cannot be misread; both ids must be
/// digits.
fn named_ids(kind: Kind, id: &str, why: &str) -> Option<(u32, u32)> {
    let rest = why.strip_prefix(&format!("{}/{id} (display ", kind.dir()))?;
    let (display, rest) = rest.split_once(", model ")?;
    let model = rest.split_once(')')?.0;
    if !display.bytes().all(|b| b.is_ascii_digit()) || !model.bytes().all(|b| b.is_ascii_digit()) {
        return None;
    }
    Some((display.parse().ok()?, model.parse().ok()?))
}

pub fn figure(kind: Kind, id: &str, alt: &str) -> String {
    let reasons = reasons();
    figure_in_why(&cache_dir(), kind, id, alt, reasons.get(kind, id), reasons.why(kind, id))
}

/// The `src` of every model figure one rendered page names, in document
/// order. Only the component's `<figure class="render">` arm is read: a bare
/// `/renders/` string in prose is not a figure. This is the parser half of
/// the build-time served-bytes assertion below.
pub fn render_figure_srcs(html: &str) -> Vec<String> {
    let mut out = Vec::new();
    for segment in html.split("<figure class=\"render\">").skip(1) {
        let tag = segment.split('>').next().unwrap_or("");
        if let Some(at) = tag.find("src=\"") {
            let rest = &tag[at + 5..];
            if let Some(end) = rest.find('"') {
                out.push(rest[..end].to_string());
            }
        }
    }
    out
}

/// Build-time assertion core, for BOTH kinds: every figure `src` a rendered
/// page names must resolve to a non-empty file inside `tree`. Returns the
/// problems by name; the caller refuses the build when any exist. Both the
/// item and NPC page directories are walked, so a figure a build draws but
/// does not copy (a 404 on the fresh tree) is caught regardless of kind.
pub fn missing_render_figures(tree: &Path) -> Vec<String> {
    let mut problems = Vec::new();
    for kind in [Kind::Item, Kind::Npc] {
        let dir = tree.join(kind.dir());
        let Ok(entries) = std::fs::read_dir(&dir) else {
            continue;
        };
        for entry in entries.flatten() {
            let page = entry.path().join("index.html");
            let Ok(html) = std::fs::read_to_string(&page) else {
                continue;
            };
            for src in render_figure_srcs(&html) {
                // Anchored shape: /renders/<item|npc>/<digits>.png. A figure
                // naming anything else is off-tree and refused too, so the
                // assertion cannot be walked around by a path-shaped src.
                let valid = src
                    .strip_prefix("/renders/")
                    .and_then(|rest| rest.strip_suffix(".png"))
                    .and_then(|rest| rest.split_once('/'))
                    .map(|(k, id)| {
                        (k == "item" || k == "npc")
                            && !id.is_empty()
                            && id.bytes().all(|b| b.is_ascii_digit())
                    })
                    .unwrap_or(false);
                if !valid {
                    problems.push(format!(
                        "{} names a figure src {src:?} that is not an in-tree render path",
                        page.display()
                    ));
                    continue;
                }
                let rel = src.trim_start_matches('/');
                let file = tree.join(rel);
                let ok = std::fs::metadata(&file)
                    .map(|m| m.is_file() && m.len() > 0)
                    .unwrap_or(false);
                if !ok {
                    problems.push(format!(
                        "{} names {src} but the tree carries no non-empty {rel}",
                        page.display()
                    ));
                }
            }
        }
    }
    problems
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::atomic::{AtomicU32, Ordering};

    fn temp_dir(tag: &str) -> PathBuf {
        static N: AtomicU32 = AtomicU32::new(0);
        let n = N.fetch_add(1, Ordering::Relaxed);
        let dir = std::env::temp_dir()
            .join(format!("notthott-renders-{tag}-{}-{n}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    /// An explicit bake-report verdict of "no appearance / creature-display
    /// row" — the ONLY reason that may say the client records no model.
    fn no_reason() -> Reason {
        Reason::NoAppearance
    }

    /// A cold tree: no bake report, so no terminal reason for any entity.
    fn no_report() -> Reason {
        Reason::Unknown
    }

    #[test]
    fn warm_cache_draws_the_render() {
        let dir = temp_dir("warm");
        std::fs::create_dir_all(dir.join("item")).unwrap();
        std::fs::write(dir.join("item/25.png"), b"\x89PNG\r\n\x1a\n").unwrap();
        let html = figure_in(&dir, Kind::Item, "25", "Worn Shortsword", no_reason());
        assert!(html.contains(r#"src="/renders/item/25.png""#), "{html}");
        assert!(html.contains(r#"alt="Worn Shortsword model""#), "{html}");
        assert!(!html.contains("render-none"), "{html}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn a_name_with_markup_cannot_leave_the_attribute() {
        let dir = temp_dir("escape");
        std::fs::create_dir_all(dir.join("item")).unwrap();
        std::fs::write(dir.join("item/25.png"), b"png").unwrap();
        let html = figure_in(&dir, Kind::Item, "25", r#"Sword "of" A&B <C>"#, no_reason());
        assert!(html.contains(r#"alt="Sword &quot;of&quot; A&amp;B &lt;C&gt; model""#),
                "{html}");
        assert!(!html.contains(r#"<C>"#), "{html}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn cold_cache_draws_the_named_absence() {
        let dir = temp_dir("cold");
        let html = figure_in(&dir, Kind::Item, "25", "Worn Shortsword", no_reason());
        assert!(html.contains("render-none"), "{html}");
        assert!(html.contains(Kind::Item.absence(Reason::NoAppearance)), "{html}");
        assert!(!html.contains("<img"), "{html}");
        let npc = figure_in(&dir, Kind::Npc, "2671", "Mechanical Squirrel", no_reason());
        assert!(npc.contains(Kind::Npc.absence(Reason::NoAppearance)), "{npc}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn the_kind_is_half_the_key() {
        let dir = temp_dir("kind");
        std::fs::create_dir_all(dir.join("npc")).unwrap();
        std::fs::write(dir.join("npc/25.png"), b"png").unwrap();
        assert!(figure_in(&dir, Kind::Npc, "25", "x", no_reason()).contains("<img"));
        assert!(figure_in(&dir, Kind::Item, "25", "x", no_reason()).contains("render-none"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn a_named_texture_refusal_leads_with_the_chosen_ids() {
        let dir = temp_dir("named");
        let why = "npc/61544 (display 13069, model 124640) resolves to a model with no texture — refusing to draw a silhouette";
        let html = figure_in_why(
            &dir,
            Kind::Npc,
            "61544",
            "Orphan Spell Visual Invisible Holder",
            Reason::TextureRefusal,
            Some(why),
        );
        assert!(html.contains("(display 13069, model 124640)"), "{html}");
        assert!(html.contains("textures could not all be bound"), "{html}");
        assert!(!html.contains("npc/61544"), "{html}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn an_unnamed_texture_refusal_keeps_the_fixed_sentence() {
        let dir = temp_dir("unnamed");
        let why = "npc/1 samples texture slot(s) [1] with no material bound — refusing to serve an untextured model";
        let html = figure_in_why(
            &dir,
            Kind::Npc,
            "1",
            "x",
            Reason::TextureRefusal,
            Some(why),
        );
        assert_eq!(
            html,
            format!(
                "<p class=\"render render-none\" data-render=\"absent\">{}</p>",
                Kind::Npc.absence(Reason::TextureRefusal)
            )
        );
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn a_why_for_another_entity_is_not_misread() {
        let dir = temp_dir("anchor");
        let why = "npc/61544 (display 13069, model 124640) resolves to a model with no texture — refusing to draw a silhouette";
        let html = figure_in_why(&dir, Kind::Npc, "270313", "x", Reason::TextureRefusal, Some(why));
        assert_eq!(
            html,
            format!(
                "<p class=\"render render-none\" data-render=\"absent\">{}</p>",
                Kind::Npc.absence(Reason::TextureRefusal)
            )
        );
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn a_host_path_why_is_never_quoted() {
        let dir = temp_dir("path");
        let why = "render_batch failed (exit 1): {\"out\":\"/home/ian/.hermes/workspace/item-22514.png\"}";
        let html = figure_in_why(
            &dir,
            Kind::Item,
            "22514",
            "x",
            Reason::MissingBytes,
            Some(why),
        );
        assert!(!html.contains("/home/"), "{html}");
        assert!(html.contains(Kind::Item.absence(Reason::MissingBytes)), "{html}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn an_empty_png_is_not_a_render() {
        let dir = temp_dir("empty");
        std::fs::create_dir_all(dir.join("item")).unwrap();
        std::fs::write(dir.join("item/25.png"), b"").unwrap();
        assert!(!has_png_in(&dir, Kind::Item, "25"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn a_path_shaped_id_is_not_served() {
        let dir = temp_dir("bad");
        std::fs::create_dir_all(dir.join("item")).unwrap();
        std::fs::write(dir.join("item/../evil.png"), b"png").unwrap();
        assert!(!has_png_in(&dir, Kind::Item, "../evil"));
        assert!(!has_png_in(&dir, Kind::Item, ""));
        assert!(!has_png_in(&dir, Kind::Item, "25?x=1"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn the_override_repoints_the_reader() {
        // One test, not two: the process env is shared across cargo's test
        // threads, and a second env test here would race this one.
        let dir = temp_dir("override");
        std::env::set_var("NOTTHOTT_RENDERS", &dir);
        assert_eq!(cache_dir(), dir);
        std::env::set_var("NOTTHOTT_RENDERS", "");
        assert_eq!(
            cache_dir(),
            Path::new(env!("CARGO_MANIFEST_DIR")).join(CACHE_REL)
        );
        std::env::remove_var("NOTTHOTT_RENDERS");
        println!("served root: {}", served_dir().display());
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn the_terminal_reason_classifies_the_bakes_own_words() {
        // The flagship D3 case (item 19019 / Thunderfury): the client records
        // a model, the bake refused its untextured object. Never NoAppearance.
        assert_eq!(
            Reason::from_why(
                "item/19019 samples texture slot(s) [1, 2, 3, 4] with no material bound — refusing to serve an untextured model"
            ),
            Reason::TextureRefusal
        );
        assert_eq!(
            Reason::from_why("item/21331 resolves to a model with no texture — refusing to draw a silhouette"),
            Reason::TextureRefusal
        );
        assert_eq!(Reason::from_why("item/17182 rendered no bytes"), Reason::MissingBytes);
        assert_eq!(
            Reason::from_why("no ModelFileData row for ModelResourcesID 16810 (display 1542)"),
            Reason::MissingBytes
        );
        // A missing item appearance row is its own refusal: the client may
        // still record an icon, so the page names the missing row, not the
        // client. A missing creature-display row with no client evidence
        // keeps the client-has-no-model sentence.
        assert_eq!(
            Reason::from_why("no ItemModifiedAppearance row names item 999"),
            Reason::NoAppearanceRow
        );
        // A missing Creature row is a measured client-data fact, not an
        // encrypted residue: the full decrypted Creature table (189 rows,
        // sha256 545d7964...) has no row for 15,123 of the 15,314 overlay
        // ids (join-diagnostic.json, t_92ce5fb6). The page names that table,
        // must not blame the client for a model it does record, and must not
        // call those rows "encrypted" or "zero-filled".
        assert_eq!(Reason::from_why("no Creature row names NPC 9999"),
                   Reason::NoCreatureRow);
        // The measured miss the scoped client lookup records names the same
        // client-table gap, not a second reason.
        assert_eq!(Reason::from_why("no row in extract for NPC 448"),
                   Reason::NoCreatureRow);
        assert_eq!(
            Kind::Npc.absence(Reason::NoCreatureRow),
            "The client's Creature table has no row for this NPC, so the page shows none."
        );
        assert!(!Kind::Npc.absence(Reason::NoCreatureRow)
                    .to_ascii_lowercase()
                    .contains("client records no model"));
        let no_row = Kind::Npc.absence(Reason::NoCreatureRow).to_ascii_lowercase();
        assert!(!no_row.contains("encrypted"), "{no_row}");
        assert!(!no_row.contains("zero-filled"), "{no_row}");
        // The display row exists but names no world model: a distinct
        // refusal, and never the client-has-no-model sentence (3,789
        // corpus entries are this shape).
        assert_eq!(
            Reason::from_why(
                "display 6048 (item 38) carries no ModelResourcesID_0 — this item has no world model"
            ),
            Reason::NoWorldModel
        );
        // Missing appearance row / blank model: resolver refusals, never the
        // client-has-no-model sentence (12,732 corpus pages carry a client
        // icon and one of these whys).
        assert_eq!(
            Reason::from_why("no ItemModifiedAppearance row names item 41"),
            Reason::NoAppearanceRow
        );
        assert_eq!(
            Reason::from_why("item 41 names no ItemAppearance with a display id"),
            Reason::NoAppearanceRow
        );
        assert_eq!(
            Reason::from_why(
                "rendered 0/102400 opaque pixels (< 1% coverage) — refusing to publish a blank model"
            ),
            Reason::BlankModel
        );
    }

    #[test]
    fn a_refused_bake_never_prints_the_client_has_no_model_sentence() {
        // A page whose bake refused for a RESOLUTION reason must never blame
        // the client for a model it does record. Both refused classes, and
        // both kinds, are covered; the cold NoAppearance case is the control
        // that still says it.
        let dir = temp_dir("refused");
        let claim = "client records no model";
        for (kind, reason) in [
            (Kind::Item, Reason::TextureRefusal),
            (Kind::Item, Reason::MissingBytes),
            (Kind::Item, Reason::NoWorldModel),
            (Kind::Npc, Reason::TextureRefusal),
            (Kind::Npc, Reason::MissingBytes),
            (Kind::Npc, Reason::NoWorldModel),
            (Kind::Item, Reason::NoAppearanceRow),
            (Kind::Npc, Reason::NoAppearanceRow),
            (Kind::Item, Reason::BlankModel),
            (Kind::Npc, Reason::BlankModel),
            (Kind::Npc, Reason::NoCreatureRow),
        ] {
            let page = figure_in(&dir, kind, "19019", "Thunderfury", reason);
            assert!(page.contains("render-none"), "{page}");
            assert!(!page.to_ascii_lowercase().contains(claim),
                    "{kind:?}/{reason:?} printed the client-has-no-model sentence: {page}");
        }
        let cold = figure_in(&dir, Kind::Item, "19019", "Thunderfury", Reason::NoAppearance);
        assert!(cold.contains(claim), "{cold}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn a_build_with_no_report_never_claims_the_client_has_no_model() {
        // The shipped defect (t_a1e7e4df): a cold build has NO terminal reason,
        // yet every cold page said "the client records no model" — including
        // pages whose own World DB row lists a Display id. No report means no
        // source for a claim about the client, for either kind.
        let dir = temp_dir("no-report");
        let claim = "client records no model";
        for kind in [Kind::Item, Kind::Npc] {
            let page = figure_in(&dir, kind, "19019", "Thunderfury", no_report());
            assert!(page.contains("render-none"), "{page}");
            assert!(page.contains("no bake report naming why"), "{page}");
            assert!(!page.to_ascii_lowercase().contains(claim),
                    "{kind:?} without a report printed the client-has-no-model sentence: {page}");
        }
        assert_eq!(Reasons { by_key: BTreeMap::new() }.get(Kind::Item, "19019"),
                   Reason::Unknown);
        assert_eq!(Reasons { by_key: BTreeMap::new() }.get(Kind::Npc, "2671"),
                   Reason::Unknown);
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn missing_render_figures_checks_both_kinds() {
        let tree = temp_dir("figures");
        let item = tree.join("item/25");
        let npc = tree.join("npc/2671");
        std::fs::create_dir_all(&item).unwrap();
        std::fs::create_dir_all(&npc).unwrap();
        let figure = |kind: &str, id: &str| {
            format!(r#"<figure class="render"><img class="render-img" src="/renders/{kind}/{id}.png" alt="x model" width="320" height="320" loading="lazy" decoding="async"></figure>"#)
        };
        std::fs::write(item.join("index.html"), figure("item", "25")).unwrap();
        std::fs::write(npc.join("index.html"), figure("npc", "2671")).unwrap();
        // Neither kind's bytes shipped: two problems, one per kind.
        assert_eq!(missing_render_figures(&tree).len(), 2);
        // Ship the item bytes only: the NPC 404 is still caught.
        std::fs::create_dir_all(tree.join("renders/item")).unwrap();
        std::fs::write(tree.join("renders/item/25.png"), b"png").unwrap();
        let problems = missing_render_figures(&tree);
        assert_eq!(problems.len(), 1, "{problems:?}");
        assert!(problems[0].contains("/renders/npc/2671.png"), "{problems:?}");
        // Ship the NPC bytes too: clean.
        std::fs::create_dir_all(tree.join("renders/npc")).unwrap();
        std::fs::write(tree.join("renders/npc/2671.png"), b"png").unwrap();
        assert!(missing_render_figures(&tree).is_empty());
        // An empty served file is not served bytes.
        std::fs::write(tree.join("renders/npc/2671.png"), b"").unwrap();
        assert_eq!(missing_render_figures(&tree).len(), 1);
        let _ = std::fs::remove_dir_all(&tree);
    }
}
