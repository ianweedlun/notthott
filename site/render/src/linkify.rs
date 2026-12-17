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
//! - only a proper-noun-shaped name of at least two words may link in prose
//!   (`LinkPolicy::prose_min_words`): a bare word such as the NPC
//!   `Stormwind`, the zone `City` or the item `Hammer` is a noun, a
//!   fragment of a longer name or a same-spelled row of another kind far
//!   more often than it is that entity, and a measured sample put those
//!   one-word links at 88% precision. Structured references still reach
//!   every page by id, so nothing loses its link route;
//! - a match that opens a longer title — `Craftsman's Writ - Dense
//!   Weightstone`, `Cauldron Lord`, `the stone watcher Fozruk` — is never
//!   linked: the remaining words are somebody else's name;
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
    /// How many words a name needs before the prose pass may link it. The
    /// default of two is the measured floor: one-word rows (`Stormwind`,
    /// `City`, `Hammer`, `Lady`, `Maul`) are the wrong-target class, and a
    /// hand-labelled 200-link sample of the two-word floor measured 96.5%.
    pub prose_min_words: usize,
}

impl Default for LinkPolicy {
    fn default() -> Self {
        LinkPolicy {
            per_name: 1,
            min_name_chars: 4,
            prose_min_words: 2,
        }
    }
}

#[derive(Debug, Clone)]
struct NameEntry {
    /// The lowered, escaped name the scanner matches against.
    lower: String,
    kind: Kind,
    id: i64,
    /// The item quality class token (`q-epic`), when the row names one.
    quality: Option<&'static str>,
    /// True when the prose pass may link this name: at least
    /// `prose_min_words` words and proper-noun shaped. Structured
    /// references resolve by id or by unique name and ignore this flag.
    prose: bool,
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
        let prose = is_prose_name(name, self.policy.prose_min_words);
        self.entries.push(NameEntry {
            lower: escaped_lower(name),
            kind,
            id,
            quality,
            prose,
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
    /// boundary, with the byte length it consumed. Only names the policy
    /// lets the prose pass link are considered, and a name that opens a
    /// longer title is skipped: `Craftsman's Writ - Khorium Belt` must not
    /// become a link to the quest `Craftsman's Writ`.
    fn longest_match_at(&self, text: &str, i: usize) -> Option<(usize, &NameEntry)> {
        let token: String = text[i..]
            .chars()
            .take_while(|c| is_word_char(*c))
            .map(|c| c.to_ascii_lowercase())
            .collect();
        let indices = self.by_first.get(&token)?;
        for idx in indices {
            let entry = &self.entries[*idx];
            if !entry.prose {
                continue;
            }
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
            if opens_longer_title(text, i + len) {
                continue;
            }
            return Some((len, entry));
        }
        None
    }
}

/// True when a name may be linked in prose: at least `min_words` words and
/// shaped like a proper noun. A leading article may be lower case
/// (`the Shimmering Flats`), and lower-case connector words inside the name
/// are fine (`Brood of Nozdormu`, `Warsong Gulch Mark of Honor`); every
/// other word must open with a capital.
///
/// The rule exists because a row named with an ordinary word or a fragment
/// is not evidence that the prose means that row: `new life` is quest text,
/// `the rot` is a noun, `Stormwind` is the city before it is an NPC.
fn is_prose_name(name: &str, min_words: usize) -> bool {
    if min_words == 0 {
        return false;
    }
    let mut words = name.split_whitespace();
    let Some(first) = words.next() else {
        return false;
    };
    let mut rest: Vec<&str> = words.collect();
    let first_is_article = matches!(
        first.to_ascii_lowercase().as_str(),
        "the" | "a" | "an"
    );
    if !first_is_article && !first.chars().next().map_or(false, char::is_uppercase) {
        return false;
    }
    if first_is_article && rest.is_empty() {
        return false;
    }
    let count = 1 + rest.len();
    if count < min_words {
        return false;
    }
    rest.retain(|word| !word.is_empty());
    rest.iter().all(|word| {
        word.chars().next().map_or(false, char::is_uppercase) || is_connector(word)
    })
}

/// Lower-case words that belong inside a proper name without opening a new
/// capitalised word.
fn is_connector(word: &str) -> bool {
    matches!(
        word.trim_matches(|c: char| !c.is_alphabetic()).to_ascii_lowercase().as_str(),
        "of" | "the" | "and" | "a" | "an" | "in" | "on" | "at" | "for" | "from" | "to" | "with"
    )
}

/// True when the text after a match opens another capitalised word — the
/// match is only the front of somebody's longer name or title. A dash or
/// colon between the two still counts (`Craftsman's Writ - Khorium Belt`,
/// `Cauldron Lord`).
fn opens_longer_title(text: &str, end: usize) -> bool {
    let mut chars = text[end..].chars().peekable();
    let mut gap = false;
    while let Some(&c) = chars.peek() {
        if matches!(c, ' ' | '\t' | '-' | ':') {
            gap = true;
            chars.next();
        } else {
            break;
        }
    }
    gap && chars.next().map_or(false, char::is_uppercase)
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
        rows.push((Kind::Npc, 7, "Kobold Vermin King".to_string(), None));
        assert_eq!(
            linker(rows).linkify(None, "a Kobold Vermin King and a Kobold Vermin"),
            r#"
            a <a href="/npc/7/">Kobold Vermin King</a> and a <a href="/npc/6/">Kobold Vermin</a>
            "#
            .trim()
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
    fn one_word_names_never_link_in_prose() {
        // Real rows: zone 3459 is named `City`, zone 16607 `Ruins`, NPC
        // 271638 `Here!`, NPC 176553 `Stormwind` (while the city is the
        // zone `Stormwind`), and the item `Hammer` sits inside the faction
        // `Twilight's Hammer`. A lone word is a noun or a fragment far
        // more often than it is the entity, so the prose pass never links
        // one — the measured reason is in the task record.
        let rows = vec![
            (Kind::Zone, 16607, "Stormhold".to_string(), None),
            (Kind::Npc, 6, "Sentinel".to_string(), None),
        ];
        assert_eq!(
            linker(rows).linkify(None, "a sentinel of Northshire"),
            "a sentinel of Northshire"
        );
        assert_eq!(
            linker(base()).linkify(None, "the Kobold Vermin stirs"),
            r#"the <a href="/npc/6/">Kobold Vermin</a> stirs"#
        );
    }

    #[test]
    fn a_lowercase_named_row_never_links_in_prose() {
        // Quest names arrive as prose fragments (`new life`, `the good
        // stuff`) and some item names as lower-case nouns (`grizzled bear
        // heart`); matching those case-insensitively turns ordinary prose
        // into links.
        let rows = vec![
            (Kind::Quest, 6381, "new life".to_string(), None),
            (Kind::Quest, 4286, "the good stuff".to_string(), None),
            (Kind::Item, 3253, "grizzled bear heart".to_string(), None),
        ];
        let l = linker(rows);
        for text in [
            "your training is about to take on a new life, and he will train you",
            "we should get the good stuff, since this is the last run",
            "a potion from a grizzly bear heart is what we need",
        ] {
            assert_eq!(l.linkify(None, text), text, "text: {text:?}");
        }
    }

    #[test]
    fn a_name_that_opens_a_longer_title_is_a_fragment() {
        // Real prose: "the Cauldron Lord present there" (zone `The
        // Cauldron`), "Craftsman's Writ - Dense Weightstone" (quest
        // `Craftsman's Writ`), "Gryphon Master Talonaxe" (NPC `Gryphon`).
        let rows = vec![
            (Kind::Zone, 246, "The Cauldron".to_string(), None),
            (Kind::Quest, 9142, "Craftsman's Writ".to_string(), None),
            (Kind::Npc, 252091, "Gryphon".to_string(), None),
        ];
        let l = linker(rows);
        for text in [
            "defeat the Cauldron Lord present there",
            "Deliver the Craftsman&#39;s Writ - Dense Weightstone to Packmaster",
            "Speak with Gryphon Master Talonaxe inside the Aviary",
        ] {
            assert_eq!(l.linkify(None, text), text, "text: {text:?}");
        }
        assert_eq!(
            l.linkify(None, "travel to the Cauldron in the Searing Gorge"),
            r#"travel to <a href="/zone/246/">the Cauldron</a> in the Searing Gorge"#
        );
    }

    #[test]
    fn connector_words_keep_a_proper_name_linkable() {
        let rows = vec![
            (Kind::Npc, 15185, "Brood of Nozdormu".to_string(), None),
            (Kind::Item, 20558, "Warsong Gulch Mark of Honor".to_string(), None),
        ];
        let l = linker(rows);
        assert_eq!(
            l.linkify(None, "neutral faction with the Brood of Nozdormu"),
            r#"neutral faction with the <a href="/npc/15185/">Brood of Nozdormu</a>"#
        );
        assert_eq!(
            l.linkify(None, "turn in a Warsong Gulch Mark of Honor"),
            r#"turn in a <a href="/item/20558/">Warsong Gulch Mark of Honor</a>"#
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
            linker(base()).linkify(None, "Kobold Vermin, Kobold Vermin."),
            r#"<a href="/npc/6/">Kobold Vermin</a>, Kobold Vermin."#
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
        let rows = vec![(Kind::Zone, 2159, "Onyxia's Lair".to_string(), None)];
        let l = linker(rows);
        assert_eq!(
            l.linkify(None, &escape("Onyxia's Lair waits")),
            r#"<a href="/zone/2159/">Onyxia&#39;s Lair</a> waits"#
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
