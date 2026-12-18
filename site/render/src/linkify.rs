//! The cross-link pass: a record's own typed references become links to
//! the page that owns the referenced entity.
//!
//! The brief (t_bf33b750 §5) allowed two shapes of link: typed references
//! an entity row already carries (an objective's target id, a drop's
//! source, a quest's `starts_quest`, a zone's parent), and a name scan over
//! rendered prose. The name scan needs a precision floor the corpus cannot
//! meet yet — QA measured 88–95% on a hand-labelled sample against a 95%
//! floor, because 875 NPC and 472 item names are ordinary English words —
//! so this module ships the typed references only (owner ruling, option A
//! of the t_24fa89b3 BRIEF). Prose linking is a separate card behind a
//! hand-labelled precision artifact.
//!
//! Typed references do not guess:
//!
//! - the index is built once from the read model at render start and
//!   shared by every page (no per-page query);
//! - [`Linker::anchor_for`] links an id only when this render emits that
//!   page, so a link can never 404;
//! - [`Linker::anchor_for_verified`] links an id only when the page it
//!   names carries the same name the row claims, so a colliding id can
//!   never point at a stranger;
//! - [`Linker::anchor_for_name`] links a name only when exactly one page
//!   owns it; an ambiguous name stays text.

use std::collections::{BTreeMap, BTreeSet};

use notthott_data::{Field, ReadError, ReadModel};

/// The entity kinds whose pages this renderer emits and whose typed
/// references this module turns into links.
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
pub enum Kind {
    Item,
    Npc,
    Quest,
    Zone,
}

impl Kind {
    /// The URL segment `/‹segment›/<id>/`.
    pub fn segment(self) -> &'static str {
        match self {
            Kind::Item => "item",
            Kind::Npc => "npc",
            Kind::Quest => "quest",
            Kind::Zone => "zone",
        }
    }
}

/// The entity index: which pages this render emits, what each is called,
/// and which page exclusively owns a name.
#[derive(Debug, Default)]
pub struct Linker {
    /// The name of every page this index can link to: (kind, id) → name.
    pages: BTreeMap<(Kind, i64), String>,
    /// Escaped lowercase name → the one page that owns it. A name absent
    /// here is shared by several rows and is never linked by name.
    unique_names: BTreeMap<String, (Kind, i64)>,
    /// Item id → quality class token.
    qualities: BTreeMap<i64, &'static str>,
    /// Escaped lowercase item name → every item page carrying it, with the
    /// model's client quality id for that row. The quest identity cells
    /// resolve a name through this index, so an item mention there reads
    /// the same tier table as every other mention on the site.
    item_names: BTreeMap<String, Vec<(i64, Option<i64>)>>,
    /// Escaped lowercase names that a non-item page also owns. A quest
    /// identity cell carrying one is coloured by its item tier but claims
    /// no item id (the name might mean the quest or NPC).
    cross_kind_names: BTreeSet<String>,
    /// Escaped lowercase name → every page that carries it, before the
    /// ambiguous ones are dropped.
    owners: BTreeMap<String, BTreeSet<(Kind, i64)>>,
}

impl Linker {
    /// Build the index from the model of record. Groups the model never
    /// built contribute nothing (named absence, not a lie); every other
    /// refusal is the caller's to report.
    pub fn build(model: &ReadModel) -> Result<Linker, String> {
        let mut linker = Linker::default();
        let items = match model.items() {
            Ok(items) => items,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for item in &items {
            if let Some(name) = item.name.answered() {
                let quality = quality_class(&item.quality);
                linker.add(Kind::Item, item.id, name, quality,
                           item.quality_id.answered().copied());
            }
        }
        let npcs = match model.npcs() {
            Ok(npcs) => npcs,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for npc in &npcs {
            if let Some(name) = npc.name.answered() {
                linker.add(Kind::Npc, npc.id, name, None, None);
            }
        }
        let quests = match model.quests() {
            Ok(quests) => quests,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for quest in &quests {
            if let Some(name) = quest.name.answered() {
                linker.add(Kind::Quest, quest.id, name, None, None);
            }
        }
        let zones = match model.zones() {
            Ok(zones) => zones,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for zone in &zones {
            linker.add(Kind::Zone, zone.id, &zone.name, None, None);
        }
        linker.finish();
        Ok(linker)
    }

    /// A linker over an explicit catalog, for tests.
    #[cfg(test)]
    pub fn from_catalog(
        rows: Vec<(Kind, i64, String, Option<&'static str>)>,
    ) -> Linker {
        let mut linker = Linker::default();
        for (kind, id, name, quality) in rows {
            // The catalog names a class token; the client quality id it
            // stands for comes from the one quality table, not a second map.
            let quality_id = quality.and_then(|class| {
                crate::quality::QUALITIES
                    .iter()
                    .find(|q| q.class.trim() == class)
                    .map(|q| q.id)
            });
            linker.add(kind, id, &name, quality, quality_id);
        }
        linker.finish();
        linker
    }

    fn add(
        &mut self,
        kind: Kind,
        id: i64,
        name: &str,
        quality: Option<&'static str>,
        quality_id: Option<i64>,
    ) {
        let name = name.trim();
        if name.is_empty() {
            return;
        }
        let key = (kind, id);
        // One page, one name: a second row for the same page must not
        // inflate the name's ambiguity.
        if self.pages.contains_key(&key) {
            return;
        }
        self.pages.insert(key, name.to_string());
        if let Some(class) = quality {
            self.qualities.insert(id, class);
        }
        if kind == Kind::Item {
            self.item_names
                .entry(escaped_lower(name))
                .or_default()
                .push((id, quality_id));
        }
        self.owners
            .entry(escaped_lower(name))
            .or_default()
            .insert(key);
    }

    /// Keep only the names exactly one page owns: an ambiguous name is
    /// never linked by name. Names a non-item page also owns are recorded
    /// for the item-mention resolver, which colours them without claiming
    /// an item id.
    fn finish(&mut self) {
        for (name, pages) in std::mem::take(&mut self.owners) {
            if pages.iter().any(|(kind, _)| *kind != Kind::Item) {
                self.cross_kind_names.insert(name.clone());
            }
            if pages.len() == 1 {
                if let Some(owner) = pages.into_iter().next() {
                    self.unique_names.insert(name, owner);
                }
            }
        }
    }

    /// True when this render emits a page for the entity.
    pub fn has_page(&self, kind: Kind, id: i64) -> bool {
        self.pages.contains_key(&(kind, id))
    }

    /// The page's display name, when this index carries the page.
    pub fn page_name(&self, kind: Kind, id: i64) -> Option<&str> {
        self.pages.get(&(kind, id)).map(String::as_str)
    }

    /// The item's quality class token (`q-epic`), when the row names one.
    pub fn item_quality_class(&self, id: i64) -> Option<&'static str> {
        self.qualities.get(&id).copied()
    }

    /// Resolve an entity name printed in a quest's "Starts with"/"Ends
    /// with" cell, so the cell can be routed through the shared item
    /// mention component instead of printing ordinary ink.
    ///
    /// `Some((Some(id), quality_id))`: exactly one item page owns the name
    /// and no other kind does — the caller can link with the tooltip's facts.
    /// `Some((None, Some(quality_id)))`: several item pages own the name,
    /// or another kind shares it, but all item rows agree on one client tier
    /// — colour the name, claim no id.
    /// `None`: not an item name, or the owning item rows disagree on the tier
    /// (a guessed colour would be a false claim).
    pub fn item_name_mention(&self, name: &str) -> Option<(Option<i64>, Option<i64>)> {
        let key = escaped_lower(name);
        let owners = self.item_names.get(&key)?;
        let quality_id = owners.first()?.1;
        if owners.iter().any(|(_, q)| *q != quality_id) {
            return None;
        }
        if owners.len() == 1 && !self.cross_kind_names.contains(&key) {
            Some((Some(owners[0].0), quality_id))
        } else {
            Some((None, quality_id))
        }
    }

    /// A typed reference's anchor. `text_html` must already be escaped.
    /// `None` when the target page does not exist — the caller prints the
    /// text unlinked, which keeps the "never a 404" rule.
    pub fn anchor_for(&self, kind: Kind, id: i64, text_html: &str) -> Option<String> {
        if !self.has_page(kind, id) || text_html.is_empty() {
            return None;
        }
        let class = if kind == Kind::Item {
            self.item_quality_class(id)
                .map(|c| format!(r#" class="{c}""#))
                .unwrap_or_default()
        } else {
            String::new()
        };
        Some(format!(
            r#"<a{class} href="/{segment}/{id}/">{text_html}</a>"#,
            segment = kind.segment(),
        ))
    }

    /// A typed reference by name: anchors only when exactly one page in
    /// the index owns that name.
    pub fn anchor_for_name(&self, kind: Kind, name: &str, text_html: &str) -> Option<String> {
        let key = escaped_lower(name);
        match self.unique_names.get(&key) {
            Some((owner_kind, id)) if *owner_kind == kind => self.anchor_for(kind, *id, text_html),
            _ => None,
        }
    }

    /// A typed reference by id, guarded by the name: anchors only when
    /// the page the id names carries exactly this name. The guard is what
    /// makes an objective row's id safe to trust for `kill`/`talk` rows —
    /// an id collision can never point at a different entity.
    pub fn anchor_for_verified(&self, kind: Kind, id: i64, name: &str) -> Option<String> {
        let page_name = self.page_name(kind, id)?;
        if escaped_lower(page_name) != escaped_lower(name) {
            return None;
        }
        self.anchor_for(kind, id, &escape(name))
    }
}

/// The site's quality class token for a quality designation. The item
/// card already keys its colours on these names; an item link reuses them.
pub fn quality_class(quality: &Field<String>) -> Option<&'static str> {
    match quality.answered().map(String::as_str) {
        Some("Poor") => Some("q-poor"),
        Some("Common") => Some("q-common"),
        Some("Uncommon") => Some("q-uncommon"),
        Some("Rare") => Some("q-rare"),
        Some("Epic") => Some("q-epic"),
        Some("Legendary") => Some("q-legendary"),
        _ => None,
    }
}

/// The renderer's escaping, so a name is indexed and printed in the same
/// bytes.
pub fn escape(s: &str) -> String {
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

fn escaped_lower(s: &str) -> String {
    escape(s).chars().map(|c| c.to_ascii_lowercase()).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn base() -> Vec<(Kind, i64, String, Option<&'static str>)> {
        vec![
            (Kind::Npc, 6, "Kobold Vermin".to_string(), None),
            (Kind::Item, 868, "Example Item".to_string(), Some("q-epic")),
            (Kind::Quest, 705, "Link Trading Quest".to_string(), None),
            (Kind::Zone, 12, "Northshire".to_string(), None),
        ]
    }

    fn linker(rows: Vec<(Kind, i64, String, Option<&'static str>)>) -> Linker {
        Linker::from_catalog(rows)
    }

    #[test]
    fn a_quest_identity_name_resolves_to_the_tier_not_a_sample_id() {
        // The mechanism the D2 fix needs: an item name in a quest's
        // start/end cell resolves to (id, client quality id); two pages of
        // one tier resolve to the tier alone; a name shared with another
        // kind, or owned by rows of different tiers, is not a claim.
        let l = linker(vec![
            (Kind::Item, 19016, "Vessel of Rebirth".to_string(), Some("q-legendary")),
            (Kind::Item, 18422, "Head of Onyxia".to_string(), Some("q-epic")),
            (Kind::Item, 18423, "Head of Onyxia".to_string(), Some("q-epic")),
            (Kind::Item, 700, "Shared Name".to_string(), Some("q-rare")),
            (Kind::Npc, 701, "Shared Name".to_string(), None),
            (Kind::Item, 702, "Split Tier".to_string(), Some("q-poor")),
            (Kind::Item, 703, "Split Tier".to_string(), Some("q-epic")),
            (Kind::Npc, 6, "Kobold Vermin".to_string(), None),
        ]);
        assert_eq!(l.item_name_mention("Vessel of Rebirth"), Some((Some(19016), Some(5))));
        assert_eq!(l.item_name_mention("head of onyxia"), Some((None, Some(4))));
        // The item tier is unanimous, but an NPC shares the name: colour it,
        // claim no id (the cell might mean the NPC).
        assert_eq!(l.item_name_mention("Shared Name"), Some((None, Some(3))));
        assert_eq!(l.item_name_mention("Split Tier"), None);
        assert_eq!(l.item_name_mention("Kobold Vermin"), None);
        assert_eq!(l.item_name_mention("No Such Item"), None);
    }

    #[test]
    fn structured_anchor_only_when_the_page_exists() {
        let l = linker(base());
        assert_eq!(
            l.anchor_for(Kind::Quest, 705, "Link Trading Quest").as_deref(),
            Some(r#"<a href="/quest/705/">Link Trading Quest</a>"#)
        );
        assert_eq!(l.anchor_for(Kind::Quest, 999, "Missing Quest"), None);
    }

    #[test]
    fn item_links_carry_the_quality_class() {
        let l = linker(base());
        assert_eq!(
            l.anchor_for(Kind::Item, 868, "Example Item").as_deref(),
            Some(r#"<a class="q-epic" href="/item/868/">Example Item</a>"#)
        );
        assert_eq!(l.item_quality_class(868), Some("q-epic"));
    }

    #[test]
    fn an_empty_text_is_never_an_anchor() {
        assert_eq!(linker(base()).anchor_for(Kind::Npc, 6, ""), None);
    }

    #[test]
    fn a_typed_reference_by_name_needs_one_owner() {
        let l = linker(base());
        assert_eq!(
            l.anchor_for_name(Kind::Zone, "Northshire", "Northshire")
                .as_deref(),
            Some(r#"<a href="/zone/12/">Northshire</a>"#)
        );
        // The name belongs to another kind: never linked across kinds.
        assert_eq!(l.anchor_for_name(Kind::Zone, "Kobold Vermin", "x"), None);
        // A name no page owns.
        assert_eq!(l.anchor_for_name(Kind::Zone, "Durotar", "Durotar"), None);
    }

    #[test]
    fn a_name_shared_by_two_pages_is_never_linked() {
        let rows = vec![
            (Kind::Npc, 295, "Stalker".to_string(), None),
            (Kind::Npc, 296, "Stalker".to_string(), None),
            (Kind::Zone, 12, "Northshire".to_string(), None),
        ];
        let l = linker(rows);
        assert_eq!(l.anchor_for_name(Kind::Npc, "Stalker", "Stalker"), None);
        assert_eq!(
            l.anchor_for_name(Kind::Zone, "Northshire", "Northshire")
                .as_deref(),
            Some(r#"<a href="/zone/12/">Northshire</a>"#)
        );
        // The pages still exist: a caller with the id may link them.
        assert!(l.has_page(Kind::Npc, 295));
        assert_eq!(
            l.anchor_for(Kind::Npc, 296, "Stalker").as_deref(),
            Some(r#"<a href="/npc/296/">Stalker</a>"#)
        );
    }

    #[test]
    fn the_verified_anchor_refuses_a_colliding_id() {
        let l = linker(base());
        // The id names a page, and the page carries this name: linked.
        assert_eq!(
            l.anchor_for_verified(Kind::Npc, 6, "Kobold Vermin").as_deref(),
            Some(r#"<a href="/npc/6/">Kobold Vermin</a>"#)
        );
        // The id names a page but the row claims a different name: the id
        // is a collision, and a stranger is never linked in its place.
        assert_eq!(l.anchor_for_verified(Kind::Npc, 6, "Kobold"), None);
        // No page at all: unlinked text.
        assert_eq!(l.anchor_for_verified(Kind::Npc, 7, "Kobold Vermin"), None);
    }

    #[test]
    fn page_name_is_the_rows_own_name() {
        assert_eq!(linker(base()).page_name(Kind::Quest, 705), Some("Link Trading Quest"));
        assert_eq!(linker(base()).page_name(Kind::Quest, 1), None);
    }

    #[test]
    fn names_with_escaped_apostrophes_resolve() {
        let rows = vec![(Kind::Npc, 9, "Kel'Thuzad".to_string(), None)];
        let l = linker(rows);
        assert_eq!(
            l.anchor_for_verified(Kind::Npc, 9, "Kel'Thuzad").as_deref(),
            Some(r#"<a href="/npc/9/">Kel&#39;Thuzad</a>"#)
        );
        assert_eq!(
            l.anchor_for_name(Kind::Npc, "Kel'Thuzad", "Kel&#39;Thuzad").as_deref(),
            Some(r#"<a href="/npc/9/">Kel&#39;Thuzad</a>"#)
        );
    }

    #[test]
    fn a_duplicate_row_for_one_page_does_not_poison_the_name() {
        let rows = vec![
            (Kind::Zone, 12, "Northshire".to_string(), None),
            (Kind::Zone, 12, "Northshire".to_string(), None),
        ];
        let l = linker(rows);
        assert_eq!(
            l.anchor_for_name(Kind::Zone, "Northshire", "Northshire")
                .as_deref(),
            Some(r#"<a href="/zone/12/">Northshire</a>"#)
        );
    }

    #[test]
    fn blank_names_contribute_no_page() {
        let rows = vec![(Kind::Zone, 12, "  ".to_string(), None)];
        let l = linker(rows);
        assert!(!l.has_page(Kind::Zone, 12));
    }
}
