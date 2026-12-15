//! avatars.rs — the read side: which bust the Archive card draws.
//!
//! The look is data: `cast.json` carries the producer's record as `look`, or
//! `null` plus a reason when the tables could not resolve one. The render is a
//! cache: `wow-sync/databases/comment-avatars/<id>.png` (and `@2x`), with a
//! copy a bake leaves in the served root as `avatars/<id>.png`. This module
//! makes no choice and has no default of its own:
//!
//! * a member with `look: null` never gets an image — the tables did not
//!   resolve an appearance, and inventing one is the thing the split forbids;
//! * a member with a look and a warm cache gets the 3D bust;
//! * a member with a look and a cold cache gets the class-coloured disc.
//!
//! It reads no character database, armory output or addon dump: a real player's
//! character is never presented as a commenter.

use std::path::{Path, PathBuf};

/// The gitignored render cache, relative to this crate (`site/render`).
const CACHE_REL: &str = "../../wow-sync/databases/comment-avatars";
/// The copy a bake leaves inside the served root (`site/dist`).
const SERVED_REL: &str = "avatars";

/// The override `archive_avatars.py` documents: a gate points the READER at a
/// throwaway directory so a warm bake store cannot leak busts into a render
/// that must byte-match a bare tree. The writer never honours this — a bake
/// always writes the default cache. An empty value is not a directory; it
/// falls back to the default.
pub fn cache_dir() -> PathBuf {
    if let Some(dir) = std::env::var_os("NOTTHOTT_AVATARS") {
        if !dir.is_empty() {
            return PathBuf::from(dir);
        }
    }
    Path::new(env!("CARGO_MANIFEST_DIR")).join(CACHE_REL)
}

pub fn served_dir() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join(SERVED_REL)
}

fn is_slug(id: &str) -> bool {
    !id.is_empty()
        && id.bytes()
            .all(|b| b.is_ascii_lowercase() || b.is_ascii_digit() || b == b'-')
}

fn has_png_in(root: &Path, id: &str) -> bool {
    if !is_slug(id) {
        return false;
    }
    let path = root.join(format!("{id}.png"));
    path.is_file() && path.metadata().map(|m| m.len() > 0).unwrap_or(false)
}

pub fn has_png(id: &str) -> bool {
    has_png_in(&cache_dir(), id) || has_png_in(&served_dir(), id)
}

/// The avatar slot for one commenter. `has_look` is the producer's record being
/// present, not a guess; `initial` and `colour` are the cold disc.
pub fn markup_in(root: &Path, id: &str, initial: char, colour: &str, has_look: bool) -> String {
    if has_look && has_png_in(root, id) {
        format!(
            r#"<img class="comment-avatar" src="/avatars/{id}.png" width="44" height="44" alt="" loading="lazy" decoding="async" style="width:44px;height:44px;border-radius:50%;object-fit:cover;flex:0 0 44px">"#
        )
    } else {
        // No resolved look gets a neutral disc: a grey initial is not a face
        // and not a class colour pretending to be one.
        let background = if has_look { colour } else { "#8a8a8a" };
        format!(
            r#"<span class="comment-avatar comment-avatar--initial" style="background:{background};width:44px;height:44px;border-radius:50%;display:inline-flex;align-items:center;justify-content:center;color:#fff;font-weight:600;flex:0 0 44px">{initial}</span>"#
        )
    }
}

pub fn markup(id: &str, initial: char, colour: &str, has_look: bool) -> String {
    markup_in(&cache_dir(), id, initial, colour, has_look)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::atomic::{AtomicU32, Ordering};

    fn temp_dir(tag: &str) -> PathBuf {
        static N: AtomicU32 = AtomicU32::new(0);
        let n = N.fetch_add(1, Ordering::Relaxed);
        let dir = std::env::temp_dir()
            .join(format!("notthott-avatars-{tag}-{}-{n}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn cold_draws_the_coloured_disc() {
        let dir = temp_dir("cold");
        let html = markup_in(&dir, "marlow", 'M', "#C79C6E", true);
        assert!(html.contains("comment-avatar--initial"));
        assert!(html.contains("#C79C6E"));
        assert!(!html.contains("<img"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn warm_draws_the_bust() {
        let dir = temp_dir("warm");
        std::fs::write(dir.join("marlow.png"), b"\x89PNG\r\n\x1a\n").unwrap();
        let html = markup_in(&dir, "marlow", 'M', "#C79C6E", true);
        assert!(html.contains(r#"src="/avatars/marlow.png""#));
        assert!(!html.contains("comment-avatar--initial"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn no_look_never_draws_a_bust() {
        let dir = temp_dir("nolook");
        std::fs::write(dir.join("ghost.png"), b"png").unwrap();
        let html = markup_in(&dir, "ghost", 'G', "#C79C6E", false);
        assert!(html.contains("comment-avatar--initial"));
        assert!(!html.contains("/avatars/ghost.png"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn an_unknown_id_is_not_served() {
        let dir = temp_dir("bad");
        std::fs::write(dir.join("../evil.png"), b"png").unwrap();
        assert!(!has_png_in(&dir, "../evil"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn the_override_repoints_the_reader() {
        // One test, not two: the process env is shared across cargo's test
        // threads, and a second env test here would race this one.
        let dir = temp_dir("override");
        std::env::set_var("NOTTHOTT_AVATARS", &dir);
        assert_eq!(cache_dir(), dir);
        std::env::set_var("NOTTHOTT_AVATARS", "");
        assert_eq!(cache_dir(), Path::new(env!("CARGO_MANIFEST_DIR")).join(CACHE_REL));
        std::env::remove_var("NOTTHOTT_AVATARS");
        assert_eq!(cache_dir(), Path::new(env!("CARGO_MANIFEST_DIR")).join(CACHE_REL));
        let _ = std::fs::remove_dir_all(&dir);
    }
}