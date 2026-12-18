//! The one quality table: the client's OverallQualityID -> the tier's name,
//! its CSS class, and the colour each theme prints.
//!
//! Before this module the repository spelled a quality colour in four
//! places that disagreed with each other: the item card's palette, the
//! night preview's, the light preview's, and the search script's own id
//! map. Four of six shared hexes differed between the card and the preview,
//! and the card's own comment claimed "an epic is one purple everywhere".
//! Artifact (6) and Heirloom (7) had no slot in any of them, so the 18
//! Artifact/Heirloom items in the read model rendered as ordinary ink —
//! measured: `/item/6698/` shipped `class="item-card"` with no tier class.
//!
//! This module is now the only place a quality colour is chosen. The
//! search script's id map is generated from it ([`js_class_map`]) and
//! `design.css` declares its `--q-*` custom properties from the same
//! values — a unit test below parses the stylesheet and refuses any drift,
//! including a component that grows its own palette again.
//!
//! Two hexes per tier, never one. Dark surfaces (night shell, the item
//! card's navy, the tooltip's `#171a23`) take the canonical client colour;
//! the paper shell takes a hue-preserving counterpart, because three
//! canonical values measure under 2:1 on paper and cannot be read there
//! (#ffffff common 1.15:1, #1eff00 uncommon 1.19:1, #e6cc80 artifact
//! 1.38:1 against `#f5efe3`). Source for the canonical row: Wowpedia
//! `Quality`; Artifact #e6cc80 and Heirloom #00ccff, which is why the
//! single `#e5cc80` this work was carded with matches no source.

/// One quality tier: everything the renderer needs to colour a name, and
/// nothing that depends on which page it is printed on.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Quality {
    /// The client's OverallQualityID (0 Poor … 7 Heirloom).
    pub id: i64,
    /// The read model's own designation for the tier (`r_items.quality`).
    pub name: &'static str,
    /// The class the renderer emits, leading space included, so a card's
    /// `class="item-card{quality_class}"` composes without a second join.
    pub class: &'static str,
    /// Canonical client colour: dark surfaces.
    pub night: &'static str,
    /// Hue-preserving counterpart for the paper shell. The value in the
    /// comment beside it is its measured contrast ratio against `#f5efe3`.
    pub light: &'static str,
}

/// The eight tiers, in client id order. Order is the id, and every reader
/// below is a lookup, never an iteration that could reorder a page.
pub const QUALITIES: [Quality; 8] = [
    Quality { id: 0, name: "Poor", class: " q-poor", night: "#9d9d9d", light: "#6b6457" },
    Quality { id: 1, name: "Common", class: " q-common", night: "#ffffff", light: "#5b564c" },
    Quality { id: 2, name: "Uncommon", class: " q-uncommon", night: "#1eff00", light: "#1d6b3a" },
    Quality { id: 3, name: "Rare", class: " q-rare", night: "#0070dd", light: "#1b5fb3" },
    Quality { id: 4, name: "Epic", class: " q-epic", night: "#a335ee", light: "#6b2fa0" },
    Quality { id: 5, name: "Legendary", class: " q-legendary", night: "#ff8000", light: "#8a3a12" },
    Quality { id: 6, name: "Artifact", class: " q-artifact", night: "#e6cc80", light: "#806213" },
    Quality { id: 7, name: "Heirloom", class: " q-heirloom", night: "#00ccff", light: "#0a5f74" },
];

/// The tier for a client quality id, or `None` for an id the client does
/// not define (or a row whose quality the model does not carry). `None` is
/// the named absence: the caller prints the surrounding ink and no class,
/// never a guessed tier.
pub fn tier(quality_id: Option<i64>) -> Option<&'static Quality> {
    quality_id.and_then(|id| QUALITIES.iter().find(|q| q.id == id))
}

/// The tier for the read model's designation (`r_items.quality`), for the
/// callers that hold the text and not the id. The id is authoritative —
/// the renderer keys on it — so this is a cross-check, not a second lookup
/// that could disagree: the two agree for every row in the model (a gate
/// refuses a row where they do not).
pub fn by_name(name: &str) -> Option<&'static Quality> {
    QUALITIES.iter().find(|q| q.name == name)
}

/// The class suffix a caller appends to a class attribute, or `""` when the
/// quality is absent or unknown.
pub fn class_suffix(quality_id: Option<i64>) -> &'static str {
    match tier(quality_id) {
        Some(quality) => quality.class,
        None => "",
    }
}

/// The search script's id -> class map, generated from [`QUALITIES`]. The
/// script had its own literal copy with six ids; tiers 6 and 7 were then
/// unmappable on the landing and the search page by construction. A second
/// literal would be a second palette, so this is the only producer.
pub fn js_class_map() -> &'static str {
    static MAP: std::sync::OnceLock<String> = std::sync::OnceLock::new();
    MAP.get_or_init(|| {
        let pairs: Vec<String> = QUALITIES
            .iter()
            .map(|q| format!("{}: 'q-{}'", q.id, q.class.trim_start_matches(" q-")))
            .collect();
        format!("var QUALITY_CLASS = {{\n  {}\n}};", pairs.join(", "))
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::design::DESIGN_CSS;

    #[test]
    fn every_client_tier_maps_to_its_name_class_and_two_colours() {
        // The mapping is the card's acceptance criterion: the utility must
        // return the right hex for every tier, so every tier is spelled out
        // here rather than sampled.
        let expected = [
            (0, "Poor", " q-poor", "#9d9d9d", "#6b6457"),
            (1, "Common", " q-common", "#ffffff", "#5b564c"),
            (2, "Uncommon", " q-uncommon", "#1eff00", "#1d6b3a"),
            (3, "Rare", " q-rare", "#0070dd", "#1b5fb3"),
            (4, "Epic", " q-epic", "#a335ee", "#6b2fa0"),
            (5, "Legendary", " q-legendary", "#ff8000", "#8a3a12"),
            (6, "Artifact", " q-artifact", "#e6cc80", "#806213"),
            (7, "Heirloom", " q-heirloom", "#00ccff", "#0a5f74"),
        ];
        assert_eq!(QUALITIES.len(), expected.len());
        for (id, name, class, night, light) in expected {
            let quality = tier(Some(id)).unwrap_or_else(|| panic!("no tier for id {id}"));
            assert_eq!(quality.id, id);
            assert_eq!(quality.name, name);
            assert_eq!(quality.class, class);
            assert_eq!(quality.night, night);
            assert_eq!(quality.light, light);
            assert_eq!(class_suffix(Some(id)), class);
            // The text designation resolves to the same row: the model
            // carries both, and they must not be able to disagree.
            assert_eq!(by_name(name).map(|q| q.id), Some(id));
        }
    }

    #[test]
    fn an_unknown_or_absent_quality_is_a_named_absence_not_a_colour() {
        // The pre-existing behaviour that must survive: no id, or an id the
        // client does not define, colours nothing. A guessed tier would be
        // worse than an uncoloured name — it would claim a quality.
        for id in [None, Some(-1), Some(8), Some(99)] {
            assert!(tier(id).is_none(), "id {quality_id:?} must not map", quality_id = id);
            assert_eq!(class_suffix(id), "");
        }
        assert!(by_name("Mythic").is_none());
    }

    #[test]
    fn the_search_scripts_map_is_generated_from_the_table() {
        let map = js_class_map();
        for quality in QUALITIES {
            let needle = format!("{}: 'q-{}'", quality.id, quality.class.trim_start_matches(" q-"));
            assert!(map.contains(&needle), "the generated map lost {needle}");
        }
        // One entry per tier, not a superset that could drift.
        assert_eq!(map.matches(": 'q-").count(), QUALITIES.len());
    }

    /// The stylesheet with every `/* … */` span removed, so a prose note
    /// cannot be mistaken for part of a selector or a value.
    fn without_comments(css: &str) -> String {
        let mut out = String::with_capacity(css.len());
        let mut rest = css;
        while let Some(open) = rest.find("/*") {
            out.push_str(&rest[..open]);
            match rest[open + 2..].find("*/") {
                Some(close) => rest = &rest[open + 2 + close + 2..],
                None => return out,
            }
        }
        out.push_str(rest);
        out
    }

    /// Every `--q-<tier>: #hex` declaration in the stylesheet, with the
    /// selector list that declares it. A stylesheet with a second palette
    /// produces more than eight declarations per theme, which is the drift
    /// this test exists to refuse.
    fn palette_declarations(css: &str) -> Vec<(String, String, String)> {
        let css = without_comments(css);
        let mut out = Vec::new();
        let mut i = 0;
        while let Some(brace) = css[i..].find('{').map(|p| p + i) {
            let Some(close) = css[brace..].find('}').map(|p| p + brace) else {
                break;
            };
            // The prelude is the gap since the previous rule closed: the
            // selector list. Comments are dropped so a selector list split
            // across a comment line still reads as one selector list.
            let selector: String = css[i..brace]
                .lines()
                .map(str::trim)
                .filter(|line| !line.is_empty() && !line.starts_with("/*") && !line.starts_with('*'))
                .collect::<Vec<_>>()
                .join(" ");
            for decl in css[brace + 1..close].split(';') {
                let Some((name, value)) = decl.trim().split_once(':') else { continue };
                if let Some(tier) = name.trim().strip_prefix("--q-") {
                    // A trailing `/* … */` contrast note is prose, not part
                    // of the value.
                    let value = value.split("/*").next().unwrap_or("").trim();
                    out.push((selector.clone(), tier.to_string(), value.to_string()));
                }
            }
            i = close + 1;
        }
        out
    }

    #[test]
    fn the_stylesheet_carries_exactly_one_palette_per_theme() {
        let declarations = palette_declarations(DESIGN_CSS);
        for quality in QUALITIES {
            let slug = quality.class.trim_start_matches(" q-");
            let for_tier: Vec<&(String, String, String)> =
                declarations.iter().filter(|(_, tier, _)| tier == slug).collect();
            assert_eq!(
                for_tier.len(),
                2,
                "--q-{slug} must be declared exactly twice (paper + dark), found {}: {:?}",
                for_tier.len(),
                for_tier
            );
            let light = for_tier
                .iter()
                .find(|(selector, _, _)| selector.contains(":root"))
                .unwrap_or_else(|| panic!("--q-{slug} has no :root (paper) declaration"));
            let night = for_tier
                .iter()
                .find(|(selector, _, _)| selector.contains("body.night"))
                .unwrap_or_else(|| panic!("--q-{slug} has no body.night declaration"));
            assert_eq!(light.2, quality.light, "--q-{slug} paper drifted from the table");
            assert_eq!(night.2, quality.night, "--q-{slug} dark drifted from the table");
        }
        // Nothing declares a --q- name the table does not know.
        for (selector, tier, _) in &declarations {
            let known = QUALITIES
                .iter()
                .any(|q| q.class.trim_start_matches(" q-") == tier);
            assert!(known, "{selector} declares --q-{tier}, which is not a tier");
        }
    }

    #[test]
    fn the_tier_rules_reference_the_palette_and_are_not_container_scoped() {
        // Two defects this keeps dead: a tier rule carrying its own hex
        // (a fourth palette), and a tier rule that only applies inside one
        // container (`.item-card h1 .q-epic`), where a class on a new
        // surface silently does nothing.
        let mut rules = 0;
        for quality in QUALITIES {
            let class = quality.class.trim();
            let bare = format!(".{class} {{");
            assert!(
                DESIGN_CSS.contains(&bare),
                "the stylesheet has no standalone `{bare}` rule, so the class is container-scoped"
            );
            let start = DESIGN_CSS.find(&bare).expect("checked above") + bare.len();
            let end = DESIGN_CSS[start..].find('}').expect("unterminated rule") + start;
            let body = &DESIGN_CSS[start..end];
            assert!(
                !body.contains('#'),
                "`.{class}` carries a raw colour ({body}); the palette is the only hex source"
            );
            rules += 1;
        }
        assert_eq!(rules, QUALITIES.len());
        // The item card publishes the tier to its heading; the heading must
        // read the same custom property, not a second colour.
        assert!(
            DESIGN_CSS.contains("color: var(--tier-colour"),
            "the item card's heading no longer resolves through the palette variable"
        );
    }
}
