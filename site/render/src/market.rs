//! Market pages: the pinned Battle.net Game Data API commodity book.
//!
//! The snapshot is a listing book, not a price per item. Every row the page
//! prints is copied from the snapshot (quantity, unit price, expiry) or from
//! the KB (name, quality, sell price). The page never averages, forecasts or
//! invents a "market value": it shows the lowest ask and the listings behind
//! it, with the snapshot's own fetch/export stamps and sha256. A value the
//! KB does not carry is a named absence, never zero.
//!
//! `/market/` is the index over the snapshot; `/market/item/<id>/` is one
//! item's listing book. The same book feeds `/craft-index.json`, so a recipe
//! page and a market page agree on the same snapshot and the same lowest ask.

use std::collections::{BTreeMap, BTreeSet};
use std::fmt::Write as _;
use std::path::Path;

use notthott_data::{Field, ItemRoute, ReadModel};

use crate::design;
use crate::sha256::sha256_hex;

const SCHEMA: &str = "market-capture/1";

/// One auction row in the pinned snapshot, verbatim: the API's `id`,
/// `quantity`, `unit_price` and `time_left`. The snapshot records the
/// quantity and the unit price separately; a total is arithmetic on those
/// two, never another source's number.
#[derive(Debug, Clone)]
pub struct MarketListing {
    pub id: i64,
    pub quantity: i64,
    pub unit_price: i64,
    pub time_left: String,
}

/// The pinned snapshot, parsed once per build. The book is keyed by item id;
/// each item's listings are sorted by `(unit_price, auction id)` so the
/// lowest ask is the first row and two runs over the same snapshot are
/// byte-identical.
pub struct MarketBook {
    meta: serde_json::Value,
    auctions: BTreeMap<i64, Vec<MarketListing>>,
}

impl MarketBook {
    pub fn load(dir: &Path) -> Result<MarketBook, String> {
        let meta_path = dir.join("meta.json");
        let book_path = dir.join("commodities.json");
        let meta_text = std::fs::read_to_string(&meta_path)
            .map_err(|e| format!("market: cannot read {}: {e}", meta_path.display()))?;
        let book_text = std::fs::read_to_string(&book_path)
            .map_err(|e| format!("market: cannot read {}: {e}", book_path.display()))?;
        let meta: serde_json::Value = serde_json::from_str(&meta_text)
            .map_err(|e| format!("market: meta.json is not JSON: {e}"))?;
        let book: serde_json::Value = serde_json::from_str(&book_text)
            .map_err(|e| format!("market: commodities.json is not JSON: {e}"))?;
        if meta.get("schema").and_then(|v| v.as_str()) != Some(SCHEMA) {
            return Err(format!("market: meta.json schema is not {SCHEMA}"));
        }
        let auction_rows = book
            .get("auctions")
            .and_then(|v| v.as_array())
            .ok_or("market: commodities.json has no auctions array")?;
        let entry_count = meta
            .get("entry_count")
            .and_then(|v| v.as_u64())
            .ok_or("market: meta.json has no entry_count")? as usize;
        if entry_count != auction_rows.len() {
            return Err(format!(
                "market: meta.json entry_count {entry_count} != {} auction rows",
                auction_rows.len()
            ));
        }
        let distinct = meta
            .get("distinct_item_ids")
            .and_then(|v| v.as_u64())
            .ok_or("market: meta.json has no distinct_item_ids")? as usize;
        if distinct == 0 {
            return Err(
                "market: distinct_item_ids is zero; an empty house is a named absence, not a book"
                    .to_string(),
            );
        }

        let market_key = meta_string(&meta, "market_key");
        if market_key.is_empty() || !market_key.contains(":house:") {
            return Err("market: meta.json market_key is not a region:house key".to_string());
        }
        let sha = meta_string(&meta, "snapshot_sha256");
        if !is_hex64(&sha) {
            return Err("market: meta.json snapshot_sha256 is not a sha256".to_string());
        }
        let fetched_at = meta_string(&meta, "fetched_at");
        let export_last_modified = meta_string(&meta, "export_last_modified");
        if fetched_at.is_empty() || export_last_modified.is_empty() {
            return Err(
                "market: meta.json is missing fetched_at or export_last_modified".to_string(),
            );
        }

        let mut by_item: BTreeMap<i64, Vec<MarketListing>> = BTreeMap::new();
        let mut seen_auction_ids: BTreeSet<i64> = BTreeSet::new();
        for row in auction_rows {
            let auction_id = row
                .get("id")
                .and_then(|v| v.as_i64())
                .ok_or("market: an auction row has no id")?
                .max(0);
            if auction_id == 0 || !seen_auction_ids.insert(auction_id) {
                return Err(format!(
                    "market: duplicate or non-positive auction id {auction_id}"
                ));
            }
            let item_id = row
                .get("item")
                .and_then(|i| i.get("id"))
                .and_then(|v| v.as_i64())
                .ok_or("market: an auction row has no item.id")?
                .max(0);
            if item_id == 0 {
                return Err("market: an auction row has a non-positive item.id".to_string());
            }
            let quantity = row
                .get("quantity")
                .and_then(|v| v.as_i64())
                .ok_or("market: an auction row has no quantity")?;
            let unit_price = row
                .get("unit_price")
                .and_then(|v| v.as_i64())
                .ok_or("market: an auction row has no unit_price")?;
            let time_left = row
                .get("time_left")
                .and_then(|v| v.as_str())
                .ok_or("market: an auction row has no time_left")?
                .to_string();
            by_item.entry(item_id).or_default().push(MarketListing {
                id: auction_id,
                quantity,
                unit_price,
                time_left,
            });
        }
        if by_item.len() != distinct {
            return Err(format!(
                "market: meta.json distinct_item_ids {distinct} != {} distinct items",
                by_item.len()
            ));
        }
        for listings in by_item.values_mut() {
            listings.sort_by(|a, b| (a.unit_price, a.id).cmp(&(b.unit_price, b.id)));
        }
        Ok(MarketBook { meta, auctions: by_item })
    }

    pub fn meta(&self) -> &serde_json::Value {
        &self.meta
    }

    /// `(listing count, lowest unit price)` for an item, or `None` when the
    /// snapshot carries no listing for it.
    pub fn price(&self, item_id: i64) -> Option<(usize, i64)> {
        self.auctions
            .get(&item_id)
            .map(|listings| (listings.len(), listings[0].unit_price))
    }

    pub fn listings(&self, item_id: i64) -> &[MarketListing] {
        self.auctions
            .get(&item_id)
            .map(Vec::as_slice)
            .unwrap_or(&[])
    }

    pub fn lowest(&self, item_id: i64) -> Option<&MarketListing> {
        self.auctions
            .get(&item_id)
            .and_then(|listings| listings.first())
    }

    pub fn entry_count(&self) -> usize {
        self.meta
            .get("entry_count")
            .and_then(|v| v.as_u64())
            .unwrap_or(0) as usize
    }

    pub fn distinct_items(&self) -> usize {
        self.auctions.len()
    }

    /// `battle-net-api/us:house:111` — the source the precedence gate pins.
    pub fn api_source(&self) -> String {
        format!("battle-net-api/{}", meta_string(&self.meta, "market_key"))
    }

    pub fn market_key(&self) -> String {
        meta_string(&self.meta, "market_key")
    }

    pub fn snapshot_sha256(&self) -> String {
        meta_string(&self.meta, "snapshot_sha256")
    }

    pub fn export_last_modified(&self) -> String {
        meta_string(&self.meta, "export_last_modified")
    }

    pub fn fetched_at(&self) -> String {
        meta_string(&self.meta, "fetched_at")
    }

    /// The API-stamp attribute block the precedence gate verifies. Every
    /// market field carries the same pins: the snapshot's sha256, its export
    /// stamp and its fetch stamp. The age is the captured fetch stamp, never
    /// a clock.
    fn api_attrs(&self, field: &str, value: &str) -> String {
        format!(
            r#"data-field="{field}" data-value="{}" data-source="{}" data-sha256="{}" data-export-last-modified="{}" data-built-at="{}" data-tier="api""#,
            esc_attr(value),
            esc_attr(&self.api_source()),
            self.snapshot_sha256(),
            esc_attr(&self.export_last_modified()),
            esc_attr(&self.fetched_at()),
        )
    }

    /// A named block on the index/item pages: the snapshot's own stamps and
    /// age. The gate accepts `market.export_as_of` and `market.fetched_at`
    /// as api-tier fields.
    pub fn snapshot_stamps_html(&self) -> String {
        let export = self.export_last_modified();
        let fetched = self.fetched_at();
        format!(
            "<div><dt>Export last modified</dt><dd>{} <span {}>{}</span></dd></div>\
             <div><dt>Snapshot fetched</dt><dd>{} <span {}>{}</span></dd></div>",
            esc_attr(&export),
            self.api_attrs("market_export_as_of", &export),
            esc_attr(&export),
            esc_attr(&fetched),
            self.api_attrs("market_fetched_at", &fetched),
            esc_attr(&fetched),
        )
    }
}

fn meta_string(meta: &serde_json::Value, key: &str) -> String {
    meta.get(key)
        .and_then(|v| v.as_str())
        .unwrap_or("")
        .to_string()
}

fn is_hex64(value: &str) -> bool {
    value.len() == 64 && value.bytes().all(|b| b.is_ascii_hexdigit())
}

pub fn esc_attr(value: &str) -> String {
    value
        .replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\'', "&#39;")
}

fn esc(value: &str) -> String {
    esc_attr(value)
}

fn money(copper: i64) -> String {
    let negative = copper < 0;
    let digits = copper.unsigned_abs().to_string();
    let mut out = String::new();
    for (index, ch) in digits.chars().rev().enumerate() {
        if index > 0 && index % 3 == 0 {
            out.push(',');
        }
        out.push(ch);
    }
    if negative {
        out.push('-');
    }
    out.chars().rev().collect()
}

pub fn comma(n: usize) -> String {
    money(n as i64)
}

fn meta_value(book: &MarketBook, key: &str) -> String {
    match book.meta().get(key) {
        Some(serde_json::Value::String(value)) => value.clone(),
        Some(serde_json::Value::Number(value)) => value.to_string(),
        Some(serde_json::Value::Bool(value)) => value.to_string(),
        _ => String::new(),
    }
}

fn item_page_link(model: &ReadModel, item: &notthott_data::Item) -> String {
    let name = item
        .name
        .answered()
        .map(|value| (*value).clone())
        .unwrap_or_else(|| format!("Item {}", item.id));
    let quality = model.item_quality(item.id).ok().flatten();
    design::item_link(item.id, &name, quality)
}

pub(crate) fn item_block(model: &ReadModel, item: &notthott_data::Item, market: &MarketBook) -> String {
    let key = esc(&market.market_key());
    let Some(lowest) = market.lowest(item.id) else {
        return format!(
            r#"<section class="market-block" aria-labelledby="market-block-{id}"><h2 id="market-block-{id}">Market · {key}</h2><p class="absent">No listing in this pinned snapshot for this item.</p></section>"#,
            id = item.id
        );
    };
    let listings = market.listings(item.id);
    let item_route = model.item_link_route(item.id).ok();
    let item_page = match item_route {
        Some(ItemRoute::Page) => format!(" · {}", item_page_link(model, item)),
        _ => String::new(),
    };
    format!(
        r#"<section class="market-block" aria-labelledby="market-block-{id}">
<h2 id="market-block-{id}">Market · {key}</h2>
<dl>
<div><dt>Lowest ask</dt><dd><span {attrs}>{price}</span></dd></div>
<div><dt>Listings</dt><dd>{count}</dd></div>
<div><dt>Snapshot fetched</dt><dd>{fetched} <span {attrs2}>{fetched}</span></dd></div>
<div><dt>Export last modified</dt><dd>{export} <span {attrs3}>{export}</span></dd></div>
</dl>
<p><a href="/market/item/{id}/">All {count} listings</a>{item_page}</p>
<p class="smallprint">Pinned snapshot · sha256 <code>{sha}</code> · a book, not a live feed.</p>
</section>"#,
        id = item.id,
        key = key,
        attrs = market.api_attrs("market_unit_price", &lowest.unit_price.to_string()),
        price = money(lowest.unit_price),
        count = listings.len(),
        fetched = esc(&market.fetched_at()),
        attrs2 = market.api_attrs("market_fetched_at", &market.fetched_at()),
        export = esc(&market.export_last_modified()),
        attrs3 = market.api_attrs("market_export_as_of", &market.export_last_modified()),
        sha = esc(&market.snapshot_sha256()),
        item_page = item_page,
    )
}

fn index_absence() -> String {
    r#"<div class="prose">
<p class="kicker">Market</p>
<h1>Market</h1>
<p class="absent">No pinned market snapshot was supplied to this build. The route exists; the market does not.</p>
<p class="smallprint">The market pages are generated from the pinned snapshot in
<code>data/market/&lt;key&gt;/</code>. A build without that directory renders this
named absence, never a zero and never a guess.</p>
</div>"#
        .to_string()
}

fn index_main(
    model: &ReadModel,
    book: &MarketBook,
    items: &BTreeMap<i64, &notthott_data::Item>,
) -> Result<String, String> {
    let mut rows: Vec<(i64, &Vec<MarketListing>)> = book
        .auctions
        .iter()
        .map(|(id, listings)| (*id, listings))
        .collect();
    rows.sort_by(|a, b| {
        let a_low = a.1.first().map(|l| l.unit_price).unwrap_or(i64::MAX);
        let b_low = b.1.first().map(|l| l.unit_price).unwrap_or(i64::MAX);
        a_low.cmp(&b_low).then_with(|| a.0.cmp(&b.0))
    });
    let key = esc(&book.market_key());
    let commas = comma(book.entry_count());
    let items_n = comma(book.distinct_items());
    let fetched = esc(&book.fetched_at());
    let rows_n = comma(rows.len());
    let mut out = format!(
        r#"<div class="prose">
<p class="kicker">Market · pinned snapshot</p>
<h1>Market</h1>
<p>What this commodity is worth on <span id="market-key">{key}</span> right now
in this pinned snapshot — and how old that answer is. The page is a book of
auction rows, not a live feed: every price names the snapshot it came from,
and a missing name or sell price is a named absence.</p>
<div class="market-summary">
  <div class="market-card"><p><strong>Auction rows</strong><br>{commas}</p></div>
  <div class="market-card"><p><strong>Items</strong><br>{items_n}</p></div>
  <div class="market-card"><p><strong>House</strong><br>{key}</p></div>
  <div class="market-card"><p><strong>Snapshot fetched</strong><br>{fetched}</p></div>
</div>
<div class="market-toolbar">
  <label for="market-filter">Filter the {items_n} items</label>
  <input id="market-filter" type="search" placeholder="name or item id" autocomplete="off">
  <p id="market-count" class="market-count" aria-live="polite">{items_n} of {items_n} items</p>
</div>
<div class="table-wrap">
<table id="market-table" class="market-table">
<caption>All {rows_n} items in the snapshot, lowest ask first. A vendor sell price is
the KB's, not the market's; an absent cell is named, not zero.</caption>
<thead><tr>
<th scope="col">Item</th><th scope="col">Quality</th><th scope="col">Lowest ask</th>
<th scope="col">Listings</th><th scope="col">Vendor sell (KB)</th><th scope="col">Pages</th>
</tr></thead>
<tbody>
"#,
        key = key,
        commas = commas,
        items_n = items_n,
        fetched = fetched,
        rows_n = rows_n,
    );
    for (id, listings) in &rows {
        out.push_str(&index_row(model, book, items, *id, listings));
    }
    out.push_str(&format!(
        r#"</tbody>
</table>
</div>
<p class="smallprint">Snapshot sha256 <code>{sha}</code> · export last modified
{export} · fetched {fetched}. This is a pinned snapshot, not a live market;
the API item endpoint's own coverage is the snapshot's, and a missing name is
the KB's absence.</p>
</div>"#,
        sha = esc(&book.snapshot_sha256()),
        export = esc(&book.export_last_modified()),
        fetched = fetched,
    ));
    Ok(out)
}

#[allow(clippy::too_many_arguments)]
fn index_row(
    model: &ReadModel,
    book: &MarketBook,
    items: &BTreeMap<i64, &notthott_data::Item>,
    id: i64,
    listings: &[MarketListing],
) -> String {
    let lowest = listings
        .first()
        .expect("an item in the book has at least one listing");
    let (item, name, name_absence, quality_absence, sell_absence) = match items.get(&id) {
        Some(item) => {
            let name = item.name.answered().map(|s| (*s).clone());
            let name_absence = match &item.name {
                Field::Absent { reason, .. } => Some((*reason).to_string()),
                Field::Answered { .. } => None,
            };
            let quality_absence = match &item.quality {
                Field::Absent { reason, .. } => Some((*reason).to_string()),
                Field::Answered { .. } => None,
            };
            let sell_absence = match &item.sell_price_copper {
                Field::Absent { reason, .. } => Some((*reason).to_string()),
                Field::Answered { .. } => None,
            };
            (
                Some(item),
                name,
                name_absence,
                quality_absence,
                sell_absence,
            )
        }
        None => (
            None,
            None,
            Some("the KB has no item row with this id".to_string()),
            Some("the KB has no item row with this id".to_string()),
            Some("the KB has no item row with this id".to_string()),
        ),
    };
    let label_html = match (&name, &name_absence) {
        (Some(name), None) => format!(
            "<span class=\"market-item-name\">{}</span>",
            esc(name)
        ),
        _ => format!(
            "<span class=\"market-item-name\">Item {id}</span> <span class=\"absent\">{}</span>",
            esc(name_absence.as_deref().unwrap_or("the KB names no item with this id"))
        ),
    };
    let quality = match items.get(&id).and_then(|item| item.quality.answered()) {
        Some(quality) => esc(quality),
        None => format!(
            "<span class=\"absent\">{}</span>",
            esc(quality_absence.as_deref().unwrap_or("the KB records no quality for this item"))
        ),
    };
    let sell = match items.get(&id).and_then(|item| item.sell_price_copper.answered()) {
        Some(price) => format!("{}c", money(*price)),
        None => format!(
            "<span class=\"absent\">{}</span>",
            esc(sell_absence.as_deref().unwrap_or("the KB records no sell price for this item"))
        ),
    };
    let item_page = match item {
        Some(item) if model.item_link_route(id).ok() == Some(ItemRoute::Page) => {
            Some(item_page_link(model, item))
        }
        _ => None,
    };
    let item_page_html = item_page
        .map(|link| format!(" · {link}"))
        .unwrap_or_default();
    let search = format!(
        "{id} {} {}",
        name.clone().unwrap_or_else(|| format!("Item {id}")).to_lowercase(),
        match items.get(&id).and_then(|item| item.sell_price_copper.answered()) {
            Some(price) => money(*price),
            None => "absent".to_string(),
        }
    );
    format!(
        r#"<tr data-search="{search}"><td>{label_html} {item_page_html}</td><td>{quality}</td><td class="num"><span {attrs}>{price}</span></td><td class="num">{count}</td><td>{sell}</td><td><a href="/market/item/{id}/">Market page</a></td></tr>"#,
        label_html = label_html,
        item_page_html = item_page_html,
        quality = quality,
        attrs = book.api_attrs("market_unit_price", &lowest.unit_price.to_string()),
        price = money(lowest.unit_price),
        count = listings.len(),
        sell = sell,
        id = id,
        search = esc_attr(&search),
    )
}

fn item_main(
    model: &ReadModel,
    book: &MarketBook,
    items: &BTreeMap<i64, &notthott_data::Item>,
    id: i64,
    listings: &[MarketListing],
    built_at: &str,
    build: &str,
) -> Result<String, String> {
    let lowest = listings
        .first()
        .ok_or_else(|| format!("market: item {id} has no listings"))?;
    let (item, title, name_absence, quality_absence, sell_absence) = match items.get(&id) {
        Some(item) => {
            let name = item.name.answered().map(|s| (*s).clone());
            let absence = match &item.name {
                Field::Absent { reason, .. } => Some((*reason).to_string()),
                Field::Answered { .. } => None,
            };
            let quality_absence = match &item.quality {
                Field::Absent { reason, .. } => Some((*reason).to_string()),
                Field::Answered { .. } => None,
            };
            let sell_absence = match &item.sell_price_copper {
                Field::Absent { reason, .. } => Some((*reason).to_string()),
                Field::Answered { .. } => None,
            };
            let title = name.clone().unwrap_or_else(|| format!("Item {id}"));
            (Some(item), title, absence, quality_absence, sell_absence)
        }
        None => (
            None,
            format!("Item {id}"),
            Some("the KB has no item row with this id".to_string()),
            Some("the KB has no item row with this id".to_string()),
            Some("the KB has no item row with this id".to_string()),
        ),
    };
    let item_page = match item {
        Some(item) if model.item_link_route(id).ok() == Some(ItemRoute::Page) => {
            Some(item_page_link(model, item))
        }
        _ => None,
    };
    let item_page_html = item_page
        .map(|link| format!("<p>{link}</p>"))
        .unwrap_or_default();
    let key = esc(&book.market_key());
    let attrs = book.api_attrs("market_unit_price", &lowest.unit_price.to_string());
    let price = money(lowest.unit_price);
    let count = listings.len();
    let fetched = esc(&book.fetched_at());
    let attrs2 = book.api_attrs("market_fetched_at", &book.fetched_at());
    let export = esc(&book.export_last_modified());
    let attrs3 = book.api_attrs("market_export_as_of", &book.export_last_modified());
    let sha = esc(&book.snapshot_sha256());
    let mut out = format!(
        r#"<div class="prose">
<p class="kicker">Market · {key}</p>
<h1>{title}</h1>
"#
    );
    if let Some(absence) = &name_absence {
        out.push_str(&format!("<p class=\"absent\">{absence}</p>"));
    }
    if let Some(absence) = &quality_absence {
        out.push_str(&format!("<p class=\"absent\">{absence}</p>"));
    }
    if let Some(absence) = &sell_absence {
        out.push_str(&format!("<p class=\"absent\">{absence}</p>"));
    }
    out.push_str(&format!(
        r#"<section class="market-block" aria-labelledby="market-summary">
<h2 id="market-summary">Market · {key}</h2>
<dl>
<div><dt>Lowest ask</dt><dd><span {attrs}>{price}</span></dd></div>
<div><dt>Listings</dt><dd>{count}</dd></div>
<div><dt>Snapshot fetched</dt><dd>{fetched} <span {attrs2}>{fetched}</span></dd></div>
<div><dt>Export last modified</dt><dd>{export} <span {attrs3}>{export}</span></dd></div>
</dl>
{item_page_html}
<p class="smallprint">Pinned snapshot · sha256 <code>{sha}</code> · a book, not a live feed.</p>
</section>"#,
        key = key,
        attrs = attrs,
        price = price,
        count = count,
        fetched = fetched,
        attrs2 = attrs2,
        export = export,
        attrs3 = attrs3,
        item_page_html = item_page_html,
        sha = sha,
    ));
    let _ = write!(
        out,
        r#"<h2 id="listings">Listings</h2>
<div class="table-wrap">
<table class="market-table">
<caption>All {count} auction rows for this item, lowest ask first. Total is
computed as unit price × quantity; the snapshot records the two separately.</caption>
<thead><tr><th scope="col">Auction</th><th scope="col">Quantity</th><th scope="col">Unit price</th><th scope="col">Expiry</th><th scope="col">Total (computed)</th></tr></thead>
<tbody>"#,
        count = count,
    );
    for listing in listings {
        let _ = write!(
            out,
            r#"<tr><td>{id}</td><td class="num"><span {qty_attrs}>{quantity}</span></td><td class="num"><span {price_attrs}>{price}</span></td><td><span {time_attrs}>{time_left}</span></td><td class="num">{total}</td></tr>"#,
            id = listing.id,
            qty_attrs = book.api_attrs("market_quantity", &listing.quantity.to_string()),
            quantity = listing.quantity,
            price_attrs = book.api_attrs("market_unit_price", &listing.unit_price.to_string()),
            price = money(listing.unit_price),
            time_attrs = book.api_attrs("market_time_left", &listing.time_left),
            time_left = esc(&listing.time_left),
            total = money(listing.unit_price * listing.quantity),
        );
    }
    out.push_str(&format!(
        r#"</tbody>
</table>
</div>
<section class="market-block" aria-labelledby="snapshot">
<h2 id="snapshot">Snapshot</h2>
<dl>
<div><dt>Market key</dt><dd>{market_key}</dd></div>
<div><dt>Namespace</dt><dd>{namespace}</dd></div>
<div><dt>Region / house / ruleset</dt><dd>{region} / {house} / {ruleset}</dd></div>
<div><dt>Source</dt><dd>{source}</dd></div>
<div><dt>Snapshot SHA-256</dt><dd><code>{sha}</code></dd></div>
{snapshot_stamps}
</dl>
</section>
<section class="market-block" aria-labelledby="sources">
<h2 id="sources">Sources</h2>
<ul>
<li>Market prices, quantities and expiry: the pinned Battle.net Game Data API snapshot
<code>{market_key}</code>. That snapshot is the only source for these fields; the page
never averages, forecasts or carries a price the snapshot did not say.</li>
<li>Item name, quality and vendor sell price: the KB, when it carries the item.
A missing value is a named absence, not a zero.</li>
<li>Item facts and the item page: <code>/item/{id}/</code> when the KB names the item.</li>
</ul>
<p class="smallprint">This is a pinned snapshot, not a live market. A listing is one
auction row; the total is arithmetic on the snapshot's unit price and quantity.
The age is the snapshot's fetch stamp.</p>
</section>
</div>"#,
        market_key = key,
        namespace = esc(&meta_value(book, "namespace")),
        region = esc(&meta_value(book, "region")),
        house = esc(&meta_value(book, "house")),
        ruleset = esc(&meta_value(book, "ruleset_name")),
        source = esc(&meta_value(book, "source")),
        sha = sha,
        snapshot_stamps = book.snapshot_stamps_html(),
        id = id,
    ));
    Ok(design::shell(
        &format!("Market · {title}"),
        "market",
        &out,
        built_at,
        build,
        "",
    ))
}

/// Render `/market/index.html` and one `/market/item/<id>/index.html` per
/// item in the snapshot. A build without a snapshot still writes the index
/// with its named absence, so the route exists and says why the market does
/// not; it never renders a zero price.
pub fn render_pages(
    model: &ReadModel,
    market: Option<&MarketBook>,
    root: &Path,
    built_at: &str,
    build: &str,
) -> Result<(), String> {
    let js = include_str!("market.js");
    let js_hash = sha256_hex(js.as_bytes());
    let js_dir = root.join("js");
    std::fs::create_dir_all(&js_dir)
        .map_err(|e| format!("market: cannot create {}: {e}", js_dir.display()))?;
    std::fs::write(js_dir.join("market.js"), js)
        .map_err(|e| format!("market: cannot write {}: {e}", js_dir.display()))?;
    let items = model
        .items()
        .map_err(|e| format!("market: cannot read items: {e}"))?;
    let item_map: BTreeMap<i64, &notthott_data::Item> =
        items.iter().map(|item| (item.id, item)).collect();

    let market_dir = root.join("market");
    std::fs::create_dir_all(&market_dir)
        .map_err(|e| format!("market: cannot create {}: {e}", market_dir.display()))?;
    let index_main = match market {
        None => index_absence(),
        Some(book) => index_main(model, book, &item_map)?,
    };
    let extra_head = format!(r#"<script src="/js/market.js?v={js_hash}"></script>"#);
    let index = design::shell("Market", "market", &index_main, built_at, build, &extra_head);
    std::fs::write(market_dir.join("index.html"), index).map_err(|e| {
        format!(
            "market: cannot write {}: {e}",
            market_dir.join("index.html").display()
        )
    })?;

    if let Some(book) = market {
        let item_dir = market_dir.join("item");
        std::fs::create_dir_all(&item_dir)
            .map_err(|e| format!("market: cannot create {}: {e}", item_dir.display()))?;
        for (id, listings) in book.auctions.iter() {
            let html = item_main(model, book, &item_map, *id, listings, built_at, build)?;
            let dir = item_dir.join(id.to_string());
            std::fs::create_dir_all(&dir)
                .map_err(|e| format!("market: cannot create {}: {e}", dir.display()))?;
            std::fs::write(dir.join("index.html"), html).map_err(|e| {
                format!(
                    "market: cannot write {}: {e}",
                    dir.join("index.html").display()
                )
            })?;
        }
    }
    Ok(())
}