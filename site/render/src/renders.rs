//! renders.rs — the read side: which baked model render a detail page shows.
//!
//! The render is generated, not drawn at request time: a host-local bake
//! (`wow-sync/router/scripts/asset_renders.py`) resolves an entity's model,
//! draws it once with the shipped rasteriser and leaves the PNG in
//! `wow-sync/databases/asset-renders/<kind>/<entity-id>.png`, with a copy in
//! the served root as `renders/<kind>/<entity-id>.png`. This module makes no
//! choice of its own and carries no default:
//!
//! * an entity with a baked render gets `<img src="/renders/<kind>/<id>.png">`;
//! * an entity with no baked render gets a named absence — the honest sentence
//!   the tables would have to answer, never a placeholder image, never a
//!   broken `<img>`, and never a fabricated model;
//! * a build over a checkout whose cache is absent is byte-identical to the
//!   committed goldens, which is the same contract `avatars.rs` keeps.
//!
//! Keying is by entity id, not by display id: a page knows the item or NPC it
//! is about, and the bake resolves that id's chain itself. Two entities that
//! share a display therefore carry byte-identical PNGs, which the bake's
//! determinism makes a rebuild-diff rather than a judgement call.
//! `NOTTHOTT_RENDERS` repoints the reader at a throwaway cache so a gate can
//! prove the absence; the writer never honours it.

use std::path::{Path, PathBuf};

/// The gitignored render cache, relative to this crate (`site/render`).
const CACHE_REL: &str = "../../wow-sync/databases/asset-renders";
/// The copy a bake leaves inside the served root (`site/dist`).
const SERVED_REL: &str = "../../site/dist/renders";
/// The size the bake writes, in pixels (square).
pub const SIZE: u32 = 320;

/// Which register a page is asking about. The kind is half the key: the same
/// number is an item and an NPC in this domain.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Kind {
    Item,
    Npc,
}

impl Kind {
    pub fn dir(self) -> &'static str {
        match self {
            Kind::Item => "item",
            Kind::Npc => "npc",
        }
    }

    /// The sentence an entity with no render earns. It names what the tables
    /// answered, because "no image" alone reads as a broken page.
    pub fn absence(self) -> &'static str {
        match self {
            Kind::Item => {
                "The client records no model for this item, so the page shows none."
            }
            Kind::Npc => {
                "The client records no model for this creature, so the page shows none."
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
/// the absence sentence is a constant; only the name is unescaped data.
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
/// drops in, or the named absence. `alt` is the entity's own name, so the image
/// reads as what it is to anyone who cannot see it.
pub fn figure_in(root: &Path, kind: Kind, id: &str, alt: &str) -> String {
    if has_png_in(root, kind, id) {
        let src = src_for(kind, id);
        let alt = escape_attr(alt);
        format!(
            r#"<figure class="render"><img class="render-img" src="{src}" alt="{alt} model" width="{SIZE}" height="{SIZE}" loading="lazy" decoding="async"></figure>"#
        )
    } else {
        format!(
            r#"<p class="render render-none" data-render="absent">{}</p>"#,
            kind.absence()
        )
    }
}

pub fn figure(kind: Kind, id: &str, alt: &str) -> String {
    figure_in(&cache_dir(), kind, id, alt)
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

    #[test]
    fn warm_cache_draws_the_render() {
        let dir = temp_dir("warm");
        std::fs::create_dir_all(dir.join("item")).unwrap();
        std::fs::write(dir.join("item/25.png"), b"\x89PNG\r\n\x1a\n").unwrap();
        let html = figure_in(&dir, Kind::Item, "25", "Worn Shortsword");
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
        let html = figure_in(&dir, Kind::Item, "25", r#"Sword "of" A&B <C>"#);
        assert!(html.contains(r#"alt="Sword &quot;of&quot; A&amp;B &lt;C&gt; model""#),
                "{html}");
        assert!(!html.contains(r#"<C>"#), "{html}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn cold_cache_draws_the_named_absence() {
        let dir = temp_dir("cold");
        let html = figure_in(&dir, Kind::Item, "25", "Worn Shortsword");
        assert!(html.contains("render-none"), "{html}");
        assert!(html.contains(Kind::Item.absence()), "{html}");
        assert!(!html.contains("<img"), "{html}");
        let npc = figure_in(&dir, Kind::Npc, "2671", "Mechanical Squirrel");
        assert!(npc.contains(Kind::Npc.absence()), "{npc}");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn the_kind_is_half_the_key() {
        let dir = temp_dir("kind");
        std::fs::create_dir_all(dir.join("npc")).unwrap();
        std::fs::write(dir.join("npc/25.png"), b"png").unwrap();
        assert!(figure_in(&dir, Kind::Npc, "25", "x").contains("<img"));
        assert!(figure_in(&dir, Kind::Item, "25", "x").contains("render-none"));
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
}
