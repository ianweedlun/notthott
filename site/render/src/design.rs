//! The trust surface, shared by every page: the design tokens, the
//! four-verbs receipt, named gaps, and the Prove-It claim card.
//!
//! A receipt is one sentence a player can read out loud: a dot for the
//! source family, the verb in plain words, and the age of that source
//! against this page's build. The full form adds the source the verb
//! stands for and a link to the exact claim. A gap is naked — no dot, no
//! invented verb — because a missing answer is not a source.

use std::fmt::Write as _;
use std::sync::OnceLock;

use notthott_data::Tier;

pub const DESIGN_CSS: &str = include_str!("design.css");

/// The one tooltip behaviour, shipped as one external asset and hash-pinned
/// in the URL like the stylesheets. Embedding it in every page duplicated a
/// multi-KB block across the corpus and the size gate caught it (237 page
/// pairs) — repeated blocks are externalized, not inlined. The script reads
/// only attributes the renderer wrote; it fetches nothing and names nothing
/// the page does not carry.
pub const TOOLTIP_JS: &str = include_str!("tooltip.js");

/// The shell's tooltip script tag, emitted once per page, pointing at the
/// external asset with its content hash.
pub fn tooltip_script() -> String {
    let hash = crate::sha256::sha256_hex(TOOLTIP_JS.as_bytes());
    format!("<script src=\"/js/tooltip.js?v={}\"></script>", &hash[..16])
}

/// The bracketed, tier-classed name every item mention prints. The class is
/// [`crate::quality::tier`]'s — the one palette — and a quality the model
/// cannot name is the named absence: brackets and ink, never a guessed tier.
///
/// [`item_link`] wraps this in the anchor that carries the tooltip's facts.
/// A name several item pages own can still be coloured here without claiming
/// which of those pages a row meant.
pub fn item_mention(name: &str, quality_id: Option<i64>) -> String {
    let name = crate::esc(name);
    match crate::quality::tier(quality_id) {
        Some(q) => format!(r#"<span class="{class}">[{name}]</span>"#, class = q.class.trim()),
        None => format!("[{name}]"),
    }
}

/// One item mention, rendered the way the game renders a link: the full
/// name in brackets, the mention in its quality colour, pointing at the
/// item page.
///
/// This is the only producer of an `<a href="/item/…">` on the site. Before
/// it nine `format!` sites each wrote their own anchor, so a mention had no
/// class and no colour — measured on the built tree, 30k pages and zero
/// quality classes on a cross-page item link.
///
/// The tier rides an inner `<span>` rather than the anchor's own class: a
/// span's own colour beats any inherited anchor colour, while a tier class
/// on the anchor would lose to every page-scoped anchor rule (`.item-card
/// a`, `body.night a`). The colour itself still comes from the one palette
/// in [`crate::quality`] — this function only names the class.
///
/// The anchor also carries the facts the item tooltip speaks: the name, the
/// id and, when the model carries one, the tier. `tooltip.js` builds the
/// bubble out of text nodes and one classed span — never `innerHTML` — so a
/// name holding `<` or `&` stays inert.
pub fn item_link(id: i64, name: &str, quality_id: Option<i64>) -> String {
    let quality = crate::quality::tier(quality_id);
    let mut tier_attrs = String::new();
    if let Some(q) = quality {
        let _ = write!(
            tier_attrs,
            r#" data-quality="{id}" data-quality-name="{tier}" data-quality-class="{class}""#,
            id = q.id,
            tier = q.name,
            class = q.class.trim(),
        );
    }
    let mention = item_mention(name, quality_id);
    let name = crate::esc(name);
    format!(
        r#"<a class="item-link" href="/item/{id}/" data-item-id="{id}" data-item-name="{name}"{tier_attrs}>{mention}</a>"#
    )
}

/// The omnibar's keyboard contract (`/` focuses, `Esc` clears then leaves),
/// shipped as one external asset and hash-pinned like the tooltip script.
/// It fetches nothing: the bar is form-first, so with no script at all Enter
/// is still a GET to /search/.
pub const OMNIBAR_JS: &str = include_str!("omnibar.js");

/// The omnibar script tag, once per page, with its content hash.
pub fn omnibar_script() -> String {
    let hash = crate::sha256::sha256_hex(OMNIBAR_JS.as_bytes());
    format!("<script src=\"/js/omnibar.js?v={}\"></script>", &hash[..16])
}

/// The omnibar: the one search-or-ask affordance, in the masthead of every
/// page (the landing and `/ask/` carry their own since before the masthead
/// existed; a second control on those pages would be the duplication this
/// replaces). It is a plain GET form to /search/, so it works with no
/// script at all. With the script (`omnibar.js`) the label is kept two
/// ways: text shaped as a question goes to `/ask/?q=<text>` at submit, and
/// everything else takes the form's GET to /search/, whose zero state
/// prints the honest absence and carries the same text into its own
/// `/ask/?q=` link. The id is `#omnibar` everywhere but /search/, which the
/// shell swaps for that page's own `#q` field — one box per page, never two.
pub fn omnibar() -> &'static str {
    r#"<form class="omnibar" role="search" action="/search/" method="get"><input id="omnibar" name="q" type="search" placeholder="Search or ask" autocomplete="off" aria-label="Search or ask"></form>"#
}

/// The masthead's search-page form: the page's own `#q` input moved into the
/// header (the app's chips/floor/zero states read it). Submitting re-enters
/// /search/ with `?q=`, which is the same page's prompt path.
fn search_omnibar() -> &'static str {
    r#"<form class="omnibar" role="search" action="/search/" method="get"><input id="q" name="q" type="search" placeholder="Search by name, kind, or id" autocomplete="off" autofocus aria-label="Search the KB"></form>"#
}

/// The /ask/ surface's own stylesheet (externalized from an inline
/// `<style>` in the serve layer, same seam as #601's design.css split).
/// A second asset because the ask form is a bare dark surface, not a page
/// of the paper theme; it ships beside site.css and is hash-pinned the
/// same way.
pub const ASK_CSS: &str = include_str!("ask.css");

/// The frontend base layer: `modern-normalize` 3.0.1, vendored byte-exact at
/// `vendor/css/modern-normalize/modern-normalize.css`. It normalizes the
/// cross-browser UA defaults the 2006 theme leans on (form margins, `hidden`,
/// monospace spacing, `sub`/`sup`, `summary`/`progress` display, tab-size).
/// It is a measured no-op on all 22 probe properties under the Chromium the
/// gates run; its value is the browsers CI cannot run.
pub const BASE_CSS: &str = include_str!("../../../vendor/css/modern-normalize/modern-normalize.css");

/// sha256 of the stylesheet bytes, lowercase hex. Deterministic: a pure
/// function of `design.css`, so the same design version hashes the same on
/// every render (the artifact boundary ruling — the corpus is a pure
/// function of the data and the design version).
pub fn css_sha256() -> &'static str {
    static HASH: OnceLock<String> = OnceLock::new();
    HASH.get_or_init(|| crate::sha256::sha256_hex(DESIGN_CSS.as_bytes()))
}

/// sha256 of the base-layer bytes, lowercase hex — the vendored file's own
/// content hash, so `/css/base.css?v=<this[:16]>` pins the exact vendored
/// bytes, independently of the theme's hash.
pub fn base_css_sha256() -> &'static str {
    static HASH: OnceLock<String> = OnceLock::new();
    HASH.get_or_init(|| crate::sha256::sha256_hex(BASE_CSS.as_bytes()))
}

/// The one `<link>` every page carries for the theme. The href pins the
/// content hash in the query: a design swap replaces `/css/site.css`, the
/// bytes under the old hash go stale for no one, and no HTML byte is
/// re-rendered (the ruling's asset-swap consequence). Sixteen hex is 64
/// bits — no collision concern for a hash that changes only with an
/// intentional design edit.
pub fn css_link() -> &'static str {
    static LINK: OnceLock<String> = OnceLock::new();
    LINK.get_or_init(|| {
        format!(
            r#"<link rel="stylesheet" href="/css/site.css?v={}">"#,
            &css_sha256()[..16]
        )
    })
}

/// The base-layer `<link>`, linked before the theme so the theme's rules
/// win after the UA normalization. Same 16-hex content-hash discipline,
/// its own field, its own asset — never concatenated into `site.css`,
/// because the vendor gate pins the vendored file byte-exact.
pub fn base_css_link() -> &'static str {
    static LINK: OnceLock<String> = OnceLock::new();
    LINK.get_or_init(|| {
        format!(
            r#"<link rel="stylesheet" href="/css/base.css?v={}">"#,
            &base_css_sha256()[..16]
        )
    })
}

/// Both stylesheet links, base before theme — the one string a page head
/// carries in place of the old single theme link.
pub fn css_links() -> String {
    format!("{}\n{}", base_css_link(), css_link())
}

/// The four verbs, in the owner's words (owner riff 2026-12-14).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Verb {
    /// The game files say: the client build, or a dated client cache.
    GameFiles,
    /// The server says: the world dump, or the server-side market book.
    Server,
    /// The snapshot says: a dated snapshot of the server's own lists (the
    /// EG Link vendor cache), not the client build and not the live world
    /// dump. Its receipt names the snapshot build, never "the game files".
    Snapshot,
    /// Players report: the staged knowledge base, including the
    /// pfQuest/Questie community merge.
    Players,
    /// We computed: a join or arithmetic over the tiers above.
    Computed,
    /// The extract is stale: the value is recorded from a superseded source,
    /// and the receipt does not attest the build it is read against. Still
    /// server-tier — the data is server data — but it does not claim the
    /// current build (owner ruling 2026-12-15, "What this means").
    StaleExtract,
}

impl Verb {
    pub fn label(self) -> &'static str {
        match self {
            Verb::GameFiles => "The game files say",
            Verb::Server => "The server says",
            Verb::Snapshot => "The snapshot says",
            Verb::Players => "Players report",
            Verb::Computed => "We computed",
            Verb::StaleExtract => "The extract is stale",
        }
    }

    /// The CSS hook for the dot. Never color-only: the verb text is right
    /// next to it, and the dot is `aria-hidden`.
    pub fn tier_class(self) -> &'static str {
        match self {
            Verb::GameFiles => "client",
            Verb::Server => "server",
            Verb::Snapshot => "snapshot",
            Verb::Players => "kb",
            Verb::Computed => "computed",
            Verb::StaleExtract => "server",
        }
    }
}

/// The tier-to-verb map. The verb is a reading of the tier, never a
/// replacement for the source: the full receipt prints the source too.
pub fn verb_for_tier(tier: Tier) -> Verb {
    match tier {
        Tier::Client => Verb::GameFiles,
        Tier::Snapshot => Verb::Snapshot,
        Tier::Server | Tier::Api => Verb::Server,
        Tier::Kb => Verb::Players,
    }
}

/// Days between two ISO dates, either may carry a time suffix. No clock:
/// both stamps come from the model, so two renders of one model agree.
fn days_between(later: &str, earlier: &str) -> Option<i64> {
    let parse = |raw: &str| -> Option<i64> {
        let day = raw.get(..10)?;
        let bytes = day.as_bytes();
        if bytes.len() != 10 || bytes[4] != b'-' || bytes[7] != b'-' {
            return None;
        }
        let num = |at: usize, len: usize| -> Option<i64> {
            day.get(at..at + len)?
                .parse::<i64>()
                .ok()
        };
        let y = num(0, 4)?;
        let m = num(5, 2)?;
        let d = num(8, 2)?;
        if !(1..=12).contains(&m) || !(1..=31).contains(&d) {
            return None;
        }
        // Howard Hinnant's days_from_civil; deterministic, no chrono.
        let y = if m <= 2 { y - 1 } else { y };
        let era = if y >= 0 { y } else { y - 399 } / 400;
        let yoe = y - era * 400;
        let doy = (153 * (if m > 2 { m - 3 } else { m + 9 }) + 2) / 5 + d - 1;
        let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
        Some(era * 146097 + doe - 719468)
    };
    let a = parse(later)?;
    let b = parse(earlier)?;
    Some(a - b)
}

fn age_label(built_at: &str, page_built_at: &str) -> String {
    let built = built_at.trim();
    if built.is_empty() {
        return "no build date".to_string();
    }
    match days_between(page_built_at, built) {
        Some(0) => "same build".to_string(),
        Some(days) if days > 0 => {
            let unit = if days == 1 {
                "day"
            } else {
                "days"
            };
            format!("built {} · {days} {unit} old", short_date(built))
        }
        Some(_) => format!("built {} (ahead of this page)", short_date(built)),
        None => format!("built {built}"),
    }
}

/// The fixed age standing for a value pinned to a named historical build —
/// the `Receipt.age` hatch's second use. It names the build the value came
/// from and when that tree was built, instead of measuring the assembly
/// stamp and printing "same build" for a four-day-old number. `age_label`
/// itself stays general: no claim is mislabelled by a special case.
pub fn pinned_age(built_at: &str, build: &str) -> String {
    format!("pinned to KB {} · built {}", build, short_date(built_at))
}

fn short_date(raw: &str) -> String {
    raw.get(..10).filter(|d| d.as_bytes().get(4) == Some(&b'-')).unwrap_or(raw).to_string()
}

fn percent_encode(value: &str) -> String {
    let mut out = String::new();
    for byte in value.bytes() {
        match byte {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'_' | b'.' | b'~' => {
                out.push(byte as char)
            }
            _ => out.push_str(&format!("%{byte:02X}")),
        }
    }
    out
}

/// A claim id is `capability/id/field` (e.g. `item/100/sell_price_copper`);
/// its anchor is `claim-` with the slashes as dashes.
pub fn claim_anchor(claim: &str) -> String {
    format!("claim-{}", claim.replace('/', "-"))
}

/// One receipt, compact (inline on a page) or full (on the Prove-It page).
pub struct Receipt<'a> {
    pub verb: Verb,
    pub built_at: &'a str,
    pub page_built_at: &'a str,
    /// The source as the visitor reads it; empty on the compact form.
    pub source: &'a str,
    /// `item/100/sell_price_copper`; links to the exact claim.
    pub claim: Option<&'a str>,
    /// The capability the claim lives under (`items`, `spells`, ...).
    pub capability: &'a str,
    /// When set, the receipt links to the source page's own claim anchor
    /// instead of the Prove-It page: the row and its receipt live on the
    /// same page, so the link cannot dangle on a sampled hub. The anchor id
    /// is always emitted on the receipt, so the link has a target.
    pub page: Option<&'a str>,
    pub full: bool,
    /// A fixed age instead of the built-at/page age: the stale-extract
    /// receipt states its standing ("replacement pending") rather than
    /// measuring a gap that would say "same build" for a 2024 extract, and
    /// a value pinned to a historical tree names that tree's build and age
    /// (see [`pinned_age`]) instead of the assembly stamp's "same build".
    pub age: Option<&'a str>,
}

pub fn receipt(r: &Receipt<'_>) -> String {
    let age = r
        .age
        .map(|age| age.to_string())
        .unwrap_or_else(|| age_label(r.built_at, r.page_built_at));
    let mut out = String::new();
    let _ = write!(
        out,
        "<p class=\"receipt\" data-receipt=\"{}\" data-verb=\"{}\" data-tier=\"{}\" data-built-at=\"{}\" data-age=\"{}\"",
        if r.full { "full" } else { "compact" },
        r.verb.label().replace(' ', "-"),
        r.verb.tier_class(),
        crate::esc(r.built_at),
        crate::esc(&age),
    );
    if let Some(claim) = r.claim {
        let _ = write!(out, " data-claim=\"{}\"", crate::esc(claim));
        // The anchor is the receipt's own id, so a self-link (r.page) and
        // a deep link to the claim both have a target on this page.
        let _ = write!(out, " id=\"{}\"", crate::esc(&claim_anchor(claim)));
    }
    out.push('>');
    let _ = write!(
        out,
        r#" <span class="receipt-dot" aria-hidden="true"></span> <span class="receipt-verb">{}</span> <span class="receipt-age">{}</span>"#,
        crate::esc(r.verb.label()),
        crate::esc(&age),
    );
    if r.full && !r.source.is_empty() {
        let _ = write!(out, r#" <span class="receipt-source">{}</span>"#, crate::esc(r.source));
    }
    if let Some(claim) = r.claim {
            let href = match r.page {
                Some(page) => page.to_string(),
                None => format!(
                    "/prove-it/{}/#{}",
                    r.capability,
                    claim_anchor(claim)
                ),
            };
            let _ = write!(
                out,
                r#" <a class="receipt-prove" href="{}">Prove it</a>"#,
                crate::esc(&href),
            );
        }
    out.push_str("</p>");
    out
}

/// A named gap renders naked: no dot, no verb, no number that was never
/// read. The reason names the field; the next step is a real control.
pub fn gap(reason: &str, next: Option<&str>) -> String {
    let mut out = String::from(r#"<p class="gap"><span class="gap-label">No receipt</span> "#);
    out.push_str(&crate::esc(reason));
    if let Some(next) = next {
        out.push_str(r#" <span class="gap-next">"#);
        out.push_str(next);
        out.push_str("</span>");
    }
    out.push_str("</p>");
    out
}

/// One claim card on the Prove-It page. A claim with a gap renders the
/// gap, never a receipt with a fabricated source.
pub struct Claim {
    pub id: String,
    pub title: String,
    pub detail: String,
    pub verb: Option<Verb>,
    pub built_at: Option<String>,
    pub page_built_at: String,
    pub source: String,
    pub capability: &'static str,
    pub page_url: String,
    pub page_anchor: Option<String>,
    pub gap: Option<String>,
}

impl Claim {
    pub fn anchor(&self) -> String {
        claim_anchor(&self.id)
    }
}

pub fn claim_card(claim: &Claim) -> String {
    let mut out = String::new();
    let _ = write!(
        out,
        "<li class=\"claim claim--{}\" id=\"{}\" data-claim=\"{}\"",
        claim.verb.map(|v| v.tier_class()).unwrap_or("computed"),
        crate::esc(&claim.anchor()),
        crate::esc(&claim.id),
    );
    out.push('>');
    let _ = write!(
        out,
        r#" <h3 class="claim-title">{}</h3> <p class="claim-id">{}</p> <p class="claim-verdict">{}</p>"#,
        crate::esc(&claim.title),
        crate::esc(&claim.id),
        match claim.verb {
            Some(verb) => format!(
                "{} · {}",
                verb.label(),
                age_label(
                    claim.built_at.as_deref().unwrap_or(""),
                    &claim.page_built_at,
                )
            ),
            None => "No receipt".to_string(),
        },
    );
    if let Some(reason) = &claim.gap {
        out.push_str(&format!(r#" <p class="claim-source">{}</p>"#, crate::esc(reason)));
    } else {
        let _ = write!(
            out,
            r#" <p class="claim-source">{}</p>"#,
            crate::esc(&claim.detail),
        );
        if !claim.source.is_empty() {
            let _ = write!(out, r#" <p class="claim-source">Source: {}</p>"#, crate::esc(&claim.source));
        }
    }
    let mut links = Vec::new();
    if !claim.page_url.is_empty() {
        let url = match &claim.page_anchor {
            Some(anchor) => format!("{}/#{}", claim.page_url.trim_end_matches('/'), anchor),
            None => claim.page_url.clone(),
        };
        links.push(format!(r#" <a href="{}">Open the source page</a>"#, crate::esc(&url)));
    }
    links.push(format!(
        r#" <a href="/prove-it/{}/#{}">Link to this claim</a>"#,
        claim.capability,
        crate::esc(&claim.anchor()),
    ));
    out.push_str(&links.join(""));
    out.push_str("</li>");
    out
}

/// The portrait the about page draws, when the build copied one in. The
/// path is the build output's own asset — the page never fetches a portrait
/// at render time — and `None` is the named absence, not a broken image.
pub struct PortraitSpec {
    pub src: &'static str,
    pub width: u32,
    pub height: u32,
}

/// The about page: the operator's bust on the left, the prose from
/// content/about.toml on the right, both on the site's paper.
///
/// The portrait carries its own transparent background and its baked bottom
/// fade, so the CSS only places it. A mask here would fade the face, not the
/// chest: the art is already faded where it ends.
pub fn about_page(
    heading: &str,
    intro: &str,
    paragraphs: &[String],
    closing: &str,
    photo_alt: &str,
    photo_caption: &str,
    portrait: Option<&PortraitSpec>,
    built_at: &str,
    build: &str,
) -> String {
    let mut main = String::new();
    main.push_str("<section class=\"about\">\n");
    main.push_str("  <div class=\"about__left\">\n");
    main.push_str("    <figure class=\"about__frame\">\n");
    match portrait {
        Some(p) => {
            main.push_str("      <div class=\"about__art\">\n");
            main.push_str(&format!(
                "        <img class=\"about__render\" src=\"{}\" alt=\"{}\" width=\"{}\" height=\"{}\" loading=\"eager\" decoding=\"async\">\n",
                crate::esc(p.src),
                crate::esc(photo_alt),
                p.width,
                p.height
            ));
            main.push_str("      </div>\n");
        }
        None => {
            main.push_str("      <div class=\"about__art about__art--missing\">\n");
            // Visitor copy only. Why the portrait is absent, and what to do
            // about it, is a build/log concern — never a line shown to a
            // visitor who just wants to read about Douglas.
            main.push_str("        <p class=\"about__missing\">The portrait is being prepared.</p>\n");
            main.push_str("      </div>\n");
        }
    }
    main.push_str("      <figcaption class=\"about__plate\">\n");
    main.push_str("        <span class=\"about__name\">Douglas Falcon</span>\n");
    main.push_str("        <span class=\"about__detail\">US-Forever · Human mage</span>\n");
    main.push_str("        <span class=\"about__photo-caption\">");
    main.push_str(&crate::esc(photo_caption));
    main.push_str("</span>\n");
    main.push_str("      </figcaption>\n");
    main.push_str("    </figure>\n");
    main.push_str("  </div>\n");
    main.push_str("  <div class=\"about__copy\">\n");
    main.push_str("    <p class=\"about__kicker\">About</p>\n");
    main.push_str(&format!(
        "    <h1 class=\"about__headline\">{}</h1>\n",
        crate::esc(heading)
    ));
    main.push_str(&format!(
        "    <p class=\"about__intro\">{}</p>\n",
        crate::esc(intro)
    ));
    main.push_str("    <div class=\"about__prose\">\n");
    for paragraph in paragraphs {
        main.push_str(&format!("      <p>{}</p>\n", crate::esc(paragraph)));
    }
    main.push_str("    </div>\n");
    main.push_str(&format!(
        "    <p class=\"about__closing\">{}</p>\n",
        crate::esc(closing)
    ));
    main.push_str("    <p class=\"about__content\">This page is generated from <a href=\"/content/about.toml\">content/about.toml</a>.</p>\n");
    main.push_str("  </div>\n");
    main.push_str("</section>\n");

    crate::design::shell(
        "About",
        "about",
        &main,
        built_at,
        build,
        "",
    )
}

/// The Prove-It page frame: the source ladder (why one source outranks
/// another), the plain-language reading key, and the claim list.
/// `claims_html` is one `<li class="claim">` per claim, already rendered.
pub fn prove_it_page(
    capability: &str,
    title: &str,
    blurb: &str,
    claims_html: &str,
    built_at: &str,
    build: &str,
) -> String {
    let main = format!(
        r#"<div class="prose">
<p class="kicker">Prove it</p>
<h1>{title}</h1>
<p>{blurb}</p>

<h2>Why one source outranks another</h2>
<div class="table-wrap" tabindex="0" role="region" aria-label="Precedence ladder">
<table class="ladder">
<caption class="smallprint">The ladder is the precedence order in docs/data-precedence.md. A receipt never names only the verb: the full form prints the source the verb stands for.</caption>
<thead><tr><th scope="col">Source family</th><th scope="col">Verb a reader hears</th><th scope="col">Why it sits here</th><th scope="col">What it cannot answer</th></tr></thead>
<tbody>
<tr><td>The game client build (or a dated client cache)</td><td>The game files say</td><td>Tier 1: the files the game ships from. A dated cache sits below the installed build.</td><td>Drops, vendor stock, spawns, and anything only the running server decides.</td></tr>
<tr><td>The Forever server dump / the server-side market book</td><td>The server says</td><td>Tier 2: the live world's own data, or the server's book of what is listed.</td><td>Client-only numbers (quality, icon, item level) and anything the client computes.</td></tr>
<tr><td>The staged knowledge base, including the pfQuest/Questie merge</td><td>Players report</td><td>Tier 3: answers only where tiers 1 and 2 are silent, plus the joins that make a page. It may copy a value, but the copy is not the authority.</td><td>A field a higher tier already answers; a disagreement left unresolved is a named gap, not a pick.</td></tr>
<tr><td>A join or arithmetic over the tiers</td><td>We computed</td><td>Tier 4: reproducible from the recipe, with the inputs named.</td><td>Anything whose input is missing; an estimate without evidence is not a computed value.</td></tr>
<tr><td>Deliberately not drawn / unresolved</td><td>No receipt</td><td>Tier 5: silence with a name. The page says what it does not carry.</td><td>Everything a page would have to guess.</td></tr>
</tbody>
</table>
</div>

<h2>How to read a receipt</h2>
<ul class="prose">
<li><strong>The dot</strong> is the source family. It is a visual cue, never the only cue: the verb is printed in words.</li>
<li><strong>The verb</strong> is the sentence a player can say out loud: “The game files say 12g 34s 56c.”</li>
<li><strong>The age</strong> is how old that source is against this page's build. “Same build” means the source and the page were built together; a number means the source is older.</li>
<li><strong>Prove it</strong> opens this exact claim, with the source printed, and the source page's row anchor.</li>
<li><strong>No receipt</strong> is a named gap: the site does not carry the answer. It is never a zero, a blank, or a quiet omission.</li>
</ul>
</div>
<section aria-labelledby="claims-heading">
<h2 id="claims-heading">Claims</h2>
<p class="smallprint">Every claim is a page field, a source, and an age. Claims are listed deterministically; a deep link to one anchor lands on that card.</p>
<ul class="claims">
{claims_html}
</ul>
</section>
"#,
        title = crate::esc(title),
        blurb = crate::esc(blurb),
        claims_html = claims_html,
    );
    crate::design::shell(
        &format!("Prove it — {title}"),
        "prove-it",
        &main,
        built_at,
        build,
        "",
    )
}

/// The Prove-It landing: the four verbs, the ladder in one paragraph, and
/// links per shipped capability.
pub fn prove_it_landing(built_at: &str, build: &str, links: &str) -> String {
    let main = format!(
        r#"<div class="prose">
<p class="kicker">Trust</p>
<h1>Prove it</h1>
<p>notthott answers from first-party data with receipts. A receipt is one
sentence: <strong>The game files say</strong>, <strong>The server says</strong>,
<strong>Players report</strong>, or <strong>We computed</strong> — with the
source's age beside it. Where the site does not carry an answer, it says so
by name.</p>

<h2>What you can check</h2>
<ul class="claims">
{links}
</ul>

<h2>The rule in one line</h2>
<p>The client build is the primary source for every field the client
carries, and for nothing else. The server answers drops and the world. The
knowledge base answers only where both are silent. Computed values show
their inputs. A disagreement is a named gap, not a winner.</p>

<p class="smallprint">Data built at {built_at} (KB build {build}). The ladder
and the field matrix live in <code>docs/data-precedence.md</code>; the
per-behavior Wowhead register sits beside <code>CAPABILITIES.md</code>.</p>
</div>
"#,
        built_at = crate::esc(built_at),
        build = crate::esc(build),
        links = links,
    );
    crate::design::shell("Prove it", "prove-it", &main, built_at, build, "")
}

/// One link in the landing's claim list: a capability page and a count.
pub fn landing_link(capability: &str, title: &str, count: usize, blurb: &str) -> String {
    format!(
        r#"<li><a href="/prove-it/{capability}/">{title}</a> <span class="smallprint">({count} claims)</span><br>{blurb}</li>"#,
        capability = capability,
        title = crate::esc(title),
        count = count,
        blurb = crate::esc(blurb),
    )
}
pub fn shell(
    title: &str,
    nav: &str,
    main: &str,
    built_at: &str,
    build: &str,
    extra_head: &str,
) -> String {
    let current_home = if nav == "home" { " aria-current=\"page\"" } else { "" };
    let current_prove = if nav == "prove-it" { " aria-current=\"page\"" } else { "" };
    let current_about = if nav == "about" { " aria-current=\"page\"" } else { "" };
    let current_market = if nav == "market" { " aria-current=\"page\"" } else { "" };
    // One box per page: on the search shell the masthead carries that page's
    // own `#q` field, because two live search inputs on one page is the
    // defect this replaces — not a second variant of it.
    let omnibar_html = if nav == "search" { search_omnibar() } else { omnibar() };
    format!(
        r##"<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="icon" href="data:,">
<title>{title} — notthott</title>
{css_links}
{extra_head}
</head>
<body>
<a class="skip-link" href="#main">Skip to content</a>
<header class="masthead">
  <div class="masthead-inner">
    <a class="brand" href="/">notthott<span class="brand-thin">the Forever answer · every number names its source</span></a>
    <nav class="nav" aria-label="Main">
      <a href="/"{current_home}>Home</a>
      <a href="/prove-it/"{current_prove}>Prove it</a>
      <a href="/about/"{current_about}>About</a>
      <a href="/market/"{current_market}>Market</a>
    </nav>
    {omnibar}
  </div>
</header>
<main id="main" class="shell-main">
{main}
</main>
<footer class="shell-footer smallprint">
  <p>Data built at {built_at} (KB build {build}). Every receipt names a source and an age; a gap is named, never filled.</p>
  <p><a href="/prove-it/">Read how to trust a number</a> · <a href="/search/">Search the KB</a> · <a href="/ask/">Ask the site</a></p>
</footer>
{script}
{omnibar_script}
</body>
</html>

"##,
        title = crate::esc(title),
        extra_head = extra_head,
        css_links = css_links(),
        script = tooltip_script(),
        omnibar = omnibar_html,
        omnibar_script = self::omnibar_script(),
        current_home = current_home,
        current_prove = current_prove,
        current_about = current_about,
        built_at = crate::esc(built_at),
        build = crate::esc(build),
        main = main,
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn an_item_mention_is_the_full_bracketed_name_in_its_tier_colour() {
        // The card's example, end to end: a comma in the name, Legendary's
        // class, the brackets the client uses, and every fact the tooltip
        // reads. Asserted as bytes because this function is the one
        // producer — a second `format!` site would not look like this.
        let link = item_link(
            19019,
            "Thunderfury, Blessed Blade of the Windseeker",
            Some(5),
        );
        assert_eq!(
            link,
            concat!(
                r#"<a class="item-link" href="/item/19019/" data-item-id="19019" "#,
                r#"data-item-name="Thunderfury, Blessed Blade of the Windseeker" "#,
                r#"data-quality="5" data-quality-name="Legendary" data-quality-class="q-legendary">"#,
                r#"<span class="q-legendary">[Thunderfury, Blessed Blade of the Windseeker]</span></a>"#,
            )
        );
    }

    #[test]
    fn an_apostrophe_and_hostile_characters_stay_text_in_mention_and_tooltip() {
        // Punctuation the model actually carries (`Gordok's …`) and the
        // fixture's hostile row: both the visible mention and the tooltip
        // attribute must escape, or the anchor breaks and the tooltip reads
        // markup. The tooltip builds text nodes, so escaped text is the
        // whole safety story here.
        let name = "Salt, Pepper & 'Cursed' \"Beta\" <v2>";
        let link = item_link(874, name, Some(2));
        assert!(
            link.contains(r#"<span class="q-uncommon">[Salt, Pepper &amp; &#39;Cursed&#39; &quot;Beta&quot; &lt;v2&gt;]</span>"#),
            "{link}"
        );
        assert!(
            link.contains(r#"data-item-name="Salt, Pepper &amp; &#39;Cursed&#39; &quot;Beta&quot; &lt;v2&gt;""#),
            "{link}"
        );
        // No unescaped `<` survives outside the anchor's own markup.
        assert!(!link.contains("<v2>"), "{link}");
        // Two opening tags, two closing, and nothing the name smuggled in.
        assert_eq!(link.matches('<').count(), 4, "only <a> and <span> are tags: {link}");
    }

    #[test]
    fn a_standalone_item_mention_colours_a_name_without_claiming_an_id() {
        // The quest identity cells reach this path when several item pages
        // own one name: the bracket and the tier class still come from the
        // one palette, and no id (or guessed link) is printed.
        assert_eq!(
            item_mention("Head of Onyxia", Some(4)),
            r#"<span class="q-epic">[Head of Onyxia]</span>"#
        );
        assert_eq!(item_mention("Hostile <v2> Item", Some(6)),
                   r#"<span class="q-artifact">[Hostile &lt;v2&gt; Item]</span>"#);
        assert_eq!(item_mention("Plain Item", None), "[Plain Item]");
        assert_eq!(item_mention("Plain Item", Some(99)), "[Plain Item]");
    }

    #[test]
    fn a_mention_without_a_named_tier_keeps_the_link_and_drops_the_colour() {
        // Named absence, not a guess: the item still links and still shows
        // its full bracketed name, but no tier class or tier fact is
        // invented for an id the client does not define.
        for id in [None, Some(-1), Some(8), Some(99)] {
            let link = item_link(42, "Plain Item", id);
            assert!(link.contains(r#"class="item-link""#), "{link}");
            assert!(link.contains(">[Plain Item]<"), "{link}");
            assert!(!link.contains("data-quality"), "{id:?}: {link}");
            assert!(!link.contains("<span"), "{id:?}: {link}");
        }
    }
}

