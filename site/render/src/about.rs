//! The about page's content: one TOML file, read at build time.
//!
//! `content/about.toml` is the page's prose. The renderer reads it rather
//! than embedding strings, so the owner edits the copy and the page follows
//! without a code change. The reader supports the small subset the file
//! documents — tables, basic and literal strings, arrays of strings, comments
//! — and refuses the build by name for anything else rather than guessing a
//! value or rendering an empty page. Every error names the file and the line.

use std::collections::BTreeMap;
use std::path::Path;

/// The page's prose, all of it from the content file. The nameplate is not
/// prose and is not here: it is the operator's identity, rendered by `design`.
#[derive(Debug)]
pub struct AboutContent {
    pub heading: String,
    pub intro: String,
    pub paragraphs: Vec<String>,
    pub closing: String,
    pub photo_alt: String,
    pub photo_caption: String,
}

#[derive(Debug, PartialEq)]
enum Value {
    String(String),
    Array(Vec<Value>),
    Table(BTreeMap<String, Value>),
}

struct Parser<'a> {
    chars: Vec<char>,
    pos: usize,
    line: usize,
    path: &'a Path,
}

impl<'a> Parser<'a> {
    fn new(text: &'a str, path: &'a Path) -> Self {
        Self {
            chars: text.chars().collect(),
            pos: 0,
            line: 1,
            path,
        }
    }

    fn err(&self, msg: impl Into<String>) -> String {
        format!("{}:{}: {}", self.path.display(), self.line, msg.into())
    }

    fn peek(&self) -> Option<char> {
        self.chars.get(self.pos).copied()
    }

    fn bump(&mut self) -> Option<char> {
        let c = self.peek()?;
        self.pos += 1;
        if c == '\n' {
            self.line += 1;
        }
        Some(c)
    }

    /// Whitespace and `#` comments to the end of the line. Newlines count, so
    /// arrays may span lines and a trailing comment may follow any value.
    fn skip_ws_comments(&mut self) {
        loop {
            match self.peek() {
                Some(' ') | Some('\t') | Some('\r') => self.pos += 1,
                Some('\n') => {
                    self.pos += 1;
                    self.line += 1;
                }
                Some('#') => {
                    while let Some(c) = self.peek() {
                        if c == '\n' {
                            break;
                        }
                        self.pos += 1;
                    }
                }
                _ => return,
            }
        }
    }

    fn parse_document(&mut self) -> Result<BTreeMap<String, Value>, String> {
        let ctx = self.path.display().to_string();
        let mut root = BTreeMap::new();
        // The table subsequent keys belong to: root before any header, then
        // the last table header. Keys are inserted there, never at the root.
        let mut current: Vec<String> = Vec::new();
        loop {
            self.skip_ws_comments();
            match self.peek() {
                None => break,
                Some('[') => {
                    let (path, is_array_table) = self.parse_table_header()?;
                    if is_array_table {
                        return Err(self
                            .err("array tables ([[..]]) are not supported in content/about.toml"));
                    }
                    ensure_table(&mut root, &path, &ctx).map_err(|e| self.err(e))?;
                    current = path;
                }
                Some(_) => {
                    let key = self.parse_bare_key()?;
                    self.skip_ws_comments();
                    if self.peek() != Some('=') {
                        return Err(self.err(format!("expected '=' after key {key:?}")));
                    }
                    self.bump();
                    let value = self.parse_value(&key)?;
                    if current.is_empty() {
                        root.insert(key, value);
                    } else {
                        let table =
                            ensure_table(&mut root, &current, &ctx).map_err(|e| self.err(e))?;
                        table.insert(key, value);
                    }
                }
            }
        }
        Ok(root)
    }

    fn parse_table_header(&mut self) -> Result<(Vec<String>, bool), String> {
        self.bump(); // '['
        let mut is_array = false;
        if self.peek() == Some('[') {
            self.bump();
            is_array = true;
        }
        let mut path = Vec::new();
        loop {
            self.skip_ws_comments();
            match self.peek() {
                None => return Err(self.err("unterminated table header")),
                Some(']') => {
                    self.bump();
                    if is_array && self.peek() != Some(']') {
                        return Err(self.err("expected ']]' in array table header"));
                    }
                    if is_array {
                        self.bump();
                    }
                    break;
                }
                Some(_) => {
                    let key = self.parse_bare_key()?;
                    path.push(key);
                    self.skip_ws_comments();
                    match self.peek() {
                        Some('.') => {
                            self.bump();
                        }
                        Some(']') => {
                            self.bump();
                            if is_array {
                                if self.peek() != Some(']') {
                                    return Err(self.err("expected ']]' in array table header"));
                                }
                                self.bump();
                            }
                            break;
                        }
                        _ => return Err(self.err("expected '.' or ']' in table header")),
                    }
                }
            }
        }
        Ok((path, is_array))
    }

    fn parse_bare_key(&mut self) -> Result<String, String> {
        let start = self.pos;
        while let Some(c) = self.peek() {
            if c.is_ascii_alphanumeric() || c == '_' || c == '-' {
                self.pos += 1;
            } else {
                break;
            }
        }
        if self.pos == start {
            return Err(self.err("expected a key name"));
        }
        Ok(self.chars[start..self.pos].iter().collect())
    }

    fn parse_value(&mut self, key: &str) -> Result<Value, String> {
        self.skip_ws_comments();
        match self.peek() {
            Some('"') => Ok(Value::String(self.parse_basic_string()?)),
            Some('\'') => Ok(Value::String(self.parse_literal_string()?)),
            Some('[') => self.parse_array(key),
            Some(c) if c == '-' || c == '+' || c.is_ascii_digit() => {
                Err(self.err(format!(
                    "value for {key:?} must be a string (numbers are not part of content/about.toml's schema)"
                )))
            }
            Some(c) if c == 't' || c == 'f' => {
                Err(self.err(format!(
                    "value for {key:?} must be a string (booleans are not part of content/about.toml's schema)"
                )))
            }
            Some(c) => Err(self.err(format!("unsupported value for {key:?} starting with {c:?}"))),
            None => Err(self.err(format!("expected a value for {key:?}"))),
        }
    }

    fn parse_basic_string(&mut self) -> Result<String, String> {
        self.bump(); // opening "
        let mut out = String::new();
        loop {
            match self.bump() {
                None => return Err(self.err("unterminated string")),
                Some('"') => break,
                Some('\\') => {
                    let esc = self
                        .bump()
                        .ok_or_else(|| self.err("unterminated escape sequence"))?;
                    match esc {
                        '"' => out.push('"'),
                        '\\' => out.push('\\'),
                        'b' => out.push('\u{8}'),
                        't' => out.push('\t'),
                        'n' => out.push('\n'),
                        'f' => out.push('\u{c}'),
                        'r' => out.push('\r'),
                        'u' => {
                            let code = self.parse_hex(4)?;
                            out.push(
                                char::from_u32(code)
                                    .ok_or_else(|| self.err("invalid unicode escape"))?,
                            );
                        }
                        'U' => {
                            let code = self.parse_hex(8)?;
                            out.push(
                                char::from_u32(code)
                                    .ok_or_else(|| self.err("invalid unicode escape"))?,
                            );
                        }
                        other => return Err(self.err(format!("invalid escape \\{other}"))),
                    }
                }
                Some('\n') => {
                    return Err(
                        self.err("multiline strings are not supported in content/about.toml")
                    )
                }
                Some(c) => out.push(c),
            }
        }
        Ok(out)
    }

    fn parse_literal_string(&mut self) -> Result<String, String> {
        self.bump(); // opening '
        let mut out = String::new();
        loop {
            match self.bump() {
                None => return Err(self.err("unterminated string")),
                Some('\'') => break,
                Some('\n') => {
                    return Err(
                        self.err("multiline strings are not supported in content/about.toml")
                    )
                }
                Some(c) => out.push(c),
            }
        }
        Ok(out)
    }

    fn parse_hex(&mut self, digits: usize) -> Result<u32, String> {
        let mut out: u32 = 0;
        for _ in 0..digits {
            match self.bump() {
                Some(c) if c.is_ascii_hexdigit() => {
                    out = out * 16
                        + c.to_digit(16)
                            .ok_or_else(|| self.err("invalid unicode escape"))?;
                }
                _ => return Err(self.err("invalid unicode escape: expected hex digits")),
            }
        }
        Ok(out)
    }

    fn parse_array(&mut self, key: &str) -> Result<Value, String> {
        self.bump(); // '['
        let mut items = Vec::new();
        loop {
            self.skip_ws_comments();
            match self.peek() {
                None => return Err(self.err("unterminated array")),
                Some(']') => {
                    self.bump();
                    break;
                }
                Some(',') => return Err(self.err("unexpected ',' in array")),
                _ => items.push(self.parse_value(key)?),
            }
            self.skip_ws_comments();
            match self.peek() {
                Some(',') => {
                    self.bump();
                }
                Some(']') => {
                    self.bump();
                    break;
                }
                None => return Err(self.err("unterminated array")),
                _ => return Err(self.err("expected ',' or ']' in array")),
            }
        }
        Ok(Value::Array(items))
    }
}

/// The table at `path`, created when absent and rejected when a value already
/// sits there. Returns the table so the caller can insert into it.
fn ensure_table<'b>(
    root: &'b mut BTreeMap<String, Value>,
    path: &[String],
    ctx: &str,
) -> Result<&'b mut BTreeMap<String, Value>, String> {
    let (key, rest) = path
        .split_first()
        .ok_or_else(|| format!("{ctx}: empty table path"))?;
    let existing = match root.get(key) {
        Some(Value::Table(_)) => true,
        Some(_) => return Err(format!("{ctx}: {key:?} is a value, not a table")),
        None => false,
    };
    if existing {
        match root.get_mut(key) {
            Some(Value::Table(t)) => {
                if rest.is_empty() {
                    Ok(t)
                } else {
                    ensure_table(t, rest, ctx)
                }
            }
            _ => unreachable!("checked the key is a table above"),
        }
    } else {
        root.insert(key.clone(), Value::Table(BTreeMap::new()));
        let table = match root.get_mut(key) {
            Some(Value::Table(t)) => t,
            _ => unreachable!("just inserted a table"),
        };
        if rest.is_empty() {
            Ok(table)
        } else {
            ensure_table(table, rest, ctx)
        }
    }
}

fn table<'a>(
    root: &'a BTreeMap<String, Value>,
    key: &str,
    ctx: &str,
) -> Result<&'a BTreeMap<String, Value>, String> {
    match root.get(key) {
        Some(Value::Table(t)) => Ok(t),
        Some(_) => Err(format!("{ctx}: {key:?} must be a table")),
        None => Err(format!("{ctx}: missing [{key}] table")),
    }
}

fn expect_string(table: &BTreeMap<String, Value>, key: &str, ctx: &str) -> Result<String, String> {
    match table.get(key) {
        Some(Value::String(s)) => Ok(s.clone()),
        Some(_) => Err(format!("{ctx}: {key:?} must be a string")),
        None => Err(format!("{ctx}: missing {key:?}")),
    }
}

fn expect_string_array(
    table: &BTreeMap<String, Value>,
    key: &str,
    ctx: &str,
) -> Result<Vec<String>, String> {
    match table.get(key) {
        Some(Value::Array(items)) => {
            let mut out = Vec::with_capacity(items.len());
            for (i, item) in items.iter().enumerate() {
                match item {
                    Value::String(s) => out.push(s.clone()),
                    _ => return Err(format!("{ctx}: {key:?}[{i}] must be a string")),
                }
            }
            Ok(out)
        }
        Some(_) => Err(format!("{ctx}: {key:?} must be an array of strings")),
        None => Err(format!("{ctx}: missing {key:?}")),
    }
}

impl AboutContent {
    /// Parse the about content file. A missing or malformed file is a build
    /// failure with the file and line in the message — never a page with a
    /// silent gap.
    pub fn parse(text: &str, path: &Path) -> Result<Self, String> {
        let ctx = path.display().to_string();
        let root = Parser::new(text, path)
            .parse_document()
            .map_err(|e| format!("{ctx}: {e}"))?;
        let about = table(&root, "about", &ctx)?;
        let photo = table(about, "photo", &ctx)?;
        Ok(AboutContent {
            heading: expect_string(about, "heading", &ctx)?,
            intro: expect_string(about, "intro", &ctx)?,
            paragraphs: expect_string_array(about, "paragraphs", &ctx)?,
            closing: expect_string(about, "closing", &ctx)?,
            photo_alt: expect_string(photo, "alt", &ctx)?,
            photo_caption: expect_string(photo, "caption", &ctx)?,
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const SAMPLE: &str = r#"# a comment
[about]
heading = "Hello \"quoted\" world"
intro = 'It has \backslash and "quotes" literally'
paragraphs = [
  "First paragraph.",
  "Second paragraph, # not a comment",
]
closing = "Done."

[about.photo]
alt = "Douglas Falcon"
caption = "A photo of Douglas."
"#;

    fn parse(sample: &str) -> Result<AboutContent, String> {
        AboutContent::parse(sample, Path::new("content/about.toml"))
    }

    #[test]
    fn reads_the_documented_schema() {
        let c = parse(SAMPLE).expect("sample parses");
        assert_eq!(c.heading, "Hello \"quoted\" world");
        assert_eq!(c.intro, r#"It has \backslash and "quotes" literally"#);
        assert_eq!(
            c.paragraphs,
            vec!["First paragraph.", "Second paragraph, # not a comment"]
        );
        assert_eq!(c.closing, "Done.");
        assert_eq!(c.photo_alt, "Douglas Falcon");
        assert_eq!(c.photo_caption, "A photo of Douglas.");
    }

    #[test]
    fn handles_escapes_unicode_and_literal_strings() {
        let c = parse(
            "[about]\n\
             heading = \"tab\\there\\nnewline \\u00e9 \\U0001F3D3\"\n\
             intro = 'literal'\n\
             paragraphs = []\n\
             closing = \"c\"\n\
             [about.photo]\n\
             alt = \"a\"\n\
             caption = \"b\"\n",
        )
        .expect("escapes parse");
        assert_eq!(c.heading, "tab\there\nnewline é 🏓");
        assert_eq!(c.intro, "literal");
        assert!(c.paragraphs.is_empty());
    }

    #[test]
    fn accepts_trailing_comma_and_comments_inside_arrays() {
        let c = parse(
            "[about]\n\
             heading = \"h\" # trailing\n\
             intro = \"i\"\n\
             paragraphs = [\"a\", # one\n               \"b\",]\n\
             closing = \"c\"\n\
             [about.photo]\n\
             alt = \"a\" # x\n\
             caption = \"b\"\n",
        )
        .expect("trailing comma and comments parse");
        assert_eq!(c.paragraphs, vec!["a", "b"]);
    }

    #[test]
    fn rejects_missing_keys_by_name() {
        let err = parse("[about]\nheading = \"h\"\nintro = \"i\"\nclosing = \"c\"\n[about.photo]\nalt = \"a\"\ncaption = \"b\"\n")
            .expect_err("missing paragraphs must fail");
        assert!(err.contains("paragraphs"), "error was: {err}");
    }

    #[test]
    fn rejects_wrong_types_by_name() {
        let err = parse(
            "[about]\n\
             heading = 3\n\
             intro = \"i\"\n\
             paragraphs = []\n\
             closing = \"c\"\n\
             [about.photo]\n\
             alt = \"a\"\n\
             caption = \"b\"\n",
        )
        .expect_err("a number must fail");
        assert!(err.contains("heading"), "error was: {err}");
        assert!(err.contains("string"), "error was: {err}");
    }

    #[test]
    fn rejects_array_tables_and_multiline_strings() {
        let arr = parse("[about]\nheading = \"h\"\nintro = \"i\"\nparagraphs = []\nclosing = \"c\"\n[about.photo]\nalt = \"a\"\ncaption = \"b\"\n[[about.extra]]\n")
        .expect_err("array table must fail");
        assert!(arr.contains("array tables"), "error was: {arr}");

        let ml = parse("[about]\nheading = \"a\nb\"\nintro = \"i\"\nparagraphs = []\nclosing = \"c\"\n[about.photo]\nalt = \"a\"\ncaption = \"b\"\n")
            .expect_err("multiline string must fail");
        assert!(ml.contains("multiline"), "error was: {ml}");
    }

    #[test]
    fn parses_the_repository_content_file() {
        // The real file is the contract's example: a parse that only works on
        // a sample would not catch a schema drift in the shipped content.
        let text = include_str!("../../../content/about.toml");
        let c = AboutContent::parse(text, Path::new("content/about.toml"))
            .expect("the repository content file parses");
        assert!(!c.heading.is_empty());
        assert_eq!(c.paragraphs.len(), 3);
        assert!(c.photo_alt.contains("Lorem"));
        assert!(c.photo_caption.contains("Lorem"));
    }

    fn sample() -> AboutContent {
        AboutContent {
            heading: "The heading".into(),
            intro: "The intro.".into(),
            paragraphs: vec!["First.".into(), "Second.".into()],
            closing: "The closing.".into(),
            photo_alt: "Douglas Falcon".into(),
            photo_caption: "A caption.".into(),
        }
    }

    #[test]
    fn page_composition_with_portrait() {
        let c = sample();
        let html = crate::design::about_page(
            &c.heading,
            &c.intro,
            &c.paragraphs,
            &c.closing,
            &c.photo_alt,
            &c.photo_caption,
            Some(&crate::design::PortraitSpec {
                src: "/assets/douglas-about-portrait.png",
                width: 1200,
                height: 1800,
            }),
            "2026-01-01T00:00:00Z",
            "1.0",
        );
        assert!(html.contains(r#"src="/assets/douglas-about-portrait.png""#));
        assert!(html.contains(r#"width="1200" height="1800""#));
        assert!(html.contains("Douglas Falcon"));
        assert!(html.contains("The heading"));
        assert!(html.contains("The intro."));
        assert!(html.contains("<p>First.</p>"));
        assert!(html.contains("<p>Second.</p>"));
        assert!(html.contains("The closing."));
        assert!(html.contains(r#"href="/content/about.toml""#));
        assert!(html.contains(r#"href="/about/" aria-current="page""#));
    }

    #[test]
    fn page_composition_without_portrait_is_a_named_absence() {
        let html = crate::design::about_page(
            "h",
            "i",
            &[],
            "c",
            "a",
            "cap",
            None,
            "2026-01-01T00:00:00Z",
            "1.0",
        );
        assert!(!html.contains("<img"), "no portrait must not render an img");
        assert!(html.contains("about__art--missing"));
        assert!(html.contains("The portrait is being prepared."));
        assert!(
            !html.contains("Build the about asset"),
            "build instructions must not reach a visitor"
        );
        assert!(html.contains(r#"href="/content/about.toml""#));
    }
}
