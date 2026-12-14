//! The notthott site renderer. Reads one built read model and writes the
//! static tree: one page per named item, an omnibar landing page, and a
//! deterministic suggest index. No clock, no random, no set iteration —
//! two runs over the same model produce byte-identical trees.
//!
//! Every format template is a raw string, so the emitted HTML never
//! carries stray escapes: what you read in the template is the bytes.

use std::fmt::Write as _;
use std::path::PathBuf;

use notthott_data::{Field, ReadModel, Stamp, Tier};

fn main() {
    let mut args = std::env::args().skip(1);
    let mut model_path: Option<PathBuf> = None;
    let mut out_dir: Option<PathBuf> = None;
    let usage = "usage: notthott-site --read-model <path> --out <dir>";
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--read-model" => model_path = args.next().map(PathBuf::from),
            "--out" => out_dir = args.next().map(PathBuf::from),
            _ => {
                eprintln!(r#"{usage}: unknown argument "{arg}""#);
                std::process::exit(2);
            }
        }
    }
    let (Some(model_path), Some(out_dir)) = (model_path, out_dir) else {
        eprintln!("{usage}");
        std::process::exit(2);
    };

    // B12: every refusal happens before a single page is written —
    // ReadModel::open probes shape and stamps first, and it names the error.
    let model = match ReadModel::open(&model_path) {
        Ok(model) => model,
        Err(e) => {
            eprintln!(
                r#"NOTTHOTT-SITE FAIL: {e} (model at {})"#,
                model_path.display()
            );
            std::process::exit(1);
        }
    };

    // Render into a staging directory beside --out, then swap in: a failed
    // run leaves the previous tree untouched instead of half a site.
    let staging = out_dir.with_extension("staging");
    if staging.exists() {
        std::fs::remove_dir_all(&staging).expect("clear staging dir");
    }

    let items = model.items().expect("read items");
    let mut pages = 0usize;
    let mut skipped_no_name = 0usize;
    let mut index_entries: Vec<(i64, String, String)> = Vec::new();

    for item in &items {
        let Field::Answered { value: name, .. } = &item.name else {
            skipped_no_name += 1;
            continue;
        };
        let dir = staging.join("item").join(item.id.to_string());
        std::fs::create_dir_all(&dir).expect("create item dir");
        let html = render_item_page(&model, item);
        std::fs::write(dir.join("index.html"), html).expect("write item page");
        pages += 1;

        // The suggest index entry: id, name, label — id order, no scores.
        let mut label = String::new();
        let _ = write!(label, "{name}");
        if let Some(class) = item.item_class.answered() {
            let _ = write!(label, " — {class}");
        }
        index_entries.push((item.id, name.clone(), label));
    }

    // The landing page with the omnibar, and the suggest index it reads.
    std::fs::create_dir_all(&staging).expect("create staging root");
    std::fs::write(
        staging.join("index.html"),
        render_landing(&model, &index_entries),
    )
    .expect("write landing page");
    std::fs::write(staging.join("search.json"), render_search_json(&index_entries))
        .expect("write suggest index");

    // Swap the staging tree into place.
    if out_dir.exists() {
        let previous = out_dir.with_extension("previous");
        if previous.exists() {
            std::fs::remove_dir_all(&previous).expect("clear previous tree");
        }
        std::fs::rename(&out_dir, &previous).expect("move old tree");
        std::fs::rename(&staging, &out_dir).expect("swap in new tree");
        std::fs::remove_dir_all(&previous).ok();
    } else {
        if let Some(parent) = out_dir.parent() {
            std::fs::create_dir_all(parent).expect("create out parent");
        }
        std::fs::rename(&staging, &out_dir).expect("move tree into place");
    }

    println!("pages={pages} skipped_no_name={skipped_no_name}");
}

/// Money per the seam: 255355 copper renders as 25g 53s 55c, and a recorded
/// zero renders as 0c — never as an absence.
fn money(copper: i64) -> String {
    let gold = copper / 10000;
    let silver = (copper / 100) % 100;
    let coins = copper % 100;
    if gold > 0 {
        format!("{gold}g {silver}s {coins}c")
    } else if silver > 0 {
        format!("{silver}s {coins}c")
    } else {
        format!("{coins}c")
    }
}

/// HTML-escape every value that came from data (B11).
fn esc(s: &str) -> String {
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

/// The `data-*` provenance attributes for an answered field (B5): value,
/// source, built_at and tier ride together.
fn data_attrs(
    field_name: &str,
    stamp: &Stamp,
    built_at: &str,
    tier: Tier,
    raw_value: &str,
) -> String {
    let tier_name = match tier {
        Tier::Server => "server",
        Tier::Kb => "kb",
    };
    match stamp {
        Stamp::Kb { db, table, id } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="{db}/{table}/{id}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            db = esc(db),
            table = esc(table),
            built_at = esc(built_at),
        ),
        Stamp::Extract {
            name,
            sha256,
            licence,
            upstream,
        } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="{name}" data-sha256="{sha256}" data-licence="{licence}" data-upstream="{upstream}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            name = esc(name),
            sha256 = esc(sha256),
            licence = esc(licence),
            upstream = esc(upstream),
            built_at = esc(built_at),
        ),
    }
}

/// One string field as a table row (B5–B7): provenance in the attributes,
/// the value in visible text, absence as a sentence.
/// The source as the visitor reads it (B6): provenance is visible text,
/// not just attributes. KB rows name their db/table/id; extract rows name
/// the extract and its pins.
fn visible_source(stamp: &Stamp) -> String {
    match stamp {
        Stamp::Kb { db, table, id } => format!("{db}/{table}/{id}"),
        Stamp::Extract {
            name,
            sha256,
            licence,
            upstream,
        } => format!(
            "{name} (sha256 {sha256}, licence {licence}, upstream {upstream})"
        ),
    }
}

fn field_row(label: &str, field_name: &'static str, field: &Field<String>) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, value);
            format!(
                r#"<tr><th scope="row">{label}</th><td {attrs}>{value} <small class="src">source: {source}</small></td></tr>"#,
                value = esc(value),
                source = esc(&visible_source(stamp)),
            )
        }
        Field::Absent { reason, .. } => format!(
            r#"<tr><th scope="row">{label}</th><td class="absent" data-field="{field_name}" data-absent="1">{reason}</td></tr>"#
        ),
    }
}

/// One integer field as a table row; `render` shapes the visible form
/// (money for prices, digits for ids and stats).
fn int_field_row(
    label: &str,
    field_name: &'static str,
    field: &Field<i64>,
    render: fn(i64) -> String,
) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, &value.to_string());
            format!(
                r#"<tr><th scope="row">{label}</th><td {attrs}>{shown} <small class="src">source: {source}</small></td></tr>"#,
                shown = esc(&render(*value)),
                source = esc(&visible_source(stamp)),
            )
        }
        Field::Absent { reason, .. } => format!(
            r#"<tr><th scope="row">{label}</th><td class="absent" data-field="{field_name}" data-absent="1">{reason}</td></tr>"#
        ),
    }
}

fn render_item_page(model: &ReadModel, item: &notthott_data::Item) -> String {
    let title = item
        .name
        .answered()
        .cloned()
        .unwrap_or_else(|| format!("Item {}", item.id));
    let mut rows = String::new();
    rows.push_str(&int_field_row(
        "Sell price",
        "sell_price_copper",
        &item.sell_price_copper,
        money,
    ));
    rows.push_str(&field_row("Item class", "item_class", &item.item_class));
    rows.push_str(&field_row("Quality", "quality", &item.quality));
    rows.push_str(&int_field_row(
        "Starts quest",
        "starts_quest",
        &item.starts_quest,
        |v| v.to_string(),
    ));
    rows.push_str(&field_row("Wowhead", "wowhead", &item.wowhead));
    rows.push_str(&int_field_row(
        "Max durability",
        "max_durability",
        &item.max_durability,
        |v| v.to_string(),
    ));

    // B6: the page names the model's own stamps in visible text.
    format!(
        r#"<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{title} — notthott</title>
</head>
<body>
<nav><a href="/">notthott</a></nav>
<main>
<h1>{title}</h1>
<p>Item {id}. Every number on this page names where it came from and when that source was built. Read model built at {built_at} (KB build {build}).</p>
<table>
<tbody>
{rows}</tbody>
</table>
</main>
</body>
</html>
"#,
        title = esc(&title),
        id = item.id,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
    )
}

fn render_landing(model: &ReadModel, entries: &[(i64, String, String)]) -> String {
    let head = r#"<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>notthott — the Forever answer</title>
<style>
body { font-family: system-ui, sans-serif; margin: 0; background: #12141a; color: #e8e8ee; }
header { padding: 5rem 1rem 2rem; text-align: center; }
h1 { font-weight: 700; letter-spacing: -0.02em; margin: 0 0 0.25rem; font-size: 2rem; }
.sub { color: #9aa0b4; margin: 0 0 2rem; }
#omnibar { width: min(640px, 92vw); height: 3rem; font-size: 1.1rem; padding: 0 1rem;
  border: 1px solid #2e3345; border-radius: 10px; background: #1b1f2a; color: #e8e8ee; }
#omnibar:focus { outline: 2px solid #7c8cf8; }
#suggest { width: min(640px, 92vw); margin: 0.25rem auto 0; padding: 0; list-style: none;
  border: 1px solid #2e3345; border-radius: 10px; background: #1b1f2a; overflow: hidden; text-align: left; }
#suggest li a { display: block; padding: 0.6rem 1rem; color: #e8e8ee; text-decoration: none; }
#suggest li + li { border-top: 1px solid #232839; }
#suggest li mark { background: none; color: #7c8cf8; font-weight: 600; }
#suggest li .id { color: #9aa0b4; margin-right: 0.75rem; }
.hint { color: #6b7186; font-size: 0.85rem; margin-top: 1.5rem; }
</style>
</head>
<body>
<header>
<h1>notthott</h1>
<p class="sub">What is this item — stats, source, and where the number came from.</p>
<form id="f"><input id="omnibar" type="text" placeholder="Search items by name or id…"
 autocomplete="off" autofocus aria-label="Search items"></form>
<ul id="suggest" hidden></ul>
<p class="hint">Type to search; Enter opens the first match. Every page names its sources.
Data built at "#;
    let tail = r#".</p>
</header>
<script>
(function () {
  var bar = document.getElementById('omnibar');
  var list = document.getElementById('suggest');
  var entries = null, first = null;
  function esc(s) {
    return s.replace(/[&<>"']/g, function (c) {
      return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];
    });
  }
  function render(items, q) {
    list.innerHTML = items.map(function (e) {
      var name = esc(e.name);
      var i = e.name.toLowerCase().indexOf(q.toLowerCase());
      if (i >= 0) {
        name = esc(e.name.slice(0, i)) + '<mark>' + esc(e.name.slice(i, i + q.length)) +
               '</mark>' + esc(e.name.slice(i + q.length));
      }
      return '<li><a href="' + e.url + '"><span class="id">' + e.id + '</span>' + name +
             '</a></li>';
    }).join('');
    list.hidden = items.length === 0;
    first = items.length ? items[0].url : null;
  }
  function search(q) {
    if (!entries) return;
    var t = q.trim();
    if (!t) { render([], t); return; }
    var tl = t.toLowerCase();
    var out = [];
    for (var n = 0; n < entries.length && out.length < 8; n++) {
      var e = entries[n];
      if (String(e.id) === tl || e.name.toLowerCase().indexOf(tl) >= 0) out.push(e);
    }
    render(out, t);
  }
  fetch('search.json').then(function (r) { return r.json(); }).then(function (j) {
    entries = j;
  });
  bar.addEventListener('input', function () { search(bar.value); });
  document.getElementById('f').addEventListener('submit', function (ev) {
    ev.preventDefault();
    if (first) window.location = first;
  });
})();
</script>
</body>
</html>
"#;
    // The landing carries no per-field values; it names the model's stamps.
    // The suggest index is INLINED — a sandboxed pane (preview, offline
    // mirror) kills fetch() silently, and a search box that shows nothing
    // is a defect. search.json still ships for anything that wants it.
    let entries_js = render_search_json(entries);
    let entries_js = entries_js.trim_end();
    let inlined = format!("var entries = {entries_js}, first = null;");
    format!(
        "{head}{built_at} (KB build {build}){tail}",
        built_at = esc(model.built_at()),
        build = esc(model.build()),
    )
    .replace("var entries = null, first = null;", &inlined)
    .replace(
        "  fetch('search.json').then(function (r) { return r.json(); }).then(function (j) {\n    entries = j;\n  });\n",
        "",
    )
}

fn render_search_json(entries: &[(i64, String, String)]) -> String {
    let mut out = String::from("[");
    for (n, (id, name, label)) in entries.iter().enumerate() {
        if n > 0 {
            out.push(',');
        }
        let _ = write!(
            out,
            r#"{{"id":{id},"name":"{name}","label":"{label}","url":"/item/{id}/"}}"#,
            name = esc(name),
            label = esc(label),
        );
    }
    out.push_str("]\n");
    out
}
