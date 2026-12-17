//! The cross-link pass: entity names mentioned in rendered prose become
//! links to the page that owns the entity.
//!
//! The brief (t_bf33b750 §5) put name-based prose linking behind a
//! precision floor because 875 NPC names and 472 item names are shared by
//! more than one row, and a wrong link is a lie. This module is that pass
//! with the floor built in:
//!
//! - the index is built once from the read model at render start and
//!   shared by every page (no per-page query);
//! - a name that resolves to more than one row is never linked — an
//!   ambiguous name is left as text, never guessed at;
//! - matching is longest-name-first, case-insensitive and word-bounded,
//!   so `Kobold Vermin` beats `Kobold` and `Kobolds` never matches;
//! - a field links each name once by default (`LinkPolicy::per_name`);
//! - the page never links to itself;
//! - text inside an existing anchor, `code`/`pre` block or heading is
//!   never touched, so a pass over already-rendered HTML is safe.
//!
//! Input is the already-escaped field value (the renderer's `esc`), so the
//! index stores each name in the same escaped form; that keeps `&` and
//! `'` in names matchable without decoding anything.
//!
//! Structured references (an id the record already carries) do not need
//! this pass: they call [`Linker::anchor_for`] directly and only link when
//! the target page exists.

use std::collections::{BTreeMap, BTreeSet};

use notthott_data::{Field, ReadError, ReadModel};

/// The entity kinds whose pages this renderer emits and whose names are
/// linkable inside prose. Spells are deliberately absent: 32,184 spell
/// names are ordinary English words (`Fire`, `Attack`) and the brief
/// records spell links as later work, not this pass.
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

/// How the pass behaves. The defaults are the card's rule: first mention
/// of each name per field, names of four characters or more.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct LinkPolicy {
    /// How many occurrences of one entity name a single field may link.
    /// `1` links the first mention only; `0` disables the pass.
    pub per_name: usize,
    /// Names shorter than this many characters are never linked: short
    /// names are ordinary words far more often than they are entities.
    pub min_name_chars: usize,
}

impl Default for LinkPolicy {
    fn default() -> Self {
        LinkPolicy {
            per_name: 1,
            min_name_chars: 4,
        }
    }
}

#[derive(Debug, Clone)]
struct NameEntry {
    /// The escaped, lowercased name — the scanner's comparison key.
    lower: String,
    kind: Kind,
    id: i64,
    /// The item quality class token (`q-epic`), when the row names one.
    quality: Option<&'static str>,
}

/// The name → URL index, built once per render.
#[derive(Debug, Default)]
pub struct Linker {
    policy: LinkPolicy,
    /// Every linkable name, sorted longest-first then alphabetically so
    /// matching is deterministic and prefers the longest name.
    entries: Vec<NameEntry>,
    /// The first word of each entry's escaped lowercase name → entry
    /// indices, already in longest-first order. Looking up one token keeps
    /// a pass over 6,000 quest fields linear in the text, not the corpus.
    by_first: BTreeMap<String, Vec<usize>>,
    /// The name of every page this index can link to: (kind, id) → name.
    pages: BTreeMap<(Kind, i64), String>,
    /// Escaped lowercase name → the one page that owns it. A name absent
    /// here is shared by several rows and is never linked.
    unique_names: BTreeMap<String, (Kind, i64)>,
    /// Item id → quality class token.
    qualities: BTreeMap<i64, &'static str>,
}

impl Linker {
    /// Build the index from the model of record. Groups the model never
    /// built contribute nothing (named absence, not a lie); every other
    /// refusal is the caller's to report.
    pub fn build(model: &ReadModel, policy: LinkPolicy) -> Result<Linker, String> {
        let mut linker = Linker {
            policy,
            ..Linker::default()
        };
        let items = match model.items() {
            Ok(items) => items,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for item in &items {
            if let Some(name) = item.name.answered() {
                let quality = quality_class(&item.quality);
                linker.add(Kind::Item, item.id, name, quality);
            }
        }
        let npcs = match model.npcs() {
            Ok(npcs) => npcs,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for npc in &npcs {
            if let Some(name) = npc.name.answered() {
                linker.add(Kind::Npc, npc.id, name, None);
            }
        }
        let quests = match model.quests() {
            Ok(quests) => quests,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for quest in &quests {
            if let Some(name) = quest.name.answered() {
                linker.add(Kind::Quest, quest.id, name, None);
            }
        }
        let zones = match model.zones() {
            Ok(zones) => zones,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("link index: {e}")),
        };
        for zone in &zones {
            linker.add(Kind::Zone, zone.id, &zone.name, None);
        }
        linker.finish();
        Ok(linker)
    }

    /// A linker over an explicit catalog, for tests.
    #[cfg(test)]
    pub fn from_catalog(
        policy: LinkPolicy,
        rows: Vec<(Kind, i64, String, Option<&'static str>)>,
    ) -> Linker {
        let mut linker = Linker {
            policy,
            ..Linker::default()
        };
        for (kind, id, name, quality) in rows {
            linker.add(kind, id, &name, quality);
        }
        linker.finish();
        linker
    }

    fn add(&mut self, kind: Kind, id: i64, name: &str, quality: Option<&'static str>) {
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
        if name.chars().count() < self.policy.min_name_chars {
            return;
        }
        self.entries.push(NameEntry {
            lower: escaped_lower(name),
            kind,
            id,
            quality,
        });
    }

    /// Sort the entries longest-first and drop every name that resolves
    /// to more than one page: an ambiguous name is never linked.
    fn finish(&mut self) {
        self.entries.sort_by(|a, b| {
            b.lower
                .chars()
                .count()
                .cmp(&a.lower.chars().count())
                .then_with(|| a.lower.cmp(&b.lower))
                .then_with(|| a.kind.cmp(&b.kind))
                .then_with(|| a.id.cmp(&b.id))
        });
        let mut owners: BTreeMap<String, BTreeSet<(Kind, i64)>> = BTreeMap::new();
        for entry in &self.entries {
            owners
                .entry(entry.lower.clone())
                .or_default()
                .insert((entry.kind, entry.id));
        }
        let unambiguous: BTreeSet<String> = owners
            .into_iter()
            .filter(|(_, pages)| pages.len() == 1)
            .map(|(name, _)| name)
            .collect();
        self.entries.retain(|entry| unambiguous.contains(&entry.lower));
        for (idx, entry) in self.entries.iter().enumerate() {
            self.unique_names
                .insert(entry.lower.clone(), (entry.kind, entry.id));
            let first = first_token(&entry.lower);
            self.by_first.entry(first).or_default().push(idx);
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

    /// A structured reference's anchor. `text_html` must already be
    /// escaped. `None` when the target page does not exist — the caller
    /// prints the text unlinked, which keeps the "never a 404" rule.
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

    /// A structured reference by name: anchors only when exactly one page
    /// in the index owns that name.
    pub fn anchor_for_name(&self, kind: Kind, name: &str, text_html: &str) -> Option<String> {
        let key = escaped_lower(name);
        match self.unique_names.get(&key) {
            Some((owner_kind, id)) if *owner_kind == kind => self.anchor_for(kind, *id, text_html),
            _ => None,
        }
    }

    /// A structured reference by id, guarded by the name: anchors only
    /// when the page the id names carries exactly this name. The guard is
    /// what makes an objective row's id safe to trust for `kill`/`talk`
    /// rows — an id collision can never point at a different entity.
    pub fn anchor_for_verified(&self, kind: Kind, id: i64, name: &str) -> Option<String> {
        let page_name = self.page_name(kind, id)?;
        if escaped_lower(page_name) != escaped_lower(name) {
            return None;
        }
        self.anchor_for(kind, id, &escape(name))
    }

    /// Wrap the first mention of every known entity name in a field's text
    /// nodes with a link to its page. `html` is the already-escaped field
    /// value (plus whatever markup the caller authored); tags and their
    /// attributes are never rewritten, and text inside an anchor, code
    /// block or heading is left alone.
    pub fn linkify(&self, self_page: Option<(Kind, i64)>, html: &str) -> String {
        if self.policy.per_name == 0 || self.entries.is_empty() {
            return html.to_string();
        }
        let mut out = String::with_capacity(html.len());
        let mut seen: BTreeMap<String, usize> = BTreeMap::new();
        let mut stack: Vec<String> = Vec::new();
        let mut i = 0usize;
        while i < html.len() {
            let rest = &html[i..];
            if rest.starts_with('<') {
                if let Some(len) = tag_len(rest) {
                    let tag = &html[i..i + len];
                    out.push_str(tag);
                    update_skip_stack(tag, &mut stack);
                    i += len;
                    continue;
                }
            }
            let end = rest.find('<').map(|p| i + p).unwrap_or(html.len());
            let run = &html[i..end];
            if stack.is_empty() {
                out.push_str(&self.link_run(self_page, &mut seen, run));
            } else {
                out.push_str(run);
            }
            i = end;
        }
        out
    }

    fn link_run(
        &self,
        self_page: Option<(Kind, i64)>,
        seen: &mut BTreeMap<String, usize>,
        run: &str,
    ) -> String {
        let mut out = String::with_capacity(run.len());
        let mut i = 0usize;
        let mut prev: Option<char> = None;
        while i < run.len() {
            let ch = run[i..].chars().next().expect("char at a char boundary");
            let starts_word = prev.map_or(true, |p| !is_word_char(p));
            if starts_word && ch.is_alphanumeric() {
                if let Some((len, entry)) = self.longest_match_at(run, i) {
                    let used = seen.get(&entry.lower).copied().unwrap_or(0);
                    let is_self = self_page == Some((entry.kind, entry.id));
                    if !is_self && used < self.policy.per_name {
                        let matched = &run[i..i + len];
                        let class = entry
                            .quality
                            .map(|c| format!(r#" class="{c}""#))
                            .unwrap_or_default();
                        out.push_str(&format!(
                            r#"<a{class} href="/{segment}/{id}/">{matched}</a>"#,
                            segment = entry.kind.segment(),
                            id = entry.id,
                        ));
                        *seen.entry(entry.lower.clone()).or_insert(0) += 1;
                        prev = matched.chars().last();
                        i += len;
                        continue;
                    }
                }
            }
            out.push(ch);
            prev = Some(ch);
            i += ch.len_utf8();
        }
        out
    }

    /// The longest catalogued name that starts at `i` and ends on a word
    /// boundary, with the byte length it consumed.
    fn longest_match_at(&self, text: &str, i: usize) -> Option<(usize, &NameEntry)> {
        let token: String = text[i..]
            .chars()
            .take_while(|c| is_word_char(*c))
            .map(|c| c.to_ascii_lowercase())
            .collect();
        let indices = self.by_first.get(&token)?;
        for idx in indices {
            let entry = &self.entries[*idx];
            let len = entry.lower.len();
            let Some(candidate) = text[i..].get(..len) else {
                continue;
            };
            if !candidate.eq_ignore_ascii_case(&entry.lower) {
                continue;
            }
            if text[i + len..]
                .chars()
                .next()
                .map_or(false, is_word_char)
            {
                continue;
            }
            // A one-word name that the prose spells in lowercase is the
            // ordinary noun, not the entity: the zone named `Ruins` must
            // not turn "the ruins of Zoram" into a link, and the NPC named
            // `Here!` must not claim every "here!". Proper nouns arrive
            // capitalised; a multi-word name (`Kobold Vermin`) still
            // matches case-insensitively, as the field's casing varies.
            if !entry.lower.contains(' ')
                && !candidate.chars().next().map_or(false, char::is_uppercase)
            {
                continue;
            }
            return Some((len, entry));
        }
        None
    }
}

/// The site's quality class token for a quality designation. The item
/// card already keys its colours on these names; a prose link reuses them
/// so a legendary mention reads as legendary.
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

/// The renderer's escaping, so a name is indexed in the exact bytes the
/// page prints (the pass runs on escaped values).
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

/// The first word of an escaped lowercase name: the scanner's lookup key.
/// A word is alphanumerics plus the hyphen; escaping already removed every
/// apostrophe, so `Kel&#39;Thuzad` keys on `kel`.
fn first_token(s: &str) -> String {
    s.chars().take_while(|c| is_word_char(*c)).collect()
}

fn is_word_char(c: char) -> bool {
    c.is_alphanumeric() || c == '-'
}

/// The byte length of the tag that starts at `html` (which begins with
/// `<`), including the closing `>`. `None` when the `<` is not a tag.
fn tag_len(html: &str) -> Option<usize> {
    if html.starts_with("<!--") {
        return html.find("-->").map(|p| p + 3);
    }
    let mut quote: Option<char> = None;
    for (offset, ch) in html.char_indices() {
        if offset == 0 {
            continue;
        }
        match quote {
            Some(q) => {
                if ch == q {
                    quote = None;
                }
            }
            None => match ch {
                '"' | '\'' => quote = Some(ch),
                '>' => return Some(offset + 1),
                _ => {}
            },
        }
    }
    None
}

/// The element name of a tag (`"</A href>"` → `"a"`).
fn tag_name(tag: &str) -> Option<String> {
    let inner = tag.strip_prefix('<')?;
    let inner = inner.strip_prefix('/').unwrap_or(inner);
    let name: String = inner
        .chars()
        .take_while(|c| c.is_alphanumeric())
        .collect::<String>()
        .to_ascii_lowercase();
    (!name.is_empty()).then_some(name)
}

/// Keep the skip stack honest: text inside these elements is never
/// linkified.
fn update_skip_stack(tag: &str, stack: &mut Vec<String>) {
    let Some(name) = tag_name(tag) else {
        return;
    };
    if tag.starts_with("</") {
        if stack.last().map(|open| open == &name).unwrap_or(false) {
            stack.pop();
        }
        return;
    }
    if tag.trim_end_matches('>').ends_with('/') {
        return;
    }
    let skip = matches!(
        name.as_str(),
        "a" | "code"
            | "pre"
            | "h1"
            | "h2"
            | "h3"
            | "h4"
            | "h5"
            | "h6"
            | "script"
            | "style"
            | "textarea"
            | "title"
    );
    if skip {
        stack.push(name);
    }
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
        Linker::from_catalog(LinkPolicy::default(), rows)
    }

    #[test]
    fn links_a_plain_mention() {
        assert_eq!(
            linker(base()).linkify(None, "The Kobold Vermin attacks"),
            r#"The <a href="/npc/6/">Kobold Vermin</a> attacks"#
        );
    }

    #[test]
    fn prefers_the_longest_name() {
        let mut rows = base();
        rows.push((Kind::Npc, 7, "Kobold".to_string(), None));
        assert_eq!(
            linker(rows).linkify(None, "a Kobold Vermin and a Kobold"),
            r#"a <a href="/npc/6/">Kobold Vermin</a> and a <a href="/npc/7/">Kobold</a>"#
        );
    }

    #[test]
    fn matching_is_case_insensitive_and_keeps_the_original_case() {
        assert_eq!(
            linker(base()).linkify(None, "THE KOBOLD VERMIN"),
            r#"THE <a href="/npc/6/">KOBOLD VERMIN</a>"#
        );
    }

    #[test]
    fn respects_word_boundaries() {
        assert_eq!(
            linker(base()).linkify(None, "Kobolds everywhere"),
            "Kobolds everywhere"
        );
        // Escaped prose: the apostrophe is `&#39;`, so the possessive link
        // ends at the entity name and leaves the suffix alone.
        assert_eq!(
            linker(base()).linkify(None, "the Kobold Vermin&#39;s den"),
            r#"the <a href="/npc/6/">Kobold Vermin</a>&#39;s den"#
        );
    }

    #[test]
    fn links_the_first_occurrence_only_by_default() {
        assert_eq!(
            linker(base()).linkify(None, "Kobold Vermin! More Kobold Vermin!"),
            r#"<a href="/npc/6/">Kobold Vermin</a>! More Kobold Vermin!"#
        );
    }

    #[test]
    fn per_name_is_configurable() {
        let rows = base();
        let two = Linker::from_catalog(
            LinkPolicy {
                per_name: 2,
                ..LinkPolicy::default()
            },
            rows,
        );
        assert_eq!(
            two.linkify(None, "Kobold Vermin, Kobold Vermin, Kobold Vermin"),
            r#"<a href="/npc/6/">Kobold Vermin</a>, <a href="/npc/6/">Kobold Vermin</a>, Kobold Vermin"#
        );
    }

    #[test]
    fn disabled_policy_leaves_text_alone() {
        let off = Linker::from_catalog(
            LinkPolicy {
                per_name: 0,
                ..LinkPolicy::default()
            },
            base(),
        );
        assert_eq!(off.linkify(None, "Kobold Vermin"), "Kobold Vermin");
    }

    #[test]
    fn never_links_inside_an_existing_anchor() {
        let html = r#"<a href="/elsewhere/">Kobold Vermin</a> and Kobold Vermin"#;
        assert_eq!(
            linker(base()).linkify(None, html),
            r#"<a href="/elsewhere/">Kobold Vermin</a> and <a href="/npc/6/">Kobold Vermin</a>"#
        );
    }

    #[test]
    fn never_links_inside_code_or_headings() {
        let html = "<h2>Kobold Vermin</h2><code>Kobold Vermin</code><pre>Kobold Vermin</pre>";
        assert_eq!(linker(base()).linkify(None, html), html);
    }

    #[test]
    fn never_links_the_page_to_itself() {
        let l = linker(base());
        assert_eq!(
            l.linkify(Some((Kind::Npc, 6)), "Kobold Vermin"),
            "Kobold Vermin"
        );
        assert_eq!(
            l.linkify(Some((Kind::Item, 868)), "Kobold Vermin"),
            r#"<a href="/npc/6/">Kobold Vermin</a>"#
        );
    }

    #[test]
    fn ambiguous_names_are_never_linked_but_still_have_pages() {
        let rows = vec![
            (Kind::Npc, 295, "Stalker".to_string(), None),
            (Kind::Npc, 296, "Stalker".to_string(), None),
            (Kind::Item, 1, "Taming Rod".to_string(), None),
            (Kind::Item, 2, "Taming Rod".to_string(), None),
        ];
        let l = linker(rows);
        assert_eq!(
            l.linkify(None, "a Stalker and a Taming Rod"),
            "a Stalker and a Taming Rod"
        );
        assert!(l.has_page(Kind::Item, 1));
        assert_eq!(
            l.anchor_for(Kind::Item, 2, "Taming Rod").as_deref(),
            Some(r#"<a href="/item/2/">Taming Rod</a>"#)
        );
    }

    #[test]
    fn a_name_shared_across_kinds_is_ambiguous() {
        let rows = vec![
            (Kind::Item, 1, "Elwynn Forest".to_string(), None),
            (Kind::Zone, 12, "Elwynn Forest".to_string(), None),
        ];
        assert_eq!(
            linker(rows).linkify(None, "in Elwynn Forest"),
            "in Elwynn Forest"
        );
    }

    #[test]
    fn a_lowercase_single_word_is_the_noun_not_the_entity() {
        // Real rows: zone 3459 is named `City`, zone 16607 `Ruins`, and NPC
        // 271638 is named `Here!`. Prose uses those words constantly; only
        // the capitalised spelling is the entity.
        let rows = vec![
            (Kind::Zone, 16607, "Ruins".to_string(), None),
            (Kind::Zone, 3459, "City".to_string(), None),
            (Kind::Npc, 271638, "Here!".to_string(), None),
        ];
        let l = linker(rows);
        assert_eq!(
            l.linkify(None, "submerged ruins of Zoram, city of the night elves, here!"),
            "submerged ruins of Zoram, city of the night elves, here!"
        );
        assert_eq!(
            l.linkify(None, "The Ruins hold Zoram"),
            r#"The <a href="/zone/16607/">Ruins</a> hold Zoram"#
        );
    }

    #[test]
    fn text_with_no_mentions_is_unchanged() {
        let l = linker(base());
        for text in [
            "",
            "No entity is named here.",
            "the kobolds and the kobold",
            "A bounty posted by the fixture giver. &amp; &lt;b&gt;bold&lt;/b&gt;",
        ] {
            assert_eq!(l.linkify(None, text), text, "text: {text:?}");
        }
    }

    #[test]
    fn short_names_stay_unlinked() {
        let rows = vec![(Kind::Npc, 1, "An".to_string(), None)];
        assert_eq!(linker(rows).linkify(None, "An orc"), "An orc");
    }

    #[test]
    fn item_links_carry_the_quality_class() {
        assert_eq!(
            linker(base()).linkify(None, "Loot the Example Item now"),
            r#"Loot the <a class="q-epic" href="/item/868/">Example Item</a> now"#
        );
    }

    #[test]
    fn punctuation_around_the_mention_is_kept() {
        assert_eq!(
            linker(base()).linkify(None, "Northshire, Northshire."),
            r#"<a href="/zone/12/">Northshire</a>, Northshire."#
        );
    }

    #[test]
    fn multi_word_names_match_across_the_space() {
        assert_eq!(
            linker(base()).linkify(None, "Take the Link Trading Quest from the board"),
            r#"Take the <a href="/quest/705/">Link Trading Quest</a> from the board"#
        );
    }

    #[test]
    fn a_name_at_the_end_of_the_field_still_links() {
        assert_eq!(
            linker(base()).linkify(None, "speak to the Kobold Vermin"),
            r#"speak to the <a href="/npc/6/">Kobold Vermin</a>"#
        );
    }

    #[test]
    fn attributes_are_never_rewritten() {
        let html = r#"<td data-value="Kobold Vermin" data-source="x">Kobold Vermin</td>"#;
        assert_eq!(
            linker(base()).linkify(None, html),
            r#"<td data-value="Kobold Vermin" data-source="x"><a href="/npc/6/">Kobold Vermin</a></td>"#
        );
    }

    #[test]
    fn names_with_escaped_apostrophes_link() {
        let rows = vec![(Kind::Npc, 9, "Kel'Thuzad".to_string(), None)];
        let l = linker(rows);
        assert_eq!(
            l.linkify(None, &escape("Kel'Thuzad waits")),
            r#"<a href="/npc/9/">Kel&#39;Thuzad</a> waits"#
        );
    }

    #[test]
    fn structured_anchor_only_when_the_page_exists() {
        let l = linker(base());
        assert_eq!(
            l.anchor_for(Kind::Quest, 705, "Link Trading Quest").as_deref(),
            Some(r#"<a href="/quest/705/">Link Trading Quest</a>"#)
        );
        assert_eq!(l.anchor_for(Kind::Quest, 999, "Missing Quest"), None);
        assert_eq!(
            l.anchor_for_name(Kind::Zone, "Northshire", "Northshire")
                .as_deref(),
            Some(r#"<a href="/zone/12/">Northshire</a>"#)
        );
        assert_eq!(l.anchor_for_name(Kind::Zone, "Kobold Vermin", "x"), None);
    }
}
