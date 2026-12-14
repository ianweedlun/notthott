//! The notthott site renderer. Reads one built read model and writes the
//! static tree: one page per named item, an omnibar landing page, and a
//! deterministic suggest index. No clock, no random, no set iteration —
//! two runs over the same model produce byte-identical trees.
//!
//! Every format template is a raw string, so the emitted HTML never
//! carries stray escapes: what you read in the template is the bytes.

use std::collections::BTreeMap;
use std::fmt::Write as _;
use std::path::PathBuf;

use notthott_data::{
    Field, ItemDrop, ItemRoute, ReadError, ReadModel, Stamp, SuggestEntry, SuggestKind, Tier,
};

/// The bounded inline top: how many index entries the landing page and the
/// search shell carry INSIDE their own bytes. A sandboxed pane (preview,
/// offline mirror) kills fetch() silently; these bytes keep search alive
/// there, and the visible note names the degradation. 64 names, never the
/// whole corpus inline — inlining everything is the exact theater this
/// capability replaced.
const SUGGEST_INLINE_TOP: usize = 64;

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
    // The quest-only-drop overlay, grouped per item (the SQL already orders
    // by (item_id, source_kind, source_id), so each group is page-ready in
    // read order), and the quest-objective item set — what makes an item
    // page owe the drop section its honest absence. Groups the model never
    // built contribute nothing (named absence, not a lie).
    let mut drops_by_item: BTreeMap<i64, Vec<ItemDrop>> = BTreeMap::new();
    match model.item_drops() {
        Ok(drops) => {
            for drop in drops {
                drops_by_item.entry(drop.item_id).or_default().push(drop);
            }
        }
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    }
    let objective_items: std::collections::BTreeSet<i64> =
        match model.quest_objective_items() {
            Ok(ids) => ids.into_iter().collect(),
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        };
    let mut pages = 0usize;
    let mut skipped_no_name = 0usize;

    for item in &items {
        if matches!(&item.name, Field::Absent { .. }) {
            skipped_no_name += 1;
            continue;
        }
        let dir = staging.join("item").join(item.id.to_string());
        std::fs::create_dir_all(&dir).expect("create item dir");
        let empty: Vec<ItemDrop> = Vec::new();
        let drops = drops_by_item.get(&item.id).unwrap_or(&empty);
        let html = render_item_page(
            &model,
            item,
            drops,
            objective_items.contains(&item.id),
        );
        std::fs::write(dir.join("index.html"), html).expect("write item page");
        pages += 1;
    }

    // Spell pages: every named spell, plus every recipe whose teaching
    // spell has no named row (the recipe facts are real and the absence is
    // the answer). A nameless spell with no recipe gets no page — the same
    // skip rule the item pages follow. Groups the model never built simply
    // contribute nothing.
    let spells = match model.spells() {
        Ok(spells) => spells,
        Err(ReadError::GroupAbsent { .. }) => Vec::new(),
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    };
    let recipes = match model.recipes() {
        Ok(recipes) => recipes,
        Err(ReadError::GroupAbsent { .. }) => Vec::new(),
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    };
    let spell_by_id: BTreeMap<i64, &_> = spells.iter().map(|s| (s.id, s)).collect();
    // Deterministic page set: a BTreeSet of ids, walked in ascending order.
    let mut page_ids: std::collections::BTreeSet<i64> = spell_by_id.keys().copied().collect();
    for recipe in &recipes {
        page_ids.insert(recipe.spell_id);
    }
    let mut spell_pages = 0usize;
    for id in &page_ids {
        let dir = staging.join("spell").join(id.to_string());
        std::fs::create_dir_all(&dir).expect("create spell dir");
        let recipe_page = match model.recipe(*id) {
            Ok(page) => page,
            Err(ReadError::GroupAbsent { .. }) => None,
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        };
        let html = render_spell_page(&model, *id, spell_by_id.get(id).copied(), recipe_page.as_ref());
        std::fs::write(dir.join("index.html"), html).expect("write spell page");
        spell_pages += 1;
    }

    // The suggest index: every named row of the model's FTS groups, read
    // THROUGH the FTS tables themselves (seam §3 R5: the rowid join; R6:
    // never a bare FTS row). Kind order is fixed — item, quest, npc,
    // spell — and ids ascend within a kind; the bytes are byte-stable.
    //
    // The index carries ONLY kinds whose pages this render emitted — the
    // linkable set is derived from the render itself (pages > 0), never a
    // literal. An entry the index cannot link is a stranded click, so a
    // kind with no page surface has no rows here at all; quest and npc
    // ride nowhere today (their pages do not exist yet — their FTS rows
    // stay in the read model, and they rejoin the day their pages ship).
    // A kind whose group was never built contributes no rows (named
    // absence, not a lie); any other refusal stops the build by name.
    let mut linkable: Vec<SuggestKind> = Vec::new();
    if pages > 0 {
        linkable.push(SuggestKind::Item);
    }
    if spell_pages > 0 {
        linkable.push(SuggestKind::Spell);
    }
    let mut suggest: Vec<SuggestEntry> = Vec::new();
    for kind in linkable {
        match model.suggest_kind(kind) {
            Ok(entries) => suggest.extend(entries),
            Err(ReadError::GroupAbsent { .. }) => {}
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        }
    }

    // The landing page with the omnibar, the search shell at /search/, and
    // the suggest index both read.
    std::fs::create_dir_all(&staging).expect("create staging root");
    std::fs::write(
        staging.join("index.html"),
        render_landing(&model, &suggest),
    )
    .expect("write landing page");
    std::fs::write(staging.join("search.json"), render_search_json(&suggest))
        .expect("write suggest index");
    let search_dir = staging.join("search");
    std::fs::create_dir_all(&search_dir).expect("create search dir");
    std::fs::write(
        search_dir.join("index.html"),
        render_search_shell(&model, &suggest),
    )
    .expect("write search shell");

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

    println!(
        "pages={pages} spell_pages={spell_pages} suggest={} skipped_no_name={skipped_no_name}",
        suggest.len()
    );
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
        Tier::Client => "client",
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
        // A KB-only table (§4.2): the row is the KB's by construction —
        // the source NAMES the table; no db/table/id triple is invented.
        Stamp::KbByConstruction { table } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="kb-by-construction/{table}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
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
        // A pinned overlay dataset row: the dataset and its source file,
        // with the version + commit the manifest pins and the file's
        // declared sha256 — the row's own NOT NULL columns, verbatim.
        Stamp::Overlay {
            dataset,
            source_file,
            sha256,
            version,
            commit,
        } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="{dataset}/{source_file}" data-sha256="{sha256}" data-version="{version}" data-commit="{commit}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            dataset = esc(dataset),
            source_file = esc(source_file),
            sha256 = esc(sha256),
            version = esc(version),
            commit = esc(commit),
            built_at = esc(built_at),
        ),
        // A pinned client DB2 export row (the oracle, tier 1): the source
        // names the oracle and the build's table; the three pins make the
        // export reproducible from the client-oracle manifest. The tier is
        // `client` and nothing else — client evidence never renders as
        // kb or server (`precedence_gate.py`, client-stamp-agreement).
        Stamp::ClientTable {
            build,
            table,
            sha256,
            licence,
            upstream,
        } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="client-oracle/{build}/{table}" data-sha256="{sha256}" data-licence="{licence}" data-upstream="{upstream}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            build = esc(build),
            table = esc(table),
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
        Stamp::KbByConstruction { table } => {
            // §4.2: the KB-only groups are KB by construction — the row's
            // lineage columns are rendered on the recipe block, and the
            // page's build chip names read_model_meta.build.
            format!("{table} (KB by construction)")
        }
        Stamp::Extract {
            name,
            sha256,
            licence,
            upstream,
        } => format!(
            "{name} (sha256 {sha256}, licence {licence}, upstream {upstream})"
        ),
        Stamp::Overlay {
            dataset,
            source_file,
            sha256,
            version,
            commit,
        } => format!(
            "{dataset} {source_file} (version {version}, commit {commit}, sha256 {sha256})"
        ),
        Stamp::ClientTable {
            build,
            table,
            sha256,
            licence,
            upstream,
        } => format!(
            "client oracle {build} {table} (sha256 {sha256}, licence {licence}, upstream {upstream})"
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

/// The chance as the dataset states it — the value verbatim, no invented
/// precision (`80` renders `80%`, `12.5` renders `12.5%`).
fn chance_text(chance: f64) -> String {
    format!("{chance}%")
}

/// One drop row's provenance-stamped cell: the row's own overlay stamp on
/// every cell, so each value answers "where from, how old" on its own.
fn drop_cell(field_name: &'static str, shown: &str, raw: &str, drop: &ItemDrop) -> String {
    let attrs = data_attrs(field_name, &drop.stamp, &drop.built_at.0, Tier::Server, raw);
    format!(r#"<td {attrs}>{}</td>"#, esc(shown))
}

/// One drop row's absent cell: the dataset's own absence sentence, naming
/// its field.
fn drop_absent_cell(field_name: &'static str, reason: &str) -> String {
    format!(
        r#"<td class="absent" data-field="{field_name}" data-absent="1">{reason}</td>"#
    )
}

/// The levels cell: `5–5` when both ends answer, the single end otherwise,
/// the dataset's absence sentence when neither does.
fn levels_cell(drop: &ItemDrop) -> String {
    match (&drop.min_level, &drop.max_level) {
        (
            Field::Answered {
                value: min, ..
            },
            Field::Answered {
                value: max, ..
            },
        ) => {
            let shown = if min == max {
                min.to_string()
            } else {
                format!("{min}\u{2013}{max}")
            };
            drop_cell("quest_drop_levels", &shown, &shown, drop)
        }
        (Field::Answered { value, .. }, Field::Absent { .. }) => {
            let shown = value.to_string();
            drop_cell("quest_drop_levels", &shown, &shown, drop)
        }
        (Field::Absent { .. }, Field::Answered { value, .. }) => {
            let shown = value.to_string();
            drop_cell("quest_drop_levels", &shown, &shown, drop)
        }
        (
            Field::Absent { reason, .. },
            Field::Absent { .. },
        ) => drop_absent_cell("quest_drop_levels", reason),
    }
}

/// The source cell: the resolved name when the dataset carries one — the
/// kind and id always, since the name resolves against authorities the
/// dataset does not control.
fn source_cell(drop: &ItemDrop) -> String {
    let target = format!("{} {}", drop.source_kind, drop.source_id);
    match &drop.name {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs("quest_drop_name", stamp, &built_at.0, *tier, value);
            format!(
                r#"<td {attrs}>{} <small class="src">{}</small></td>"#,
                esc(value),
                esc(&target)
            )
        }
        Field::Absent { reason, .. } => format!(
            r#"<td data-field="quest_drop_name">{target} <span class="absent" data-absent="1">{reason}</span></td>"#,
            target = esc(&target),
            reason = esc(reason),
        ),
    }
}

/// The quest-only-drop section. The builder's scope rule is what makes the
/// section's claim safe: an item with overlay rows has NO usable served
/// source in the KB — the overlay exists precisely for the items the KB's
/// `item_sources` never covered. An objective item with no overlay row gets
/// the honest sentence: the read model carries no served sources at all, so
/// the page cannot and does not claim the KB has none.
fn drops_section(drops: &[ItemDrop], is_objective: bool) -> String {
    if drops.is_empty() && !is_objective {
        return String::new();
    }
    let mut out = String::from("<h2>Quest-only drops</h2>\n");
    if drops.is_empty() {
        out.push_str(
            r#"<table>
<thead><tr><th scope="col">Kind</th><th scope="col">Source</th><th scope="col">Zone</th><th scope="col">Levels</th><th scope="col">Chance</th></tr></thead>
<tbody>
<tr><td colspan="5" class="absent" data-field="quest_drop_sources" data-absent="1">This item is a quest objective. The quest-only-drop overlay names no source for it, and the read model carries no served sources.</td></tr>
</tbody>
</table>"#,
        );
        return out;
    }
    // The rows share one dataset stamp by construction; the paragraph names
    // it in visible text once, and every cell carries it in attributes.
    if let Stamp::Overlay {
        dataset,
        source_file,
        sha256,
        version,
        commit,
    } = &drops[0].stamp
    {
        out.push_str(&format!(
            r#"<p class="src-note">Quest-only drop sources: the served sources never covered these. Provenance: {dataset} {source_file}, version {version}, commit {commit}, sha256 {sha256}.</p>"#,
            dataset = esc(dataset),
            source_file = esc(source_file),
            sha256 = esc(sha256),
            version = esc(version),
            commit = esc(commit),
        ));
    }
    let mut rows = String::new();
    for drop in drops {
        let kind_cell = drop_cell("quest_drop_kind", &drop.kind, &drop.kind, drop);
        let zone_cell = match &drop.zone {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let attrs = data_attrs("quest_drop_zone", stamp, &built_at.0, *tier, value);
                format!(r#"<td {attrs}>{}</td>"#, esc(value))
            }
            Field::Absent { reason, .. } => drop_absent_cell("quest_drop_zone", reason),
        };
        let chance_cell = match &drop.chance {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let shown = chance_text(*value);
                let attrs = data_attrs(
                    "quest_drop_chance",
                    stamp,
                    &built_at.0,
                    *tier,
                    &value.to_string(),
                );
                format!(r#"<td {attrs}>{}</td>"#, esc(&shown))
            }
            Field::Absent { reason, .. } => drop_absent_cell("quest_drop_chance", reason),
        };
        let _ = write!(
            rows,
            r#"<tr data-drop-source="{}:{}">{}{}{}{}{}</tr>"#,
            esc(&drop.source_kind),
            drop.source_id,
            kind_cell,
            source_cell(drop),
            zone_cell,
            levels_cell(drop),
            chance_cell,
        );
    }
    let _ = write!(
        out,
        r#"<table>
<thead><tr><th scope="col">Kind</th><th scope="col">Source</th><th scope="col">Zone</th><th scope="col">Levels</th><th scope="col">Chance</th></tr></thead>
<tbody>{rows}</tbody>
</table>"#
    );
    out
}

fn render_item_page(
    model: &ReadModel,
    item: &notthott_data::Item,
    drops: &[ItemDrop],
    is_objective: bool,
) -> String {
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
    // The Wowhead citation row is gone outright (owner ruling §2,
    // docs/decisions/2026-12-14-owner-directives-late.md): no item page
    // emits a wowhead.com link, and an absent citation is silence — no
    // named-absence sentence stands in for it. The page gate refuses any
    // wowhead.com href that appears on an item page.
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
{drops_section}
</main>
</body>
</html>
"#,
        title = esc(&title),
        id = item.id,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
        drops_section = drops_section(drops, is_objective),
    )
}

/// The recipe row's own lineage, verbatim: the attributes are the page
/// vocabulary (`data-lineage-source|build|generated-at`), present only
/// when the row carries the value. The row's `build` is lineage — it is
/// never the page's build chip, which stays `ReadModel::build()`.
fn lineage_span(lineage: &notthott_data::RecipeLineage) -> String {
    let mut out = String::from(r#"<p class="lineage""#);
    if let Some(source) = &lineage.source {
        let _ = write!(out, r#" data-lineage-source="{}""#, esc(source));
    }
    if let Some(build) = &lineage.build {
        let _ = write!(out, r#" data-lineage-build="{}""#, esc(build));
    }
    if let Some(generated_at) = &lineage.generated_at {
        let _ = write!(out, r#" data-lineage-generated-at="{}""#, esc(generated_at));
    }
    out.push('>');
    let mut sentences: Vec<String> = Vec::new();
    if let Some(source) = &lineage.source {
        sentences.push(format!("source {}", esc(source)));
    }
    if let Some(build) = &lineage.build {
        sentences.push(format!("build {}", esc(build)));
    }
    if let Some(generated_at) = &lineage.generated_at {
        sentences.push(format!("generated at {}", esc(generated_at)));
    }
    if sentences.is_empty() {
        out.push_str("the KB records no lineage for this row.");
    } else {
        let _ = write!(out, "Recipe row lineage: {}.", sentences.join(", "));
    }
    out.push_str("</p>");
    out
}

/// The Produces row: a link only when the item page exists; otherwise the
/// id as text plus the route's own absence sentence. Never a link to a
/// page that would 404.
fn produces_row(recipe: &notthott_data::Recipe) -> String {
    let (text, attrs) = match (&recipe.output_item_name, &recipe.output_item_id) {
        (Field::Answered { value, stamp, built_at, tier }, _) => (
            value.clone(),
            data_attrs("output_item_name", stamp, &built_at.0, *tier, value),
        ),
        (_, Field::Answered { value, stamp, built_at, tier }) => (
            format!("item {value}"),
            data_attrs(
                "output_item_id",
                stamp,
                &built_at.0,
                *tier,
                &value.to_string(),
            ),
        ),
        _ => (String::new(), String::new()),
    };
    match recipe.output_item_route {
        ItemRoute::Page => {
            let id = recipe
                .output_item_id
                .answered()
                .copied()
                .expect("a Page route implies an item id");
            format!(
                r#"<tr><th scope="row">Produces</th><td {attrs}><a href="/item/{id}/">{text}</a></td></tr>"#,
                text = esc(&text),
            )
        }
        ItemRoute::NoRow => {
            let sentence = match recipe.output_item_id.answered() {
                Some(id) => format!("the KB records no item with id {id}"),
                None => "the KB records no item with this id".to_string(),
            };
            format!(
                r#"<tr><th scope="row">Produces</th><td {attrs}>{text} <span class="absent" data-absent="1">{sentence}</span></td></tr>"#,
                text = esc(&text),
            )
        }
        ItemRoute::NoName => format!(
            r#"<tr><th scope="row">Produces</th><td {attrs}>{text} <span class="absent" data-absent="1">the KB records no name for this item</span></td></tr>"#,
            text = esc(&text),
        ),
        ItemRoute::NoId => r#"<tr><th scope="row">Produces</th><td class="absent" data-field="output_item_id" data-absent="1">the KB records no output item id for this recipe</td></tr>"#.to_string(),
    }
}

/// One reagent row's name cell: a link only when the item page exists;
/// otherwise text plus the route's absence sentence. A link to a nameless
/// item is a 404, never a link.
fn reagent_name_cell(reagent: &notthott_data::Reagent) -> String {
    let id = reagent.item_id.answered().copied();
    let (text, attrs) = match (&reagent.item_name, &reagent.item_id) {
        (Field::Answered { value, stamp, built_at, tier }, _) => (
            value.clone(),
            data_attrs("item_name", stamp, &built_at.0, *tier, value),
        ),
        (_, Field::Answered { value, stamp, built_at, tier }) => (
            format!("item {value}"),
            data_attrs("item_id", stamp, &built_at.0, *tier, &value.to_string()),
        ),
        _ => (String::new(), String::new()),
    };
    let link = |text: &str| {
        let id = id.expect("a Page route implies an item id");
        format!(r#"<a href="/item/{id}/">{}</a>"#, esc(text))
    };
    match reagent.item_route {
        ItemRoute::Page => format!(r#"<td {attrs}>{}</td>"#, link(&text)),
        ItemRoute::NoRow => {
            let sentence = match id {
                Some(id) => format!("the KB records no item with id {id}"),
                None => "the KB records no item with this id".to_string(),
            };
            format!(
                r#"<td {attrs}>{text} <span class="absent" data-absent="1">{sentence}</span></td>"#,
                text = esc(&text),
            )
        }
        ItemRoute::NoName => format!(
            r#"<td {attrs}>{text} <span class="absent" data-absent="1">the KB records no name for this item</span></td>"#,
            text = esc(&text),
        ),
        ItemRoute::NoId => {
            r#"<td class="absent" data-field="item_id" data-absent="1">the KB records no item id for this slot</td>"#.to_string()
        }
    }
}

/// The reagents table: the list IS the truth about the cost. The KB's
/// `reagent_count` claim renders separately, labelled as a claim — the two
/// disagree in the wild, and the claim never becomes the list's length.
fn reagents_table(reagents: &[notthott_data::Reagent]) -> String {
    let mut rows = String::new();
    if reagents.is_empty() {
        rows.push_str(
            r#"<tr><td colspan="3" class="absent" data-absent="1">the KB records no reagent rows for this recipe</td></tr>"#,
        );
    }
    for reagent in reagents {
        let count_cell = match &reagent.count {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let attrs = data_attrs("count", stamp, &built_at.0, *tier, &value.to_string());
                format!(r#"<td {attrs}>{value}</td>"#)
            }
            Field::Absent { reason, .. } => format!(
                r#"<td class="absent" data-field="count" data-absent="1">{reason}</td>"#
            ),
        };
        let _ = write!(
            rows,
            r#"<tr><td data-field="slot" data-value="{slot}" data-source="kb-by-construction/recipe_reagents" data-built-at="{built_at}" data-tier="kb">{slot}</td>{name_cell}{count_cell}</tr>"#,
            slot = reagent.slot,
            built_at = esc(&reagent.built_at.0),
            name_cell = reagent_name_cell(reagent),
        );
    }
    format!(
        r#"<table>
<thead><tr><th scope="col">Slot</th><th scope="col">Reagent</th><th scope="col">Count</th></tr></thead>
<tbody>{rows}</tbody>
</table>"#
    )
}

/// One `/spell/<id>/` page: identity plus the recipe facet. What the spell
/// DOES is not in the read model (`r_spells` carries no description or
/// effects), and the page says so instead of inventing it.
fn render_spell_page(
    model: &ReadModel,
    id: i64,
    spell: Option<&notthott_data::Spell>,
    page: Option<&notthott_data::RecipePage>,
) -> String {
    let title = spell
        .and_then(|s| s.name.answered())
        .cloned()
        .unwrap_or_else(|| format!("Spell {id}"));
    let mut identity_rows = String::new();
    match spell {
        Some(spell) => {
            identity_rows.push_str(&field_row("Name", "name", &spell.name));
            identity_rows.push_str(&field_row("Subtext", "subtext", &spell.subtext));
            identity_rows.push_str(&field_row(
                "Category",
                "category_name",
                &spell.category_name,
            ));
        }
        None => {
            identity_rows.push_str(
                r#"<tr><th scope="row">Spell</th><td class="absent" data-field="spell" data-absent="1">the KB names no spell with this id</td></tr>"#,
            );
        }
    }

    let recipe_html = match page {
        Some(page) => {
            let recipe = &page.recipe;
            let mut rows = String::new();
            rows.push_str(&field_row("Recipe name", "recipe_name", &recipe.name));
            rows.push_str(&field_row("Profession", "profession", &recipe.profession));
            rows.push_str(&int_field_row(
                "Required skill",
                "required_skill",
                &recipe.required_skill,
                |v| v.to_string(),
            ));
            // The KB tier is a separate claim that runs above the real
            // requirement — its own label, never merged with the skill.
            rows.push_str(&int_field_row(
                "Skill tier (KB)",
                "skill_tier",
                &recipe.skill_tier,
                |v| v.to_string(),
            ));
            rows.push_str(&field_row("Tool", "tool", &recipe.tool));
            // `cooldown_ms` is preferred; the text `cooldown` renders only
            // when the milliseconds are absent.
            let cooldown_row = match &recipe.cooldown_ms {
                Field::Answered {
                    value,
                    stamp,
                    built_at,
                    tier,
                } => {
                    let attrs =
                        data_attrs("cooldown_ms", stamp, &built_at.0, *tier, &value.to_string());
                    format!(
                        r#"<tr><th scope="row">Cooldown (ms)</th><td {attrs}>{value}</td></tr>"#
                    )
                }
                Field::Absent { .. } => {
                    field_row("Cooldown", "cooldown", &recipe.cooldown)
                }
            };
            rows.push_str(&cooldown_row);
            rows.push_str(&produces_row(recipe));
            rows.push_str(&int_field_row(
                "Output count",
                "output_count",
                &recipe.output_count,
                |v| v.to_string(),
            ));
            rows.push_str(&int_field_row(
                "Trivial low",
                "trivial_low",
                &recipe.trivial_low,
                |v| v.to_string(),
            ));
            rows.push_str(&int_field_row(
                "Trivial high",
                "trivial_high",
                &recipe.trivial_high,
                |v| v.to_string(),
            ));
            // The KB's own claim about the cost — labelled as a claim, so
            // it can never pass for the reagent list's length.
            rows.push_str(&int_field_row(
                "Reagent count (KB claim)",
                "reagent_count",
                &recipe.reagent_count,
                |v| v.to_string(),
            ));
            rows.push_str(&field_row(
                "Taught by spell",
                "teaching_spell",
                &recipe.teaching_spell,
            ));
            let reagents = reagents_table(&page.reagents);
            format!(
                r#"<h2>Recipe</h2>
{lineage}
<table>
<tbody>
{rows}</tbody>
</table>
<h2>Reagents</h2>
{reagents}"#,
                lineage = lineage_span(&recipe.lineage),
            )
        }
        None => r#"<p class="absent-note" data-absent="1">the KB records no recipe that teaches this spell</p>"#.to_string(),
    };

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
<p>Spell {id}. Every number on this page names where it came from and when that source was built. Read model built at {built_at} (KB build {build}).</p>
<p class="absent-note">The KB carries no spell description or effects — what this spell does is not in the read model.</p>
<h2>Identity</h2>
<table>
<tbody>
{identity_rows}</tbody>
</table>
{recipe_html}
</main>
</body>
</html>
"#,
        title = esc(&title),
        built_at = esc(model.built_at()),
        build = esc(model.build()),
    )
}


/// The search JS core, shared byte-for-byte by the landing page and the
/// /search/ shell. Three rules live here and nowhere else:
/// - MIN_TERM = 3 — the floor (seam §3 R8): a shorter term is refused
///   before matching. Not because it cannot match — the client is a
///   substring scan and a short term matches plenty — but because the
///   flood of partial hits is not useful. The refusal says that, never
///   a false mechanism claim.
/// - The rank — shortest name first, then kind order, then id. A NAME,
///   never a score: two runs order identically because nothing is
///   measured, only counted.
/// - An all-digits term is an id: "17" finds item 17 even though no name
///   contains it.
/// - Matching is case-insensitive (t_166da9cd): the term is lowercased
///   once and compared against the lowercased name, so a visitor typing
///   "Liadrin" gets the same rows as "liadrin". A raw-term comparison
///   answers a capitalized name with a false absence — the lie class the
///   zero state exists to kill.
const SEARCH_CORE: &str = r#"var KINDS = {item: 0, quest: 1, npc: 2, spell: 3};
var MIN_TERM = 3;
function nttEsc(s) {
  return s.replace(/[&<>"']/g, function (c) {
    return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];
  });
}
function nttRank(a, b) {
  return (a.name.length - b.name.length) ||
         (KINDS[a.kind] - KINDS[b.kind]) || (a.id - b.id);
}
function nttFind(entries, t) {
  var q = t.toLowerCase();
  var digits = /^[0-9]+$/.test(t), out = [];
  for (var i = 0; i < entries.length; i++) {
    var e = entries[i];
    if ((digits && String(e.id) === t) ||
        e.name.toLowerCase().indexOf(q) >= 0) out.push(e);
  }
  out.sort(nttRank);
  return out;
}
function nttMark(name, t) {
  var i = t ? name.toLowerCase().indexOf(t.toLowerCase()) : -1;
  if (i < 0) return nttEsc(name);
  return nttEsc(name.slice(0, i)) + '<mark>' + nttEsc(name.slice(i, i + t.length)) +
         '</mark>' + nttEsc(name.slice(i + t.length));
}
function nttRow(e, t) {
  var tag = '<span class="kind">' + e.kind + '</span>';
  var body = '<span class="id">' + e.id + '</span>' + nttMark(e.name, t);
  return '<a href="' + e.url + '">' + tag + body + '</a>';
}
function nttWatch(fetchUrl, onLoad) {
  var note = document.getElementById('index-note');
  return fetch(fetchUrl).then(function (r) {
    if (!r.ok) throw new Error(r.status);
    return r.json();
  }).then(onLoad).catch(function () {
    // A sandboxed pane kills fetch() silently. The degradation is VISIBLE:
    // the page says exactly what it is searching instead.
    note.hidden = false;
    note.textContent = 'The full search index did not load in this pane — showing ' +
      'the first ' + INDEX.top.length + ' of ' + INDEX.total + ' named rows only.';
  });
}
"#;

/// The URL for one suggest entry, as a JSON string. Every entry in the
/// index is of a kind whose pages this render emitted (the linkable
/// filter), so the URL always resolves — an entry the index cannot link
/// is a stranded click, and the index carries none. Quest and npc kinds
/// never reach here: no pages, no index rows.
fn suggest_url(kind: SuggestKind, id: i64) -> String {
    match kind {
        SuggestKind::Item => format!("\"/item/{id}/\""),
        SuggestKind::Spell => format!("\"/spell/{id}/\""),
        SuggestKind::Quest | SuggestKind::Npc => {
            unreachable!("suggest entries are filtered to kinds with rendered pages")
        }
    }
}

/// A string as JSON, not as HTML: the index is machine-read, and the
/// client does the HTML escaping at render time (one escape, never two).
/// The real corpus carries backslashes in names — an HTML escaper lets
/// them through and the JSON is invalid at `\_`.
fn json_str(s: &str) -> String {
    let mut out = String::with_capacity(s.len() + 2);
    out.push('"');
    for ch in s.chars() {
        match ch {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            c if (c as u32) < 0x20 => {
                let _ = write!(out, "\\u{:04x}", c as u32);
            }
            c => out.push(c),
        }
    }
    out.push('"');
    out
}

/// The suggest index, `search.json`: every named row of the linkable
/// kinds' FTS groups (the kinds this render emitted pages for), kind
/// order fixed, ids ascending within a kind. Generated at build time
/// from the read model's FTS tables; the server never answers a query —
/// it serves these bytes.
fn render_search_json(entries: &[SuggestEntry]) -> String {
    let mut out = String::from("[");
    for (n, e) in entries.iter().enumerate() {
        if n > 0 {
            out.push(',');
        }
        let _ = write!(
            out,
            r#"{{"kind":"{kind}","id":{id},"name":{name},"url":{url}}}"#,
            kind = e.kind.as_str(),
            id = e.id,
            name = json_str(&e.name),
            url = suggest_url(e.kind, e.id),
        );
    }
    out.push_str("]\n");
    out
}

/// The inline bootstrap: the bounded top slice of the index, plus the
/// true total, as page bytes. The slice is the document'd degradation for
/// panes where fetch() cannot run; the total is what makes the
/// degradation honest (the note names exactly what was lost).
fn render_inline_index(entries: &[SuggestEntry]) -> String {
    let top = &entries[..entries.len().min(SUGGEST_INLINE_TOP)];
    let mut out = format!(r#"var INDEX = {{"total":{},"top":["#, entries.len());
    for (n, e) in top.iter().enumerate() {
        if n > 0 {
            out.push(',');
        }
        let _ = write!(
            out,
            r#"{{"kind":"{kind}","id":{id},"name":{name},"url":{url}}}"#,
            kind = e.kind.as_str(),
            id = e.id,
            name = json_str(&e.name),
            url = suggest_url(e.kind, e.id),
        );
    }
    out.push_str("]};");
    out
}

const PAGE_STYLE: &str = r#"<style>
body { font-family: system-ui, sans-serif; margin: 0; background: #12141a; color: #e8e8ee; }
header { padding: 4rem 1rem 1.5rem; text-align: center; }
h1 { font-weight: 700; letter-spacing: -0.02em; margin: 0 0 0.25rem; font-size: 2rem; }
h1 a { color: inherit; text-decoration: none; }
.sub { color: #9aa0b4; margin: 0 0 2rem; }
#omnibar { width: min(640px, 92vw); height: 3rem; font-size: 1.1rem; padding: 0 1rem;
  border: 1px solid #2e3345; border-radius: 10px; background: #1b1f2a; color: #e8e8ee; }
#omnibar:focus { outline: 2px solid #7c8cf8; }
ul.results, #suggest { width: min(640px, 92vw); margin: 0.25rem auto 0; padding: 0; list-style: none;
  border: 1px solid #2e3345; border-radius: 10px; background: #1b1f2a; overflow: hidden; text-align: left; }
ul.results li + li, #suggest li + li { border-top: 1px solid #232839; }
ul.results a, #suggest li a { display: block; padding: 0.6rem 1rem; color: #e8e8ee; text-decoration: none; }
#suggest li mark, ul.results li mark { background: none; color: #7c8cf8; font-weight: 600; }
#suggest li .id, ul.results li .id { color: #9aa0b4; margin-right: 0.75rem; }
#suggest li .kind, ul.results li .kind { display: inline-block; min-width: 3.2rem; margin-right: 0.6rem;
  color: #6b7186; font-size: 0.8rem; text-transform: uppercase; letter-spacing: 0.05em; }
#suggest li.all a, ul.results li.all a { color: #7c8cf8; }
#index-note { width: min(640px, 92vw); margin: 0.75rem auto 0; color: #d9a441; font-size: 0.9rem; }
.state { color: #9aa0b4; text-align: center; margin: 1.5rem 0; }
.count { color: #9aa0b4; text-align: center; font-size: 0.9rem; }
.hint { color: #6b7186; font-size: 0.85rem; margin-top: 1.5rem; }
</style>"#;

fn render_landing(model: &ReadModel, entries: &[SuggestEntry]) -> String {
    let inline = render_inline_index(entries);
    format!(
        r#"<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>notthott — the Forever answer</title>
{style}
</head>
<body data-inline-top="{inline_top}">
<header>
<h1><a href="/">notthott</a></h1>
<p class="sub">What is this item — stats, source, and where the number came from.</p>
<form id="f"><input id="omnibar" type="text" placeholder="Search items and spells…"
 autocomplete="off" autofocus aria-label="Search the KB"></form>
<ul id="suggest" hidden></ul>
<p id="index-note" hidden></p>
<p class="hint">Type to search; Enter opens the first match. Every page names its sources.
Data built at {built_at} (KB build {build}). The search index covers every named item
and spell — the kinds whose pages exist; a kind joins the index the day its pages do.</p>
</header>
<script>
{core}
{inline}
(function () {{
  var bar = document.getElementById('omnibar');
  var list = document.getElementById('suggest');
  var first = null;
  function render(items, t) {{
    var html = '';
    for (var i = 0; i < items.length && i < 8; i++) {{
      html += '<li>' + nttRow(items[i], t) + '</li>';
    }}
    if (items.length > 8) {{
      html += '<li class="all"><a href="search/?q=' + encodeURIComponent(t) + '">All ' +
              items.length + ' matches…</a></li>';
    }}
    list.innerHTML = html;
    list.hidden = items.length === 0;
    first = items.length ? items[0].url : null;
  }}
  function search(q) {{
    var t = q.trim(), digits = /^[0-9]+$/.test(t);
    if (!t || (t.length < MIN_TERM && !digits)) {{
      list.hidden = true; first = null; return;
    }}
    render(nttFind(entries(), t), t);
  }}
  var current = INDEX.top;
  nttWatch('search.json', function (j) {{ current = j; search(bar.value); }});
  function entries() {{ return current; }}
  bar.addEventListener('input', function () {{ search(bar.value); }});
  document.getElementById('f').addEventListener('submit', function (ev) {{
    ev.preventDefault();
    var t = bar.value.trim();
    if (first) {{ window.location = first; return; }}
    if (t) window.location = 'search/?q=' + encodeURIComponent(t);
  }});
}})();
</script>
</body>
</html>
"#,
        style = PAGE_STYLE,
        inline_top = SUGGEST_INLINE_TOP,
        core = SEARCH_CORE,
        inline = inline,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
    )
}

/// The /search/ shell: a static page, pre-generated once, that resolves
/// `?q=` client-side. The URL scheme and its states:
///   /search/            — the prompt state (no q).
///   /search/?q=th       — the floor state: under MIN_TERM, refused with
///                         the reason (an all-digits q is exempt: ids).
///   /search/?q=zzzzzz   — the zero state: the index covers every named
///                         linkable row; a miss means the name is not in
///                         the KB — once the full index has actually
///                         loaded. While only the bounded slice is held
///                         (fetch did not run) AND the bootstrap window
///                         is smaller than the index, the miss is
///                         QUALIFIED — a slice that answers absence lies
///                         about the rows it did not load. The
///                         qualification keys on what loaded, never on
///                         the window size alone: a window-size guess
///                         kept saying "the full index did not load
///                         here" after fetch had delivered every row —
///                         a false mechanism, the same class of lie the
///                         floor rule exists to kill.
///   /search/?q=thunder  — the match state: single or multi, ranked by
///                         the named rule; every row links its page.
/// The server answers every one of these with the same pre-generated
/// bytes; no query endpoint exists.
fn render_search_shell(model: &ReadModel, entries: &[SuggestEntry]) -> String {
    let inline = render_inline_index(entries);
    format!(
        r#"<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>search — notthott</title>
{style}
</head>
<body data-inline-top="{inline_top}">
<header>
<h1><a href="/">notthott</a></h1>
<p class="sub">Every named item and spell in the KB. Ranked shortest name first.</p>
<form id="f" method="get" action="/search/"><input id="omnibar" type="text" name="q"
 placeholder="Search by name or id…" autocomplete="off" autofocus aria-label="Search the KB"></form>
<p id="index-note" hidden></p>
</header>
<main><div id="results" class="state"></div></main>
<p class="hint" style="text-align:center">Data built at {built_at} (KB build {build}).</p>
<script>
{core}
{inline}
(function () {{
  var out = document.getElementById('results');
  var current = INDEX.top;
  var loaded = false;
  function show(q) {{
    var t = q.trim(), digits = /^[0-9]+$/.test(t);
    if (!t) {{
      out.innerHTML = '<p class="state">Type at least ' + MIN_TERM +
        ' characters of a name — or an id. The search box on the front page suggests as you type.</p>';
      return;
    }}
    if (t.length < MIN_TERM && !digits) {{
      out.innerHTML = '<p class="state">At least ' + MIN_TERM +
        ' characters, please — “' + nttEsc(t) +
        '” is too short to be useful.</p>';
      return;
    }}
    var items = nttFind(current, t);
    if (items.length === 0) {{
      var whole = loaded || INDEX.total <= INDEX.top.length;
      out.innerHTML = whole
        ? '<p class="state">No name in the index matches “' + nttEsc(t) +
          '”. The index covers every named item and spell — this name is not in the KB.</p>'
        : '<p class="state">No name in the loaded slice matches “' + nttEsc(t) +
          '”. Only the first ' + INDEX.top.length + ' of ' + INDEX.total +
          ' named rows are in this pane — the full index did not load here — so this is not a full answer.</p>';      return;
    }}
    var html = '<p class="count">' + items.length +
      (items.length === 1 ? ' match' : ' matches') + ' for “' + nttEsc(t) +
      '”, ranked shortest name first</p><ul class="results">';
    for (var i = 0; i < items.length; i++) html += '<li>' + nttRow(items[i], t) + '</li>';
    out.innerHTML = html + '</ul>';
  }}
  var params = new URLSearchParams(window.location.search);
  var q = params.get('q');
  show(q === null ? '' : q);
  nttWatch('../search.json', function (j) {{ current = j; loaded = true; show(q === null ? '' : q); }});
}})();
</script>
</body>
</html>
"#,
        style = PAGE_STYLE,
        inline_top = SUGGEST_INLINE_TOP,
        core = SEARCH_CORE,
        inline = inline,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
    )
}
