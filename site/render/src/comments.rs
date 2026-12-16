//! comments.rs — the Moonbrook Archive: comments from players who do not exist.
//!
//! This is the one generated surface on the site, and it is fenced off from
//! every answer. The generator seeds on `(page_kind, page_id, comment_index)`
//! only: no clock, no `rand`, no database recency and no request state. The
//! same page therefore renders the same commenters and the same words byte
//! for byte, and a rebuild of the read model cannot move the block as long
//! as the facts it cites still exist.
//!
//! The roster and the templates are data files under `site/comments/`. The
//! roster is a hundred people built once by `make_cast.py`; a page draws a
//! stable slice of them by seed, never a stranger invented at render time. A
//! commenter is a person before the comment exists: the template is filtered
//! to that person's class, level band and faction first, and to the page's
//! own vocabulary second. A level 40 warrior and a level 58 priest therefore
//! do not deliver the same line with the names swapped.
//!
//! A template declares the page facts it needs (`requires`); a page that lacks
//! one of them never selects that template. That is what keeps the content
//! referential without letting a missing fact turn into an invention: a
//! comment may say "dropped on my second Brontus kill" only because the page
//! already names Brontus. No template prints a drop chance, a price or any
//! other figure that would read as data — every body is checked to be free of
//! ASCII digits, because a number in a comment would read as a fact.
//!
//! A commenter never falls below the page's own requirement, and never has
//! their level raised to fit it either: the roster level is the person's
//! level, so a member under the page's floor is simply not drawn.
//!
//! Nothing here is read by the ask engine or an answer renderer. The page
//! appends this block below the answer (`render_item_page`,
//! `render_quest_page`).
//!
//! Provenance: a `commenter-provenance` gate fails the build if any module on
//! the comment path so much as names real player data. The cast is simulated;
//! nothing on this path may read a character record or a player-data export.
//! The gate is `provenance::gate`.

use std::collections::{BTreeMap, BTreeSet};
use std::fmt::Write as _;
use std::sync::OnceLock;

use notthott_data::{
    Item, ItemDrop, Quest, QuestDetail, QuestObjective, QuestReward, ReadModel,
};

// ---------------------------------------------------------------------------
// A small JSON reader. The renderer deliberately carries no JSON library (the
// icon index is a line format for the same reason): the comment data is data,
// and a 200-line parser keeps the binary dependency-free and the parse
// deterministic.
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, PartialEq)]
enum Json {
    Null,
    Bool(bool),
    Number(f64),
    String(String),
    Array(Vec<Json>),
    Object(BTreeMap<String, Json>),
}

impl Json {
    fn get(&self, key: &str) -> Option<&Json> {
        match self {
            Json::Object(map) => map.get(key),
            _ => None,
        }
    }

    fn as_str(&self) -> Option<&str> {
        match self {
            Json::String(value) => Some(value),
            _ => None,
        }
    }

    fn as_array(&self) -> Option<&Vec<Json>> {
        match self {
            Json::Array(values) => Some(values),
            _ => None,
        }
    }

    fn as_object(&self) -> Option<&BTreeMap<String, Json>> {
        match self {
            Json::Object(map) => Some(map),
            _ => None,
        }
    }

    fn as_f64(&self) -> Option<f64> {
        match self {
            Json::Number(value) => Some(*value),
            _ => None,
        }
    }

    fn as_u32(&self) -> Option<u32> {
        let value = self.as_f64()?;
        if value.is_finite() && value >= 0.0 && value.fract() == 0.0 && value <= u32::MAX as f64 {
            Some(value as u32)
        } else {
            None
        }
    }
}

struct Parser<'a> {
    bytes: &'a [u8],
    pos: usize,
}

impl<'a> Parser<'a> {
    fn new(text: &'a str) -> Self {
        Self { bytes: text.as_bytes(), pos: 0 }
    }

    fn parse(mut self) -> Result<Json, String> {
        let value = self.value()?;
        self.ws();
        if self.pos != self.bytes.len() {
            return Err(format!("trailing bytes at offset {}", self.pos));
        }
        Ok(value)
    }

    fn ws(&mut self) {
        while self.pos < self.bytes.len() {
            match self.bytes[self.pos] {
                b' ' | b'\n' | b'\r' | b'\t' => self.pos += 1,
                _ => break,
            }
        }
    }

    fn peek(&self) -> Option<u8> {
        self.bytes.get(self.pos).copied()
    }

    fn value(&mut self) -> Result<Json, String> {
        self.ws();
        match self.peek() {
            Some(b'{') => self.object(),
            Some(b'[') => self.array(),
            Some(b'"') => Ok(Json::String(self.string()?)),
            Some(b't') => {
                self.literal("true")?;
                Ok(Json::Bool(true))
            }
            Some(b'f') => {
                self.literal("false")?;
                Ok(Json::Bool(false))
            }
            Some(b'n') => {
                self.literal("null")?;
                Ok(Json::Null)
            }
            Some(b'-' | b'0'..=b'9') => self.number(),
            other => Err(format!("unexpected byte {other:?} at offset {}", self.pos)),
        }
    }

    fn literal(&mut self, word: &str) -> Result<(), String> {
        if self.bytes[self.pos..].starts_with(word.as_bytes()) {
            self.pos += word.len();
            Ok(())
        } else {
            Err(format!("expected {word:?} at offset {}", self.pos))
        }
    }

    fn number(&mut self) -> Result<Json, String> {
        let start = self.pos;
        if self.peek() == Some(b'-') {
            self.pos += 1;
        }
        while matches!(self.peek(), Some(b'0'..=b'9')) {
            self.pos += 1;
        }
        if self.peek() == Some(b'.') {
            self.pos += 1;
            while matches!(self.peek(), Some(b'0'..=b'9')) {
                self.pos += 1;
            }
        }
        if matches!(self.peek(), Some(b'e' | b'E')) {
            self.pos += 1;
            if matches!(self.peek(), Some(b'+' | b'-')) {
                self.pos += 1;
            }
            while matches!(self.peek(), Some(b'0'..=b'9')) {
                self.pos += 1;
            }
        }
        let text = std::str::from_utf8(&self.bytes[start..self.pos])
            .map_err(|_| "number is not UTF-8".to_string())?;
        text.parse::<f64>()
            .map(Json::Number)
            .map_err(|_| format!("bad number {text:?} at offset {start}"))
    }

    fn string(&mut self) -> Result<String, String> {
        if self.peek() != Some(b'"') {
            return Err(format!("expected string at offset {}", self.pos));
        }
        self.pos += 1; // the opening quote
        let mut out = String::new();
        loop {
            let Some(&byte) = self.bytes.get(self.pos) else {
                return Err("unterminated string".to_string());
            };
            match byte {
                b'"' => {
                    self.pos += 1;
                    return Ok(out);
                }
                b'\\' => {
                    self.pos += 1; // the backslash
                    let escape = *self.bytes.get(self.pos).ok_or("bad escape")?;
                    self.pos += 1;
                    match escape {
                        b'"' => out.push('"'),
                        b'\\' => out.push('\\'),
                        b'/' => out.push('/'),
                        b'b' => out.push('\u{0008}'),
                        b'f' => out.push('\u{000c}'),
                        b'n' => out.push('\n'),
                        b'r' => out.push('\r'),
                        b't' => out.push('\t'),
                        b'u' => {
                            let high = self.hex4()?;
                            let scalar = if (0xD800..=0xDBFF).contains(&high) {
                                if self.bytes.get(self.pos) != Some(&b'\\')
                                    || self.bytes.get(self.pos + 1) != Some(&b'u')
                                {
                                    return Err("unpaired high surrogate".to_string());
                                }
                                self.pos += 2;
                                let low = self.hex4()?;
                                if !(0xDC00..=0xDFFF).contains(&low) {
                                    return Err("unpaired low surrogate".to_string());
                                }
                                0x10000
                                    + (((high - 0xD800) as u32) << 10)
                                    + (low - 0xDC00) as u32
                            } else {
                                high as u32
                            };
                            out.push(
                                char::from_u32(scalar)
                                    .ok_or_else(|| "bad unicode escape".to_string())?,
                            );
                        }
                        other => return Err(format!(
                            "bad escape \\{} at offset {}",
                            other as char,
                            self.pos - 2
                        )),
                    }
                }
                0x00..=0x1F => return Err("control character in string".to_string()),
                _ => {
                    // The loop reads the byte at `pos` without advancing; the
                    // catch-all advances past the whole scalar. Advancing here
                    // AND in the loop skipped every other byte (the bug this
                    // replaces: "abc" read 'a', 'c', then EOF).
                    let rest = std::str::from_utf8(&self.bytes[self.pos..])
                        .map_err(|_| "string is not UTF-8".to_string())?;
                    let ch = rest.chars().next().ok_or("string ended early")?;
                    out.push(ch);
                    self.pos += ch.len_utf8();
                }
            }
        }
    }

    fn hex4(&mut self) -> Result<u16, String> {
        let text = std::str::from_utf8(&self.bytes[self.pos..self.pos + 4])
            .map_err(|_| "short unicode escape".to_string())?;
        let value = u16::from_str_radix(text, 16)
            .map_err(|_| format!("bad unicode escape {text:?}"))?;
        self.pos += 4;
        Ok(value)
    }

    fn array(&mut self) -> Result<Json, String> {
        self.pos += 1; // [
        let mut values = Vec::new();
        self.ws();
        if self.peek() == Some(b']') {
            self.pos += 1;
            return Ok(Json::Array(values));
        }
        loop {
            values.push(self.value()?);
            self.ws();
            match self.peek() {
                Some(b',') => self.pos += 1,
                Some(b']') => {
                    self.pos += 1;
                    return Ok(Json::Array(values));
                }
                _ => return Err(format!("expected , or ] at offset {}", self.pos)),
            }
        }
    }

    fn object(&mut self) -> Result<Json, String> {
        self.pos += 1; // {
        let mut map = BTreeMap::new();
        self.ws();
        if self.peek() == Some(b'}') {
            self.pos += 1;
            return Ok(Json::Object(map));
        }
        loop {
            self.ws();
            let key = self.string()?;
            self.ws();
            if self.peek() != Some(b':') {
                return Err(format!("expected : at offset {}", self.pos));
            }
            self.pos += 1;
            let value = self.value()?;
            map.insert(key, value);
            self.ws();
            match self.peek() {
                Some(b',') => self.pos += 1,
                Some(b'}') => {
                    self.pos += 1;
                    return Ok(Json::Object(map));
                }
                _ => return Err(format!("expected , or }} at offset {}", self.pos)),
            }
        }
    }
}

fn parse_json(text: &str) -> Result<Json, String> {
    Parser::new(text).parse()
}

// ---------------------------------------------------------------------------
// SHA-256. The cast seed is `sha256("moonbrook:cast:<index>")`; the comment
// seed is `sha256("moonbrook:<parts joined by :>")`. Both are hex/USHORT
// stable across hosts, so the roster and every page's block are reproducible
// without a dependency and without a clock.
// ---------------------------------------------------------------------------

const K: [u32; 64] = [
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1,
    0x923f82a4, 0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
    0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786,
    0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147,
    0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
    0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b,
    0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a,
    0x5b9cca4f, 0x682e6ff3, 0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
    0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
];

fn sha256_hex(parts: &[&str]) -> String {
    let mut text = String::from("moonbrook:");
    text.push_str(&parts.join(":"));
    let mut data = text.into_bytes();
    let bit_len = (data.len() as u64) * 8;
    data.push(0x80);
    while data.len() % 64 != 56 {
        data.push(0);
    }
    data.extend_from_slice(&bit_len.to_be_bytes());

    let mut h: [u32; 8] = [
        0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c,
        0x1f83d9ab, 0x5be0cd19,
    ];

    for chunk in data.chunks(64) {
        let mut w = [0u32; 64];
        for (index, bytes) in chunk.chunks(4).enumerate() {
            w[index] = u32::from_be_bytes([bytes[0], bytes[1], bytes[2], bytes[3]]);
        }
        for index in 16..64 {
            let s0 = w[index - 15].rotate_right(7) ^ w[index - 15].rotate_right(18) ^ (w[index - 15] >> 3);
            let s1 = w[index - 2].rotate_right(17) ^ w[index - 2].rotate_right(19) ^ (w[index - 2] >> 10);
            w[index] = w[index - 16]
                .wrapping_add(s0)
                .wrapping_add(w[index - 7])
                .wrapping_add(s1);
        }
        let (mut a, mut b, mut c, mut d, mut e, mut f, mut g, mut hh) =
            (h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7]);
        for index in 0..64 {
            let s1 = e.rotate_right(6) ^ e.rotate_right(11) ^ e.rotate_right(25);
            let ch = (e & f) ^ ((!e) & g);
            let temp1 = hh
                .wrapping_add(s1)
                .wrapping_add(ch)
                .wrapping_add(K[index])
                .wrapping_add(w[index]);
            let s0 = a.rotate_right(2) ^ a.rotate_right(13) ^ a.rotate_right(22);
            let maj = (a & b) ^ (a & c) ^ (b & c);
            let temp2 = s0.wrapping_add(maj);
            hh = g;
            g = f;
            f = e;
            e = d.wrapping_add(temp1);
            d = c;
            c = b;
            b = a;
            a = temp1.wrapping_add(temp2);
        }
        h[0] = h[0].wrapping_add(a);
        h[1] = h[1].wrapping_add(b);
        h[2] = h[2].wrapping_add(c);
        h[3] = h[3].wrapping_add(d);
        h[4] = h[4].wrapping_add(e);
        h[5] = h[5].wrapping_add(f);
        h[6] = h[6].wrapping_add(g);
        h[7] = h[7].wrapping_add(hh);
    }

    let mut out = String::with_capacity(64);
    for word in h {
        out.push_str(&format!("{word:08x}"));
    }
    out
}

fn seed(parts: &[&str]) -> u64 {
    let hex = sha256_hex(parts);
    u64::from_str_radix(&hex[..16], 16).unwrap_or(0)
}

fn seed_u32(parts: &[&str], modulus: u64) -> u64 {
    if modulus == 0 {
        return 0;
    }
    seed(parts) % modulus
}

// ---------------------------------------------------------------------------
// The cast (data) and the templates (data).
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Member {
    pub id: String,
    pub name: String,
    pub race: String,
    pub class: String,
    pub level: u32,
    pub faction: String,
    pub colour: String,
    pub guild: String,
    pub played_since: String,
    pub gear: String,
    pub seed: String,
    /// The producer's record is present and is not null.
    pub has_look: bool,
    pub look_reason: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Template {
    pub id: String,
    pub requires: Vec<String>,
    pub text: String,
    pub classes: Vec<String>,
    pub bands: Vec<String>,
    pub factions: Vec<String>,
}

const BANDS: [&str; 3] = ["low", "mid", "high"];
const UNIVERSAL: &str = "level";
const SOURCE_FACTS: &[&str] = &[
    "drop_npc", "drop_zone", "vendor_npc", "vendor_zone", "quest_name",
    "start_npc", "end_npc", "reward", "objective",
];

fn band(level: u32) -> &'static str {
    if level < 45 {
        "low"
    } else if level < 55 {
        "mid"
    } else {
        "high"
    }
}

fn voice_matches(template: &Template, member: &Member) -> bool {
    if !template.classes.is_empty() && !template.classes.iter().any(|c| c == &member.class) {
        return false;
    }
    if !template.bands.is_empty() && !template.bands.iter().any(|b| b == band(member.level)) {
        return false;
    }
    if !template.factions.is_empty() && !template.factions.iter().any(|f| f == &member.faction) {
        return false;
    }
    true
}

/// Parse and validate one page kind's template file. Validation is strict:
/// a placeholder must be declared in `requires` (or be the universal
/// `{level}`), a voice key must be one of the three known names, and a band
/// must be real. A malformed template is a build error, never a silently
/// dropped comment.
pub fn parse_templates(json: &str, kind: &str) -> Result<Vec<Template>, String> {
    let root = parse_json(json).map_err(|e| format!("{kind} templates: {e}"))?;
    let entries = root
        .get("templates")
        .and_then(Json::as_array)
        .ok_or_else(|| format!("{kind} templates: missing \"templates\" array"))?;
    let mut out = Vec::with_capacity(entries.len());
    let mut seen = BTreeSet::new();
    for (index, entry) in entries.iter().enumerate() {
        let id = entry
            .get("id")
            .and_then(Json::as_str)
            .ok_or_else(|| format!("{kind} templates[{index}]: missing id"))?
            .to_string();
        if !seen.insert(id.clone()) {
            return Err(format!("{kind} templates: duplicate id {id:?}"));
        }
        let requires = entry
            .get("requires")
            .and_then(Json::as_array)
            .ok_or_else(|| format!("{kind} template {id:?}: missing requires"))?
            .iter()
            .map(|value| {
                value
                    .as_str()
                    .map(str::to_string)
                    .ok_or_else(|| format!("{kind} template {id:?}: requires must be strings"))
            })
            .collect::<Result<Vec<String>, String>>()?;
        let text = entry
            .get("text")
            .and_then(Json::as_str)
            .ok_or_else(|| format!("{kind} template {id:?}: missing text"))?
            .to_string();
        let voice = entry.get("voice").cloned().unwrap_or(Json::Object(BTreeMap::new()));
        let voice_map = voice
            .as_object()
            .ok_or_else(|| format!("{kind} template {id:?}: voice must be an object"))?;
        let mut classes = Vec::new();
        let mut bands = Vec::new();
        let mut factions = Vec::new();
        for (key, value) in voice_map {
            match key.as_str() {
                "classes" => classes = string_list(value, &id, "classes")?,
                "bands" => {
                    bands = string_list(value, &id, "bands")?;
                    for band_name in &bands {
                        if !BANDS.contains(&band_name.as_str()) {
                            return Err(format!(
                                "{kind} template {id:?}: unknown level band {band_name:?}"
                            ));
                        }
                    }
                }
                "factions" => factions = string_list(value, &id, "factions")?,
                other => {
                    return Err(format!(
                        "{kind} template {id:?}: unknown voice key {other:?}"
                    ))
                }
            }
        }

        // Every placeholder must be declared, or be the commenter's own
        // level (a fact the generator supplies for every comment, not a page
        // fact). An undeclared placeholder would print an empty slot, which
        // is how a template lies.
        let placeholders: BTreeSet<String> = placeholders(&text);
        for name in &placeholders {
            if name == UNIVERSAL {
                continue;
            }
            if !requires.iter().any(|required| required == name) {
                return Err(format!(
                    "{kind} template {id:?}: uses undeclared fact {name:?}"
                ));
            }
        }
        out.push(Template { id, requires, text, classes, bands, factions });
    }
    Ok(out)
}

fn string_list(value: &Json, id: &str, key: &str) -> Result<Vec<String>, String> {
    value
        .as_array()
        .ok_or_else(|| format!("template {id:?}: voice.{key} must be an array"))?
        .iter()
        .map(|item| {
            item.as_str()
                .map(str::to_string)
                .ok_or_else(|| format!("template {id:?}: voice.{key} must be strings"))
        })
        .collect()
}

fn placeholders(text: &str) -> BTreeSet<String> {
    let mut out = BTreeSet::new();
    let bytes = text.as_bytes();
    let mut index = 0;
    while index < bytes.len() {
        if bytes[index] == b'{' {
            if let Some(close) = text[index..].find('}') {
                let name = &text[index + 1..index + close];
                if !name.is_empty() && !name.contains(|c: char| !c.is_ascii_lowercase() && c != '_') {
                    out.insert(name.to_string());
                }
                index += close + 1;
                continue;
            }
        }
        index += 1;
    }
    out
}

/// Fill a template's placeholders. Every placeholder is declared and every
/// declared fact is present by construction; a missing key is an error, not
/// an empty string, because an empty slot would read as a sentence gap.
fn fill(text: &str, facts: &BTreeMap<String, String>) -> Result<String, String> {
    let mut out = String::with_capacity(text.len());
    let bytes = text.as_bytes();
    let mut index = 0;
    while index < bytes.len() {
        if bytes[index] == b'{' {
            if let Some(close) = text[index..].find('}') {
                let name = &text[index + 1..index + close];
                match facts.get(name) {
                    Some(value) => {
                        out.push_str(value);
                        index += close + 1;
                        continue;
                    }
                    None => return Err(format!("template uses fact {name:?} with no value")),
                }
            }
        }
        let ch = text[index..]
            .chars()
            .next()
            .ok_or("template ended early")?;
        out.push(ch);
        index += ch.len_utf8();
    }
    Ok(out)
}

// ---------------------------------------------------------------------------
// The block.
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Comment {
    pub id: String,
    pub avatar: String,
    pub name: String,
    pub initial: String,
    pub race: String,
    pub class: String,
    pub level: u32,
    pub realm: String,
    pub guild: String,
    pub played_since: String,
    pub colour: String,
    pub ink: String,
    pub age: String,
    pub body: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Block {
    pub title: &'static str,
    pub fiction: &'static str,
    pub anchor: &'static str,
    pub comments: Vec<Comment>,
}

const MIN_COMMENTS: u32 = 3;
const MAX_COMMENTS: u32 = 6;
const ANCHOR: &str = "14 June 2007";
const REALM: &str = "Moonbrook";
const AGES: [u64; 8] = [37, 245, 1500, 3000, 9000, 16000, 30000, 60000];

/// The fixed cast and the two template files, compiled in from the committed
/// data. They are data, not code: `make_cast.py` writes the roster and
/// `comments.rs` reads these bytes.
pub const CAST_JSON: &str = include_str!("../../comments/cast.json");
pub const ITEM_TEMPLATES: &str = include_str!("../../comments/item.json");
pub const QUEST_TEMPLATES: &str = include_str!("../../comments/quest.json");

/// The parsed cast, computed once per process. `CAST_JSON` is a
/// compile-time constant and the parse is deterministic, so this returns
/// the same value on every call — the cache changes no byte and no error,
/// it only stops a 331 KB re-parse per page (profiled 2026-12-15: every
/// sampled page spent its time inside `parse_json`).
fn cast_cached() -> &'static Result<Vec<Member>, String> {
    static CAST: OnceLock<Result<Vec<Member>, String>> = OnceLock::new();
    CAST.get_or_init(|| {
        let root = parse_json(CAST_JSON).map_err(|e| format!("cast.json: {e}"));
        root.and_then(build_cast)
    })
}

fn build_cast(root: Json) -> Result<Vec<Member>, String> {
    let entries = root
        .get("members")
        .and_then(Json::as_array)
        .ok_or("cast.json: missing members array")?;
    let mut members = Vec::with_capacity(entries.len());
    for (index, entry) in entries.iter().enumerate() {
        let member = Member {
            id: entry
                .get("id")
                .and_then(Json::as_str)
                .ok_or_else(|| format!("cast[{index}]: missing id"))?
                .to_string(),
            name: entry
                .get("name")
                .and_then(Json::as_str)
                .ok_or_else(|| format!("cast[{index}]: missing name"))?
                .to_string(),
            race: entry
                .get("race")
                .and_then(Json::as_str)
                .ok_or_else(|| format!("cast[{index}]: missing race"))?
                .to_string(),
            class: entry
                .get("class")
                .and_then(Json::as_str)
                .ok_or_else(|| format!("cast[{index}]: missing class"))?
                .to_string(),
            level: entry
                .get("level")
                .and_then(Json::as_f64)
                .filter(|value| value.is_finite() && *value >= 0.0 && value.fract() == 0.0)
                .and_then(|value| u32::try_from(value as u64).ok())
                .ok_or_else(|| format!("cast[{index}]: missing or invalid level"))?,
            faction: entry
                .get("faction")
                .and_then(Json::as_str)
                .ok_or_else(|| format!("cast[{index}]: missing faction"))?
                .to_string(),
            colour: entry
                .get("colour")
                .and_then(Json::as_str)
                .ok_or_else(|| format!("cast[{index}]: missing colour"))?
                .to_string(),
            guild: entry
                .get("guild")
                .and_then(Json::as_str)
                .unwrap_or("")
                .to_string(),
            played_since: entry
                .get("played_since")
                .and_then(Json::as_str)
                .unwrap_or("")
                .to_string(),
            gear: entry
                .get("gear")
                .and_then(Json::as_str)
                .unwrap_or("")
                .to_string(),
            seed: entry
                .get("seed")
                .and_then(Json::as_str)
                .ok_or_else(|| format!("cast[{index}]: missing seed"))?
                .to_string(),
            // The embedder copies the producer's record as `look`; a null or
            // absent record means the tables did not resolve an appearance.
            has_look: entry.get("look").and_then(Json::as_object).is_some(),
            look_reason: entry
                .get("look_reason")
                .and_then(Json::as_str)
                .map(str::to_string),
        };
        if !is_colour(&member.colour) {
            return Err(format!("cast[{index}]: bad colour {:?}", member.colour));
        }
        if member.id != member.name.to_lowercase() {
            return Err(format!("cast[{index}]: id is not the lowercased name"));
        }
        members.push(member);
    }
    if members.len() != 100 {
        return Err(format!("cast.json: expected 100 members, found {}", members.len()));
    }
    let mut ids = BTreeSet::new();
    for member in &members {
        if !ids.insert(member.id.clone()) {
            return Err(format!("cast.json: duplicate id {:?}", member.id));
        }
    }
    Ok(members)
}

/// Public cast accessor: a fresh owned copy of the once-parsed cast. The
/// clone is per call and tiny (100 members); the parse happens once.
pub fn cast() -> Result<Vec<Member>, String> {
    cast_cached().clone()
}

fn is_colour(value: &str) -> bool {
    let bytes = value.as_bytes();
    bytes.len() == 7
        && bytes[0] == b'#'
        && bytes[1..].iter().all(|b| b.is_ascii_hexdigit())
}

fn ink(colour: &str) -> String {
    let value = colour.trim_start_matches('#');
    let red = u8::from_str_radix(&value[0..2], 16).unwrap_or(0) as u32;
    let green = u8::from_str_radix(&value[2..4], 16).unwrap_or(0) as u32;
    let blue = u8::from_str_radix(&value[4..6], 16).unwrap_or(0) as u32;
    if (red * 299 + green * 587 + blue * 114) / 1000 > 150 {
        "#101010".to_string()
    } else {
        "#ffffff".to_string()
    }
}

/// A stable cast order for one page: Fisher-Yates over seed-derived picks.
fn shuffled(members: &[Member], kind: &str, page_id: &str) -> Vec<Member> {
    let mut order: Vec<Member> = members.to_vec();
    for position in (1..order.len()).rev() {
        let choice = seed_u32(&[kind, page_id, "cast", &position.to_string()], (position + 1) as u64) as usize;
        order.swap(position, choice as usize);
    }
    order
}

fn age_label(minutes: u64) -> String {
    if minutes < 60 {
        return if minutes == 1 {
            "1 minute ago".to_string()
        } else {
            format!("{minutes} minutes ago")
        };
    }
    let hours = minutes / 60;
    if hours < 24 {
        return if hours == 1 {
            "1 hour ago".to_string()
        } else {
            format!("{hours} hours ago")
        };
    }
    let days = hours / 24;
    if days == 1 {
        return "yesterday".to_string();
    }
    if days < 7 {
        return format!("{days} days ago");
    }
    if days < 30 {
        let weeks = days / 7;
        return if weeks == 1 {
            "1 week ago".to_string()
        } else {
            format!("{weeks} weeks ago")
        };
    }
    let months = days / 30;
    if months == 1 {
        "1 month ago".to_string()
    } else {
        format!("{months} months ago")
    }
}

/// The comment block for one page. `facts` is the page's own vocabulary and
/// nothing else: no drop chance, no price, no figure. `floor` is the page's
/// level requirement; a member below it is not drawn and never promoted.
pub fn block(
    kind: &str,
    page_id: &str,
    facts: &BTreeMap<String, String>,
    floor: Option<u32>,
) -> Result<Option<Block>, String> {
    block_in(kind, page_id, facts, floor, None)
}

/// The parsed template set for one page kind, computed once per process —
/// same reasoning as `cast_cached`: the JSON is a compile-time constant and
/// the parse is deterministic; re-parsing it per page was the render's
/// whole wall time. Kind is validated by the caller before this runs.
fn templates_cached(kind: &str) -> &'static Result<Vec<Template>, String> {
    static ITEM: OnceLock<Result<Vec<Template>, String>> = OnceLock::new();
    static QUEST: OnceLock<Result<Vec<Template>, String>> = OnceLock::new();
    match kind {
        "item" => ITEM.get_or_init(|| parse_templates(ITEM_TEMPLATES, "item")),
        "quest" => QUEST.get_or_init(|| parse_templates(QUEST_TEMPLATES, "quest")),
        _ => unreachable!("block_in validates the kind before parsing"),
    }
}

/// `block` with the avatar cache root pinned: `None` reads the repo's live
/// cache (the render path, warm after a bake); `Some(root)` pins the cache
/// state so goldens and tests stay byte-stable regardless of which PNGs a
/// bake has left on disk (the determinism contract).
pub fn block_in(
    kind: &str,
    page_id: &str,
    facts: &BTreeMap<String, String>,
    floor: Option<u32>,
    avatar_root: Option<&std::path::Path>,
) -> Result<Option<Block>, String> {
    let parsed = match kind {
        "item" => templates_cached("item"),
        "quest" => templates_cached("quest"),
        other => return Err(format!("comments: unknown page kind {other:?}")),
    };
    let templates = match parsed {
        Ok(templates) => templates,
        Err(error) => return Err(error.clone()),
    };
    let eligible: Vec<&Template> = templates
        .iter()
        .filter(|entry| entry.requires.iter().all(|name| facts.get(name).map(|v| !v.is_empty()).unwrap_or(false)))
        .collect();
    if eligible.is_empty() {
        return Ok(None);
    }
    let cast = cast_cached().as_ref().map_err(Clone::clone)?;
    let roster: Vec<Member> = cast
        .iter()
        .filter(|member| floor.map(|floor| member.level >= floor).unwrap_or(true))
        .filter(|member| eligible.iter().any(|entry| voice_matches(entry, member)))
        .cloned()
        .collect();
    if roster.is_empty() {
        return Ok(None);
    }
    let mut order = shuffled(&roster, kind, page_id);
    // The earliest commenter who can cite a named source opens the thread, so
    // the page's own subject is in the first slot rather than the fourth.
    // The rotation is deterministic: the position is a property of the page
    // and the cast, not of any clock or request.
    let own_before: Vec<Vec<&Template>> = order
        .iter()
        .map(|member| {
            eligible
                .iter()
                .copied()
                .filter(|entry| voice_matches(entry, member))
                .collect()
        })
        .collect();
    let prefer = own_before.iter().position(|list| {
        list.iter()
            .any(|entry| placeholders(&entry.text).iter().any(|name| SOURCE_FACTS.contains(&name.as_str())))
    });
    if let Some(position) = prefer {
        order.rotate_left(position);
    }
    let own: Vec<Vec<&Template>> = order
        .iter()
        .map(|member| {
            eligible
                .iter()
                .copied()
                .filter(|entry| voice_matches(entry, member))
                .collect()
        })
        .collect();

    let count = (MIN_COMMENTS
        + seed_u32(&[kind, page_id, "count"], (MAX_COMMENTS - MIN_COMMENTS + 1) as u64) as u32)
        .min(order.len() as u32);

    let mut used: BTreeSet<String> = BTreeSet::new();
    let mut comments = Vec::with_capacity(count as usize);
    for index in 0..count {
        let member = &order[index as usize];
        let candidates = &own[index as usize];
        let mut ordered: Vec<&Template> = candidates.to_vec();
        ordered.sort_by_key(|entry| seed(&[kind, page_id, "template", &entry.id]));
        let start = seed_u32(&[kind, page_id, "template-pick", &index.to_string()], ordered.len() as u64) as usize;
        let chosen = (0..ordered.len()).find_map(|step| {
            let entry = ordered[(start + step) % ordered.len()];
            if used.contains(&entry.id) {
                None
            } else {
                used.insert(entry.id.clone());
                Some(entry)
            }
        });
        let entry = match chosen {
            Some(entry) => entry,
            None => ordered[start % ordered.len()],
        };
        let mut local = facts.clone();
        // The honesty fence: the body must carry no digit, because a digit
        // reads as a figure about the page. Page facts (item/quest/NPC names)
        // can contain digits in the live data, so they are de-digitised for
        // the simulated comment; the page itself still renders them exactly.
        for value in local.values_mut() {
            *value = value.chars().map(|c| if c.is_ascii_digit() { '\u{a7}' } else { c }).collect();
        }
        local.insert(UNIVERSAL.to_string(), member.level.to_string());
        let body = fill(&entry.text, &local)?;
        if body.as_bytes().iter().any(u8::is_ascii_digit) {
            // The honesty fence: a number in a comment would read as data
            // about the page, and no template may print one. This is a build
            // error, not a filter, so a future template cannot smuggle a
            // drop chance past the gate.
            return Err(format!(
                "comments: template {} on {kind}/{page_id} prints a figure: {body:?}",
                entry.id
            ));
        }
        let minutes = AGES[(index as usize) % AGES.len()]
            + seed_u32(&[kind, page_id, "jitter", &index.to_string()], 41);
        let initial = member.name.chars().next().map(|c| c.to_ascii_uppercase()).unwrap_or('?');
        let avatar = match avatar_root {
            Some(root) => crate::avatars::markup_in(root, &member.id, initial, &member.colour, member.has_look),
            None => crate::avatars::markup(&member.id, initial, &member.colour, member.has_look),
        };
        comments.push(Comment {
            id: member.id.clone(),
            avatar,
            name: member.name.clone(),
            initial: initial.to_string(),
            race: member.race.clone(),
            class: member.class.clone(),
            level: member.level,
            realm: REALM.to_string(),
            guild: member.guild.clone(),
            played_since: member.played_since.clone(),
            colour: member.colour.clone(),
            ink: ink(&member.colour),
            age: age_label(minutes),
            body,
        });
    }

    Ok(Some(Block {
        title: "The Moonbrook Archive",
        fiction: "Simulated players from a realm that does not exist. Nothing below is data.",
        anchor: ANCHOR,
        comments,
    }))
}

/// The item page's comment facts: the page's own vocabulary, and nothing
/// else. No drop chance, no price, no level figure — a number here would
/// read as data about the page, and the honesty fence forbids it.
///
/// The builder lives in this module, not in the caller, so the whole
/// comment path — the facts a template may cite, the template selection,
/// the rendering and the provenance gate — is one gated module.
pub fn item_facts(
    model: &ReadModel,
    item: &Item,
    drops: &[ItemDrop],
) -> BTreeMap<String, String> {
    let mut facts = BTreeMap::new();
    if let Some(name) = item.name.answered() {
        facts.insert("name".to_string(), name.clone());
    }
    if let Some(quality) = item.quality.answered() {
        facts.insert("quality_name".to_string(), quality.clone());
    }
    if let Some(class) = item.item_class.answered() {
        facts.insert("item_class".to_string(), class.clone());
    }
    let drop = drops.iter().find(|drop| {
        drop.source_id != 0 && drop.name.answered().is_some()
    });
    if let Some(drop) = drop {
        if let Some(name) = drop.name.answered() {
            facts.insert("drop_npc".to_string(), name.clone());
        }
        if let Some(zone) = drop.zone.answered() {
            facts.insert("drop_zone".to_string(), zone.clone());
        }
        if let Some(extra) = drop.extra.answered() {
            facts.insert("drop_type".to_string(), extra.clone());
        }
    }
    if let Some(starts) = item.starts_quest.answered() {
        if let Ok(Some(quest)) = model.quest(*starts) {
            if let Some(name) = quest.name.answered() {
                facts.insert("quest_name".to_string(), name.clone());
            }
        }
    }
    facts
}

/// The quest page's comment facts, from the row, its detail record, its
/// objective rows and its reward rows. No XP figure, no fee, no requirement
/// number — the page already prints those, and a comment must not add a
/// figure to them.
pub fn quest_facts(
    quest: &Quest,
    detail: Option<&QuestDetail>,
    objectives: &[QuestObjective],
    rewards: &[QuestReward],
) -> BTreeMap<String, String> {
    let mut facts = BTreeMap::new();
    if let Some(name) = quest.name.answered() {
        facts.insert("quest_name".to_string(), name.clone());
    }
    if let Some(zone) = quest.zone.answered() {
        facts.insert("zone".to_string(), zone.clone());
    }
    if let Some(faction) = quest.faction.answered() {
        // "Both" is the page saying no side is excluded; a comment that says
        // half of the players cannot take it would contradict the page.
        if faction != "Both" {
            facts.insert("faction".to_string(), faction.clone());
        }
    }
    if let Some(npc) = quest.start_npc.answered() {
        if let Some(item) = npc.strip_prefix("the item ") {
            facts.insert("start_item".to_string(), item.to_string());
        } else {
            facts.insert("start_npc".to_string(), npc.clone());
        }
    }
    if let Some(npc) = quest.end_npc.answered() {
        facts.insert("end_npc".to_string(), npc.clone());
    }
    if let Some(objective) = objectives.first() {
        let text = objective
            .target_name
            .answered()
            .map(|value| value.clone())
            .or_else(|| objective.text.answered().map(|value| value.clone()))
            .unwrap_or_default();
        if !text.is_empty() {
            facts.insert("objective".to_string(), text);
        }
    }
    if let Some(reward) = rewards.first() {
        if let Some(name) = reward.name.answered() {
            facts.insert("reward".to_string(), name.clone());
        }
    }
    if let Some(detail) = detail {
        if let Some(next) = detail.next.first().and_then(|quest_ref| quest_ref.name.clone()) {
            if !next.is_empty() {
                facts.insert("chain_next".to_string(), next);
            }
        }
        if let Some(previous) = detail.pre.first().and_then(|quest_ref| quest_ref.name.clone()) {
            if !previous.is_empty() {
                facts.insert("chain_pre".to_string(), previous);
            }
        }
        if let Some(repeatable) = detail.repeatable.answered() {
            if *repeatable != 0 {
                facts.insert("repeatable".to_string(), "yes".to_string());
            }
        }
    }
    facts
}

fn esc(value: &str) -> String {
    let mut out = String::with_capacity(value.len());
    for ch in value.chars() {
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

/// The section the page appends below the answer. The fiction line is not a
/// footer: it is the first thing under the heading, so a reader cannot take
/// the block for data.
pub fn section(block: &Block) -> String {
    let mut out = String::new();
    let _ = write!(
        out,
        "<section class=\"comments\" id=\"moonbrook-archive\" data-comments=\"moonbrook\">\n\
         <h2>{}</h2>\n\
         <p class=\"comments-fiction\">{}</p>\n\
         <p class=\"comments-anchor\">{}</p>\n\
         <ol class=\"comments-list\">\n",
        esc(block.title),
        esc(block.fiction),
        esc(block.anchor),
    );
    for comment in &block.comments {
        let _ = write!(
            out,
            "<li class=\"comment\">\n\
             <p class=\"comment-head\">{} <span class=\"comment-name\" style=\"color:{}\">{}</span> \
             <span class=\"comment-meta\">Level {}, {} · {}, {}, {} — {}</span></p>\n\
             <p class=\"comment-body\">{}</p>\n\
             <p class=\"comment-age\">{}</p>\n\
             </li>\n",
            &comment.avatar,
            esc(&comment.colour),
            esc(&comment.name),
            comment.level,
            esc(&comment.race),
            esc(&comment.class),
            esc(&comment.realm),
            esc(&comment.guild),
            esc(&comment.played_since),
            esc(&comment.body),
            esc(&comment.age),
        );
    }
    out.push_str("</ol>\n</section>\n");
    out
}

// ---------------------------------------------------------------------------
// Provenance gate.
// ---------------------------------------------------------------------------

pub mod provenance {
    //! The `commenter-provenance` gate. It fails the build if any module on
    //! the comment path names real player data. Simulated cast only.
    //!
    //! The forbidden names are the predecessor's real-data surfaces: the
    //! character database directory, player-data exports and addon exports.
    //! They are assembled here rather than written as literals so the gate's
    //! own source cannot trip it; a planted module still trips it, because
    //! the assembled string is what the scan looks for.

    use std::path::Path;

    /// The forbidden surfaces, assembled at runtime so the gate's own source
    /// carries no literal that would trip it: the character database
    /// directory, player-data exports and addon exports.
    fn forbidden() -> Vec<String> {
        vec![
            format!("wow-sync/databases/{}/", "characters"),
            format!("{}/", "characters"),
            "arm".to_string() + "ory",
            "addon ".to_string() + "dump",
            "addon-".to_string() + "dump",
            "addon ".to_string() + "dumps",
        ]
    }

    #[derive(Debug, Clone, PartialEq, Eq)]
    pub struct Violation {
        pub path: String,
        pub line: usize,
        pub needle: String,
    }

    /// Scan `root` (the repository root) for the comment path: the cast and
    /// template data, and the renderer module itself. Any hit is a build
    /// failure.
    pub fn gate(root: &Path) -> Result<Vec<Violation>, String> {
        let mut paths: Vec<std::path::PathBuf> = Vec::new();
        let data_dir = root.join("site/comments");
        if !data_dir.is_dir() {
            return Err(format!(
                "commenter-provenance: missing comment data directory {}",
                data_dir.display()
            ));
        }
        let mut entries: Vec<_> = std::fs::read_dir(&data_dir)
            .map_err(|e| format!("commenter-provenance: read_dir {}: {e}", data_dir.display()))?
            .filter_map(|entry| entry.ok())
            .map(|entry| entry.path())
            .filter(|path| path.is_file())
            .collect();
        entries.sort();
        paths.extend(entries);
        let module = root.join("site/render/src/comments.rs");
        if !module.is_file() {
            return Err(format!(
                "commenter-provenance: missing comment module {}",
                module.display()
            ));
        }
        paths.push(module);

        let mut violations = Vec::new();
        for path in paths {
            let text = match std::fs::read_to_string(&path) {
                Ok(text) => text,
                Err(err) => {
                    violations.push(Violation {
                        path: path.display().to_string(),
                        line: 0,
                        needle: format!("unreadable: {err}"),
                    });
                    continue;
                }
            };
            for (index, line) in text.lines().enumerate() {
                for needle in forbidden() {
                    if line.to_ascii_lowercase().contains(&needle.to_ascii_lowercase()) {
                        violations.push(Violation {
                            path: path.display().to_string(),
                            line: index + 1,
                            needle: (*needle).to_string(),
                        });
                    }
                }
            }
        }
        Ok(violations)
    }

    /// The build gate: prints every violation and returns `false` when the
    /// comment path names real player data.
    pub fn check_build(root: &Path) -> bool {
        match gate(root) {
            Ok(violations) if violations.is_empty() => true,
            Ok(violations) => {
                eprintln!("commenter-provenance: FAIL — the comment path names real player data:");
                for violation in violations {
                    eprintln!(
                        "  {}:{}: {}",
                        violation.path, violation.line, violation.needle
                    );
                }
                false
            }
            Err(message) => {
                eprintln!("commenter-provenance: FAIL — {message}");
                false
            }
        }
    }
}

// ---------------------------------------------------------------------------
// Tests.
// ---------------------------------------------------------------------------

#[cfg(test)]
mod tests {
    use super::*;

    fn facts(pairs: &[(&str, &str)]) -> BTreeMap<String, String> {
        pairs
            .iter()
            .map(|(key, value)| ((*key).to_string(), (*value).to_string()))
            .collect()
    }

    fn repo_root() -> std::path::PathBuf {
        // The repository root is the ancestor of the manifest that carries
        // site/comments; robust to the manifest's depth and to running the
        // bin from any profile directory.
        let mut dir = std::path::PathBuf::from(env!("CARGO_MANIFEST_DIR"));
        loop {
            if dir.join("site/comments").is_dir() {
                return dir;
            }
            match dir.parent() {
                Some(parent) => dir = parent.to_path_buf(),
                None => panic!("repository root (with site/comments) not found"),
            }
        }
    }

    #[test]
    fn sha256_matches_the_python_cast_build() {
        // The Rust hash must equal the hash make_cast.py used, byte for byte,
        // or a roster member's seed would silently change identity.
        let members = cast().expect("cast.json builds");
        for (index, member) in members.iter().enumerate() {
            let expected = sha256_hex(&["cast", &index.to_string()]);
            assert_eq!(&expected[..16], member.seed, "member {index} seed drifted");
        }
    }

    #[test]
    fn templates_validate_against_their_own_requires() {
        let item = parse_templates(ITEM_TEMPLATES, "item").expect("item templates");
        let quest = parse_templates(QUEST_TEMPLATES, "quest").expect("quest templates");
        assert!(item.len() >= 6);
        assert!(quest.len() >= 6);
        for template in item.iter().chain(quest.iter()) {
            for placeholder in placeholders(&template.text) {
                assert!(
                    template.requires.iter().any(|name| name == &placeholder)
                        || placeholder == UNIVERSAL,
                    "template {} uses undeclared {placeholder}",
                    template.id
                );
            }
        }
    }

    #[test]
    fn a_page_without_a_fact_never_selects_the_template() {
        // The honesty fence: with only generic facts, no template that names
        // a drop NPC may render, so the block cannot mention one.
        let generic = facts(&[("name", "Test Blade")]);
        let block = block("item", "12", &generic, None)
            .expect("block builds")
            .expect("generic templates still apply");
        assert!(block.comments.iter().all(|comment| !comment.body.contains("Test Grum")));
        assert!(block.comments.iter().all(|comment| !comment.body.as_bytes().iter().any(u8::is_ascii_digit)));
    }

    #[test]
    fn the_block_is_byte_stable_for_a_page() {
        let page = facts(&[
            ("name", "Test Blade"),
            ("drop_npc", "Test Grum"),
            ("drop_zone", "Test Woods"),
            ("vendor_npc", "Test Merchant"),
            ("quest_name", "Test Quest"),
            ("quality_name", "Common"),
            ("item_class", "Weapon"),
        ]);
        let first = block("item", "12", &page, None).expect("block").expect("block exists");
        let second = block("item", "12", &page, None).expect("block").expect("block exists");
        assert_eq!(section(&first), section(&second));
        assert!((3usize..=6usize).contains(&first.comments.len()));
        // Every commenter is a roster member, and no body prints a figure.
        let members = cast().expect("cast");
        for comment in &first.comments {
            assert!(members.iter().any(|member| member.name == comment.name));
            assert!(!comment.body.as_bytes().iter().any(u8::is_ascii_digit));
        }
    }

    #[test]
    fn a_page_id_changes_the_block() {
        let page = facts(&[("name", "Test Blade"), ("drop_npc", "Test Grum"), ("drop_zone", "Test Woods")]);
        let one = block("item", "12", &page, None).expect("block").expect("block exists");
        let two = block("item", "13", &page, None).expect("block").expect("block exists");
        assert_ne!(section(&one), section(&two));
    }

    #[test]
    fn a_member_below_the_floor_is_never_drawn() {
        let page = facts(&[("name", "Test Blade"), ("drop_npc", "Test Grum"), ("drop_zone", "Test Woods")]);
        let block = block("item", "12", &page, Some(60)).expect("block").expect("block exists");
        assert!(block.comments.iter().all(|comment| comment.level >= 60));
        // The roster is not empty at 60, so the floor is a filter, not a hole.
        assert!(!block.comments.is_empty());
    }

    #[test]
    fn quest_pages_use_quest_facts_and_never_print_numbers() {
        let page = facts(&[
            ("quest_name", "Test Quest"),
            ("objective", "Test Beast"),
            ("start_npc", "Test Giver"),
            ("end_npc", "Test Finisher"),
            ("reward", "Test Token"),
            ("faction", "Alliance"),
            ("repeatable", "yes"),
        ]);
        let block = block("quest", "77", &page, Some(10))
            .expect("block")
            .expect("block exists");
        assert!(!block.comments.is_empty());
        for comment in &block.comments {
            assert!(!comment.body.as_bytes().iter().any(u8::is_ascii_digit));
            assert!(comment.level >= 10);
        }
    }

    #[test]
    fn the_clean_comment_tree_passes_the_provenance_gate() {
        let root = repo_root();
        let violations = provenance::gate(&root).expect("gate runs");
        assert!(
            violations.is_empty(),
            "comment path names real player data: {violations:?}"
        );
    }

    #[test]
    fn the_provenance_gate_fails_a_clean_room_plant() {
        // Clean-room plant: copy the real comment path into a temp tree,
        // plant one real-player-data reference in the copy, and assert the
        // gate fails. The real tree is never touched.
        let root = std::env::temp_dir().join(format!(
            "notthott-comments-plant-{}-{}",
            std::process::id(),
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map(|age| age.as_nanos())
                .unwrap_or(0)
        ));
        let _ = std::fs::remove_dir_all(&root);
        std::fs::create_dir_all(root.join("site/comments")).unwrap();
        std::fs::create_dir_all(root.join("site/render/src")).unwrap();

        for entry in std::fs::read_dir(repo_root().join("site/comments")).unwrap() {
            let entry = entry.unwrap();
            let path = entry.path();
            if !path.is_file() {
                continue; // skip subdirectories such as goldens/
            }
            std::fs::copy(&path, root.join("site/comments").join(entry.file_name())).unwrap();
        }
        let source = repo_root().join("site/render/src/comments.rs");
        assert!(source.is_file(), "plant source missing: {source:?}");
        std::fs::copy(&source, root.join("site/render/src/comments.rs")).unwrap();
        // Plant in a copy of the real module: the rest of the comment path is
        // the real, clean tree, so the failure is attributable to the plant.
        let mut options = std::fs::OpenOptions::new();
        options.append(true);
        let mut planted = options
            .open(root.join("site/render/src/comments.rs"))
            .unwrap();
        use std::io::Write as _;
        // Assembled at runtime so this file's own source carries no literal
        // the gate would flag; the planted copy still carries the contiguous
        // path and is caught.
        let plant = format!(
            "// planted real-player-data reference: {}{}{}",
            "wow-sync/databases/",
            "characters",
            "/planted.csv"
        );
        writeln!(planted, "{plant}").unwrap();

        let violations = provenance::gate(&root).expect("gate runs on the clean-room tree");
        assert!(
            violations.iter().any(|violation| violation.path.contains("comments.rs")
                && violation.needle.contains("characters")),
            "plant not caught: {violations:?}"
        );
        assert!(!provenance::check_build(&root), "gate let the plant through");

        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn the_golden_item_block_is_stable() {
        // Byte-stability is proven against a PINNED avatar cache, not the
        // repo's live one: which PNGs a bake has left on disk must not
        // decide the verdict (determinism contract). Cold (empty cache:
        // coloured discs) and warm (every commenter's PNG planted: <img>
        // busts) are both golden; the render path (`block`) keeps reading
        // the live cache.
        let page = facts(&[
            ("name", "Test Blade"),
            ("drop_npc", "Test Grum"),
            ("drop_zone", "Test Woods"),
            ("vendor_npc", "Test Merchant"),
            ("quest_name", "Test Quest"),
            ("quality_name", "Common"),
            ("item_class", "Weapon"),
        ]);
        let cold_dir = repo_root().join("target/golden-cache-cold");
        let warm_dir = repo_root().join("target/golden-cache-warm");
        let _ = std::fs::remove_dir_all(&cold_dir);
        let _ = std::fs::remove_dir_all(&warm_dir);
        std::fs::create_dir_all(&cold_dir).expect("cold cache dir");
        std::fs::create_dir_all(&warm_dir).expect("warm cache dir");
        let cold_block = block_in("item", "12", &page, None, Some(&cold_dir))
            .expect("block")
            .expect("block exists");
        let cold_rendered = section(&cold_block);
        // Plant a PNG per commenter in the roster, then render warm.
        for comment in &cold_block.comments {
            std::fs::write(warm_dir.join(format!("{}.png", comment.id)), b"\x89PNG\r\n\x1a\n")
                .expect("plant warm png");
        }
        let warm_block = block_in("item", "12", &page, None, Some(&warm_dir))
            .expect("block")
            .expect("block exists");
        let warm_rendered = section(&warm_block);
        let _ = std::fs::remove_dir_all(&cold_dir);
        let _ = std::fs::remove_dir_all(&warm_dir);
        let golden_cold = repo_root().join("site/comments/goldens/item-12.txt");
        let golden_warm = repo_root().join("site/comments/goldens/item-12-warm.txt");
        if std::env::var_os("NOTTHOTT_UPDATE_GOLDENS").is_some() {
            std::fs::write(&golden_cold, &cold_rendered).expect("write cold golden");
            std::fs::write(&golden_warm, &warm_rendered).expect("write warm golden");
            return;
        }
        let committed_cold = std::fs::read_to_string(&golden_cold)
            .unwrap_or_else(|err| panic!("read golden {}: {err}", golden_cold.display()));
        assert_eq!(committed_cold, cold_rendered, "the cold item block is not byte-stable; re-run with NOTTHOTT_UPDATE_GOLDENS");
        let committed_warm = std::fs::read_to_string(&golden_warm)
            .unwrap_or_else(|err| panic!("read golden {}: {err}", golden_warm.display()));
        assert_eq!(committed_warm, warm_rendered, "the warm item block is not byte-stable; re-run with NOTTHOTT_UPDATE_GOLDENS");
    }
}
