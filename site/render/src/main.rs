//! The notthott site renderer. Reads one built read model and writes the
//! static tree: one page per named item, an omnibar landing page, and a
//! deterministic suggest index. No clock, no random, no set iteration —
//! two runs over the same model produce byte-identical trees.
//!
//! Every format template is a raw string, so the emitted HTML never
//! carries stray escapes: what you read in the template is the bytes.
//!
//! `mod comments` is the Moonbrook Archive: the deterministic 100-person
//! comment cast, its requires-fenced templates, and the provenance gate that
//! keeps the comment path away from real player data.

mod avatars;
mod about;
mod comments;
mod design;
mod linkify;
mod quality;
mod renders;
mod sha256;

use std::collections::{BTreeMap, BTreeSet};
use std::fmt::Write as _;
use std::path::{Path, PathBuf};

use linkify::{Kind, Linker};
use notthott_data::{
    Field, ItemDrop, ItemRoute, ReadError, ReadModel, Stamp, SuggestEntry, SuggestKind, Tier, Zone,
};

/// The bounded inline top: how many index entries the landing page and the
/// search shell carry INSIDE their own bytes. A sandboxed pane (preview,
/// offline mirror) kills fetch() silently; these bytes keep search alive
/// there, and the visible note names the degradation. 64 names, never the
/// whole corpus inline — inlining everything is the exact theater this
/// capability replaced.
const SUGGEST_INLINE_TOP: usize = 64;

/// The client's own icon index (`index.tsv`, written by
/// data/importer/scripts/client_icons.py): the item -> icon file data id
/// map, the encrypted ledger and the build pin, plus the cache directory
/// the PNGs live in. The file is a deterministic line format — no JSON
/// library lives in this renderer.
struct IconIndex {
    dir: PathBuf,
    build: String,
    items: BTreeMap<i64, i64>,
    encrypted: BTreeSet<i64>,
}

impl IconIndex {
    fn load(dir: &Path) -> Result<IconIndex, String> {
        let path = dir.join("index.tsv");
        let text = std::fs::read_to_string(&path)
            .map_err(|e| format!("icons: cannot read {}: {e}", path.display()))?;
        let mut build: Option<String> = None;
        let mut items = BTreeMap::new();
        let mut encrypted = BTreeSet::new();
        for line in text.lines() {
            if line.starts_with('#') || line.trim().is_empty() {
                continue;
            }
            let mut parts = line.split('\t');
            let kind = parts.next().unwrap_or("");
            match kind {
                "build" => {
                    build = parts.next().map(str::to_string);
                }
                "item" => {
                    let item_id = parts.next().and_then(|v| v.parse::<i64>().ok());
                    let fdid = parts.next().and_then(|v| v.parse::<i64>().ok());
                    match (item_id, fdid) {
                        (Some(id), Some(fdid)) if id > 0 && fdid > 0 => {
                            items.insert(id, fdid);
                        }
                        _ => return Err(format!(
                            "icons: {} carries a malformed item row: {line:?}",
                            path.display())),
                    }
                }
                "encrypted" => {
                    match parts.next().and_then(|v| v.parse::<i64>().ok()) {
                        Some(fdid) if fdid > 0 => { encrypted.insert(fdid); }
                        _ => return Err(format!(
                            "icons: {} carries a malformed encrypted row: {line:?}",
                            path.display())),
                    }
                }
                other => return Err(format!(
                    "icons: {} carries an unknown row kind {other:?}",
                    path.display())),
            }
        }
        let build = build.ok_or_else(|| {
            format!("icons: {} names no build row", path.display())
        })?;
        Ok(IconIndex { dir: dir.to_path_buf(), build, items, encrypted })
    }

    /// The stamp one item page draws, if any. PNG presence is host state at
    /// render time and part of the page's bytes — the same cache renders
    /// the same page.
    fn stamp(&self, item_id: i64) -> IconStamp {
        match self.items.get(&item_id).copied() {
            Some(fdid) => IconStamp {
                fdid,
                png: self.dir.join(format!("{fdid}.png")).is_file(),
                encrypted: self.encrypted.contains(&fdid),
                build: self.build.clone(),
            },
            None => IconStamp {
                fdid: 0,
                png: false,
                encrypted: false,
                build: self.build.clone(),
            },
        }
    }
}

/// What one item page says about the client's icon. `fdid == 0` is the
/// client recording no icon — an honest absence, not a failure.
struct IconStamp {
    fdid: i64,
    png: bool,
    encrypted: bool,
    build: String,
}

fn main() {
    let mut args = std::env::args().skip(1);
    let mut model_path: Option<PathBuf> = None;
    let mut out_dir: Option<PathBuf> = None;
    let mut professions_map: Option<PathBuf> = None;
    let mut icons_dir: Option<PathBuf> = None;
    let mut market_dir: Option<PathBuf> = None;
    let mut content_path: Option<PathBuf> = None;
    let mut portrait_path: Option<PathBuf> = None;
    let usage = "usage: notthott-site --read-model <path> --out <dir> \
                 [--professions-map <SkillLine.csv>] [--icons <dir>] \
                 [--market <snapshot-dir>] [--content <about.toml>] [--portrait <png>]";
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--read-model" => model_path = args.next().map(PathBuf::from),
            "--out" => out_dir = args.next().map(PathBuf::from),
            "--professions-map" => professions_map = args.next().map(PathBuf::from),
            "--icons" => icons_dir = args.next().map(PathBuf::from),
            "--market" => market_dir = args.next().map(PathBuf::from),
            "--content" => content_path = args.next().map(PathBuf::from),
            "--portrait" => portrait_path = args.next().map(PathBuf::from),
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
    // The client's own icons (tier `client`): the gitignored cache
    // client_icons.py fills, passed as --icons (the deploy recipe) or
    // NOTTHOTT_ICONS (the gates). Unset means no icon stamps at all — a
    // render over a checkout with no client cache stays byte-identical to
    // the committed goldens.
    let icons_dir = icons_dir.or_else(|| {
        std::env::var("NOTTHOTT_ICONS").ok().map(PathBuf::from)
    });
    let icons = match icons_dir.as_deref() {
        Some(dir) => match IconIndex::load(dir) {
            Ok(index) => Some(index),
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        },
        None => None,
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
    // The cross-link index: every page-bearing named item, NPC, quest and
    // zone, resolved once for the whole render. The prose autolink pass
    // and the structured references both read it, so neither re-queries
    // the model per page. An empty inventory links nothing and breaks
    // nothing — the named-absence rule, not a guess.
    let linker = match Linker::build(&model) {
        Ok(linker) => linker,
        Err(error) => {
            eprintln!("NOTTHOTT-SITE FAIL: {error}");
            std::process::exit(1);
        }
    };
    // The pinned commodity book, when the build is given one. Without it
    // the craft index carries `"market": null` and every price renders a
    // named gap — never a zero or a silent "no data" that looks like a
    // price.
    let market = match market_dir.as_deref() {
        Some(dir) => match MarketBook::load(dir) {
            Ok(book) => Some(book),
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        },
        None => None,
    };

    // The comment path is provenance-gated before a single page is written:
    // if any module on it names real player data, the build fails by name.
    // (The `cargo test` clean-room plant test covers the same gate without a
    // working tree; this is the build-time fail.)
    if let Some(root) = comment_root() {
        if !comments::provenance::check_build(&root) {
            std::process::exit(1);
        }
    }

    // Render into a staging directory beside --out, then swap in: a failed
    // run leaves the previous tree untouched instead of half a site.
    let staging = out_dir.with_extension("staging");
    if staging.exists() {
        std::fs::remove_dir_all(&staging).expect("clear staging dir");
    }

    // Read the bake's terminal-reason report once, before a single page is
    // written. A broken provenance source fails here by name rather than
    // letting a refused entity's page blame the client for a recorded model.
    let _ = renders::reasons();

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
    // The "Reward from" relation, grouped per item in one pass: the quests
    // that give the item, read from the read model's persisted
    // `r_quest_rewards` — never a live scrape. A model that never built the
    // quests group answers with an empty list, and the page then renders no
    // table at all (the hide-when-empty rule), never a stub.
    let mut rewards_by_item: BTreeMap<i64, Vec<notthott_data::QuestRef>> = BTreeMap::new();
    match model.item_reward_quests_all() {
        Ok(pairs) => {
            for (item_id, quest) in pairs {
                rewards_by_item.entry(item_id).or_default().push(quest);
            }
        }
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    }
    // Page rendering is embarrassingly parallel: a page's bytes depend only
    // on the model and the page's own inputs, so workers write disjoint files
    // into the same staging tree. Writes may interleave; the bytes cannot
    // (determinism contract). Counters and the stamped-icon set fold over the
    // returned results in input order after the join.
    let mut pages = 0usize;
    let mut skipped_no_name = 0usize;
    // The fdids this render actually stamped into a page with bytes on
    // disk: exactly these get copied into the tree (ascending, no dupes).
    let mut stamped_pngs: BTreeSet<i64> = BTreeSet::new();
    // rusqlite connections are not Sync, so each rayon worker reads the
    // model of record through its own connection (render_parallel opens one
    // per worker); open() probes shape and stamps first, and a failed open
    // fails that worker's pages by name.
    let item_results = render_parallel(&model_path, &items, |model, item| {
        if matches!(&item.name, Field::Absent { .. }) {
            return Ok((0usize, 1usize, BTreeSet::new()));
        }
        let dir = staging.join("item").join(item.id.to_string());
        std::fs::create_dir_all(&dir).expect("create item dir");
        let empty: Vec<ItemDrop> = Vec::new();
        let drops = drops_by_item.get(&item.id).unwrap_or(&empty);
        // The page's bottom relation tables, one persisted-store query each:
        // what the model says at render time, never a live fetch. A failed
        // query fails this page by name in the caller's loop.
        let relations = ItemRelations {
            vendors: model.item_vendors(item.id).map_err(render_fail)?,
            created_by: model.item_created_by(item.id).map_err(render_fail)?,
            reagent_for: model.item_reagent_for(item.id).map_err(render_fail)?,
            objective_of: model.item_objective_quests(item.id).map_err(render_fail)?,
        };
        let stamp = icons.as_ref().map(|ix| ix.stamp(item.id));
        let mut stamped = BTreeSet::new();
        if let Some((fdid, true)) = stamp.as_ref().map(|s| (s.fdid, s.png)) {
            stamped.insert(fdid);
        }
        let comments = comments_section(
            "item",
            &item.id.to_string(),
            &comments::item_facts(model, item, drops),
            None,
        );
        let html = render_item_page(
            model,
            item,
            drops,
            objective_items.contains(&item.id),
            rewards_by_item.get(&item.id).map(Vec::as_slice).unwrap_or(&[]),
            &relations,
            stamp.as_ref(),
            &linker,
            &comments,
        );
        std::fs::write(dir.join("index.html"), html).expect("write item page");
        // The bytes the page links: a build ships what its pages draw, the
        // same rule the stamped icons follow below. Without this the served
        // copy a bake leaves in `site/dist/renders/` is dropped by the swap
        // at the end of this build, and every figure on the fresh tree
        // points at a 404 — so the cache (or that served copy, which is the
        // same bytes) is copied into the tree beside the page that names it.
        let id = item.id.to_string();
        if let Some(src) = renders::source(renders::Kind::Item, &id) {
            let dest = staging.join("renders").join("item").join(format!("{id}.png"));
            std::fs::create_dir_all(dest.parent().expect("render dest parent"))
                .expect("create renders dir");
            std::fs::copy(&src, &dest).expect("copy the item's render into the tree");
        }
        Ok((1usize, 0usize, stamped))
    });
    for result in item_results {
        match result {
            Ok((count, skipped, stamped)) => {
                pages += count;
                skipped_no_name += skipped;
                stamped_pngs.extend(stamped);
            }
            Err(error) => {
                eprintln!("{error}");
                std::process::exit(1);
            }
        }
    }

    // The stamped icons themselves: the cache holds the client's art, the
    // rendered tree carries the bytes a page links. Only stamped fdids ride
    // — the render ships what it draws, never the whole cache.
    if let Some(ix) = &icons {
        let icon_dir = staging.join("icon");
        std::fs::create_dir_all(&icon_dir).expect("create icon dir");
        for fdid in &stamped_pngs {
            let bytes = std::fs::read(ix.dir.join(format!("{fdid}.png")))
                .expect("read stamped icon (presence was checked at stamp time)");
            std::fs::write(icon_dir.join(format!("{fdid}.png")), bytes)
                .expect("write icon into the tree");
        }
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
    let spell_ids: Vec<i64> = page_ids.into_iter().collect();
    let spell_results = render_parallel(&model_path, &spell_ids, |model, id| {
        let dir = staging.join("spell").join(id.to_string());
        std::fs::create_dir_all(&dir).expect("create spell dir");
        let recipe_page = match model.recipe(*id) {
            Ok(page) => page,
            Err(ReadError::GroupAbsent { .. }) => None,
            Err(e) => return Err(format!("NOTTHOTT-SITE FAIL: {e}")),
        };
        let html = render_spell_page(
            model,
            *id,
            spell_by_id.get(id).copied(),
            recipe_page.as_ref(),
        );
        std::fs::write(dir.join("index.html"), html).expect("write spell page");
        Ok(1usize)
    });
    for result in spell_results {
        match result {
            Ok(count) => spell_pages += count,
            Err(error) => {
                eprintln!("{error}");
                std::process::exit(1);
            }
        }
    }

    // Quest pages (CAPABILITIES row 3): every named quest row gets
    // `/quest/<id>/`. The page joins the row's detail record (the ranked
    // merge of the campaign merge and the client snapshot), objective rows
    // and reward rows. A group the model never built contributes nothing.
    let quests = match model.quests() {
        Ok(quests) => quests,
        Err(ReadError::GroupAbsent { .. }) => Vec::new(),
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    };
    let mut quest_pages = 0usize;
    let quest_results = render_parallel(&model_path, &quests, |model, quest| {
        if matches!(&quest.name, Field::Absent { .. }) {
            return Ok(0usize);
        }
        let detail = match model.quest_detail(quest.id) {
            Ok(detail) => detail,
            Err(ReadError::GroupAbsent { .. }) => None,
            Err(e) => return Err(format!("NOTTHOTT-SITE FAIL: {e}")),
        };
        let objectives = match model.quest_objectives(quest.id) {
            Ok(objectives) => objectives,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("NOTTHOTT-SITE FAIL: {e}")),
        };
        let rewards = match model.quest_rewards(quest.id) {
            Ok(rewards) => rewards,
            Err(ReadError::GroupAbsent { .. }) => Vec::new(),
            Err(e) => return Err(format!("NOTTHOTT-SITE FAIL: {e}")),
        };
        let dir = staging.join("quest").join(quest.id.to_string());
        std::fs::create_dir_all(&dir).expect("create quest dir");
        let comments = comments_section(
            "quest",
            &quest.id.to_string(),
            &comments::quest_facts(
                quest,
                detail.as_ref(),
                &objectives,
                &rewards,
            ),
            quest.required_level.answered().and_then(|value| u32::try_from(*value).ok()),
        );
        let html = render_quest_page(
            model,
            quest,
            detail.as_ref(),
            &objectives,
            &rewards,
            &linker,
            &comments,
        );
        std::fs::write(dir.join("index.html"), html).expect("write quest page");
        Ok(1usize)
    });
    for result in quest_results {
        match result {
            Ok(count) => quest_pages += count,
            Err(error) => {
                eprintln!("{error}");
                std::process::exit(1);
            }
        }
    }

    // NPC pages (CAPABILITIES row 4): every roster row gets
    // `/npc/<id>/`, including the rows the dataset records with an empty
    // name — they carry a name absence and must not be skipped. The page
    // joins the row's spawns, drops and vendor
    // stock from the surfaces the read model carries; quests join by
    // name (documented precedent — several NPCs share a name, and the
    // page says so when this one's does). A group the model never built
    // contributes nothing.
    let npcs = match model.npcs() {
        Ok(npcs) => npcs,
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    };
    let mut npc_pages = 0usize;
    for npc in &npcs {
        let npc_name = npc.name.answered().cloned();
        let spawns = match model.npc_spawns(npc.id) {
            Ok(spawns) => spawns,
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        };
        let drops = match model.npc_drops(npc.id) {
            Ok(drops) => drops,
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        };
        let vendor = match model.npc_vendor(npc.id) {
            Ok(vendor) => vendor,
            Err(e) => {
                eprintln!("NOTTHOTT-SITE FAIL: {e}");
                std::process::exit(1);
            }
        };
        // The quest join (the roster's documented precedent): a quest
        // whose start/end npc names this roster row — by name (the
        // column is TEXT and the real KB may carry names) or by the id
        // as the KB recorded it. When a NAME did the matching and
        // several NPCs share that name, the page says the join may
        // name another npc's quests; id matches are unambiguous.
        let id_str = npc.id.to_string();
        let name_matches = match &npc_name {
            Some(name) => npcs
                .iter()
                .filter(|other| other.name.answered() == Some(name))
                .count(),
            None => 0,
        };
        let mut npc_quests: Vec<(i64, String, bool, bool)> = Vec::new();
        let mut joined_by_name = false;
        for quest in &quests {
            let mut starts_here = false;
            let mut ends_here = false;
            for (field, role) in [
                (&quest.start_npc, &mut starts_here),
                (&quest.end_npc, &mut ends_here),
            ] {
                let Some(value) = field.answered() else {
                    continue;
                };
                if let Some(name) = &npc_name {
                    if value == name {
                        *role = true;
                        joined_by_name = true;
                        continue;
                    }
                }
                if value == &id_str {
                    *role = true;
                }
            }
            if !starts_here && !ends_here {
                continue;
            }
            let Some(qname) = quest.name.answered() else {
                continue;
            };
            npc_quests.push((quest.id, qname.clone(), starts_here, ends_here));
        }
        let dir = staging.join("npc").join(npc.id.to_string());
        std::fs::create_dir_all(&dir).expect("create npc dir");
        let html = render_npc_page(
            &model,
            npc,
            &spawns,
            &drops,
            &vendor,
            &npc_quests,
            joined_by_name && name_matches > 1,
        );
        std::fs::write(dir.join("index.html"), html).expect("write npc page");
        // The bytes the page links: a build ships what its pages draw, the
        // same copy step the item path above runs (renders::source over both
        // roots). Without it the NPC figure this page just drew points at a
        // 404 on a fresh tree: the bake's bytes live in the cache / served
        // copy, which the swap at the end of this build replaces. Copy the
        // render beside the page that names it, for exactly the NPC ids whose
        // pages drew a figure.
        let id = npc.id.to_string();
        if let Some(src) = renders::source(renders::Kind::Npc, &id) {
            let dest = staging.join("renders").join("npc").join(format!("{id}.png"));
            std::fs::create_dir_all(dest.parent().expect("render dest parent"))
                .expect("create renders dir");
            std::fs::copy(&src, &dest).expect("copy the npc's render into the tree");
        }
        npc_pages += 1;
    }

    // Zone pages (`/zone/<id>/`): one per AreaTable row the read model copied.
    // The table is real data now — the world DB builds `db2_areas` from the
    // pinned AreaTable export and the read model copies it — so a page with no
    // rows would be the named absence, not a guessed surface. A build that
    // names no zones writes none and the index carries no zone kind.
    let zones = match model.zones() {
        Ok(zones) => zones,
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    };
    let mut zone_pages = 0usize;
    // The name the index and each page's heading carry: identical AreaTable
    // names must not reach the visitor twice unqualified (`t_26ca7b7a` D2).
    // A row whose name collides gets a parent/map/area qualifier, except a
    // single colliding row that alone carries quests — that one is the place
    // the name plainly means. The identity row keeps the raw AreaTable name,
    // so the KB copy is still visible and stamped; only the label is shaped.
    let zone_names = zone_display_names(&zones);
    for zone in &zones {
        let dir = staging.join("zone").join(zone.id.to_string());
        std::fs::create_dir_all(&dir).expect("create zone dir");
        let display = zone_names
            .get(&zone.id)
            .cloned()
            .unwrap_or_else(|| zone.name.clone());
        let html = render_zone_page(&model, zone, &linker, &display);
        std::fs::write(dir.join("index.html"), html).expect("write zone page");
        zone_pages += 1;
    }

    // The suggest index: every named row of the model's FTS groups, read
    // THROUGH the FTS tables themselves (seam §3 R5: the rowid join; R6:
    // never a bare FTS row). Kind order is fixed — item, quest, npc,
    // spell — and ids ascend within a kind; the bytes are byte-stable.
    //
    // The index carries ONLY kinds whose pages this render emitted — the
    // linkable set is derived from the render itself (pages > 0), never a
    // literal. An entry the index cannot link is a stranded click, so a
    // kind with no page surface has no rows here at all; the NPC kind
    // rides nowhere today (its pages do not exist yet — its FTS rows stay
    // in the read model, and it rejoins the day its pages ship). A kind
    // whose group was never built contributes no rows (named absence, not
    // a lie); any other refusal stops the build by name.
    let mut linkable: Vec<SuggestKind> = Vec::new();
    if pages > 0 {
        linkable.push(SuggestKind::Item);
    }
    if quest_pages > 0 {
        linkable.push(SuggestKind::Quest);
    }
    if npc_pages > 0 {
        linkable.push(SuggestKind::Npc);
    }
    if spell_pages > 0 {
        linkable.push(SuggestKind::Spell);
    }
    if zone_pages > 0 {
        linkable.push(SuggestKind::Zone);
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
    // The zone kind shows the same qualified label its page heading carries,
    // so "elwynn forest" cannot hand the visitor two identical rows to
    // choose between (`t_26ca7b7a` D2).
    for entry in suggest.iter_mut() {
        if entry.kind == SuggestKind::Zone {
            if let Some(display) = zone_names.get(&entry.id) {
                entry.name = display.clone();
            }
        }
    }

    // The design system, the frontend base layer, and the search parser ship
    // as page assets: two external stylesheets written once — /css/base.css
    // (the vendored modern-normalize base layer, byte-identical to the pinned
    // file) and /css/site.css (the 2006 theme) — every page links both, base
    // before theme, each content-hashed into its link and the count line,
    // and one parser the search page and the eval share (no model in the
    // loop, one source of truth for the chips). All of it is embedded at
    // build time; nothing is fetched at render time.
    std::fs::create_dir_all(&staging).expect("create staging root");
    let css_dir = staging.join("css");
    std::fs::create_dir_all(&css_dir).expect("create css dir");
    std::fs::write(css_dir.join("base.css"), design::BASE_CSS)
        .expect("write css/base.css");
    std::fs::write(css_dir.join("site.css"), design::DESIGN_CSS)
        .expect("write css/site.css");
    // The /ask/ surface's own sheet ships beside site.css (a second
    // hash-pinned asset, same discipline as #601: the ask form is a bare
    // dark surface, not a paper-theme page).
    std::fs::write(css_dir.join("ask.css"), design::ASK_CSS)
        .expect("write css/ask.css");

    // The Prove-It pages: one per shipped capability, claims first, with
    // deep links that land on the exact claim card.
    // The index's kinds, derived from the index itself: the copy on the
    // search surfaces names what the index carries.
    let index_kinds = suggest_kinds(&suggest);
    write_prove_it_pages(&model, staging.join("prove-it"), suggest.len(), &index_kinds)
        .expect("write prove-it pages");
    // The search index ships as assets, written once: the full index at
    // /search.json and the bounded first-paint slice at
    // /js/search-index.json. Both are content-hashed into the URLs the
    // pages fetch, so a new index replaces one file and busts caches
    // without re-rendering a byte of HTML (the artifact-boundary logic
    // the CSS externalization established). The pages carry none of the
    // index inline — the shared `var INDEX` block is gone (t_9176b0b0).
    let index_json = render_search_json(&suggest);
    std::fs::write(staging.join("search.json"), &index_json)
        .expect("write suggest index");
    let bootstrap = render_index_bootstrap(&suggest);
    let js_dir = staging.join("js");
    std::fs::create_dir_all(&js_dir).expect("create js dir");
    std::fs::write(js_dir.join("search-index.json"), &bootstrap)
        .expect("write /js/search-index.json");
    // The one tooltip asset, externalized and hash-pinned in the page URL
    // (design::tooltip_script). Written once, beside the index it siblings.
    std::fs::write(js_dir.join("tooltip.js"), design::TOOLTIP_JS)
        .expect("write /js/tooltip.js");
    // The omnibar's keyboard asset (design::omnibar_script), externalized and
    // hash-pinned the same way. It carries no index and fetches nothing.
    std::fs::write(js_dir.join("omnibar.js"), design::OMNIBAR_JS)
        .expect("write /js/omnibar.js");
    // The search core ships as one external asset, written once beside the
    // other page assets and hash-pinned in both pages' URLs (the same
    // discipline as tooltip.js and omnibar.js). The landing and the
    // `/search/` shell printed the same script block inline; that shared
    // block was the >4 KB span the size gate refused (t_dc09d6e8).
    let core = search_core();
    std::fs::write(js_dir.join("search-core.js"), core)
        .expect("write /js/search-core.js");
    let core_hash = crate::sha256::sha256_hex(core.as_bytes());
    let core_url = format!("/js/search-core.js?v={}", &core_hash[..16]);
    let bootstrap_hash = crate::sha256::sha256_hex(bootstrap.as_bytes());
    let full_hash = crate::sha256::sha256_hex(index_json.as_bytes());
    let bootstrap_url = format!("/js/search-index.json?v={}", &bootstrap_hash[..16]);
    let full_url = format!("/search.json?v={}", &full_hash[..16]);
    std::fs::write(
        staging.join("index.html"),
        render_landing(&model, &suggest, &bootstrap_url, &full_url, &core_url),
    )
    .expect("write landing page");
    let search_dir = staging.join("search");
    std::fs::create_dir_all(&search_dir).expect("create search dir");
    std::fs::write(
        search_dir.join("index.html"),
        render_search_shell(&model, &suggest, &bootstrap_url, &full_url, &core_url),
    )
    .expect("write search shell");

    // The character page's item mentions are built client-side from this
    // join, so it has to carry everything a mention needs: the name, the
    // client quality id and the class the one palette names for it. A
    // name-only map (the shape this file had before) could only ever render
    // a bare, uncoloured link — the character page was the surface with no
    // way to colour a mention at all. The profession join beside it (id ->
    // name from the pinned SkillLine export, `--professions-map`) is
    // unchanged. Both are static game data, deterministic bytes, never
    // visitor state. Ascending id, one line of JSON.
    let mut names = String::from("{");
    let mut first = true;
    for item in &items {
        if let Some(name) = item.name.answered() {
            if !first {
                names.push(',');
            }
            first = false;
            let quality_id = item.quality_id.answered().copied();
            let tier = crate::quality::tier(quality_id);
            let _ = write!(
                names,
                "\"{}\":{{\"name\":{},\"quality\":{},\"class\":{},\"tier\":{}}}",
                item.id,
                json_str(name),
                quality_id
                    .map(|id| id.to_string())
                    .unwrap_or_else(|| "null".to_string()),
                json_str(tier.map(|t| t.class.trim()).unwrap_or("")),
                json_str(tier.map(|t| t.name).unwrap_or("")),
            );
        }
    }
    names.push_str("}\n");
    std::fs::write(staging.join("item-names.json"), names).expect("write item-names.json");
    let prof_json = render_professions_json(professions_map.as_deref());
    std::fs::write(staging.join("professions.json"), prof_json).expect("write professions.json");

    // The visitor page's recipe/price join: /craft-index.json plus the
    // external client logic (linked, never inlined — the size gate's
    // 4 KB rule is why this is a file, not a script block).
    std::fs::write(
        staging.join("craft-index.json"),
        render_craft_index(&model, market.as_ref()),
    )
    .expect("write craft-index.json");
    std::fs::create_dir_all(staging.join("js")).expect("create js dir");
    std::fs::write(
        staging.join("js").join("character-craft.js"),
        include_str!("character-craft.js"),
    )
    .expect("write character-craft.js");

    // The visitor surface at /character/: a static shell whose runtime JS
    // parses the visitor's own addon dump client-side, stores a normalized
    // projection in localStorage, and renders it — zero server-side user
    // data (the static server has no write path; docs/decisions/
    // 2026-12-14-owner-directives-late.md §3).
    let character_dir = staging.join("character");
    std::fs::create_dir_all(&character_dir).expect("create character dir");
    std::fs::write(
        character_dir.join("index.html"),
        render_character_page(&model),
    )
    .expect("write character page");

    // The about page: its prose is content/about.toml, read once and never
    // remembered, and its portrait is the asset this build copied into the
    // output tree. Both ship with the page — it links /content/about.toml
    // and /assets/douglas-about-portrait.png, so the content file is served,
    // not merely referenced. No portrait in this build is a named absence on
    // the page, never a broken image.
    let cwd = std::env::current_dir().expect("current dir");
    let repo_root = find_repo_root(&cwd).unwrap_or_else(|| {
        eprintln!(
            "NOTTHOTT-SITE FAIL: no content/about.toml above {} — the about page needs the content file",
            cwd.display()
        );
        std::process::exit(1);
    });
    let content_path = content_path.unwrap_or_else(|| repo_root.join("content/about.toml"));
    let content_text = std::fs::read_to_string(&content_path).unwrap_or_else(|e| {
        eprintln!(
            "NOTTHOTT-SITE FAIL: cannot read about content {}: {e}",
            content_path.display()
        );
        std::process::exit(1);
    });
    let content = about::AboutContent::parse(&content_text, &content_path)
        .unwrap_or_else(|e| {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        });
    if portrait_path.is_none() && !repo_root.join("content/assets/douglas-about-portrait.png").is_file() {
        // Build log, not visitor copy: a build without the bust says so here
        // and renders the named placeholder on the page. The deploy passes
        // --portrait so the shipped /about/ carries the image.
        eprintln!("notthott-site: no about portrait supplied; /about/ renders the named placeholder (pass --portrait <png> to ship the bust)");
    }
    let portrait = match portrait_path.or_else(|| {
        let candidate = repo_root.join("content/assets/douglas-about-portrait.png");
        candidate.is_file().then_some(candidate)
    }) {
        Some(path) => {
            let (width, height) = png_dimensions(&path).unwrap_or_else(|| {
                eprintln!(
                    "NOTTHOTT-SITE FAIL: about portrait {} is not a PNG with a readable header",
                    path.display()
                );
                std::process::exit(1);
            });
            std::fs::create_dir_all(staging.join("assets")).expect("create assets dir");
            std::fs::copy(&path, staging.join("assets/douglas-about-portrait.png"))
                .unwrap_or_else(|e| {
                    eprintln!(
                        "NOTTHOTT-SITE FAIL: cannot copy about portrait {}: {e}",
                        path.display()
                    );
                    std::process::exit(1);
                });
            Some(design::PortraitSpec {
                src: "/assets/douglas-about-portrait.png",
                width,
                height,
            })
        }
        None => None,
    };
    std::fs::create_dir_all(staging.join("content")).expect("create content dir");
    std::fs::copy(&content_path, staging.join("content/about.toml"))
        .expect("copy content/about.toml into the build");
    std::fs::create_dir_all(staging.join("about")).expect("create about dir");
    std::fs::write(
        staging.join("about/index.html"),
        design::about_page(
            &content.heading,
            &content.intro,
            &content.paragraphs,
            &content.closing,
            &content.photo_alt,
            &content.photo_caption,
            portrait.as_ref(),
            model.built_at(),
            model.build(),
        ),
    )
    .expect("write about page");

    // Build-time assertion, for BOTH kinds: every model figure a rendered
    // page names must resolve to a non-empty file inside this tree. A figure
    // whose bytes a build forgot to copy is a 404 on the fresh tree — the
    // exact NPC defect this check exists to catch. Refuse by name before the
    // swap, so a broken tree is never published.
    let missing = renders::missing_render_figures(&staging);
    for problem in &missing {
        eprintln!("NOTTHOTT-SITE FAIL: {problem}");
    }
    if !missing.is_empty() {
        std::process::exit(1);
    }

    // Ship the bake's run report with the build (t_20f47ac0). The pages name
    // the resolver's terminal reason, so a reader must be able to resolve
    // every one of them: copy the exact file the renderer classified from
    // into the tree it builds, and record its sha256 in the build log. The
    // copy is re-hashed and must equal the source sha — a report that changes
    // between classification and shipping is a provenance error, not a stale
    // copy. A cold build (no report) ships none; every page carries the
    // honest "no bake report naming why" sentence instead of a refusal.
    if let Some(source) = renders::report_source() {
        let dest = staging.join("asset-renders.json");
        std::fs::copy(&source.path, &dest)
            .expect("copy the bake report into the build");
        let copied = std::fs::read(&dest).expect("read the copied report");
        let actual = crate::sha256::sha256_hex(&copied);
        if actual != source.sha256 {
            eprintln!(
                "NOTTHOTT-SITE FAIL: {dest} changed between classification and shipping ({actual} != {expected}); refusing",
                dest = dest.display(),
                actual = actual,
                expected = source.sha256
            );
            std::process::exit(1);
        }
        eprintln!(
            "asset_renders={} sha256={} entities={}",
            dest.display(),
            source.sha256,
            source.entities
        );
    }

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
"pages={pages} spell_pages={spell_pages} quest_pages={quest_pages} npc_pages={npc_pages} suggest={} skipped_no_name={skipped_no_name} base_sha256={} css_sha256={}",
        suggest.len(),
        design::base_css_sha256(),
        design::css_sha256()
    );
}

/// Render every item in `items` on the rayon thread pool, opening one model
/// connection per worker (rusqlite connections are not Sync, so each worker
/// reads the model of record through its own connection; `open` probes shape
/// and stamps first, and a failed open fails that worker's items by name).
/// `render` maps one item to its deterministic contribution; results come
/// back in input order (`par_iter` is indexed), so the caller folds them in
/// order — it never sorts. A page's bytes depend only on the model and the
/// page's own inputs, so workers write disjoint files into the same staging
/// tree: the writes may interleave, the bytes cannot.
fn render_parallel<T, O, F>(
    model_path: &Path,
    items: &[T],
    render: F,
) -> Vec<Result<O, String>>
where
    T: Sync,
    O: Send,
    F: Fn(&ReadModel, &T) -> Result<O, String> + Sync,
{
    use rayon::prelude::*;
    items
        .par_iter()
        .map_init(
            || {
                ReadModel::open(model_path).map_err(|e| {
                    format!(
                        "NOTTHOTT-SITE FAIL: {e} (model at {})",
                        model_path.display()
                    )
                })
            },
            |model, item| match model {
                Ok(model) => render(model, item),
                Err(error) => Err(error.clone()),
            },
        )
        .collect()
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
    linkify::escape(s)
}

/// Every item mention on any page goes through here: the id resolves to the
/// model's client quality id, and [`design::item_link`] renders the bracketed
/// mention in that tier's colour (the tooltip's facts ride along).
///
/// The lookup result is `Option<i64>` — an item the model cannot name a
/// quality for is uncoloured, never guessed — while a *read failure* panics:
/// the renderer already refuses to page a broken model silently, and a
/// swallowed error here would print an ordinary-looking link with no colour
/// and no way to tell it apart from an absent tier.
fn item_link(model: &ReadModel, id: i64, name: &str) -> String {
    let quality = model
        .item_quality(id)
        .unwrap_or_else(|err| panic!("item_quality({id}) failed rendering a mention: {err}"));
    design::item_link(id, name, quality)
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
        Tier::Snapshot => "snapshot",
        Tier::Server => "server",
        Tier::Api => "api",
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
        // A row of the ruling-compliant world DB: the db/table/id triple
        // plus the database file's sha256, server tier.
        Stamp::WorldDb {
            db,
            table,
            id,
            sha256,
        } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="{db}/{table}/{id}" data-sha256="{sha256}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            db = esc(db),
            table = esc(table),
            sha256 = esc(sha256),
            built_at = esc(built_at),
            tier_name = tier_name,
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
        // make the export reproducible from the client-tables manifest. The
        // `client` and nothing else — client evidence never renders as
        // kb or server (`precedence_gate.py`, client-stamp-agreement).
        Stamp::ClientTable {
            build,
            table,
            sha256,
            licence,
            upstream,
        } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="client-tables/{build}/{table}" data-sha256="{sha256}" data-licence="{licence}" data-upstream="{upstream}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            build = esc(build),
            table = esc(table),
            sha256 = esc(sha256),
            licence = esc(licence),
            upstream = esc(upstream),
            built_at = esc(built_at),
        ),
        // A dated client-cache snapshot record: the verbatim source name
        // (`snapshot/<clone>/<build>`) and the reduced file's manifest pins.
        // The tier is `snapshot` and nothing else (precedence_gate's
        // snapshot-stamp-agreement).
        Stamp::Snapshot {
            source,
            sha256,
            licence,
            upstream,
        } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="{source}" data-sha256="{sha256}" data-licence="{licence}" data-upstream="{upstream}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            source = esc(source),
            sha256 = esc(sha256),
            licence = esc(licence),
            upstream = esc(upstream),
            built_at = esc(built_at),
        ),
        // A pinned market snapshot row (t_b7dd6e2e): the source names the
        // market (`battle-net-api/<region>:house:<id>` — the house id
        // selects the book), the sha256 quotes the committed snapshot's
        // bytes, and the two captured stamps both print: the API's own
        // export time in `data-export-last-modified` and the fetch time as
        // `data-built-at` (the age), both from the committed meta, never a
        // clock. The tier is `api` and nothing else
        // (`precedence_gate.py`, api-stamp-agreement).
        Stamp::Api {
            host: _,
            path: _,
            namespace,
            house,
            export_last_modified,
            snapshot_sha256,
        } => format!(
            r#"data-field="{field_name}" data-value="{value_holder}" data-source="battle-net-api/{market_key}" data-sha256="{snapshot_sha256}" data-export-last-modified="{export_last_modified}" data-built-at="{built_at}" data-tier="{tier_name}" "#,
            value_holder = esc(raw_value),
            market_key = esc(&api_market_key(namespace, *house)),
            snapshot_sha256 = esc(snapshot_sha256),
            export_last_modified = esc(export_last_modified),
            built_at = esc(built_at),
        ),
    }
}

/// The market key a `Stamp::Api` renders: `<region>:house:<house>`, derived
/// from the stamp's own namespace (`dynamic-forever-us` -> `us`). The house
/// id selects the book; the key never names a ruleset.
fn api_market_key(namespace: &str, house: i64) -> String {
    let region = namespace.rsplit('-').next().unwrap_or(namespace);
    format!("{region}:house:{house}")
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
        Stamp::WorldDb {
            db,
            table,
            id,
            sha256,
        } => format!("{db}/{table}/{id} (sha256 {sha256})"),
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
        Stamp::Snapshot {
            source,
            sha256,
            licence,
            upstream,
        } => format!(
            "client record {source} (sha256 {sha256}, licence {licence}, upstream {upstream})"
        ),
        Stamp::Api {
            host: _,
            path: _,
            namespace,
            house,
            export_last_modified,
            snapshot_sha256: _,
        } => format!(
            "Blizzard Battle.net Game Data API {} (exported {export_last_modified}; namespace {namespace})",
            api_market_key(namespace, *house)
        ),
    }
}

/// The item page's row: the same stamped cell as the shared row, plus the
/// four-verbs receipt and the claim anchor. Receipts are for non-trivial
/// answers — every value on an item page carries a source, so every row
/// gets one; the compact form stays one line under the value.
fn item_field_row(
    label: &str,
    field_name: &'static str,
    field: &Field<String>,
    item_id: i64,
    page_built_at: &str,
) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, value);
            let source = crate::visible_source(stamp);
            let claim = format!("item/{item_id}/{field_name}");
            let page = format!("/item/{}/#{}", item_id, design::claim_anchor(&claim));
            let receipt = design::receipt(&design::Receipt {
                verb: design::verb_for_tier(*tier),
                built_at: &built_at.0,
                page_built_at,
                source: "",
                claim: Some(&claim),
                capability: "items",
                page: Some(&page),
                full: false,
                age: None,
            });
            format!(
                r#"<tr id="claim-{field_name}"><th scope="row">{label}</th><td {attrs}>{value} {receipt} <small class="src">source: {source}</small></td></tr>"#,
                value = esc(value),
                receipt = receipt,
                source = esc(&source),
            )
        }
        Field::Absent { reason, .. } => format!(
            r#"<tr id="claim-{field_name}"><th scope="row">{label}</th><td class="absent" data-field="{field_name}" data-absent="1">{reason}</td></tr>"#
        ),
    }
}

/// The item page's integer row, with the receipt.
///
/// `note`/`claim` are the durability source's replacement-registry standing:
/// a note travels with a known value that no current extract backs, a claim
/// is the landed wording a current source renders. `fixed_age` is the other
/// use of `Receipt.age`: a value pinned to a named historical build prints
/// that build and its age instead of the assembly stamp's "same build".
/// All three are data from the build (read_model_meta), not a page special
/// case; every other row passes `None, None, None`.
#[allow(clippy::too_many_arguments)]
fn item_int_field_row(
    label: &str,
    field_name: &'static str,
    field: &Field<i64>,
    render: impl Fn(i64) -> String,
    item_id: i64,
    page_built_at: &str,
    note: Option<&str>,
    claim: Option<&str>,
    fixed_age: Option<&str>,
) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, &value.to_string());
            let source = crate::visible_source(stamp);
            let claim_text = format!("item/{item_id}/{field_name}");
            let stale = note.is_some();
            let page = format!("/item/{}/#{}", item_id, design::claim_anchor(&claim_text));
            let receipt = design::receipt(&design::Receipt {
                verb: if stale {
                    design::Verb::StaleExtract
                } else {
                    design::verb_for_tier(*tier)
                },
                built_at: &built_at.0,
                page_built_at,
                source: "",
                claim: Some(&claim_text),
                capability: "items",
                page: Some(&page),
                full: false,
                age: if stale { Some("replacement pending") } else { fixed_age },
            });
            let mut source_note = String::new();
            if let Some(note) = note {
                let _ = write!(
                    source_note,
                    r#"<p class="src-note">{}</p>"#,
                    crate::esc(note)
                );
            }
            if let Some(claim) = claim {
                let _ = write!(
                    source_note,
                    r#"<p class="src-note">{}</p>"#,
                    crate::esc(&claim.replace("{value}", &render(*value)))
                );
            }
            format!(
                r#"<tr id="claim-{field_name}"><th scope="row">{label}</th><td {attrs}>{shown} {receipt} <small class="src">source: {source}</small>{source_note}</td></tr>"#,
                // `render` owns its own escaping: a numeric form has nothing
                // to escape and a reference row may carry a cross-link anchor.
                shown = render(*value),
                receipt = receipt,
                source = esc(&source),
                source_note = source_note,
            )
        }
        Field::Absent { reason, .. } => format!(
            r#"<tr id="claim-{field_name}"><th scope="row">{label}</th><td class="absent" data-field="{field_name}" data-absent="1">{reason}</td></tr>"#
        ),
    }
}

/// The shared string row, unchanged for spell/quest pages (the pilot's
/// receipts live on the item page; the Prove-It pages cover those claims).
fn field_row(label: &str, field_name: &'static str, field: &Field<String>) -> String {
    field_row_with(label, field_name, field, esc)
}

/// One string field as a table row; `show` shapes the visible value (plain
/// escaping, or escaping plus an anchor the caller authored).
fn field_row_with(
    label: &str,
    field_name: &'static str,
    field: &Field<String>,
    show: impl Fn(&str) -> String,
) -> String {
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
                value = show(value),
                source = esc(&visible_source(stamp)),
            )
        }
        Field::Absent { reason, .. } => format!(
            r#"<tr><th scope="row">{label}</th><td class="absent" data-field="{field_name}" data-absent="1">{reason}</td></tr>"#
        ),
    }
}

/// A quest's "Starts with"/"Ends with" value names an entity. When the
/// value is an item name the linker can resolve, route the cell through the
/// shared item mention component so it carries the bracket, the tier class
/// and (only when the name unambiguously owns one item page) the tooltip's
/// facts; every other value stays plain escaped text. The lookup is a name
/// index built from the model once per render, not a list of quest ids.
fn item_mention_field_row(
    label: &str,
    field_name: &'static str,
    field: &Field<String>,
    model: &ReadModel,
    linker: &Linker,
) -> String {
    field_row_with(label, field_name, field, |value| {
        match linker.item_name_mention(value) {
            Some((Some(id), _)) => item_link(model, id, value),
            Some((None, quality_id)) => design::item_mention(value, quality_id),
            None => esc(value),
        }
    })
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

/// One integer table cell carrying the row's own provenance stamp — the
/// zone tables' shape (the row helpers above build identity rows, not cells).
fn int_cell(field_name: &'static str, field: &Field<i64>) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, &value.to_string());
            format!(r#"<td {attrs}>{value}</td>"#)
        }
        Field::Absent { reason, .. } => format!(
            r#"<td class="absent" data-field="{field_name}" data-absent="1">{}</td>"#,
            esc(reason)
        ),
    }
}

/// One plain text table cell with the row's own provenance stamp.
fn text_cell(field_name: &'static str, field: &Field<String>) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, value);
            format!(r#"<td {attrs}>{}</td>"#, esc(value))
        }
        Field::Absent { reason, .. } => format!(
            r#"<td class="absent" data-field="{field_name}" data-absent="1">{}</td>"#,
            esc(reason)
        ),
    }
}

/// The NPC identity cell: the same body `item_field_row` renders — value,
/// the four-verbs receipt and the source clause — with the claim scoped to
/// the npc capability.
///
/// The clause prints in the design system's small-print component
/// (`.smallprint`, `design.css:128`) rather than `small.src`: `.src` has no
/// rule in `design.css`, and adding one would move the item pages that
/// carry it (6 of 76), which the "item page unchanged" criterion forbids.
/// `.smallprint` is the component that already exists for this tone.
fn npc_claim_cell(
    shown: &str,
    stamp: &Stamp,
    row_built_at: &str,
    tier: Tier,
    claim: &str,
    page: &str,
    page_built_at: &str,
) -> String {
    let receipt = design::receipt(&design::Receipt {
        verb: design::verb_for_tier(tier),
        built_at: row_built_at,
        page_built_at,
        source: "",
        claim: Some(claim),
        capability: "npcs",
        page: Some(page),
        full: false,
        age: None,
    });
    format!(
        r#"{shown} {receipt} <span class="smallprint">source: {source}</span>"#,
        shown = esc(shown),
        receipt = receipt,
        source = esc(&visible_source(stamp)),
    )
}

/// The design system's scroll container for a wide table (`design.css:174`),
/// with the keyboard focus stop and landmark label prove-it's ladder uses.
/// A table that is wider than the phone's content column scrolls inside this
/// box instead of widening the document.
fn table_wrap(label: &str, table: &str) -> String {
    format!(
        r#"<div class="table-wrap" tabindex="0" role="region" aria-label="{label}">{table}</div>"#,
        label = esc(label),
        table = table,
    )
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
fn source_cell(drop: &ItemDrop, page_built_at: &str, linker: &Linker) -> String {
    let target = format!("{} {}", drop.source_kind, drop.source_id);
    match &drop.name {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs("quest_drop_name", stamp, &built_at.0, *tier, value);
            let claim = format!(
                "item/{}/drop_{}_{}",
                drop.item_id, drop.source_kind, drop.source_id
            );
            let page = format!("/item/{}/#{}", drop.item_id, design::claim_anchor(&claim));
            let receipt = design::receipt(&design::Receipt {
                verb: design::verb_for_tier(*tier),
                built_at: &built_at.0,
                page_built_at,
                source: "",
                claim: Some(&claim),
                capability: "items",
                page: Some(&page),
                full: false,
                age: None,
            });
            let shown = if drop.source_kind == "npc" {
                linker
                    .anchor_for(Kind::Npc, drop.source_id, &esc(value))
                    .unwrap_or_else(|| esc(value))
            } else {
                esc(value)
            };
            format!(
                r#"<td {attrs}>{value} <span class="smallprint">{target}</span> {receipt}</td>"#,
                value = shown,
                target = esc(&target),
                receipt = receipt,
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
fn drops_section(drops: &[ItemDrop], is_objective: bool, page_built_at: &str, linker: &Linker) -> String {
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
                // The zone name is the dataset's text; link it only when
                // exactly one zone page owns that name.
                let shown = linker
                    .anchor_for_name(Kind::Zone, value, &esc(value))
                    .unwrap_or_else(|| esc(value));
                format!(r#"<td {attrs}>{shown}</td>"#)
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
            source_cell(drop, page_built_at, linker),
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

/// One reusable bottom-of-page relation table — Wowhead's "Related" strip
/// shape, without its scraped sources: the heading carries the count of the
/// rows the table actually has (`Reward from (1)`), every row links to an
/// entity page of our own, and a table with no rows is not emitted at all.
/// The hide-when-empty rule is Wowhead's own (item 19019 shows 3 of ~19
/// possible item tabs), and it is what keeps a page from advertising a
/// section it cannot fill.
///
/// `marker` is the section's stable identity in the markup
/// (`data-relation="reward-from"`); the gate counts rows per marker, never
/// trusting the heading's number as the source of truth.
fn relation_table(label: &str, marker: &str, columns: &[&str], rows: &[String]) -> String {
    relation_table_heading("h2", label, marker, columns, rows)
}

/// The same section with a chosen heading level: the item and NPC pages
/// open a new `<h2>` topic for each related table, while a quest's Rewards
/// are one nested part of its `Pays` body, so that table keeps an `<h3>`.
fn relation_table_heading(
    heading: &str,
    label: &str,
    marker: &str,
    columns: &[&str],
    rows: &[String],
) -> String {
    if rows.is_empty() {
        return String::new();
    }
    let mut head = String::new();
    for column in columns {
        let _ = write!(head, r#"<th scope="col">{}</th>"#, esc(column));
    }
    let count = rows.len();
    let table = format!(
        "<table>\n<thead><tr>{head}</tr></thead>\n<tbody>{rows}</tbody>\n</table>",
        rows = rows.concat(),
    );
    relation_section(heading, label, marker, &table_wrap(&format!("{label} ({count})"), &table), count)
}

/// One relation section around a table the caller already built — the
/// NPC vendor table carries its own phone-wrap attributes, so it feeds the
/// section rather than being rebuilt by the generic column walk.
fn relation_section(heading: &str, label: &str, marker: &str, table: &str, count: usize) -> String {
    if count == 0 {
        return String::new();
    }
    format!(
        "<section class=\"relation-table\" data-relation=\"{marker}\">\n<{heading}>{label} ({count})</{heading}>\n{table}\n</section>\n",
        marker = esc(marker),
        label = esc(label),
        heading = heading,
        count = count,
        table = table,
    )
}

/// One "Reward from" row: the quest's own page when the model holds a name
/// and a page for it, the merge's name plus the route's own sentence
/// otherwise — never a link to a 404 (the `QuestRef` route contract).
fn quest_relation_row(quest: &notthott_data::QuestRef) -> String {
    match (quest.route, quest.name.as_deref()) {
        (ItemRoute::Page, Some(name)) => format!(
            r#"<tr><td><a href="/quest/{id}/">{name}</a></td></tr>"#,
            id = quest.id,
            name = esc(name),
        ),
        (ItemRoute::NoName, Some(name)) => format!(
            r#"<tr><td>{name} <span class="absent" data-absent="1">the quest merge records no name for quest {id}, so it has no page to link to</span></td></tr>"#,
            id = quest.id,
            name = esc(name),
        ),
        (ItemRoute::NoId, _) => format!(
            r#"<tr><td>quest {id} <span class="absent" data-absent="1">the reward row names no quest id</span></td></tr>"#,
            id = quest.id,
        ),
        // No name at all (or no row): the id is the whole answer, and the
        // sentence names why there is no page to link to.
        (_, _) => format!(
            r#"<tr><td>quest {id} <span class="absent" data-absent="1">the read model carries no named quest row for this reward's quest id</span></td></tr>"#,
            id = quest.id,
        ),
    }
}

/// The item page's "Reward from" table: the quests that hand this item out,
/// persisted in `r_quest_rewards` at build time (the KB's quest sources
/// first, the pinned polestar reward rows for what it never carried — never
/// a live scrape).
fn reward_from_section(quests: &[notthott_data::QuestRef]) -> String {
    let rows: Vec<String> = quests.iter().map(quest_relation_row).collect();
    relation_table("Reward from", "reward-from", &["Quest"], &rows)
}

/// The item page's "Objective of" table: the quests that count this item as
/// an objective, reversed from the persisted `r_quest_objectives` rows.
fn objective_of_section(quests: &[notthott_data::QuestRef]) -> String {
    let rows: Vec<String> = quests.iter().map(quest_relation_row).collect();
    relation_table("Objective of", "objective-of", &["Quest"], &rows)
}

/// One relation row whose target is not a quest: the target's own page when
/// the store names it and the model wrote that page, the store's name plus a
/// named absence otherwise — never a link to a page the render did not
/// write, and never a blank cell.
fn related_row(path: &str, label: &str, reference: &notthott_data::RelationRef) -> String {
    match (reference.route, reference.name.as_deref()) {
        (ItemRoute::Page, Some(name)) => format!(
            r#"<tr><td><a href="/{path}/{id}/">{name}</a></td></tr>"#,
            path = path,
            id = reference.id,
            name = esc(name),
        ),
        (_, Some(name)) => format!(
            r#"<tr><td>{name} <span class="absent" data-absent="1">the read model has no {label} page for {label} {id}</span></td></tr>"#,
            name = esc(name),
            label = label,
            id = reference.id,
        ),
        (_, None) => format!(
            r#"<tr><td>{label} {id} <span class="absent" data-absent="1">the read model carries no name for this {label}</span></td></tr>"#,
            label = label,
            id = reference.id,
        ),
    }
}

/// The item page's "Sold by" table: the vendors whose persisted stock rows
/// name this item, each row linking the vendor's own page.
fn sold_by_section(vendors: &[notthott_data::RelationRef]) -> String {
    let rows: Vec<String> = vendors
        .iter()
        .map(|vendor| related_row("npc", "vendor", vendor))
        .collect();
    relation_table("Sold by", "sold-by", &["Vendor"], &rows)
}

/// The item page's "Created by" table: the recipes whose persisted output
/// is this item. A recipe whose spell page the model does not carry keeps
/// its name and a named absence rather than a dead link.
fn created_by_section(recipes: &[notthott_data::RelationRef]) -> String {
    let rows: Vec<String> = recipes
        .iter()
        .map(|recipe| related_row("spell", "recipe", recipe))
        .collect();
    relation_table("Created by", "created-by", &["Recipe"], &rows)
}

/// The item page's "Reagent for" table: the recipes that consume this item,
/// reversed from the persisted `r_recipe_reagents` rows. An orphan reagent
/// cost row (a spell no recipe teaches) is not a recipe and does not appear.
fn reagent_for_section(recipes: &[notthott_data::RelationRef]) -> String {
    let rows: Vec<String> = recipes
        .iter()
        .map(|recipe| related_row("spell", "recipe", recipe))
        .collect();
    relation_table("Reagent for", "reagent-for", &["Recipe"], &rows)
}
/// The repository root that holds the comment path, if the process was
/// started inside one (the build and the test both are). Walk up from the
/// working directory so a render from a subdirectory still gates the same
/// tree.
fn comment_root() -> Option<PathBuf> {
    let mut dir = std::env::current_dir().ok()?;
    loop {
        if dir.join("site/comments/cast.json").is_file() {
            return Some(dir);
        }
        if !dir.pop() {
            return None;
        }
    }
}

// The comment fact builders (`item_facts`, `quest_facts`) live in
// `comments.rs`: the provenance gate scans that module and the data it
// reads, so the page-fact logic is part of the gated path, not the caller.

/// The comment section for one page, or an empty string when no template
/// applies. A build error — a template that prints a figure, an undeclared
/// fact — stops the render by name: a missing block would be silent, and so
/// would a wrong one.
fn comments_section(
    kind: &str,
    page_id: &str,
    facts: &BTreeMap<String, String>,
    floor: Option<u32>,
) -> String {
    match comments::block(kind, page_id, facts, floor) {
        Ok(Some(block)) => comments::section(&block),
        Ok(None) => String::new(),
        Err(error) => {
            eprintln!("NOTTHOTT-SITE FAIL: {kind}/{page_id} comments: {error}");
            std::process::exit(1);
        }
    }
}

/// The item card's quality class: the KB's quality name -> the palette the
/// search preview already prints, one lookup, six names. A quality the
/// palette has no slot for (Artifact, Heirloom — client ids 6/7 — or
/// anything the KB spells differently) gets no class, so the name renders
/// in the card's own ink: a default colour, never a guessed one. The same
/// six ids live in the preview's `QUALITY_CLASS`; a seventh name here
/// without a seventh rule there would be two palettes, which is the drift
/// this comment exists to refuse.
fn item_quality_class(quality: &Field<String>) -> &'static str {
    match quality.answered().map(String::as_str) {
        Some("Poor") => " q-poor",
        Some("Common") => " q-common",
        Some("Uncommon") => " q-uncommon",
        Some("Rare") => " q-rare",
        Some("Epic") => " q-epic",
        Some("Legendary") => " q-legendary",
        _ => "",
    }
}

/// The item page's bottom relation rows, read from the persisted store in
/// one pass per page (never a live fetch). Each vector is already in the
/// store's deterministic order and carries its own route probe.
struct ItemRelations {
    vendors: Vec<notthott_data::RelationRef>,
    created_by: Vec<notthott_data::RelationRef>,
    reagent_for: Vec<notthott_data::RelationRef>,
    objective_of: Vec<notthott_data::QuestRef>,
}

/// A read-model failure on one page becomes the renderer's named failure
/// string, never a silently empty table.
fn render_fail(error: ReadError) -> String {
    format!("NOTTHOTT-SITE FAIL: {error}")
}

fn render_item_page(
    model: &ReadModel,
    item: &notthott_data::Item,
    drops: &[ItemDrop],
    is_objective: bool,
    rewards: &[notthott_data::QuestRef],
    relations: &ItemRelations,
    icon: Option<&IconStamp>,
    linker: &Linker,
    comments: &str,
) -> String {
    let title = item
        .name
        .answered()
        .cloned()
        .unwrap_or_else(|| format!("Item {}", item.id));
    let page_built_at = model.built_at();
    // The durability source's registry standing (docs/durability-source-
    // registry.json), recorded by the build. A stale-pending-replacement
    // source carries the note that travels with the known value; a current
    // source carries the landed claim. Data, not a page special case — a
    // model built before the registry has neither.
    let replacement = model.durability_replacement().unwrap_or(None);
    let (replacement_note, replacement_claim) = match replacement.as_ref() {
        Some(r) if r.status == "stale-pending-replacement" => (
            (!r.note.is_empty()).then_some(r.note.as_str()),
            None,
        ),
        Some(r) => (None, (!r.claim.is_empty()).then_some(r.claim.as_str())),
        None => (None, None),
    };
    // A named overlay pins its sell prices to one HISTORICAL tree. The build
    // records that tree's KB build and read-model stamp in read_model_meta,
    // and the data layer gives THAT field its own age. The receipt prints
    // them through the existing fixed-age hatch instead of deriving "same
    // build" from the read model's assembly stamp. Data, not a page special
    // case: a model with no pinned overlay renders exactly as before.
    let sell_price_pin = model.sell_price_pin().unwrap_or(None);
    let pinned_age = match (sell_price_pin.as_ref(), &item.sell_price_copper) {
        (Some(pin), Field::Answered { stamp: Stamp::Kb { db, .. }, .. })
            if db == &pin.dataset =>
        {
            Some(design::pinned_age(&pin.built_at, &pin.build))
        }
        _ => None,
    };
    let mut rows = String::new();
    rows.push_str(&item_int_field_row(
        "Sell price",
        "sell_price_copper",
        &item.sell_price_copper,
        money,
        item.id,
        page_built_at,
        None,
        None,
        pinned_age.as_deref(),
    ));
    rows.push_str(&item_field_row(
        "Item class",
        "item_class",
        &item.item_class,
        item.id,
        page_built_at,
    ));
    rows.push_str(&item_field_row(
        "Quality",
        "quality",
        &item.quality,
        item.id,
        page_built_at,
    ));
    rows.push_str(&item_int_field_row(
        "Starts quest",
        "starts_quest",
        &item.starts_quest,
        |v| match linker.page_name(Kind::Quest, v) {
            Some(name) => linker
                .anchor_for(Kind::Quest, v, &esc(name))
                .unwrap_or_else(|| v.to_string()),
            None => v.to_string(),
        },
        item.id,
        page_built_at,
        None,
        None,
        None,
    ));
    // The Wowhead citation row is gone outright (owner ruling §2,
    // docs/decisions/2026-12-14-owner-directives-late.md): no item page
    // emits a wowhead.com link, and an absent citation is silence — no
    // named-absence sentence stands in for it. The page gate refuses any
    // wowhead.com href that appears on an item page.
    rows.push_str(&item_int_field_row(
        "Max durability",
        "max_durability",
        &item.max_durability,
        |v| v.to_string(),
        item.id,
        page_built_at,
        replacement_note,
        replacement_claim,
        None,
    ));

    // The client's own icon (tier `client`), when this render carries an
    // icon index. Three honest states: bytes on disk -> the image; bytes
    // the client holds but this install cannot read (TACT-encrypted) or
    // simply not extracted -> a named sentence, never broken art; and
    // IconFileDataID 0 / no row -> the client records no icon, which is the
    // client's answer, not a failure.
    let icon_block = match icon {
        None => String::new(),
        Some(stamp) if stamp.fdid == 0 => String::from(
            "<p class=\"icon icon-none\">The client records no icon file id for this item.</p>\n"),
        Some(stamp) if stamp.png => format!(
            "<p class=\"icon\"><img src=\"/icon/{fdid}.png\" alt=\"{alt} icon\" width=\"64\" height=\"64\" data-icon=\"{fdid}\" data-tier=\"client\" data-build=\"{build}\"></p>\n",
            fdid = stamp.fdid,
            alt = esc(&title),
            build = esc(&stamp.build),
        ),
        Some(stamp) if stamp.encrypted => format!(
            "<p class=\"icon icon-missing\" data-icon=\"{fdid}\" data-tier=\"client\" data-build=\"{build}\">The client serves this icon from a TACT-encrypted chunk; this install has no key, so the page shows no art.</p>\n",
            fdid = stamp.fdid,
            build = esc(&stamp.build),
        ),
        Some(stamp) => format!(
            "<p class=\"icon icon-missing\" data-icon=\"{fdid}\" data-tier=\"client\" data-build=\"{build}\">This icon's bytes are not extracted on this host, so the page shows no art.</p>\n",
            fdid = stamp.fdid,
            build = esc(&stamp.build),
        ),
    };

    // The item's model: the bake's render when this host has one for the
    // entity, the component's named absence when the client records none.
    // It leads the card — the model is what the item is, and the card's
    // icon/name/rows follow it — so an item page reads the way Wowhead's
    // does: a prominent render, then the tooltip. Weapons share this page
    // (there is no weapon route), so this one call covers them too.
    let model_block = renders::figure(renders::Kind::Item, &item.id.to_string(), &title);
    // B6: the page names the model's own stamps in visible text.
    let drops_html = drops_section(drops, is_objective, page_built_at, linker);
    // The bottom relation tables (Wowhead's placement, our sources). Each
    // table with no rows renders nothing at all — the hide-when-empty rule;
    // 19019's page therefore carries exactly `Reward from (1)` and no stub
    // for the two relations our sources cannot honestly reproduce.
    let relations_html = format!(
        "{}{}{}{}{}",
        reward_from_section(rewards),
        sold_by_section(&relations.vendors),
        created_by_section(&relations.created_by),
        reagent_for_section(&relations.reagent_for),
        objective_of_section(&relations.objective_of),
    );
    // The item card (2026-12-17, owner note "item pages still lack tooltip
    // design a la Wowhead"): the page's subject is presented the way the
    // game presents it — one bordered card, the client's icon at the top
    // right, the name in its quality colour, the receipt-bearing fact rows
    // inside it. The rows do not move out of the card and nothing is
    // re-stated: the card is a skin over the same claims the gate already
    // checks, so a value can only ever be printed once, with its receipt.
    // The intro sentence steps below the card, where it reads as the
    // page's provenance footnote rather than a caption on the item.
    let main = format!(
        r#"<div class="prose">
<div class="item-card{quality_class}">
{model_block}{icon_block}<h1 data-entity-id="{id}">{title}</h1>
<table>
<tbody>
{rows}</tbody>
</table>
</div>
<p>Item {id}. Every number on this page names where it came from and when that source was built. Read model built at {built_at} (KB build {build}).</p>
{drops_html}{relations_html}
{comments}
</div>"#,
        quality_class = quality::class_suffix(item.quality_id.answered().copied()),
        title = esc(&title),
        id = item.id,
        built_at = esc(page_built_at),
        build = esc(model.build()),
        model_block = model_block,
        icon_block = icon_block,
        rows = rows,
        drops_html = drops_html,
        relations_html = relations_html,
        comments = comments,
    );
    design::shell(&title, "", &main, page_built_at, model.build(), "")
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
fn produces_row(model: &ReadModel, recipe: &notthott_data::Recipe) -> String {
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
                r#"<tr><th scope="row">Produces</th><td {attrs}>{}</td></tr>"#,
                item_link(model, id, &text)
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
fn reagent_name_cell(model: &ReadModel, reagent: &notthott_data::Reagent) -> String {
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
        item_link(model, id, text)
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
fn reagents_table(model: &ReadModel, reagents: &[notthott_data::Reagent]) -> String {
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
            name_cell = reagent_name_cell(model, reagent),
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
            rows.push_str(&produces_row(model, recipe));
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
            let reagents = reagents_table(model, &page.reagents);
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

    // B6: the page names the model's own stamps in visible text. The body is
    // the shell's `<main>`: the masthead (nav + the one omnibar), the
    // viewport meta, the tooltip/omnibar scripts and the footer come from
    // `design::shell`, so this template carries content only.
    let main = format!(
        r#"<h1>{title}</h1>
<p>Spell {id}. Every number on this page names where it came from and when that source was built. Read model built at {built_at} (KB build {build}).</p>
<p class="absent-note">The KB carries no spell description or effects — what this spell does is not in the read model.</p>
<h2>Identity</h2>
<table>
<tbody>
{identity_rows}</tbody>
</table>
{recipe_html}
"#,
        title = esc(&title),
        id = id,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
    );
    design::shell(&title, "", &main, model.built_at(), model.build(), "")
}


fn absent_row(label: &str, field_name: &str, reason: &str) -> String {
    format!(
        r#"<tr><th scope="row">{label}</th><td class="absent" data-field="{field_name}" data-absent="1">{reason}</td></tr>"#,
        reason = esc(reason),
    )
}

/// One objective-row string field cell (kind / target_name / text).
fn obj_str_cell(field_name: &str, field: &Field<String>) -> String {
    obj_str_cell_with(field_name, field, esc)
}

fn obj_str_cell_with(
    field_name: &str,
    field: &Field<String>,
    show: impl Fn(&str) -> String,
) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, value);
            format!(r#"<td {attrs}>{}</td>"#, show(value))
        }
        Field::Absent { reason, .. } => format!(
            r#"<td class="absent" data-field="{field_name}" data-absent="1">{}</td>"#,
            esc(reason)
        ),
    }
}

/// One objective-row integer field cell (count).
fn obj_int_cell(field_name: &str, field: &Field<i64>) -> String {
    match field {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let raw = value.to_string();
            let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, &raw);
            format!(r#"<td {attrs}>{raw}</td>"#)
        }
        Field::Absent { reason, .. } => format!(
            r#"<td class="absent" data-field="{field_name}" data-absent="1">{}</td>"#,
            esc(reason)
        ),
    }
}

/// The objectives table "what does it want": one row per objective, with
/// the target linked when its page exists (an item target to `/item/` in
/// its quality colour, a kill/talk/object target to `/npc/` through the
/// verified anchor), and every absence a named sentence.
fn objectives_table(
    model: &ReadModel,
    linker: &Linker,
    objectives: &[notthott_data::QuestObjective],
) -> String {
    if objectives.is_empty() {
        return "<p class=\"absent\" data-absent=\"1\">the KB records no objective rows for this quest</p>"
            .to_string();
    }
    let mut rows = String::new();
    for obj in objectives {
        let kind_cell = obj_str_cell("objective_kind", &obj.kind);
        let target_cell = match &obj.target_name {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let attrs = data_attrs("objective_target_name", stamp, &built_at.0, *tier, value);
                let id = obj.target_id.answered().copied();
                let obj_kind = obj.kind.answered().map(String::as_str).unwrap_or("");
                let shown = if obj_kind != "item" {
                    // A kill / talk / object row names an NPC id. The id is
                    // only trusted when the page it names carries this same
                    // name, so a colliding id cannot point at a stranger.
                    id.and_then(|id| linker.anchor_for_verified(Kind::Npc, id, value))
                        .unwrap_or_else(|| esc(value))
                } else {
                    match obj.target_route {
                        ItemRoute::Page => {
                            let id = id.expect("a Page route implies an item id");
                            item_link(model, id, value)
                        }
                        ItemRoute::NoRow => {
                            let sentence = match id {
                                Some(id) => format!("the KB records no item with id {id}"),
                                None => "the KB records no item with this id".to_string(),
                            };
                            format!(
                                r#"{} <span class="absent" data-absent="1">{}</span>"#,
                                esc(value),
                                esc(&sentence)
                            )
                        }
                        ItemRoute::NoName => format!(
                            r#"{} <span class="absent" data-absent="1">the KB records no name for this item</span>"#,
                            esc(value)
                        ),
                        ItemRoute::NoId => esc(value),
                    }
                };
                format!(r#"<td {attrs}>{shown}</td>"#)
            }
            Field::Absent { reason, .. } => format!(
                r#"<td class="absent" data-field="objective_target_name" data-absent="1">{}</td>"#,
                esc(reason)
            ),
        };
        let count_cell = obj_int_cell("objective_count", &obj.count);
        let text_cell = obj_str_cell("objective_row_text", &obj.text);
        let _ = write!(
            rows,
            "<tr>{kind_cell}{target_cell}{count_cell}{text_cell}</tr>"
        );
    }
    format!(
        r#"<table>
<thead><tr><th scope="col">Kind</th><th scope="col">Target</th><th scope="col">Count</th><th scope="col">Text</th></tr></thead>
<tbody>{rows}</tbody>
</table>"#
    )
}

/// The required-items list: the merge's claims joined with the model's
/// route probe — a link only where the item page exists.
fn required_items_section(model: &ReadModel, detail: &notthott_data::QuestDetail) -> String {
    let mut out = String::from("<h3>Required items</h3>");
    if detail.required_items.is_empty() {
        out.push_str(
            "<p class=\"absent\" data-absent=\"1\">the quest merge lists no required items for this quest</p>",
        );
        return out;
    }
    out.push_str("<table><tbody>");
    for reference in &detail.required_items {
        let text = reference
            .name
            .clone()
            .unwrap_or_else(|| format!("item {}", reference.id));
        let attrs = data_attrs(
            "required_item_name",
            &detail.merge_stamp,
            &detail.built_at.0,
            Tier::Kb,
            &text,
        );
        let id = reference.id;
        let shown = match reference.route {
            ItemRoute::Page => item_link(model, id, &text),
            ItemRoute::NoRow => format!(
                r#"{} <span class="absent" data-absent="1">the KB records no item with id {id}</span>"#,
                esc(&text)
            ),
            ItemRoute::NoName => format!(
                r#"{} <span class="absent" data-absent="1">the KB records no name for this item</span>"#,
                esc(&text)
            ),
            ItemRoute::NoId => esc(&text),
        };
        let _ = write!(out, "<tr><td {attrs}>{shown}</td></tr>");
    }
    out.push_str("</tbody></table>");
    let _ = model;
    out
}

/// The reputation list from the merge's ranked record.
fn reputation_section(detail: &notthott_data::QuestDetail) -> String {
    if detail.reputation.is_empty() {
        return "<p class=\"absent\" data-absent=\"1\">the quest merge lists no reputation for this quest</p>"
            .to_string();
    }
    let mut out = String::from(
        r#"<table>
<thead><tr><th scope="col">Faction</th><th scope="col">Reputation</th></tr></thead>
<tbody>"#,
    );
    for rep in &detail.reputation {
        let faction_attrs = data_attrs(
            "reputation_faction",
            &detail.merge_stamp,
            &detail.built_at.0,
            Tier::Kb,
            &rep.faction,
        );
        let value_raw = rep.value.to_string();
        let value_attrs = data_attrs(
            "reputation_value",
            &detail.merge_stamp,
            &detail.built_at.0,
            Tier::Kb,
            &value_raw,
        );
        let _ = write!(
            out,
            "<tr><td {faction_attrs}>{}</td><td {value_attrs}>{value_raw}</td></tr>",
            esc(&rep.faction)
        );
    }
    out.push_str("</tbody></table>");
    out
}

/// The chain: prerequisite and following quests, linked only where the
/// quest page exists.
fn chain_refs(
    model: &ReadModel,
    refs: &[notthott_data::QuestRef],
    detail: &notthott_data::QuestDetail,
    empty_sentence: &str,
) -> String {
    let _ = model;
    if refs.is_empty() {
        return format!(
            r#"<p class="absent" data-absent="1">{}</p>"#,
            esc(empty_sentence)
        );
    }
    let mut out = String::from("<table><tbody>");
    for reference in refs {
        let text = reference
            .name
            .clone()
            .unwrap_or_else(|| format!("quest {}", reference.id));
        let attrs = data_attrs(
            "chain_quest_name",
            &detail.merge_stamp,
            &detail.built_at.0,
            Tier::Kb,
            &text,
        );
        let id = reference.id;
        let shown = match reference.route {
            ItemRoute::Page => format!(r#"<a href="/quest/{id}/">{}</a>"#, esc(&text)),
            ItemRoute::NoRow => format!(
                r#"{} <span class="absent" data-absent="1">the KB names no quest with this id</span>"#,
                esc(&text)
            ),
            ItemRoute::NoName => format!(
                r#"{} <span class="absent" data-absent="1">the KB records no name for this quest</span>"#,
                esc(&text)
            ),
            ItemRoute::NoId => esc(&text),
        };
        let _ = write!(out, "<tr><td {attrs}>{shown}</td></tr>");
    }
    out.push_str("</tbody></table>");
    out
}

/// The rewards table: what the persisted store says the quest hands out
/// (`r_quest_rewards`, the KB's quest sources first and the pinned polestar
/// reward rows for what it never carried). It is a relation table — the
/// heading counts the rows the table has, and each item links our own page.
fn rewards_section(model: &ReadModel, rewards: &[notthott_data::QuestReward]) -> String {
    if rewards.is_empty() {
        return "<h3>Rewards</h3><p class=\"absent\" data-absent=\"1\">the KB records no reward rows for this quest</p>".to_string();
    }
    let mut rows: Vec<String> = Vec::new();
    for reward in rewards {
        let id = reward.item_id.answered().copied();
        let name_cell = match &reward.name {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let attrs = data_attrs("reward_item_name", stamp, &built_at.0, *tier, value);
                let shown = match reward.item_route {
                    ItemRoute::Page => {
                        let id = id.expect("a Page route implies an item id");
                        item_link(model, id, value)
                    }
                    ItemRoute::NoRow => format!(
                        r#"{} <span class="absent" data-absent="1">the KB records no item with id {}</span>"#,
                        esc(value),
                        id.unwrap_or_default()
                    ),
                    ItemRoute::NoName => format!(
                        r#"{} <span class="absent" data-absent="1">the KB records no name for this item</span>"#,
                        esc(value)
                    ),
                    ItemRoute::NoId => esc(value),
                };
                format!(r#"<td {attrs}>{shown}</td>"#)
            }
            Field::Absent { reason, .. } => match reward.item_route {
                ItemRoute::NoName => format!(
                    r#"<td class="absent" data-field="reward_item_name" data-absent="1">item {} — {}; the KB records no name for this item</td>"#,
                    id.unwrap_or_default(),
                    esc(reason)
                ),
                _ => format!(
                    r#"<td class="absent" data-field="reward_item_name" data-absent="1">{}</td>"#,
                    esc(reason)
                ),
            },
        };
        let effect_cell = match &reward.effect {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let attrs = data_attrs("reward_effect", stamp, &built_at.0, *tier, value);
                format!(r#"<td {attrs}>{}</td>"#, esc(value))
            }
            Field::Absent { reason, .. } => format!(
                r#"<td class="absent" data-field="reward_effect" data-absent="1">{}</td>"#,
                esc(reason)
            ),
        };
        rows.push(format!("<tr>{name_cell}{effect_cell}</tr>"));
    }
    relation_table_heading("h3", "Rewards", "rewards", &["Item", "Effect"], &rows)
}

/// The client record's provided-items list (the items the quest hands
/// over per the snapshot). Ids resolve to KB item names/links; an
/// unresolved one stays a named absence, never an invented name.
fn provided_items_section(model: &ReadModel, detail: &notthott_data::QuestDetail) -> String {
    let mut out = String::from("<h3>Provided items</h3>");
    let Some(stamp) = &detail.snapshot_stamp else {
        out.push_str(
            "<p class=\"absent\" data-absent=\"1\">the client record lists no provided items for this quest</p>",
        );
        return out;
    };
    if detail.provided_items.is_empty() {
        out.push_str(
            "<p class=\"absent\" data-absent=\"1\">the client record lists no provided items for this quest</p>",
        );
        return out;
    }
    out.push_str("<table><tbody>");
    for id in &detail.provided_items {
        let id = *id;
        let name = model.item_name(id).ok().flatten();
        let route = model
            .item_link_route(id)
            .unwrap_or(ItemRoute::NoRow);
        let text = name.clone().unwrap_or_else(|| format!("item {id}"));
        let attrs = data_attrs("provided_item_name", stamp, &detail.built_at.0, Tier::Snapshot, &text);
        let shown = match route {
            ItemRoute::Page => item_link(model, id, &text),
            ItemRoute::NoRow => format!(
                r#"{} <span class="absent" data-absent="1">the KB records no item with id {id}</span>"#,
                esc(&text)
            ),
            ItemRoute::NoName => format!(
                r#"{} <span class="absent" data-absent="1">the KB records no name for this item</span>"#,
                esc(&text)
            ),
            ItemRoute::NoId => esc(&text),
        };
        let _ = write!(out, "<tr><td {attrs}>{shown}</td></tr>");
    }
    out.push_str("</tbody></table>");
    out
}

/// One `/quest/<id>/` page (CAPABILITIES row 3): what starts the quest,
/// what it wants, what it pays. Every value carries source+age+tier; the
/// client record's snapshot values say `snapshot` and its pins; every
/// absence is a named sentence.
fn render_quest_page(
    model: &ReadModel,
    quest: &notthott_data::Quest,
    detail: Option<&notthott_data::QuestDetail>,
    objectives: &[notthott_data::QuestObjective],
    rewards: &[notthott_data::QuestReward],
    linker: &Linker,
    comments: &str,
) -> String {
    let title = quest
        .name
        .answered()
        .cloned()
        .unwrap_or_else(|| format!("Quest {}", quest.id));
    let no_detail = "the KB records no quest detail row for this quest";

    let mut identity = String::new();
    identity.push_str(&int_field_row(
        "Quest level",
        "quest_level",
        &quest.quest_level,
        |v| v.to_string(),
    ));
    identity.push_str(&int_field_row(
        "Required level",
        "required_level",
        &quest.required_level,
        |v| v.to_string(),
    ));
    identity.push_str(&field_row("Faction", "faction", &quest.faction));
    // D6: the quest's Zone row is the same `place_area_id` the zone page's
    // Quests table reads, resolved to the zone's name. An anchor back to
    // `/zone/<id>/` makes the two directions one column; a quest with no
    // zone page in this build prints the row's named absence instead of a
    // dead link. The visible name carries the quest row's own stamp: the
    // merge's UiMap id (or its area) is where the place came from.
    let place = model.quest_place(quest.id).unwrap_or_else(|e| {
        eprintln!("NOTTHOTT-SITE FAIL: {e}");
        std::process::exit(1);
    });
    let zone_field = match &place {
        Some((_, name)) => Field::Answered {
            value: name.clone(),
            stamp: quest.stamp.clone(),
            built_at: quest.built_at.clone(),
            tier: Tier::Kb,
        },
        None => quest.zone.clone(),
    };
    identity.push_str(&field_row_with("Zone", "zone", &zone_field, |value| {
        match &place {
            Some((area_id, _)) => {
                format!(r#"<a href="/zone/{area_id}/">{}</a>"#, esc(value))
            }
            None => esc(value),
        }
    }));
    identity.push_str(&item_mention_field_row(
        "Starts with",
        "start_npc",
        &quest.start_npc,
        model,
        linker,
    ));
    identity.push_str(&field_row(
        "Start location",
        "start_where",
        &quest.start_where,
    ));
    identity.push_str(&item_mention_field_row(
        "Ends with",
        "end_npc",
        &quest.end_npc,
        model,
        linker,
    ));
    identity.push_str(&field_row("End location", "end_where", &quest.end_where));

    let mut wants = String::new();
    let mut pays = String::new();
    let mut chain = String::new();
    let mut client = String::new();
    let mut notes = String::new();

    match detail {
        Some(d) => {
            wants.push_str("<table><tbody>");
            wants.push_str(&field_row(
                "Objective text",
                "objective_text",
                &d.objective_text,
            ));
            wants.push_str("</tbody></table>");
            wants.push_str("<h3>Objectives</h3>");
            wants.push_str(&objectives_table(model, linker, objectives));
            wants.push_str(&required_items_section(model, d));

            let mut core = String::new();
            core.push_str(&int_field_row(
                "Experience",
                "quest_xp",
                &d.xp,
                |v| v.to_string(),
            ));
            core.push_str(&int_field_row(
                "Repeatable",
                "repeatable",
                &d.repeatable,
                |v| if v == 0 { "no".to_string() } else { "yes".to_string() },
            ));
            pays.push_str(&format!("<table><tbody>{core}</tbody></table>"));
            pays.push_str(&reputation_section(d));
            pays.push_str(&rewards_section(model, rewards));

            chain.push_str("<h3>Requires first</h3>");
            chain.push_str(&chain_refs(
                model,
                &d.pre,
                d,
                "the quest merge lists no prerequisite quest for this quest",
            ));
            chain.push_str("<h3>Leads to</h3>");
            chain.push_str(&chain_refs(
                model,
                &d.next,
                d,
                "the quest merge lists no following quest for this quest",
            ));

            let mut rows = String::new();
            rows.push_str(&field_row("Description", "description", &d.description));
            rows.push_str(&field_row(
                "Completion text",
                "completion_text",
                &d.completion_text,
            ));
            rows.push_str(&int_field_row(
                "Quest flags",
                "flags",
                &d.flags,
                |v| v.to_string(),
            ));
            rows.push_str(&field_row(
                "Client build",
                "client_build",
                &d.client_build,
            ));
            client.push_str(&format!("<table><tbody>{rows}</tbody></table>"));
            client.push_str(&provided_items_section(model, d));

            if !d.merge_sources.is_empty() {
                notes.push_str(&format!(
                    "<p class=\"src-note\">Quest detail, objectives and chain: recorded by the quest merge from {} (quests.json sha256 {}).</p>",
                    esc(&d.merge_sources.join(", ")),
                    esc(model.quests_json_sha256())
                ));
            }
            if let Some(src) = &d.facts_source {
                notes.push_str(&format!(
                    "<p class=\"src-note\">Client record: {} — the dated client-cache snapshot; the client outranks the merge, and a displaced merge value is listed under Recorded disagreements.</p>",
                    esc(src)
                ));
            }
            if !d.stale.is_empty() {
                let mut stale = String::from("<h3>Recorded disagreements</h3><ul class=\"stale\">");
                for (key, value) in &d.stale {
                    let _ = write!(
                        stale,
                        "<li><strong>{}</strong>: {}</li>",
                        esc(key),
                        esc(value)
                    );
                }
                stale.push_str("</ul>");
                notes.push_str(&stale);
            }
        }
        None => {
            wants.push_str("<table><tbody>");
            wants.push_str(&absent_row("Objective text", "objective_text", no_detail));
            wants.push_str("</tbody></table>");
            wants.push_str("<h3>Objectives</h3>");
            wants.push_str(&objectives_table(model, linker, objectives));
            wants.push_str(
                "<h3>Required items</h3><p class=\"absent\" data-absent=\"1\">the quest merge lists no required items for this quest</p>",
            );

            let mut core = String::new();
            core.push_str(&absent_row("Experience", "quest_xp", no_detail));
            core.push_str(&absent_row("Repeatable", "repeatable", no_detail));
            pays.push_str(&format!("<table><tbody>{core}</tbody></table>"));
            pays.push_str(
                "<p class=\"absent\" data-absent=\"1\">the quest merge lists no reputation for this quest</p>",
            );
            pays.push_str(&rewards_section(model, rewards));

            chain.push_str(
                "<h3>Requires first</h3><p class=\"absent\" data-absent=\"1\">the quest merge lists no prerequisite quest for this quest</p>",
            );
            chain.push_str(
                "<h3>Leads to</h3><p class=\"absent\" data-absent=\"1\">the quest merge lists no following quest for this quest</p>",
            );

            let mut rows = String::new();
            rows.push_str(&absent_row("Description", "description", no_detail));
            rows.push_str(&absent_row("Completion text", "completion_text", no_detail));
            rows.push_str(&absent_row("Quest flags", "flags", no_detail));
            rows.push_str(&absent_row("Client build", "client_build", no_detail));
            client.push_str(&format!("<table><tbody>{rows}</tbody></table>"));
            client.push_str(
                "<h3>Provided items</h3><p class=\"absent\" data-absent=\"1\">the client record lists no provided items for this quest</p>",
            );
        }
    }

    // The body is the shell's `<main>`: the masthead (nav + the one
    // omnibar), the viewport meta, the tooltip/omnibar scripts and the
    // footer come from `design::shell`, so this template carries content
    // only.
    let main = format!(
        r#"<h1>{title}</h1>
<p>Quest {id}. Every number on this page names where it came from and when that source was built. Read model built at {built_at} (KB build {build}).</p>
{notes}
<h2>Identity</h2>
<table>
<tbody>
{identity}</tbody>
</table>
<h2>Wants</h2>
{wants}
<h2>Pays</h2>
{pays}
<h2>Chain</h2>
{chain}
<h2>Client record</h2>
{client}
{comments}
"#,
        title = esc(&title),
        id = quest.id,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
        comments = comments,
    );
    design::shell(&title, "", &main, model.built_at(), model.build(), "")
}

/// The search JS core, shared byte-for-byte by the landing page and the
/// /search/ shell. Three rules live here and nowhere else:
/// - MIN_TERM = 3 — the floor (seam §3 R8): a shorter term is refused
///   before matching. Not because it cannot match — the client is a
///   substring scan and a short term matches plenty — but because the
///   flood of partial hits is not useful. The refusal says that, never
///   a false mechanism claim.
/// - The rank — a name-match tier first (exact, then prefix, then a
///   substring mention, then an id-only hit), and within a tier the
///   documented order: shortest name first, then kind order, then id.
///   A NAME, never a score: two runs order identically because nothing is
///   measured, only counted. Exact/prefix name matches outrank substring
///   mentions for any query, so a zone with no quality colour to catch the
///   eye still surfaces at the top (t_15c87f1a).
/// - An all-digits term is an id: "17" finds item 17 even though no name
///   contains it.
/// - Matching is case-insensitive (t_166da9cd): the term is lowercased
///   once and compared against the lowercased name, so a visitor typing
///   "Liadrin" gets the same rows as "liadrin". A raw-term comparison
///   answers a capitalized name with a false absence — the lie class the
///   zero state exists to kill.
const SEARCH_CORE_HEAD: &str = r#"var KINDS = {item: 0, quest: 1, npc: 2, spell: 3, zone: 4};
var MIN_TERM = 3;
// One quality lookup, keyed by the client's OverallQualityID, generated from
// `site/render/src/quality.rs` — the only place a tier colour is chosen. An
// id the table does not define gets no class and therefore the default
// colour: a named absence, never a guessed quality.
"#;

const SEARCH_CORE_TAIL: &str = r#"
function nttQualityClass(e) {
  var q = e && e.quality;
  if (q === null || q === undefined || !Object.prototype.hasOwnProperty.call(QUALITY_CLASS, q)) return '';
  return QUALITY_CLASS[q];
}
// An id outside the table's eight — or a row with no quality at all — is the
// named absence: default colour, and a marker the gates can grep.
function nttQualityState(e) {
  var q = e && e.quality;
  if (q === null || q === undefined) return 'absent';
  if (!Object.prototype.hasOwnProperty.call(QUALITY_CLASS, q)) return 'unmapped';
  return '';
}
function nttEsc(s) {
  return s.replace(/[&<>"']/g, function (c) {
    return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];
  });
}
// Name-match tier (exact>prefix>substring>id) then (length,kind,id);
// query-relative, so name matches lead for ANY query (t_15c87f1a).
function nttMatchTier(name, q) {
  var n = name.toLowerCase(), i = n.indexOf(q);
  return n === q ? 0 : i === 0 ? 1 : i > 0 ? 2 : 3;
}
function nttRank(a, b, q) {
  return (nttMatchTier(a.name, q) - nttMatchTier(b.name, q)) ||
         (a.name.length - b.name.length) ||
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
  out.sort(function(a,b){return nttRank(a,b,q);});
  return out;
}
// The matched span carries the row's generated tier class (QUALITY_CLASS
// comes from quality.rs): a bare <mark> is at the mercy of a page-scoped
// colour rule, which is the accent blue that shipped on the night surface.
function nttMark(name, t, q) {
  var i = t ? name.toLowerCase().indexOf(t.toLowerCase()) : -1;
  if (i < 0) return nttEsc(name);
  var cls = q ? ' class="' + q + '"' : '';
  return nttEsc(name.slice(0, i)) + '<mark' + cls + '>' + nttEsc(name.slice(i, i + t.length)) +
         '</mark>' + nttEsc(name.slice(i + t.length));
}
function nttRow(e, t) {
  var tag = '<span class="kind">' + e.kind + '</span>';
  var q = nttQualityClass(e);
  // The name carries the colour; the id and kind stay neutral so a row is
  // readable at a glance. No quality (or an unknown id) is the default
  // colour, and the absent marker makes the named absence greppable.
  var nameClass = 'name' + (q ? ' ' + q : '');
  var state = nttQualityState(e);
  var absent = state ? ' data-quality="' + state + '"' : '';
  var meta = window.NTT_META || {};
  var bits = [e.name, 'id ' + e.id, e.kind];
  if (e.quality !== null && e.quality !== undefined) bits.push('quality ' + e.quality);
  if (meta.built_at) bits.push('read model built ' + meta.built_at + (meta.build ? ' (KB ' + meta.build + ')' : ''));
  var body = '<span class="id">' + e.id + '</span>' +
    '<span class="' + nameClass + '">' + nttMark(e.name, t, q) + '</span>';
  return '<a href="' + e.url + '"' + absent + ' data-tip="' + nttEsc(bits.join('\n')) + '">' + tag + body + '</a>';
}
function nttWatch(fetchUrl, onLoad, onFail) {
  var note = document.getElementById('index-note');
  return fetch(fetchUrl).then(function (r) {
    if (!r.ok) throw new Error(r.status);
    return r.json();
  }).then(onLoad).catch(function () {
    // A sandboxed pane kills fetch() silently. The degradation is VISIBLE:
    // the page says exactly what it is searching instead. A page that
    // fetched an asset it can name passes onFail and owns the sentence.
    if (onFail) { onFail(); return; }
    note.hidden = false;
    note.textContent = 'The full search index did not load in this pane — showing ' +
      'the first ' + INDEX.top.length + ' of ' + INDEX.total + ' named rows only.';
  });
}
"#;

/// The shared search script: the fixed head and tail with the quality map
/// spliced in between them, so the script's id map cannot drift from the
/// table the item card and the stylesheet read. It ships as ONE external
/// asset (/js/search-core.js) that the landing and the `/search/` shell
/// both link — the same bytes inline on both pages was the shared >4 KB
/// span the size gate refused (t_dc09d6e8).
fn search_core() -> &'static str {
    static CORE: std::sync::OnceLock<String> = std::sync::OnceLock::new();
    CORE.get_or_init(|| {
        format!(
            "{}{}{}",
            SEARCH_CORE_HEAD,
            quality::js_class_map(),
            SEARCH_CORE_TAIL
        )
    })
}

/// The NPC page (CAPABILITIES row 4): who is this, where does it stand,
/// what does it drop, what does it sell, and which quests name it. Every
/// cell carries the row's own stamp — the roster/spawn/drop rows the
/// overlay's (server tier), the vendor rows the snapshot's — so the page
/// answers "where from, how old" per value, never per page.
/// A usize with thousands separators, for the scope note's counts.
fn comma(n: usize) -> String {
    let digits = n.to_string();
    let mut out = String::with_capacity(digits.len() + digits.len() / 3);
    for (index, ch) in digits.chars().rev().enumerate() {
        if index > 0 && index % 3 == 0 {
            out.push(',');
        }
        out.push(ch);
    }
    out.chars().rev().collect()
}

/// The absence wording for an overlay-sourced identity field. A world-DB-only
/// npc is not in the polestar overlay at all, so the overlay cannot be the
/// thing that "records no" the field — the page names the source that was
/// searched (the overlay has no roster row) instead of blaming it for a
/// row it never carried. Overlay rows keep the importer's sentence.
fn overlay_reason(npc: &notthott_data::Npc, field: &str, reason: &str) -> String {
    let world_only = npc
        .world_db
        .as_ref()
        .map(|w| w.world_db_only)
        .unwrap_or(false);
    if world_only {
        format!(
            "not in the polestar overlay (world DB only), so the overlay has no \
             {field} row for this npc"
        )
    } else {
        reason.to_string()
    }
}

fn render_npc_page(
    model: &ReadModel,
    npc: &notthott_data::Npc,
    spawns: &[notthott_data::NpcSpawn],
    drops: &[notthott_data::NpcDrop],
    vendor: &[notthott_data::NpcVendorEntry],
    quests: &[(i64, String, bool, bool)],
    shared_name: bool,
) -> String {
    let overlay_name = npc.name.answered().cloned();
    let world_db_name = npc
        .world_db
        .as_ref()
        .filter(|w| w.in_overlay)
        .and_then(|w| w.world_db_name.clone());
    // The roster name is the page's name; when the roster carries no
    // usable name ("Unknown"/empty) the world DB's name is the title, and
    // the Name row still shows the roster value with the world DB's name
    // beside it. Neither invents a name.
    let title = overlay_name
        .clone()
        .filter(|name| !name.is_empty() && name != "Unknown")
        .or(world_db_name.clone())
        .unwrap_or_else(|| format!("NPC {}", npc.id));
    let page_built_at = model.built_at();

    // The receipt for one server-tier overlay cell (the roster/spawn/drop
    // family) and one snapshot-tier vendor cell.
    let overlay_receipt = |claim: String| {
        let page = format!("/npc/{}/#{}", npc.id, design::claim_anchor(&claim));
        design::receipt(&design::Receipt {
            verb: design::verb_for_tier(Tier::Server),
            built_at: &npc.built_at.0,
            page_built_at,
            source: "",
            claim: Some(&claim),
            capability: "npcs",
            page: Some(&page),
            full: false,
            age: None,
        })
    };
    let snapshot_receipt = |built_at: &str, claim: String| {
        let page = format!("/npc/{}/#{}", npc.id, design::claim_anchor(&claim));
        design::receipt(&design::Receipt {
            verb: design::verb_for_tier(Tier::Snapshot),
            built_at,
            page_built_at,
            source: "",
            claim: Some(&claim),
            capability: "npcs",
            page: Some(&page),
            full: false,
            age: None,
        })
    };

    // One provenance-stamped cell for an overlay-family field.
    let overlay_cell = |field_name: &str, shown: &str, raw: &str, stamp: &Stamp, built_at: &str| {
        let attrs = data_attrs(field_name, stamp, built_at, Tier::Server, raw);
        format!(r#"<td {attrs}>{}</td>"#, esc(shown))
    };
    let absent_cell = |field_name: &str, reason: &str| {
        format!(
            r#"<td class="absent" data-field="{field_name}" data-absent="1">{}</td>"#,
            esc(reason)
        )
    };

    // The claim and its on-page anchor for one identity field. The receipt
    // emits the anchor id itself (`design::receipt`), so the "Prove it" link
    // can never dangle — the same shape `item_field_row` uses.
    let identity_claim = |field_name: &str| {
        let claim = format!("npc/{}/{}", npc.id, field_name);
        let page = format!("/npc/{}/#{}", npc.id, design::claim_anchor(&claim));
        (claim, page)
    };

    let mut identity = String::new();
    match &npc.name {
        Field::Absent { reason, .. } => {
            let reason = npc.name_absent.as_deref().unwrap_or(reason);
            identity.push_str(&format!(
                r#"<tr id="claim-npc_name"><th scope="row">Name</th><td class="absent" data-field="npc_name" data-absent="1">{}</td></tr>"#,
                esc(reason)
            ));
        }
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs("npc_name", stamp, &built_at.0, *tier, value);
            let (claim, page) = identity_claim("npc_name");
            let mut cell =
                npc_claim_cell(value, stamp, &built_at.0, *tier, &claim, &page, page_built_at);
            if let Some(world) = &npc.world_db {
                if world.in_overlay && !world.name_matches_overlay {
                    if let Some(db_name) = &world.world_db_name {
                        if db_name != value {
                            cell.push_str(&format!(
                                " <span class=\"smallprint\">the world DB calls this {}</span>",
                                esc(db_name)
                            ));
                        }
                    }
                }
            }
            identity.push_str(&format!(
                r#"<tr id="claim-npc_name"><th scope="row">Name</th><td {attrs}>{cell}</td></tr>"#
            ));
        }
    }
    match &npc.subname {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let attrs = data_attrs("npc_subname", stamp, &built_at.0, *tier, value);
            let (claim, page) = identity_claim("npc_subname");
            identity.push_str(&format!(
                r#"<tr id="claim-npc_subname"><th scope="row">Title</th><td {attrs}>{}</td></tr>"#,
                npc_claim_cell(value, stamp, &built_at.0, *tier, &claim, &page, page_built_at)
            ));
        }
        Field::Absent { reason, .. } => identity.push_str(&format!(
            r#"<tr id="claim-npc_subname"><th scope="row">Title</th><td class="absent" data-field="npc_subname" data-absent="1">{}</td></tr>"#,
            esc(&overlay_reason(npc, "subname", reason))
        )),
    }
    match (&npc.level_min, &npc.level_max) {
        (
            Field::Answered {
                value: min,
                stamp,
                built_at,
                tier,
            },
            Field::Answered {
                value: max,
                stamp: stamp2,
                built_at: built_at2,
                tier: tier2,
            },
        ) => {
            let shown = if min == max {
                min.to_string()
            } else {
                format!("{min}\u{2013}{max}")
            };
            let attrs = data_attrs("npc_level", stamp, &built_at.0, *tier, &shown);
            let _ = (stamp2, built_at2, tier2);
            let (claim, page) = identity_claim("npc_level");
            identity.push_str(&format!(
                r#"<tr id="claim-npc_level"><th scope="row">Level</th><td {attrs}>{}</td></tr>"#,
                npc_claim_cell(&shown, stamp, &built_at.0, *tier, &claim, &page, page_built_at)
            ));
        }
        _ => identity.push_str(&format!(
            r#"<tr id="claim-npc_level"><th scope="row">Level</th><td class="absent" data-field="npc_level" data-absent="1">{}</td></tr>"#,
            esc(&overlay_reason(
                npc,
                "level band",
                "the overlay dataset records no level band for this npc",
            ))
        )),
    }
    match &npc.rank {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let shown = value.to_string();
            let attrs = data_attrs("npc_rank", stamp, &built_at.0, *tier, &shown);
            let (claim, page) = identity_claim("npc_rank");
            identity.push_str(&format!(
                r#"<tr id="claim-npc_rank"><th scope="row">Rank</th><td {attrs}>{}</td></tr>"#,
                npc_claim_cell(&shown, stamp, &built_at.0, *tier, &claim, &page, page_built_at)
            ));
        }
        Field::Absent { reason, .. } => identity.push_str(&format!(
            r#"<tr id="claim-npc_rank"><th scope="row">Rank</th><td class="absent" data-field="npc_rank" data-absent="1">{}</td></tr>"#,
            esc(&overlay_reason(npc, "rank", reason))
        )),
    }
    for (label, field_name, field) in [
        ("Zone", "zone", &npc.zone),
        ("Faction", "faction", &npc.faction),
    ] {
        match field {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let attrs = data_attrs(field_name, stamp, &built_at.0, *tier, value);
                let (claim, page) = identity_claim(field_name);
                identity.push_str(&format!(
                    r#"<tr id="claim-{field_name}"><th scope="row">{label}</th><td {attrs}>{}</td></tr>"#,
                    npc_claim_cell(value, stamp, &built_at.0, *tier, &claim, &page, page_built_at)
                ));
            }
            Field::Absent { reason, .. } => identity.push_str(&format!(
                r#"<tr id="claim-{field_name}"><th scope="row">{label}</th><td class="absent" data-field="{field_name}" data-absent="1">{}</td></tr>"#,
                esc(reason)
            )),
        }
    }
    match &npc.faction_template {
        Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } => {
            let shown = value.to_string();
            let attrs = data_attrs(
                "npc_faction_template",
                stamp,
                &built_at.0,
                *tier,
                &shown,
            );
            let (claim, page) = identity_claim("npc_faction_template");
            identity.push_str(&format!(
                r#"<tr id="claim-npc_faction_template"><th scope="row">Faction template</th><td {attrs}>{}</td></tr>"#,
                npc_claim_cell(&shown, stamp, &built_at.0, *tier, &claim, &page, page_built_at)
            ));
        }
        Field::Absent { reason, .. } => identity.push_str(&format!(
            r#"<tr id="claim-npc_faction_template"><th scope="row">Faction template</th><td class="absent" data-field="npc_faction_template" data-absent="1">{}</td></tr>"#,
            esc(&overlay_reason(npc, "faction_template", reason))
        )),
    }

    // Spawns: where the dataset says this npc stands. Each cell carries
    // the spawn row's own stamp; an npc with no spawn rows says so.
    let mut spawns_html = String::new();
    if spawns.is_empty() {
        let reason = npc.spawn_absent.as_deref()
            .unwrap_or("the overlay dataset records no spawn points for this npc");
        spawns_html.push_str(&format!(
            "<p class=\"absent\" data-absent=\"1\">{}</p>",
            esc(reason)
        ));
    } else {
        let mut table = String::from(
            "<table><thead><tr><th scope=\"col\">#</th><th scope=\"col\">Map</th><th scope=\"col\">X</th><th scope=\"col\">Y</th><th scope=\"col\">Z</th><th scope=\"col\">Receipt</th></tr></thead><tbody>",
        );
        for spawn in spawns {
            let stamp = &spawn.stamp;
            let built = &spawn.built_at.0;
            let cell = |field: &str, shown: String, raw: Option<String>, reason: Option<&String>| {
                match reason {
                    Some(reason) => absent_cell(field, reason),
                    None => overlay_cell(field, &shown, &raw.unwrap_or_else(|| shown.clone()), stamp, built),
                }
            };
            let axis = |field: &str, f: &Field<f64>| match f {
                Field::Answered { value, .. } => {
                    cell(field, format!("{value:.1}"), Some(format!("{value}")), None)
                }
                Field::Absent { reason, .. } => absent_cell(field, reason),
            };
            let map_cell = match (&spawn.map, &spawn.built_at) {
                (Field::Answered { value, .. }, _) => {
                    cell("spawn_map", value.to_string(), Some(value.to_string()), None)
                }
                (Field::Absent { reason, .. }, _) => absent_cell("spawn_map", reason),
            };
            let x_cell = axis("spawn_x", &spawn.x);
            let y_cell = axis("spawn_y", &spawn.y);
            let z_cell = axis("spawn_z", &spawn.z);
            let claim = format!(
                "npc/{}/spawn_{}_{}",
                npc.id,
                spawn.map.answered().map(|m| m.to_string()).unwrap_or_else(|| "?".to_string()),
                spawn.ordinal
            );
            table.push_str(&format!(
                "<tr><td>{}</td>{map_cell}{x_cell}{y_cell}{z_cell}<td>{}</td></tr>",
                spawn.ordinal,
                overlay_receipt(claim),
            ));
        }
        table.push_str("</tbody></table>");
        spawns_html.push_str(&table_wrap("Spawn points", &table));
    }

    // Drops: the whole npc kind of the dataset's item_source — the
    // reverse of the item page's quest-only scope, and the page says so.
    // It is a relation table (Wowhead's `Drops` tab): the heading counts
    // its rows, each row links our own item page, and an npc the dataset
    // gives no drop is a named absence rather than an empty table.
    let drops_html = if drops.is_empty() {
        let reason = npc.drop_absent.as_deref()
            .unwrap_or("the overlay dataset records no drops for this npc");
        format!(
            "<h2>Drops</h2><p class=\"absent\" data-absent=\"1\">{}</p>",
            esc(reason)
        )
    } else {
        let mut rows: Vec<String> = Vec::new();
        for drop in drops {
            let item_name = model.item_name(drop.item_id).ok().flatten();
            let item_cell = match (&drop.item_route, item_name) {
                (ItemRoute::Page, Some(name)) => {
                    format!(r#"<td>{}</td>"#, item_link(model, drop.item_id, &name))
                }
                (_, Some(name)) => format!(r#"<td>{}</td>"#, esc(&name)),
                (_, None) => format!(
                    r#"<td class="absent" data-field="drop_item" data-absent="1">item {} is not a named row of the KB</td>"#,
                    drop.item_id
                ),
            };
            let chance_cell = match &drop.chance {
                Field::Answered { value, .. } => overlay_cell(
                    "drop_chance",
                    &chance_text(*value),
                    &format!("{value}"),
                    &drop.stamp,
                    &drop.built_at.0,
                ),
                Field::Absent { reason, .. } => absent_cell("drop_chance", reason),
            };
            let claim = format!("npc/{}/drop_item_{}", npc.id, drop.item_id);
            rows.push(format!(
                "<tr>{item_cell}{chance_cell}<td>{}</td></tr>",
                overlay_receipt(claim)
            ));
        }
        relation_table("Drops", "drops", &["Item", "Chance", "Receipt"], &rows)
    };

    // Vendor stock: the EG Link snapshot. Prices are per standing; the
    // entry's barter, cost-item and limited-stock forms render in their
    // own columns. A standing with no recorded price is not printed as
    // 0c — it is simply not a price the snapshot carries.
    let money = |copper: i64| -> String {
        let (g, s, c) = (copper / 10_000, (copper % 10_000) / 100, copper % 100);
        let mut out = String::new();
        if g > 0 {
            out.push_str(&format!("{g}g "));
        }
        if s > 0 || (g > 0 && c > 0) {
            out.push_str(&format!("{s}s "));
        }
        if c > 0 || out.is_empty() {
            out.push_str(&format!("{c}c"));
        }
        out.trim_end().to_string()
    };
    let standing_name = |standing: i64| -> String {
        match standing {
            4 => "Neutral".to_string(),
            5 => "Friendly".to_string(),
            6 => "Honored".to_string(),
            7 => "Revered".to_string(),
            8 => "Exalted".to_string(),
            other => format!("standing {other}"),
        }
    };
    let mut vendor_html = String::new();
    if vendor.is_empty() {
        let reason = npc.vendor_absent.as_deref()
            .unwrap_or("the vendor snapshot records no stock for this npc");
        vendor_html.push_str(&format!(
            "<h2>Sells</h2><p class=\"absent\" data-absent=\"1\">{}</p>",
            esc(reason)
        ));
    } else {
        // The phone-vs-desktop wrapping split, on the table's own two
        // groups: `overflow-wrap: anywhere` on the tbody lets a cell's
        // unbreakable token break, so the five columns fit a 366px phone
        // (their min-content sum was 378px — a 12px sideways scroll inside
        // `.table-wrap`); `white-space: nowrap` on the head row keeps
        // "Stack"/"Receipt" on one line, because the header is the shortest
        // max-content in its column and auto layout would otherwise squeeze
        // it to the widest cell token.
        let mut table = String::from(
            "<table><thead><tr style=\"white-space:nowrap\"><th scope=\"col\">Item</th><th scope=\"col\">Stack</th><th scope=\"col\">Price</th><th scope=\"col\">Special</th><th scope=\"col\">Receipt</th></tr></thead><tbody style=\"overflow-wrap:anywhere\">",
        );
        for entry in vendor {
            let item_name = model.item_name(entry.item_id).ok().flatten();
            let item_cell = match (&entry.item_route, item_name) {
                (ItemRoute::Page, Some(name)) => {
                    format!(r#"<td>{}</td>"#, item_link(model, entry.item_id, &name))
                }
                (_, Some(name)) => format!(r#"<td>{}</td>"#, esc(&name)),
                (_, None) => format!(
                    r#"<td class="absent" data-field="vendor_item" data-absent="1">item {} is not a named row of the KB</td>"#,
                    entry.item_id
                ),
            };
            let stack_cell = match &entry.stack {
                Field::Answered { value, stamp, built_at, tier } => {
                    let attrs = data_attrs(
                        "vendor_stack",
                        stamp,
                        &built_at.0,
                        *tier,
                        &value.to_string(),
                    );
                    format!(r#"<td {attrs}>{}</td>"#, value)
                }
                Field::Absent { reason, .. } => absent_cell("vendor_stack", reason),
            };
            let price_cell = if entry.prices.is_empty() {
                absent_cell(
                    "vendor_cost",
                    "the vendor snapshot records no copper price for this entry — it is a barter or cost-item trade, not 0c",
                )
            } else {
                let shown = entry
                    .prices
                    .iter()
                    .map(|price| {
                        format!(
                            "{} {}",
                            standing_name(price.standing),
                            money(price.copper)
                        )
                    })
                    .collect::<Vec<_>>()
                    .join(" · ");
                let raw = entry
                    .prices
                    .iter()
                    .map(|price| format!("{}={}", price.standing, price.copper))
                    .collect::<Vec<_>>()
                    .join(";");
                let attrs = data_attrs(
                    "vendor_cost",
                    &entry.stamp,
                    &entry.built_at.0,
                    Tier::Snapshot,
                    &raw,
                );
                format!("<td {attrs}>{}</td>", esc(&shown))
            };
            let mut specials: Vec<String> = Vec::new();
            let mut special_html: Vec<String> = Vec::new();
            if !entry.bartered.is_empty() {
                // bartered is the snapshot's rank -> standing -> amount
                // form (EG DATASETS.md: bartered[rank][standing], rank "?"
                // when the game would not say it). The outer key is the
                // rank, not a standing and not an item, so the label says
                // rank; a "?" key stays "?" rather than becoming a number.
                let trades = entry
                    .bartered
                    .iter()
                    .map(|trade| {
                        let rank = if trade.key == "?" || trade.key.parse::<i64>().is_err() {
                            "?"
                        } else {
                            trade.key.as_str()
                        };
                        format!("rank {rank} → {} {}", standing_name(trade.standing), trade.amount)
                    })
                    .collect::<Vec<_>>()
                    .join("; ");
                specials.push(format!("bartered: {trades}"));
                special_html.push(format!("bartered: {trades}"));
            }
            if !entry.cost_items.is_empty() {
                // Resolve item trades to the KB name and link it when the
                // item has a page; print the source's currency name when
                // it recorded one (Honor Points), never a bare currency id
                // the player cannot interpret. The data attribute keeps
                // the plain form; the cell shows the links.
                let mut costs = String::new();
                let mut cost_html = String::new();
                for (index, cost) in entry.cost_items.iter().enumerate() {
                    if index > 0 {
                        costs.push_str(", ");
                        cost_html.push_str(", ");
                    }
                    let mut parts = Vec::new();
                    let mut parts_html = Vec::new();
                    if let Some(item_id) = cost.item_id {
                        let name = model.item_name(item_id).ok().flatten();
                        let link = model.item_link_route(item_id).ok();
                        match (name, link) {
                            (Some(name), Some(notthott_data::ItemRoute::Page)) => {
                                parts.push(format!("{name} (id {item_id})"));
                                parts_html.push(format!(
                                    "{} (id {item_id})",
                                    item_link(model, item_id, &name)
                                ));
                            }
                            // No page to link to, or no KB name: the cell
                            // still prints what it knows. Only the linked
                            // branch used to reach `parts_html`, so these
                            // rows rendered "15×" with the name dropped
                            // (t_d376bd8b D2).
                            (Some(name), _) => {
                                parts.push(format!("{name} (id {item_id})"));
                                parts_html.push(format!(
                                    "{} (id {item_id})",
                                    esc(&name)
                                ));
                            }
                            (None, _) => {
                                parts.push(format!("item {item_id}"));
                                parts_html.push(format!("item {item_id}"));
                            }
                        }
                    }
                    if let Some(currency_id) = cost.currency_id {
                        let name = cost
                            .name
                            .clone()
                            .or_else(|| model.item_name(currency_id).ok().flatten());
                        match name {
                            Some(name) => {
                                parts.push(format!("{name} (currency {currency_id})"));
                                parts_html.push(format!(
                                    "{} (currency {currency_id})",
                                    esc(&name)
                                ));
                            }
                            None => {
                                parts.push(format!("currency {currency_id}"));
                                parts_html.push(format!("currency {currency_id}"));
                            }
                        }
                    }
                    if parts.is_empty() {
                        parts.push("?".to_string());
                        parts_html.push("?".to_string());
                    }
                    costs.push_str(&format!("{}×{}", cost.amount, parts.join(" + ")));
                    cost_html.push_str(&format!(
                        "{}×{}",
                        cost.amount,
                        parts_html.join(" + ")
                    ));
                }
                specials.push(format!("costItems: {costs}"));
                special_html.push(format!("costItems: {cost_html}"));
            }
            if matches!(entry.limited.answered(), Some(true)) || entry.stock_max.answered().is_some() {
                let max = entry
                    .stock_max
                    .answered()
                    .map(|value| value.to_string())
                    .unwrap_or_else(|| "?".to_string());
                specials.push(format!("limited (stockMax {max})"));
                // The plain string and the rendered variant must move
                // together: `shown` is what the player reads, and a push
                // into `specials` alone shipped an empty "Special" cell
                // while data-value carried the answer (t_d376bd8b D1).
                special_html.push(format!("limited (stockMax {max})"));
            }
            let special_cell = if specials.is_empty() {
                absent_cell(
                    "vendor_special",
                    "the vendor snapshot records no barter, cost-item or limited-stock form for this entry",
                )
            } else {
                let shown = special_html.join("; ");
                let raw = specials.join("|");
                let attrs = data_attrs(
                    "vendor_special",
                    &entry.stamp,
                    &entry.built_at.0,
                    Tier::Snapshot,
                    &raw,
                );
                // `special_html` is assembled from already-escaped pieces
                // (each KB/currency name goes through `esc` at its push
                // site), and the linked cost item is real markup. Escaping
                // the joined string printed a literal `&lt;a href=…&gt;` in
                // the cell, so the link never reached the player even on
                // the branch that was supposed to carry it (t_d376bd8b D2).
                format!("<td {attrs}>{shown}</td>")
            };
            let claim = format!("npc/{}/vendor_item_{}", npc.id, entry.item_id);
            table.push_str(&format!(
                "<tr>{item_cell}{stack_cell}{price_cell}{special_cell}<td>{}</td></tr>",
                snapshot_receipt(&entry.built_at.0, claim)
            ));
        }
        table.push_str("</tbody></table>");
        // The Wowhead label for this relation is `Sells`; the columns stay
        // this page's (the snapshot also carries stack, per-standing price,
        // barter/cost-item forms and a per-row receipt), and the heading's
        // count is the row count the table actually has.
        vendor_html.push_str(&relation_section(
            "h2",
            "Sells",
            "sells",
            &table_wrap(&format!("Sells ({})", vendor.len()), &table),
            vendor.len(),
        ));
        vendor_html.push_str("<p class=\"src-note\">Prices are per standing; the snapshot records only the standings it observed. A standing with no recorded price is not printed as 0c — it is simply not a price this entry carries.</p>");
        vendor_html.push_str("<p class=\"src-note\">Barter is the snapshot's bartered[rank][standing] form (EG DATASETS.md): the key is the rank, and \"?\" means the game would not say the rank. Cost items are non-copper trades — an item trade, a currency trade, or both; item trades resolve to the KB name and link to its page, and the source's currency name is printed when it recorded one.</p>");
    }

    // Quests: the name-match join's answer, always stated as a join, and
    // split the way Wowhead's NPC page splits it — `Starts` and `Ends` are
    // two relations, so a quest that both starts and ends here appears in
    // both tables. Each is a relation table with its own row count; an npc
    // the join names no quest for keeps the named absence, never an empty
    // box.
    let quests_html = if quests.is_empty() {
        "<h2>Quests</h2><p class=\"absent\" data-absent=\"1\">no quest in the KB names this npc as its start or end</p>".to_string()
    } else {
        let mut starts: Vec<String> = Vec::new();
        let mut ends: Vec<String> = Vec::new();
        for (id, name, starts_here, ends_here) in quests {
            let row = format!(
                r#"<tr><td><a href="/quest/{id}/">{name}</a></td></tr>"#,
                id = id,
                name = esc(name)
            );
            if *starts_here {
                starts.push(row.clone());
            }
            if *ends_here {
                ends.push(row);
            }
        }
        let mut out = relation_table("Starts", "start-quests", &["Quest"], &starts);
        out.push_str(&relation_table("Ends", "end-quests", &["Quest"], &ends));
        out
    };
    let shared_note = if shared_name {
        "<p class=\"src-note\">Several NPCs share this name. The quest list below joins on the name, so it may name quests that belong to a different NPC with the same name; the spawn, drop and vendor rows are this id's own.</p>"
    } else {
        ""
    };

    let mut notes = String::new();
    let scope_note = match (
        model.meta_string("npc_drops_rows").and_then(|v| v.parse::<usize>().ok()),
        model.meta_string("npc_drops_npcs").and_then(|v| v.parse::<usize>().ok()),
        model.meta_string("npc_drops_with_chance").and_then(|v| v.parse::<usize>().ok()),
        model.meta_string("npc_drops_without_chance").and_then(|v| v.parse::<usize>().ok()),
    ) {
        (Some(rows), Some(npcs), Some(with), Some(without)) => format!(
            "Drops are the overlay dataset's whole npc kind for this creature — \
             not the full loot template, and not the item page's quest-only \
             scope. Across the dataset: {} npc-kind drop rows for {} NPCs — \
             {} with a chance and {} without; a row without chance is not 0. \
             The brief's quest-flagged count (1,067 of 1,422) is not sourced \
             here: the data file carries no quest flag and the world DB's \
             quests table has 0 rows.",
            comma(rows),
            comma(npcs),
            comma(with),
            comma(without)
        ),
        _ => "Drops are the overlay dataset's whole npc kind for this creature — \
             not the full loot template and not the item page's quest-only scope."
            .to_string(),
    };
    notes.push_str(&format!("<p class=\"src-note\">{scope_note}</p>"));
    notes.push_str(shared_note);

    // The world DB's own row, when the dataset carries one. It is a
    // different fact from the overlay roster (classification, creature
    // type/family and display ids describe the world DB's creature row);
    // the page shows it instead of letting one stand in for the other.
    let world_db_html = match &npc.world_db {
        Some(world) if world.present => {
            let opt = |value: Option<i64>| match value {
                Some(value) => value.to_string(),
                None => "not recorded".to_string(),
            };
            let ids = if world.display_ids.is_empty() {
                "none".to_string()
            } else {
                world
                    .display_ids
                    .iter()
                    .map(|id| id.to_string())
                    .collect::<Vec<_>>()
                    .join(", ")
            };
            let name_row = if world.in_overlay && !world.name_matches_overlay {
                let name = world.world_db_name.as_deref().unwrap_or("");
                format!(
                    "<tr><th scope=\"row\">World DB name</th><td>{}</td></tr>",
                    esc(name)
                )
            } else {
                String::new()
            };
            let source_row = format!(
                "<tr><th scope=\"row\">Source</th><td>wow_forever.db/npcs/{npc_id}</td></tr>",
                npc_id = npc.id
            );
            let table = format!(
                r#"<table>
<tbody>
{source_row}
<tr><th scope="row">Classification</th><td>{}</td></tr>
<tr><th scope="row">Creature type</th><td>{}</td></tr>
<tr><th scope="row">Creature family</th><td>{}</td></tr>
<tr><th scope="row">Display ids</th><td>{ids}</td></tr>
<tr><th scope="row">In the polestar overlay</th><td>{}</td></tr>
<tr><th scope="row">World DB only</th><td>{}</td></tr>
<tr><th scope="row">Name matches the overlay</th><td>{}</td></tr>
{name_row}
</tbody>
</table>"#,
                opt(world.classification),
                opt(world.creature_type),
                opt(world.creature_family),
                if world.in_overlay { "yes" } else { "no" },
                if world.world_db_only { "yes" } else { "no" },
                if world.name_matches_overlay { "yes" } else { "no" },
            );
            format!(
                "<h2>World DB row</h2>\n{}",
                table_wrap("World DB row", &table)
            )
        }
        _ => String::new(),
    };

    // The item page's tail: a `.prose` body inside the shared shell, which
    // is what gives the page its measure, its viewport meta, its masthead
    // nav, its skip link and its footer build stamp. `nav=""` is what the
    // item page passes — no nav entry is "current" for a data page.
    let identity_html = table_wrap(
        "Identity",
        // `overflow-wrap: anywhere` on the table, inherited by every cell:
        // the source clause's 64-char sha256 and a single-token npc name
        // have no break point, so the identity table's min-content was 524px
        // inside a 366px container on a 390px phone — the rows clipped and
        // scrolled sideways while the document itself stayed 390 (t_d376bd8b
        // D3/D4). `design.css` is untouched; the rule belongs to this table
        // because the item page's identity rows carry no long sha in a cell.
        &format!(
            "<table style=\"overflow-wrap:anywhere\">\n<tbody>\n{identity}</tbody>\n</table>"
        ),
    );
    // The model: the shared render component, keyed by this NPC's entity id.
    // A warm cache gives the baked PNG; no bake gives the component's named
    // absence — a sentence, never a placeholder image and never a broken
    // `<img>`. The wrapper is page-local framing only: `design.css` is a
    // shared surface this card does not own.
    let render_html = format!(
        r#"<div class="npc-render" style="margin:1.25rem 0;text-align:center">{}</div>"#,
        renders::figure(renders::Kind::Npc, &npc.id.to_string(), &title)
    );
    let main = format!(
        r#"<div class="prose">
<h1 style="overflow-wrap:anywhere">{title}</h1>
<p>NPC {id}. Every number on this page names where it came from and when that source was built. Read model built at {built_at} (KB build {build}).</p>
{render}
{notes}
<h2>Identity</h2>
{identity_html}
{world_db_html}
<h2>Spawns</h2>
{spawns_html}
{drops_html}
{vendor_html}
{quests_html}
</div>"#,
        title = esc(&title),
        id = npc.id,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
        render = render_html,
        notes = notes,
        identity_html = identity_html,
        world_db_html = world_db_html,
        spawns_html = spawns_html,
        drops_html = drops_html,
        vendor_html = vendor_html,
        quests_html = quests_html,
    );
    design::shell(&title, "", &main, page_built_at, model.build(), "")
}

/// The label each zone row shows in the index and as its page heading.
///
/// The client's AreaTable reuses one name for unrelated rows (four `Elwynn
/// Forest` rows in 1.60.1.71427; two "Stormwind City"), and the index cannot
/// ask the visitor to coin-flip between a real page and a stub. A name shared
/// by more than one row gets a qualifier from the row's own fields — its
/// parent area (by id, not by name: a parent's name in the label would make
/// the child answer a search for the parent, so "arathi highlands" would stop
/// naming exactly one zone), else the map it sits on, else its own area id —
/// except when exactly one of the colliding rows carries quests: that one
/// keeps the bare name, because it is the place the name means. Qualified
/// labels are then made unique against each other, deterministically, by
/// appending the area id. The page's identity row still shows the
/// unqualified AreaTable name.
fn zone_display_names(zones: &[Zone]) -> BTreeMap<i64, String> {
    let mut groups: BTreeMap<String, Vec<&Zone>> = BTreeMap::new();
    for zone in zones {
        groups
            .entry(zone.name.to_lowercase())
            .or_default()
            .push(zone);
    }
    let mut labels: BTreeMap<i64, String> = BTreeMap::new();
    for group in groups.values() {
        if group.len() == 1 {
            labels.insert(group[0].id, group[0].name.clone());
            continue;
        }
        let quested: Vec<&&Zone> = group.iter().filter(|z| z.quests > 0).collect();
        let plain = if quested.len() == 1 {
            Some(quested[0].id)
        } else {
            None
        };
        for zone in group {
            if Some(zone.id) == plain {
                labels.insert(zone.id, zone.name.clone());
                continue;
            }
            let qualifier = match zone.parent_area_id {
                Some(parent) if parent != 0 => format!("area {parent}"),
                _ => zone
                    .continent_name
                    .clone()
                    .unwrap_or_else(|| format!("area {}", zone.id)),
            };
            labels.insert(zone.id, format!("{} ({})", zone.name, qualifier));
        }
    }
    // A qualified label can still collide with another row's bare or
    // qualified name; ids are unique, so the area id settles the rest.
    let mut taken: BTreeSet<String> = BTreeSet::new();
    let mut unique: BTreeMap<i64, String> = BTreeMap::new();
    for (id, label) in labels {
        let mut name = label.clone();
        let mut attempt = 1;
        while !taken.insert(name.to_lowercase()) {
            attempt += 1;
            name = if attempt == 2 {
                format!("{label} — area {id}")
            } else {
                format!("{label} — area {id} ({attempt})")
            };
        }
        unique.insert(id, name);
    }
    unique
}

/// The zone page, `/zone/<id>/`: the AreaTable row the read model copied —
/// the client's own name, parent id, continent id and exploration level —
/// plus the content level range and quest count the build aggregated over
/// the quests whose own `area` resolved to this id. The type is structural:
/// a parent id of 0 is a top-level area, any other parent is a subzone, and
/// no id is a named absence. The map image is absent for a stated reason: the
/// pinned corpus carries Map.csv (the map directory's name) but no
/// WorldMapArea table and no world-map texture, so no image can be drawn.
fn render_zone_page(model: &ReadModel, zone: &Zone, linker: &Linker, display_name: &str) -> String {
    let built_at = model.built_at();
    let build = model.build();
    let (zone_type, parent, parent_html) = match zone.parent_area_id {
        None => {
            let text = "not recorded — the client row carries no parent id".to_string();
            ("Zone".to_string(), text.clone(), text)
        }
        Some(0) => {
            let text = "none — this is a top-level area (parent id 0)".to_string();
            ("Zone".to_string(), text.clone(), text)
        }
        Some(id) => {
            let text = match &zone.parent_name {
                Some(name) => format!("{name} (area {id})"),
                None => format!("area {id} — no row in this build names it"),
            };
            // The id is the structured reference; the anchor only exists
            // when this render emits the parent's page. The cell prints
            // the anchor as HTML — escaping the joined markup would show
            // the player `&lt;a href…` as text (t_26ad391c D1).
            let html = match &zone.parent_name {
                Some(name) => match linker.anchor_for(Kind::Zone, id, &esc(name)) {
                    Some(anchor) => format!("{anchor} (area {id})"),
                    None => esc(&text),
                },
                None => esc(&text),
            };
            ("Subzone".to_string(), text, html)
        }
    };
    let continent = match (zone.continent_id, &zone.continent_name) {
        (Some(id), Some(name)) => format!("{} (map {id})", esc(name)),
        (Some(id), None) => format!(
            "not recorded — continent id {id} names no Map row in this build"
        ),
        (None, _) => "not recorded — the client row carries no continent id".to_string(),
    };
    let content_level = match (zone.quest_level_min, zone.quest_level_max) {
        (Some(low), Some(high)) if low == high => format!("{low}"),
        (Some(low), Some(high)) => format!("{low}–{high}"),
        _ if zone.quests > 0 => format!(
            "not recorded — the {} quests in this area carry no level",
            zone.quests
        ),
        _ => "not recorded — no quest in this build's corpus resolves to this area".to_string(),
    };
    let exploration = match zone.exploration_level {
        Some(level) if level >= 0 => level.to_string(),
        Some(level) => format!("not recorded — the client row carries {level}"),
        None => "not recorded — the client row carries no exploration level".to_string(),
    };
    let area_source = format!("wow_forever.db/db2_areas/{}", zone.id);
    // A page with no quests is the vocabulary row and three named absences —
    // that is a stub, and it says so (`t_26ca7b7a` D2: a zone row's page must
    // carry content or be labelled a stub).
    let stub = if zone.quests == 0 {
        "\n<p class=\"absent\" data-field=\"zone_stub\" data-absent=\"1\">stub — this AreaTable row is a vocabulary entry: no quest in this build's corpus resolves to it, so every table below is a named absence.</p>"
    } else {
        ""
    };
    // The continent NAME is the Map row's, so a named continent stamps the map
    // row it came from; an unnamed one stamps the area row that carries the id.
    let continent_source = match (zone.continent_id, &zone.continent_name) {
        (Some(map_id), Some(_)) => format!("wow_forever.db/db2_maps/{map_id}"),
        _ => area_source.clone(),
    };
    let main = format!(
        r#"<div class="prose">
<h1 data-entity-id="{id}">{display}</h1>
<p>Zone {id}. Every number on this page names where it came from and when that source was built. Read model built at {built_at} (KB build {build}).</p>{stub}
<table>
<tbody>
<tr><th scope="row">Area id</th><td data-field="zone_area_id" data-value="{id}" data-source="{area_source}" data-tier="kb" data-built-at="{built_at}">{id}</td></tr>
<tr><th scope="row">Name</th><td data-field="zone_name" data-value="{name}" data-source="{area_source}" data-tier="kb" data-built-at="{built_at}">{name}</td></tr>
<tr><th scope="row">Type</th><td data-field="zone_type" data-value="{zone_type}" data-source="{area_source}" data-tier="kb" data-built-at="{built_at}">{zone_type}</td></tr>
<tr><th scope="row">Parent area</th><td data-field="zone_parent" data-value="{parent}" data-source="{area_source}" data-tier="kb" data-built-at="{built_at}">{parent_html}</td></tr>
<tr><th scope="row">Continent</th><td data-field="zone_continent" data-value="{continent}" data-source="{continent_source}" data-tier="kb" data-built-at="{built_at}">{continent}</td></tr>
<tr><th scope="row">Quest levels</th><td data-field="zone_level_range" data-value="{content_level}" data-source="kb-by-construction/r_zones" data-tier="kb" data-built-at="{built_at}">{content_level}</td></tr>
<tr><th scope="row">Quests in area</th><td data-field="zone_quests" data-value="{quests}" data-source="kb-by-construction/r_zones" data-tier="kb" data-built-at="{built_at}">{quests}</td></tr>
<tr><th scope="row">Exploration level</th><td data-field="zone_exploration_level" data-value="{exploration}" data-source="{area_source}" data-tier="kb" data-built-at="{built_at}">{exploration}</td></tr>
<tr><th scope="row">Map image</th><td data-field="zone_map_image" class="absent">none — the pinned corpus carries the map's own name (Map.csv) but no WorldMapArea table and no world-map texture, so no image can be drawn</td></tr>
</tbody>
</table>
<h2>Quests</h2>
{quests_section}
<h2>NPCs</h2>
<p class="absent" data-absent="1">none — this page has no NPCs table yet: the read model carries no quest-giver/turn-in id join, and the spawn-to-ui-map join that reaches near Wowhead's tab is a read-build card (both pinned data files are on disk and unread).</p>
<h2>Fishing</h2>
<p class="absent" data-absent="1">none — the pinned corpus carries no fishable-object type and no fishing loot table, so no fishing table can be drawn from it.</p>
<h2>Quest rewards</h2>
<p class="absent" data-absent="1">none — r_quest_rewards carries 0 rows and the quest merge records a reward block on 36 of 6,217 quests, so a rewards table would be a guess.</p>
<p>Quest levels is the minimum and maximum quest level among the corpus's quests the client places in this area; the count is those quests. It is a level range over the listed quests, not a client zone level range — the pinned export carries no ContentTuning table. Where the build carries no such quests, the range is a named absence, not a zero.</p>
</div>"#,
        id = zone.id,
        name = esc(&zone.name),
        display = esc(display_name),
        stub = stub,
        built_at = esc(built_at),
        build = esc(build),
        area_source = esc(&area_source),
        continent_source = esc(&continent_source),
        zone_type = esc(&zone_type),
        parent = esc(&parent),
        parent_html = parent_html,
        continent = esc(&continent),
        content_level = esc(&content_level),
        exploration = esc(&exploration),
        quests = zone.quests,
        quests_section = zone_quests_section(model, zone),
    );
    design::shell(display_name, "", &main, built_at, model.build(), "")
}

/// The zone page's Quests table: every row of the quest merge whose own
/// client area id is this zone, listed by name then id with each row's own
/// provenance stamp. The count in the Identity table and these rows read one
/// source (`r_quests`), so they cannot disagree; a zone with no quests prints
/// a named absence, never an empty `<tbody>`.
fn zone_quests_section(model: &ReadModel, zone: &Zone) -> String {
    let quests = match model.zone_quests(zone.id) {
        Ok(quests) => quests,
        Err(ReadError::GroupAbsent { .. }) => Vec::new(),
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: {e}");
            std::process::exit(1);
        }
    };
    if quests.is_empty() {
        return "<p class=\"absent\" data-absent=\"1\">no quest in this build's corpus resolves to this area — the Quests table has no rows here, and the count above is not a zero this page invented.</p>".to_string();
    }
    let mut rows = String::new();
    for quest in &quests {
        let name = match &quest.name {
            Field::Answered {
                value,
                stamp,
                built_at,
                tier,
            } => {
                let attrs = data_attrs("zone_quest_name", stamp, &built_at.0, *tier, value);
                format!(
                    r#"<td {attrs}><a href="/quest/{}/">{}</a></td>"#,
                    quest.id,
                    esc(value)
                )
            }
            Field::Absent { reason, .. } => format!(
                r#"<td class="absent" data-field="zone_quest_name" data-absent="1">{}</td>"#,
                esc(reason)
            ),
        };
        rows.push_str(&format!(
            "<tr>{name}{level}{required}</tr>",
            name = name,
            level = int_cell("zone_quest_level", &quest.quest_level),
            required = int_cell("zone_quest_required_level", &quest.required_level),
        ));
    }
    let table = format!(
        "<table><thead><tr><th scope=\"col\">Quest</th><th scope=\"col\">Level</th><th scope=\"col\">Requires level</th></tr></thead><tbody>{rows}</tbody></table>"
    );
    // The model note names what the rows ARE, not a promise of parity the
    // pinned corpus cannot keep: Wowhead's tab also counts quests that only
    // start or end here (the hub/spawn model), which needs the spawn join and
    // a settled frame rule. Printing an invented Wowhead number here would be
    // a guess; the measured shortfall per zone is stated in the change's
    // receipts instead.
    let pin_sha = model.meta_string("ui_map_assignment_sha256")
        .unwrap_or_else(|| "not recorded — this model predates the UiMap assignment pin".to_string());
    format!(
        "<p class=\"src-note\">Quests: every row of the quest merge whose own client UiMap zone resolves to this area through the client's UiMapAssignment table (pin sha256 {pin_sha}; quests.json sha256 {sha}), or whose own area rolls up to it through the client's parent-area chain — listed by name then id; the rows and the count above read one column, r_quests.place_area_id, and each quest page links back to this zone. Sub-area quests roll up here. This lists every quest the client places in this area; Wowhead's tab also counts quests that merely start or end here, so its count is higher and the shortfall is measured, not hidden.</p>{table}",
        sha = esc(model.quests_json_sha256()),
        pin_sha = esc(&pin_sha),
        table = table_wrap("Quests in this zone", &table),
    )
}

/// The URL for one suggest entry, as a JSON string. Every entry in the
/// index is of a kind whose pages this render emitted (the linkable
/// filter), so the URL always resolves — an entry the index cannot link
/// is a stranded click, and the index carries none.
fn suggest_url(kind: SuggestKind, id: i64) -> String {
    match kind {
        SuggestKind::Item => format!("\"/item/{id}/\""),
        SuggestKind::Quest => format!("\"/quest/{id}/\""),
        SuggestKind::Npc => format!("\"/npc/{id}/\""),
        SuggestKind::Spell => format!("\"/spell/{id}/\""),
        SuggestKind::Zone => format!("\"/zone/{id}/\""),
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

/// The distinct kinds an index carries, in the index's fixed order. The
/// copy on the search surfaces names this set, never a literal list — a
/// list drifts the day a kind's pages ship, and a page that undercounts
/// the kinds it searches is a claim the index contradicts.
fn suggest_kinds(entries: &[SuggestEntry]) -> Vec<SuggestKind> {
    SuggestKind::ALL
        .iter()
        .copied()
        .filter(|kind| entries.iter().any(|e| e.kind == *kind))
        .collect()
}

/// One English phrase for a kind set, in the index's fixed order
/// (`item, quest and npc`). Empty input names nothing.
fn kinds_phrase(kinds: &[SuggestKind]) -> String {
    let names: Vec<&str> = kinds.iter().map(|kind| kind.as_str()).collect();
    match names.split_last() {
        None => String::new(),
        Some((last, [])) => (*last).to_string(),
        Some((last, rest)) => format!("{} and {}", rest.join(", "), last),
    }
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
            r#"{{"kind":"{kind}","id":{id},"name":{name},"url":{url},"quality":{quality}}}"#,
            kind = e.kind.as_str(),
            id = e.id,
            name = json_str(&e.name),
            url = suggest_url(e.kind, e.id),
            // Additive: a row without a quality still parses; the client
            // treats a missing or null quality as the named absence (default
            // colour), never a guessed one.
            quality = e.quality.map(|q| q.to_string()).unwrap_or_else(|| "null".to_string()),
        );
    }
    out.push_str("]\n");
    out
}

/// The bounded first-paint slice, as the asset's JSON object: the true
/// total and exactly the first SUGGEST_INLINE_TOP rows. Written once by
/// the renderer to `/js/search-index.json` and fetched by the landing and
/// the search shell. The pages no longer carry this inline: the same
/// `var INDEX` block on two pages was the shared >4 KB span the size gate
/// leased (t_9176b0b0 — the registration is a lease, and this closes it).
///
/// The slice is a bounded first-paint prefix, not the result set: its
/// composition is a prefix by construction, so it cannot be reordered to
/// lead with quality-colored rows (and testing/page_gate.py pins exactly
/// that prefix). The full `/search.json` is authoritative and carries
/// `quality`; the pages upgrade to it and render the full set, and a pane
/// that only has the slice says it is not a full answer. The preview
/// therefore shows quality colour once the full index lands — the normal
/// path — and never claims a colour the slice cannot back.
fn render_index_bootstrap(entries: &[SuggestEntry]) -> String {
    let top = &entries[..entries.len().min(SUGGEST_INLINE_TOP)];
    let mut out = format!(r#"{{"total":{},"top":["#, entries.len());
    for (n, e) in top.iter().enumerate() {
        if n > 0 {
            out.push(',');
        }
        let _ = write!(
            out,
            r#"{{"kind":"{kind}","id":{id},"name":{name},"url":{url},"quality":{quality}}}"#,
            kind = e.kind.as_str(),
            id = e.id,
            name = json_str(&e.name),
            url = suggest_url(e.kind, e.id),
            // Additive: a row without a quality still parses; the client
            // treats a missing or null quality as the named absence (default
            // colour), never a guessed one.
            quality = e.quality.map(|q| q.to_string()).unwrap_or_else(|| "null".to_string()),
        );
    }
    out.push_str("]}");
    out
}

fn render_landing(
    model: &ReadModel,
    entries: &[SuggestEntry],
    bootstrap_url: &str,
    full_url: &str,
    core_url: &str,
) -> String {
    format!(
        r#"<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>notthott — the Forever answer</title>
{style}
</head>
<body class="night">
<header>
<h1><a href="/">notthott</a></h1>
<p class="sub">What is this item — stats, source, and where the number came from.</p>
<form id="f"><input id="omnibar" type="text" placeholder="Search items, quests and spells…"
 autocomplete="off" autofocus aria-label="Search the KB"></form>
<ul id="suggest" hidden></ul>
<p id="index-note" hidden></p>
<p class="hint">Type to search; Enter opens the first match — or asks the site a
question. Every page names its sources.
Data built at {built_at} (KB build {build}). The search index covers every named item,
quest and spell — the kinds whose pages exist; a kind joins the index the day its pages do.
Playing yourself? <a href="/character/">Bring your exported character</a>.</p>
</header>
<script src="{core_url}"></script>
<script>
var NTT_META = {{built_at: "{built_at}", build: "{build}"}};
(function () {{
  var bar = document.getElementById('omnibar');
  var list = document.getElementById('suggest');
  var first = null;
  var INDEX = {{total: 0, top: []}};
  var current = [];
  var loaded = false;
  var bootLoaded = false;
  var fullFailed = false;
  var fullPending = false;
  function refreshNote() {{
    var n = document.getElementById('index-note');
    // The full is in flight, not failed: the slice is live and there is no
    // failure to report. A pending full must never paint the slice-only
    // failure note (t_cee8e178 — a false banner for the whole 4.5 MB fetch).
    if (loaded || fullPending || (!bootLoaded && !fullFailed)) {{ n.hidden = true; n.textContent = ''; return; }}
    if (bootLoaded) {{
      n.hidden = false;
      n.textContent = 'The full search index did not load in this pane — showing the first ' +
        INDEX.top.length + ' of ' + INDEX.total + ' named rows only.';
    }} else {{
      n.hidden = false;
      n.textContent = 'The search index did not load in this pane — search is unavailable.';
    }}
  }}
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
  function refresh() {{ if (!loaded) search(bar.value); }}
  nttWatch("{bootstrap_url}", function (j) {{
    if (loaded) return;
    bootLoaded = true;
    INDEX = j;
    current = j.top;
    refresh();
    refreshNote();
  }}, function () {{
    bootLoaded = false;
    refreshNote();
  }});
  fullPending = true;
  nttWatch("{full_url}", function (j) {{
    fullPending = false;
    current = j;
    loaded = true;
    search(bar.value);
    refreshNote();
  }}, function () {{
    fullPending = false;
    fullFailed = true;
    refreshNote();
  }});
  function entries() {{ return current; }}
  bar.addEventListener('input', function () {{ search(bar.value); }});
  document.getElementById('f').addEventListener('submit', function (ev) {{
    ev.preventDefault();
    var t = bar.value.trim();
    if (first) {{ window.location = first; return; }}
    if (t) window.location = 'ask/?q=' + encodeURIComponent(t);
  }});
}})();
</script>
{script}
</body>
</html>
"#,
        style = design::css_links(),
        core_url = core_url,
        bootstrap_url = bootstrap_url,
        full_url = full_url,
        built_at = esc(model.built_at()),
        build = esc(model.build()),
        script = design::tooltip_script(),
    )
}

/// The profession-name join, `professions.json`: SkillLine id -> display
/// name, read from a pinned client-oracle SkillLine export passed as
/// `--professions-map` (the committed fixture CSV backs the CI render;
/// the host-local pinned CSV backs the real one — `wow-sync/` is not in
/// git, so the pin cannot be hard-coded into the renderer). Ids ascend;
/// the bytes are deterministic given the input. With no input the map is
/// empty and the page renders its qualified absence — the join never
/// pretends to know a name it was not given.
fn render_professions_json(path: Option<&Path>) -> String {
    let mut rows: Vec<(i64, String)> = Vec::new();
    if let Some(path) = path {
        let text = std::fs::read_to_string(path).unwrap_or_else(|e| {
            eprintln!(r#"NOTTHOTT-SITE FAIL: professions map unreadable: {e}"#);
            std::process::exit(1);
        });
        let mut lines = text.lines();
        let header = lines.next().unwrap_or_default();
        let cols: Vec<&str> = header.split(',').collect();
        let id_i = cols.iter().position(|c| *c == "ID");
        let name_i = cols.iter().position(|c| *c == "DisplayName_lang");
        let (Some(id_i), Some(name_i)) = (id_i, name_i) else {
            eprintln!(
                r#"NOTTHOTT-SITE FAIL: professions map lacks ID/DisplayName_lang columns"#
            );
            std::process::exit(1);
        };
        for line in lines {
            if line.is_empty() {
                continue;
            }
            // Quote-aware split: a quoted field may carry commas (the
            // client exports quote every Description_lang); a naive
            // split(',') would shift the columns and read a lie.
            let mut cols: Vec<String> = Vec::new();
            let mut field = String::new();
            let mut in_quotes = false;
            let mut chars = line.chars().peekable();
            while let Some(c) = chars.next() {
                if in_quotes {
                    if c == '"' {
                        if chars.peek() == Some(&'"') {
                            field.push('"');
                            chars.next();
                        } else {
                            in_quotes = false;
                        }
                    } else {
                        field.push(c);
                    }
                    continue;
                }
                match c {
                    '"' => in_quotes = true,
                    ',' => {
                        cols.push(std::mem::take(&mut field));
                    }
                    _ => field.push(c),
                }
            }
            cols.push(field);
            if cols.len() <= id_i.max(name_i) {
                continue;
            }
            if let Ok(id) = cols[id_i].trim().parse::<i64>() {
                if !cols[name_i].is_empty() {
                    rows.push((id, cols[name_i].to_string()));
                }
            }
        }
        rows.sort_by(|a, b| a.0.cmp(&b.0).then_with(|| a.1.cmp(&b.1)));
    }
    let mut out = String::from("{");
    for (n, (id, name)) in rows.iter().enumerate() {
        if n > 0 {
            out.push(',');
        }
        let _ = write!(out, "\"{}\":{}", id, json_str(name));
    }
    out.push_str("}\n");
    out
}

/// The pinned market snapshot, parsed once at render time. The commodity
/// book is a listing book, not a price per item: the index keeps the
/// listing count and the lowest ask per item, both verbatim from the
/// snapshot, and the page shows them with the snapshot's own stamps.
/// Never an average, never a value the snapshot did not say.
struct MarketBook {
    meta: serde_json::Value,
    lowest_ask: BTreeMap<i64, (usize, i64)>, // item id -> (listings, lowest unit price)
}

impl MarketBook {
    fn load(dir: &Path) -> Result<MarketBook, String> {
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
        if meta.get("schema").and_then(|v| v.as_str()) != Some("market-capture/1") {
            return Err("market: meta.json schema is not market-capture/1".to_string());
        }
        let auctions = book
            .get("auctions")
            .and_then(|v| v.as_array())
            .ok_or("market: commodities.json has no auctions array")?;
        let entry_count = meta
            .get("entry_count")
            .and_then(|v| v.as_u64())
            .unwrap_or(0) as usize;
        if entry_count != auctions.len() {
            return Err(format!(
                "market: meta.json entry_count {entry_count} != {} auction rows",
                auctions.len()
            ));
        }
        let mut per: BTreeMap<i64, (usize, i64)> = BTreeMap::new();
        for auction in auctions {
            let id = auction
                .get("item")
                .and_then(|i| i.get("id"))
                .and_then(|v| v.as_i64())
                .ok_or("market: an auction row has no item.id")?;
            let price = auction
                .get("unit_price")
                .and_then(|v| v.as_i64())
                .ok_or("market: an auction row has no unit_price")?;
            let entry = per.entry(id).or_insert((0, price));
            entry.0 += 1;
            if price < entry.1 {
                entry.1 = price;
            }
        }
        let distinct = meta
            .get("distinct_item_ids")
            .and_then(|v| v.as_u64())
            .unwrap_or(0) as usize;
        if distinct != per.len() {
            return Err(format!(
                "market: meta.json distinct_item_ids {distinct} != {} distinct items",
                per.len()
            ));
        }
        Ok(MarketBook {
            meta,
            lowest_ask: per,
        })
    }

    fn price(&self, item_id: i64) -> Option<(usize, i64)> {
        self.lowest_ask.get(&item_id).copied()
    }
}

/// One row of the craft index: a KB recipe with its reagent rows, plus
/// every item it touches with the vendor sell price the KB carries and
/// the pinned commodity lowest ask (if the snapshot lists it).
struct CraftItem {
    name: Option<String>,
    name_absence: Option<String>,
    sell_price_copper: Option<i64>,
    market: Option<(usize, i64)>,
}

struct CraftReagent {
    item_id: Option<i64>,
    name: Option<String>,
    count: Option<i64>,
}

struct CraftRecipe {
    spell_id: i64,
    name: Option<String>,
    name_absence: Option<String>,
    profession: String,
    required_skill: Option<i64>,
    output_item_id: Option<i64>,
    output_count: Option<i64>,
    reagents: Vec<CraftReagent>,
}

fn opt_json_str(out: &mut String, value: &Option<String>) {
    match value {
        Some(s) => out.push_str(&json_str(s)),
        None => out.push_str("null"),
    }
}

/// `/craft-index.json` — the recipe half the visitor page joins against.
///
/// Built from the read model and the pinned snapshot, never from the
/// visitor: every recipe row is a KB row by construction, every price
/// carries the source it came from (KB build, or the snapshot's own
/// fetched_at), and an absent value is `null`, never zero. Recipes sort
/// by spell id, items by id, so two builds over the same inputs are
/// byte-identical.
fn render_craft_index(model: &ReadModel, market: Option<&MarketBook>) -> String {
    let recipes = match model.recipes() {
        Ok(recipes) => recipes,
        Err(e) => {
            eprintln!("NOTTHOTT-SITE FAIL: craft index: {e}");
            std::process::exit(1);
        }
    };
    // KB item names/sell prices, for every id the recipes touch.
    let mut names: BTreeMap<i64, Option<String>> = BTreeMap::new();
    let mut sells: BTreeMap<i64, Option<i64>> = BTreeMap::new();
    if let Ok(items) = model.items() {
        for item in items {
            // The KB name, or NULL — never a synthesized "item 868". An
            // unnamed item is a named absence in the index and on the page,
            // not a name the KB did not give us.
            names.insert(item.id, item.name.answered().cloned());
            sells.insert(item.id, item.sell_price_copper.answered().copied());
        }
    }
    let mut referenced: BTreeMap<i64, Option<String>> = BTreeMap::new();
    let mut out_recipes: Vec<CraftRecipe> = Vec::new();
    for recipe in &recipes {
        let mut reagents = Vec::new();
        if let Ok(rows) = model.recipe_reagents(recipe.spell_id) {
            for reagent in &rows {
                let id = reagent.item_id.answered().copied();
                let name = reagent.item_name.answered().cloned();
                if let Some(id) = id {
                    referenced.entry(id).or_insert(name.clone());
                }
                reagents.push(CraftReagent {
                    item_id: id,
                    name,
                    count: reagent.count.answered().copied(),
                });
            }
        }
        let output_id = recipe.output_item_id.answered().copied();
        if let Some(id) = output_id {
            let name = recipe.output_item_name.answered().cloned();
            referenced.entry(id).or_insert(name);
        }
        out_recipes.push(CraftRecipe {
            spell_id: recipe.spell_id,
            name: recipe.name.answered().cloned(),
            // A row with no name is a named absence, not a blank name: the
            // page and the gate both have to be able to tell "the KB does not
            // name this spell" from "the join dropped the name".
            name_absence: if recipe.name.answered().is_none() {
                Some("the KB names no recipe with this spell id".to_string())
            } else {
                None
            },
            profession: recipe.profession.answered().map(|s| s.to_string()).unwrap_or_default(),
            required_skill: recipe.required_skill.answered().copied(),
            output_item_id: output_id,
            output_count: recipe.output_count.answered().copied(),
            reagents,
        });
    }
    let mut items: BTreeMap<i64, CraftItem> = BTreeMap::new();
    for (id, fallback) in &referenced {
        let name = names.get(id).cloned().flatten().or_else(|| fallback.clone());
        items.insert(
            *id,
            CraftItem {
                name_absence: if name.is_some() {
                    None
                } else {
                    Some("the KB names no item with this id".to_string())
                },
                name: name.clone(),
                sell_price_copper: sells.get(id).copied().flatten(),
                market: market.and_then(|m| m.price(*id)),
            },
        );
    }
    let mut out = String::new();
    out.push_str("{\"schema\":1,\"built_at\":");
    out.push_str(&json_str(model.built_at()));
    out.push_str(",\"build\":");
    out.push_str(&json_str(model.build()));
    out.push_str(",\"market\":");
    match market {
        Some(book) => out.push_str(&book.meta.to_string()),
        None => out.push_str("null"),
    }
    out.push_str(",\"items\":{");
    for (i, (id, item)) in items.iter().enumerate() {
        if i > 0 {
            out.push(',');
        }
        out.push_str(&json_str(&id.to_string()));
        out.push_str(":{\"name\":");
        opt_json_str(&mut out, &item.name);
        match &item.name_absence {
            Some(absence) => {
                out.push_str(",\"name_absence\":");
                out.push_str(&json_str(absence));
            }
            None => {}
        }
        out.push_str(",\"sell_price_copper\":");
        match item.sell_price_copper {
            Some(value) => out.push_str(&value.to_string()),
            None => out.push_str("null"),
        }
        out.push_str(",\"market\":");
        match item.market {
            Some((listings, lowest)) => {
                out.push_str("{\"listings\":");
                out.push_str(&listings.to_string());
                out.push_str(",\"lowest_ask\":");
                out.push_str(&lowest.to_string());
                out.push('}');
            }
            None => out.push_str("null"),
        }
        out.push('}');
    }
    out.push_str("},\"recipes\":[");
    for (i, recipe) in out_recipes.iter().enumerate() {
        if i > 0 {
            out.push(',');
        }
        out.push_str("{\"spell_id\":");
        out.push_str(&recipe.spell_id.to_string());
        out.push_str(",\"name\":");
        opt_json_str(&mut out, &recipe.name);
        match &recipe.name_absence {
            Some(absence) => {
                out.push_str(",\"name_absence\":");
                out.push_str(&json_str(absence));
            }
            None => {}
        }
        out.push_str(",\"profession\":");
        out.push_str(&json_str(&recipe.profession));
        out.push_str(",\"required_skill\":");
        match recipe.required_skill {
            Some(value) => out.push_str(&value.to_string()),
            None => out.push_str("null"),
        }
        out.push_str(",\"output_item_id\":");
        match recipe.output_item_id {
            Some(value) => out.push_str(&value.to_string()),
            None => out.push_str("null"),
        }
        out.push_str(",\"output_count\":");
        match recipe.output_count {
            Some(value) => out.push_str(&value.to_string()),
            None => out.push_str("null"),
        }
        out.push_str(",\"reagents\":[");
        for (j, reagent) in recipe.reagents.iter().enumerate() {
            if j > 0 {
                out.push(',');
            }
            out.push_str("{\"item_id\":");
            match reagent.item_id {
                Some(value) => out.push_str(&value.to_string()),
                None => out.push_str("null"),
            }
            out.push_str(",\"name\":");
            opt_json_str(&mut out, &reagent.name);
            out.push_str(",\"count\":");
            match reagent.count {
                Some(value) => out.push_str(&value.to_string()),
                None => out.push_str("null"),
            }
            out.push('}');
        }
        out.push_str("]}");
    }
    out.push_str("]}\n");
    out
}

/// The Prove-It pages: one per shipped capability, claims built from the
/// same read model the pages render (never a literal list), plus the
/// surface claims for the search index and the ask engine. Every claim
/// carries its own stamp and age; a claim the model cannot answer is a
/// named gap, not a guess.
fn write_prove_it_pages(
    model: &ReadModel,
    root: PathBuf,
    suggest_count: usize,
    suggest_kinds: &[SuggestKind],
) -> Result<(), String> {
    let built_at = model.built_at().to_string();
    let build = model.build().to_string();
    for capability in ["items", "spells", "quests", "npcs", "search", "ask"] {
        std::fs::create_dir_all(root.join(capability))
            .map_err(|e| format!("prove-it/{capability}: {e}"))?;
    }

    let mut links = String::new();
    let mut item_claims: Vec<design::Claim> = Vec::new();
    let items = model.items().map_err(|e| format!("prove-it items: {e}"))?;
    for item in &items {
        if item_claims.len() >= 40 {
            break;
        }
        let notthott_data::Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } = &item.sell_price_copper
        else {
            continue;
        };
        item_claims.push(design::Claim {
            id: format!("item/{}/sell_price_copper", item.id),
            title: "Sell price".to_string(),
            detail: money(*value),
            verb: Some(design::verb_for_tier(*tier)),
            built_at: Some(built_at.0.clone()),
            page_built_at: model.built_at().to_string(),
            source: crate::visible_source(stamp),
            capability: "items",
            page_url: format!("/item/{}/", item.id),
            page_anchor: Some("claim-sell_price_copper".to_string()),
            gap: None,
        });
    }
    let item_cards: String = item_claims
        .iter()
        .map(design::claim_card)
        .collect::<Vec<_>>()
        .join("");
    links.push_str(&design::landing_link(
        "items",
        "Item claims",
        item_claims.len(),
        "Sell price, with the source and the age behind every number.",
    ));
    std::fs::write(
        root.join("items/index.html"),
        design::prove_it_page(
            "items",
            "Item claims",
            "What an item is worth, where the price came from, and how old that source is. A gap stays a gap.",
            &item_cards,
            &built_at,
            &build,
        ),
    )
    .map_err(|e| format!("write prove-it/items: {e}"))?;

    let mut spell_claims: Vec<design::Claim> = Vec::new();
    let spells = model.spells().map_err(|e| format!("prove-it spells: {e}"))?;
    for spell in &spells {
        if spell_claims.len() >= 20 {
            break;
        }
        let notthott_data::Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } = &spell.name
        else {
            continue;
        };
        spell_claims.push(design::Claim {
            id: format!("spell/{}/name", spell.id),
            title: "Name".to_string(),
            detail: value.clone(),
            verb: Some(design::verb_for_tier(*tier)),
            built_at: Some(built_at.0.clone()),
            page_built_at: model.built_at().to_string(),
            source: crate::visible_source(stamp),
            capability: "spells",
            page_url: format!("/spell/{}/", spell.id),
            // The spell page renders the name as its heading, not as a
            // receipt row, so the hub links the page itself; a fragment
            // would target an id the page does not emit.
            page_anchor: None,
            gap: None,
        });
    }
    let spell_cards: String = spell_claims
        .iter()
        .map(design::claim_card)
        .collect::<Vec<_>>()
        .join("");
    links.push_str(&design::landing_link(
        "spells",
        "Spell claims",
        spell_claims.len(),
        "A spell's name, from the same read model the spell page prints.",
    ));
    std::fs::write(
        root.join("spells/index.html"),
        design::prove_it_page(
            "spells",
            "Spell claims",
            "What the site calls a spell, and where that name came from.",
            &spell_cards,
            &built_at,
            &build,
        ),
    )
    .map_err(|e| format!("write prove-it/spells: {e}"))?;

    let mut quest_claims: Vec<design::Claim> = Vec::new();
    let quests = model.quests().map_err(|e| format!("prove-it quests: {e}"))?;
    for quest in &quests {
        if quest_claims.len() >= 20 {
            break;
        }
        let notthott_data::Field::Answered {
            value,
            stamp,
            built_at,
            tier,
        } = &quest.name
        else {
            continue;
        };
        quest_claims.push(design::Claim {
            id: format!("quest/{}/name", quest.id),
            title: "Name".to_string(),
            detail: value.clone(),
            verb: Some(design::verb_for_tier(*tier)),
            built_at: Some(built_at.0.clone()),
            page_built_at: model.built_at().to_string(),
            source: crate::visible_source(stamp),
            capability: "quests",
            page_url: format!("/quest/{}/", quest.id),
            // The quest page renders the name as its heading, not as a
            // receipt row, so the hub links the page itself; a fragment
            // would target an id the page does not emit.
            page_anchor: None,
            gap: None,
        });
    }
    let quest_cards: String = quest_claims
        .iter()
        .map(design::claim_card)
        .collect::<Vec<_>>()
        .join("");
    links.push_str(&design::landing_link(
        "quests",
        "Quest claims",
        quest_claims.len(),
        "A quest's name, from the same read model the quest page prints.",
    ));
    std::fs::write(
        root.join("quests/index.html"),
        design::prove_it_page(
            "quests",
            "Quest claims",
            "What the site calls a quest, and where that name came from.",
            &quest_cards,
            &built_at,
            &build,
        ),
    )
    .map_err(|e| format!("write prove-it/quests: {e}"))?;

    // NPC claims: the capability the NPC pages' receipts used to point at.
    // The hub carries a deterministic sample (the first rows in roster
    // order) with the same claim ids and anchors the pages emit; every
    // row's own receipt also anchors on its page, so no link depends on
    // this sample. A sample is labelled as one.
    let mut npc_claims: Vec<design::Claim> = Vec::new();
    let npcs = model.npcs().map_err(|e| format!("prove-it npcs: {e}"))?;
    'npcs: for npc in &npcs {
        for spawn in model.npc_spawns(npc.id).map_err(|e| format!("prove-it npc spawns: {e}"))? {
            if npc_claims.len() >= 40 {
                break 'npcs;
            }
            let map = spawn
                .map
                .answered()
                .map(|value| value.to_string())
                .unwrap_or_else(|| "?".to_string());
            let detail = format!(
                "map {map} x {} y {} z {}",
                spawn.x.answered().map(|v| format!("{v:.1}")).unwrap_or_else(|| "?".into()),
                spawn.y.answered().map(|v| format!("{v:.1}")).unwrap_or_else(|| "?".into()),
                spawn.z.answered().map(|v| format!("{v:.1}")).unwrap_or_else(|| "?".into()),
            );
            let claim_id = format!("npc/{}/spawn_{}_{}", npc.id, map, spawn.ordinal);
            npc_claims.push(design::Claim {
                id: claim_id.clone(),
                title: "Spawn".to_string(),
                detail,
                verb: Some(design::verb_for_tier(Tier::Server)),
                built_at: Some(spawn.built_at.0.clone()),
                page_built_at: model.built_at().to_string(),
                source: crate::visible_source(&spawn.stamp),
                capability: "npcs",
                page_url: format!("/npc/{}/", npc.id),
                page_anchor: Some(design::claim_anchor(&claim_id)),
                gap: None,
            });
        }
        for drop in model.npc_drops(npc.id).map_err(|e| format!("prove-it npc drops: {e}"))? {
            if npc_claims.len() >= 40 {
                break 'npcs;
            }
            let name = model.item_name(drop.item_id).ok().flatten();
            let detail = match &drop.chance {
                notthott_data::Field::Answered { value, .. } => match &name {
                    Some(name) => format!(
                        "item {name} (id {}), chance {value}%",
                        drop.item_id
                    ),
                    None => format!(
                        "item {} (id {}), chance {value}%",
                        drop.item_id, drop.item_id
                    ),
                },
                notthott_data::Field::Absent { .. } => match &name {
                    Some(name) => format!(
                        "item {name} (id {}), no chance recorded",
                        drop.item_id
                    ),
                    None => format!(
                        "item {} (id {}), no chance recorded",
                        drop.item_id, drop.item_id
                    ),
                },
            };
            let claim_id = format!("npc/{}/drop_item_{}", npc.id, drop.item_id);
            npc_claims.push(design::Claim {
                id: claim_id.clone(),
                title: "Drop".to_string(),
                detail,
                verb: Some(design::verb_for_tier(Tier::Server)),
                built_at: Some(drop.built_at.0.clone()),
                page_built_at: model.built_at().to_string(),
                source: crate::visible_source(&drop.stamp),
                capability: "npcs",
                page_url: format!("/npc/{}/", npc.id),
                page_anchor: Some(design::claim_anchor(&claim_id)),
                gap: None,
            });
        }
        for entry in model.npc_vendor(npc.id).map_err(|e| format!("prove-it npc vendor: {e}"))? {
            if npc_claims.len() >= 40 {
                break 'npcs;
            }
            let name = model.item_name(entry.item_id).ok().flatten();
            let detail = match name {
                Some(name) => format!("item {name} (id {}), stack {}", entry.item_id, entry.stack.answered().copied().unwrap_or(0)),
                None => format!("item {} (id {}), stack {}", entry.item_id, entry.item_id, entry.stack.answered().copied().unwrap_or(0)),
            };
            let claim_id = format!("npc/{}/vendor_item_{}", npc.id, entry.item_id);
            npc_claims.push(design::Claim {
                id: claim_id.clone(),
                title: "Vendor item".to_string(),
                detail,
                verb: Some(design::verb_for_tier(Tier::Snapshot)),
                built_at: Some(entry.built_at.0.clone()),
                page_built_at: model.built_at().to_string(),
                source: crate::visible_source(&entry.stamp),
                capability: "npcs",
                page_url: format!("/npc/{}/", npc.id),
                page_anchor: Some(design::claim_anchor(&claim_id)),
                gap: None,
            });
        }
    }
    let npc_cards: String = npc_claims
        .iter()
        .map(design::claim_card)
        .collect::<Vec<_>>()
        .join("");
    std::fs::write(
        root.join("npcs/index.html"),
        design::prove_it_page(
            "npcs",
            "NPC claims",
            "Who this is, what it spawns, drops and sells — with the source and age behind every number. This page carries a deterministic sample; every NPC row also carries its own claim anchor, and that row's Prove it link opens it.",
            &npc_cards,
            &built_at,
            &build,
        ),
    )
    .map_err(|e| format!("write prove-it/npcs: {e}"))?;
    links.push_str(&design::landing_link(
        "npcs",
        "NPC claims",
        npc_claims.len(),
        "Spawn, drop and vendor claims from the same read model the NPC pages render. A sample here; every row carries its own anchor.",
    ));

    // Surface claims: the search index and the ask engine are computed
    // surfaces, so their receipt is "We computed" with the count as the
    // claim. Neither is a guess about a page.
    let surface_claims = format!(
        r#"<li class="claim claim--computed" id="{}" data-claim="search/index">
<h3 class="claim-title">Search index coverage</h3>
<p class="claim-id">search/index</p>
<p class="claim-verdict">We computed · {}</p>
<p class="claim-source">The suggest index carries {suggest_count} named rows across the kinds with pages: {suggest_kinds}.</p>
<p class="claim-source">Source: the read model's suggest tables, read through the FTS rowid join.</p>
<p><a href="/search/">Open the search surface</a></p>
</li>"#,
        design::claim_anchor("search/index"),
        suggest_count = suggest_count,
        suggest_kinds = kinds_phrase(suggest_kinds),
    );
    let ask_claims = format!(
        r#"<li class="claim claim--computed" id="{}" data-claim="ask/engine">
<h3 class="claim-title">Ask engine: templates, no model</h3>
<p class="claim-id">ask/engine</p>
<p class="claim-verdict">We computed · same build</p>
<p class="claim-source">The ask engine classifies free text with the vendored hassil template grammar; no model sits between a source and a rendered answer.</p>
<p class="claim-source">Source: site/ask/engine.py and site/ask/templates.yaml, committed and reviewed like any other source.</p>
<p><a href="/ask/">Open the ask surface</a></p>
</li>"#,
        design::claim_anchor("ask/engine"),
    );
    std::fs::write(
        root.join("search/index.html"),
        design::prove_it_page(
            "search",
            "Search claims",
            "What the search surface covers, and how its index is built.",
            &surface_claims,
            &built_at,
            &build,
        ),
    )
    .map_err(|e| format!("write prove-it/search: {e}"))?;
    std::fs::write(
        root.join("ask/index.html"),
        design::prove_it_page(
            "ask",
            "Ask claims",
            "What the ask surface is: a deterministic menu of shipped capabilities, never a guess.",
            &ask_claims,
            &built_at,
            &build,
        ),
    )
    .map_err(|e| format!("write prove-it/ask: {e}"))?;

    links.push_str(&design::landing_link(
        "search",
        "Search claims",
        1,
        "The index's row count and the rule that no model fills a gap.",
    ));
    links.push_str(&design::landing_link(
        "ask",
        "Ask claims",
        1,
        "The engine is template-based: the same text always takes the same route.",
    ));
    std::fs::write(
        root.join("index.html"),
        design::prove_it_landing(&built_at, &build, &links),
    )
    .map_err(|e| format!("write prove-it/index: {e}"))?;
    Ok(())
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
fn render_search_shell(
    model: &ReadModel,
    entries: &[SuggestEntry],
    bootstrap_url: &str,
    full_url: &str,
    core_url: &str,
) -> String {
    let script = String::from("<script>\n")
        + &format!("var NTT_META = {{built_at: \"{}\", build: \"{}\"}};\n",
                  crate::esc(model.built_at()), crate::esc(model.build()))
        + "</script>\n"
        + &format!("<script src=\"{}\"></script>\n", core_url)
        + "<script>\n"
        + include_str!("search_parse.js")
        + "\n"
        + r#""use strict";
var out = document.getElementById('results');
var chipsEl = document.getElementById('chips');
var facetsEl = document.getElementById('facets');
var qInput = document.getElementById('q');
var INDEX = {total: 0, top: []};
var current = [];
var loaded = false;
var bootLoaded = false;
var fullFailed = false;
var fullPending = false;
var lastChips = [];

function refresh() { if (!loaded) update(lastChips); }

function refreshNote() {
  var n = document.getElementById('index-note');
  // The full is in flight, not failed: the slice is live and there is no
  // failure to report. A pending full must never paint the slice-only
  // failure note (t_cee8e178 — a false banner for the whole 4.5 MB fetch).
  if (loaded || fullPending || (!bootLoaded && !fullFailed)) { n.hidden = true; n.textContent = ''; return; }
  if (bootLoaded) {
    n.hidden = false;
    n.textContent = 'The full search index did not load in this pane — showing the first ' + INDEX.top.length + ' of ' + INDEX.total + ' named rows only.';
  } else {
    n.hidden = false;
    n.textContent = 'The search index did not load in this pane — search is unavailable.';
  }
}

function renderChips(parsed) {
  chipsEl.innerHTML = '';
  parsed.chips.forEach(function (chip, i) {
    var li = document.createElement('li');
    li.className = 'chip';
    var input = document.createElement('input');
    input.className = 'chip-input';
    input.value = chip.value;
    input.setAttribute('aria-label', chip.kind === 'text' ? 'Search text' : 'Filter fragment: ' + chip.value);
    input.addEventListener('change', function () {
      var rep = SearchParse.parseQuery(input.value);
      var next = parsed.chips.slice(0, i).concat(rep.chips, parsed.chips.slice(i + 1));
      update(next);
    });
    var rm = document.createElement('button');
    rm.type = 'button';
    rm.className = 'chip-remove';
    rm.textContent = '\u00d7';
    rm.setAttribute('aria-label', 'Remove fragment: ' + chip.value);
    rm.addEventListener('click', function () {
      update(parsed.chips.filter(function (_c, j) { return j !== i; }));
    });
    li.appendChild(input);
    li.appendChild(rm);
    chipsEl.appendChild(li);
  });
  if (!parsed.chips.length) {
    var empty = document.createElement('li');
    empty.className = 'chip smallprint';
    empty.textContent = 'No fragments yet — type a name, a kind, or an id.';
    chipsEl.appendChild(empty);
  }
}

function renderFacets(entries, chips) {
  var facets = SearchParse.facetsFor(entries);
  var active = {};
  chips.forEach(function (c) { if (c.kind === 'kind') active[c.value] = true; });
  var html = '<fieldset class="facets"><legend>Refine these results</legend>';
  html += '<div class="facet-row"><button type="button" class="facet-clear"' + (Object.keys(active).length ? '' : ' disabled') + '>All kinds: ' + facets.total + '</button></div>';
  // Every kind the facets counted, in the index's own order — the panel
  // grows from the result set (facetsFor's keys), never from a shorter
  // literal list that would hide a kind the index ships.
  Object.keys(facets.kinds).forEach(function (kind) {
    html += '<div class="facet-row"><button type="button" class="facet-clear" data-kind="' + kind + '" aria-pressed="' + (active[kind] ? 'true' : 'false') + '">' + kind + ': ' + facets.kinds[kind] + '</button></div>';
  });
  if (facets.idMin !== null) {
    html += '<p class="smallprint">Ids in this set: ' + facets.idMin + '\u2013' + facets.idMax + '.</p>';
  }
  html += '</fieldset>';
  facetsEl.innerHTML = html;
  var all = facetsEl.querySelector('.facet-clear');
  if (all && !all.hasAttribute('data-kind')) {
    all.addEventListener('click', function () {
      update(lastChips.filter(function (c) { return c.kind !== 'kind'; }));
    });
  }
  Array.prototype.forEach.call(facetsEl.querySelectorAll('[data-kind]'), function (btn) {
    btn.addEventListener('click', function () {
      var kind = btn.getAttribute('data-kind');
      var next = lastChips.filter(function (c) { return !(c.kind === 'kind' && c.value === kind); });
      if (next.length === lastChips.length) next.push({ value: kind, kind: 'kind' });
      update(next);
    });
  });
}

function update(chips) {
  lastChips = chips;
  var parsed = { chips: chips, text: '' };
  for (var i = 0; i < chips.length; i++) if (chips[i].kind === 'text') parsed.text = chips[i].value;
  var q = SearchParse.chipsQuery(chips);
  if (qInput.value !== q) qInput.value = q;
  renderChips(parsed);
  // The ask handoff carries the visitor's text (/ask/?q=<text>): the same
  // promise the landing bar keeps, and the one the "Search or ask" label
  // makes. A state with no text (chips only) links the bare surface.
  var askHref = '/ask/' + (parsed.text ? '?q=' + encodeURIComponent(parsed.text) : '');

  if (!chips.length) {
    out.innerHTML = '<p class="state">Type a name, a kind, or an id. The front page suggests as you type.</p>';
    facetsEl.innerHTML = '';
    return;
  }
  if (!parsed.text && !chips.some(function (c) { return c.kind === 'id'; })) {
    out.innerHTML = '<p class="state">Add a name or an id to narrow the list.</p>';
    facetsEl.innerHTML = '';
    return;
  }
  if (parsed.text.length < MIN_TERM && !chips.some(function (c) { return c.kind === 'id'; })) {
    out.innerHTML = '<p class="state state--error">At least ' + MIN_TERM + ' characters of a name — or an id. \u201c' + nttEsc(parsed.text) + '\u201d is too short to be useful.</p><p class="smallprint"><a href="' + askHref + '">Ask the site a question</a> \u00b7 <a href="/search/?q=' + encodeURIComponent('100') + '">Try an id</a></p>';
    facetsEl.innerHTML = '';
    return;
  }
  var matches = parsed.text ? nttFind(current, parsed.text) : current.slice();
  var entries = SearchParse.filterEntries(matches, chips, '', current);
  renderFacets(entries, chips);
  if (entries.length === 0) {
    var whole = loaded || (INDEX.total > 0 && INDEX.top.length >= INDEX.total);
    if (!whole) {
      if (INDEX.total === 0) {
        out.innerHTML = '<p class="state">The search index did not load here — this is not a full answer.</p>';
        return;
      }
      // The full is in flight, not failed: say "still loading", never
      // "did not load", until the fetch settles (t_cee8e178).
      var why = fullPending
        ? 'the full index is still loading here'
        : 'the full index did not load here';
      out.innerHTML = '<p class="state">No entry in the loaded slice matches the current chips. Only the first ' + INDEX.top.length + ' of ' + INDEX.total + ' rows are in this pane — ' + why + ' — so this is not a full answer.</p>';
      return;
    }
    // A name miss with no filters can answer absence from the whole index;
    // a filter miss cannot — the chips, not the index, did the excluding.
    var nameOnly = !lastChips.some(function (c) { return c.kind !== 'text'; });
    out.innerHTML = whole
      ? (nameOnly
        ? '<p class="state">No entry in the index matches “' + nttEsc(parsed.text) + '”. The index covers every named __KIND_LIST__ — this name is not in the KB.</p><p class="smallprint">Try fewer words, <a href="/search/?q=' + encodeURIComponent('100') + '">search an id</a>, or <a href="' + askHref + '">ask the site</a>.</p>'
        : '<p class="state">No entry in the index matches the current chips. The index covers every named __KIND_LIST__ — the filters exclude everything.</p><p class="smallprint">Try fewer words, remove a filter, <a href="/search/?q=' + encodeURIComponent('100') + '">search an id</a>, or <a href="' + askHref + '">ask the site</a>.</p>')
      : '<p class="state">No entry in the loaded slice matches the current chips. Only the first ' + INDEX.top.length + ' of ' + INDEX.total + ' rows are in this pane — ' + why + ' — so this is not a full answer.</p>';
    return;
  }
  var html = '<p class="count">' + entries.length + (entries.length === 1 ? ' match' : ' matches') + (parsed.text ? ' for \u201c' + nttEsc(parsed.text) + '\u201d' : '') + '</p><ul class="results">';
  for (var i = 0; i < entries.length; i++) html += '<li>' + nttRow(entries[i], parsed.text) + '</li>';
  out.innerHTML = html + '</ul>';
}

qInput.addEventListener('input', function () {
  update(SearchParse.parseQuery(qInput.value).chips);
});
var params = new URLSearchParams(window.location.search);
var q = params.get('q');
qInput.value = q || '';
update(SearchParse.parseQuery(q || '').chips);
nttWatch("__BOOTSTRAP_URL__", function (j) {
  if (loaded) return;
  bootLoaded = true;
  INDEX = j;
  current = j.top;
  refresh();
  refreshNote();
}, function () {
  bootLoaded = false;
  refreshNote();
});
fullPending = true;
nttWatch("__FULL_URL__", function (j) { fullPending = false; current = j; loaded = true; update(lastChips); refreshNote(); }, function () {
  fullPending = false;
  fullFailed = true;
  refreshNote();
});
</script>"#;
    let kinds_list = kinds_phrase(&suggest_kinds(entries));
    let script = script
        .replace("__BOOTSTRAP_URL__", bootstrap_url)
        .replace("__FULL_URL__", full_url)
        .replace("__KIND_LIST__", &kinds_list);
    design::shell(
        "Search the KB",
        "search",
        &(format!(r#"<div class="prose">
<p class="kicker">Search</p>
<h1>Search the KB</h1>
<p class="smallprint">Every named {kinds_list} in the KB, ranked by name match (exact, then prefix, then a mention), shortest name first within a tier. The parse shows as editable chips; the facets grow from the result set, not a fixed panel.</p>
<p id="status" class="count" role="status"></p>
<p id="index-note" hidden></p>
<ul id="chips" class="chips" aria-label="Parsed query"></ul>
<div id="facets"></div>
<div id="results"></div>
</div>"#) + &script),
        model.built_at(),
        model.build(),
        "",
    )
}

/// The visitor surface at /character/. The static bytes are deterministic
/// (no model data but the build footer); every character value is runtime
/// JS: the visitor brings their own addon dump, the page parses it with a
/// bounded Lua-table reader (no eval, the same cap table and named
/// refusal codes as `data/importer/scripts/wow_character_sync.py:128-153`,
/// plus `dump_unknown_root` — the root global must be `NotthottAddonDB`
/// (the current addon), `HermesAddonDB` (pre-v0.25.0), or
/// `NotthottDB` (the reboot fixture's name), stores a normalized
/// `notthott.character.v1` projection in localStorage, and renders it.
/// Zero user data server-side is the hard rule: the page performs no
/// network write, sets no cookie, and stamps nothing as game data —
/// visitor values carry `data-origin="visitor"` and the page carries no
/// `data-tier`/`data-source` at all. Absence is verbatim from the dump
/// format contract (`addon/DUMP-FORMAT.md`): an absent section is NOT
/// captured, an empty table is none, a missing `dumpedAt` is no age,
/// `clientUnloaded` is a stale flag, non-empty `errors` is a suspect
/// section. Export-first (schema 3), full-dump fallback for older addons.
const CHARACTER_PAGE: &str = r#"<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>my character — notthott</title>
{style}
</head>
<body class="night">
<header>
<h1><a href="/">notthott</a></h1>
<p class="sub">Your exported character state — read, stored and rendered entirely in this browser.</p>
{omnibar}
</header>
<main>
<div id="import-row">
  <label for="ntt-file">Bring your addon dump (NotthottAddon.lua; older HermesAddon.lua dumps still accepted — addon/DUMP-FORMAT.md):</label>
  <input id="ntt-file" type="file" aria-label="Addon dump file">
  <button id="ntt-import" type="button">Import pasted text</button>
</div>
<textarea id="ntt-paste" placeholder="…or paste the dump's text here (the whole file, from the root global to the closing brace)."
 aria-label="Paste the addon dump text"></textarea>
<p id="ntt-status" role="status"></p>
<div id="ntt-surface"></div>
<div id="ntt-crafts" aria-label="What your character can make"></div>
<select id="ntt-picker" aria-label="Stored character" hidden></select>
<button id="ntt-clear" type="button">Clear my character data</button>
<p class="hint" style="text-align:center">Item and profession names join against the KB
(built at %BUILT_AT%, KB build %BUILD%). Your character values are never sent anywhere —
the static server has no write path, and nothing here leaves your browser.</p>
</main>
<script src="/js/character-craft.js"></script>
<script>
var NTT_CHAR = (function () {
  'use strict';
  var STORE_KEY = 'notthott.character.v1';
  // The same cap table the importer's reader obeys
  // (data/importer/scripts/wow_character_sync.py:128-153); the two
  // projection caps are the storage contract in addon/DUMP-FORMAT.md.
  var CAPS = {
    maxBytes: 16 * 1024 * 1024,
    maxDepth: 64,
    maxNodes: 750000,
    maxEntries: 500000,
    maxCharacters: 200,
    wallMs: 30000,
    maxCharBytes: 512 * 1024,
    maxTotalBytes: 2 * 1024 * 1024
  };
  function refuse(code, detail) {
    var e = new Error(code + ': ' + detail);
    e.nttCode = code;
    throw e;
  }
  function esc(s) {
    return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;')
      .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }
  // ---- the Lua reader: the SavedVariables subset, no eval; caps are
  // checked while reading and every failure is a named refusal. ----
  function parseLua(text) {
    var t0 = Date.now();
    var i = 0, depth = 0, nodes = 0, entries = 0;
    var n = text.length;
    if (n > CAPS.maxBytes) {
      refuse('dump_too_large', n + ' characters, over the ' + CAPS.maxBytes + '-byte cap');
    }
    function ws() {
      while (i < n) {
        var c = text[i];
        if (c === ' ' || c === '\t' || c === '\r' || c === '\n') { i++; continue; }
        if (c === '-' && text[i + 1] === '-') { while (i < n && text[i] !== '\n') i++; continue; }
        break;
      }
    }
    function str() {
      var q = text[i]; i++;
      var out = '';
      while (i < n) {
        var c = text[i];
        if (c === '\\') {
          var e2 = text[i + 1];
          out += e2 === 'n' ? '\n' : e2 === 't' ? '\t' : e2;
          i += 2;
          continue;
        }
        if (c === q) { i++; return out; }
        out += c; i++;
      }
      refuse('dump_unparseable', 'unterminated string at byte ' + i);
    }
    function number() {
      var s = '';
      while (i < n && /[-+0-9.eExAaFf]/.test(text[i])) s += text[i++];
      var v = Number(s);
      if (!isFinite(v)) refuse('dump_unparseable', 'bad number ' + s);
      return v;
    }
    function value() {
      if (Date.now() - t0 > CAPS.wallMs) refuse('dump_too_slow', 'parsing exceeded ' + CAPS.wallMs + 'ms');
      ws();
      var c = text[i];
      if (c === '{') return table();
      if (c === '"' || c === "'") return str();
      if (/[-0-9]/.test(c)) return number();
      if (text.startsWith('true', i)) { i += 4; return true; }
      if (text.startsWith('false', i)) { i += 5; return false; }
      if (text.startsWith('nil', i)) { i += 3; return null; }
      refuse('dump_unparseable', 'unexpected ' + JSON.stringify(c) + ' at byte ' + i);
    }
    function count() {
      if (++entries > CAPS.maxEntries) refuse('dump_too_deep', 'over ' + CAPS.maxEntries + ' entries');
    }
    function table() {
      depth++;
      if (depth > CAPS.maxDepth) refuse('dump_too_deep', 'nesting deeper than ' + CAPS.maxDepth);
      if (++nodes > CAPS.maxNodes) refuse('dump_too_deep', 'over ' + CAPS.maxNodes + ' table nodes');
      i++;
      var obj = {};
      var maxIdx = 0;
      for (;;) {
        ws();
        if (i >= n) refuse('dump_unparseable', 'unterminated table at byte ' + i);
        if (text[i] === '}') { i++; depth--; return obj; }
        if (text[i] === '[') {
          i++; ws();
          var key = (text[i] === '"' || text[i] === "'") ? str() : number();
          ws();
          if (text[i] !== ']') refuse('dump_unparseable', 'expected ] at byte ' + i);
          i++; ws();
          if (text[i] !== '=') refuse('dump_unparseable', 'expected = at byte ' + i);
          i++;
          count();
          obj[key] = value();
        } else if (/[A-Za-z_]/.test(text[i])) {
          // A bare word is a KEY only when '=' follows it — the check is a
          // lookahead that never consumes the word (the reference reader,
          // wow_character_sync.py, matches `name\s*=` the same way), so
          // true/false/nil at ELEMENT position fall through to value()
          // and parse as values. Real captures carry exactly that shape
          // (legacy.discovery.readings = {0,{},false,} in addon 0.23.0).
          var j = i;
          while (j < n && /[A-Za-z0-9_]/.test(text[j])) j++;
          var k2 = j;
          while (k2 < n && (text[k2] === ' ' || text[k2] === '\t' ||
                            text[k2] === '\r' || text[k2] === '\n')) k2++;
          if (text[k2] === '=') {
            var s = text.slice(i, j);
            i = k2 + 1;
            count();
            obj[s] = value();
          } else {
            obj[++maxIdx] = value();
          }
        } else if (text[i] === '"' || text[i] === "'") {
          // a bare string at element start is an array VALUE, never a key
          // (Lua needs ["k"] brackets for string keys; real dumps carry
          // tables like {["requires"] = {"Bartering"}}).
          obj[++maxIdx] = str();
        } else if (text[i] === '{') {
          obj[++maxIdx] = table();
        } else if (/[-0-9]/.test(text[i])) {
          obj[++maxIdx] = number();
        } else {
          refuse('dump_unparseable', 'unexpected ' + JSON.stringify(text[i]) + ' at byte ' + i);
        }
        ws();
        if (text[i] === ',' || text[i] === ';') { i++; continue; }
        if (text[i] === '}') { i++; depth--; return obj; }
        refuse('dump_unparseable', 'expected , or } at byte ' + i);
      }
    }
    ws();
    var m = /^[A-Za-z_][A-Za-z0-9_]*/.exec(text.slice(i, i + 64));
    if (!m) refuse('dump_unparseable', 'no root global assignment found');
    var root = m[0];
    i += root.length;
    ws();
    if (text[i] !== '=') refuse('dump_unparseable', 'expected = after the root global ' + root);
    i++;
    var val = value();
    return { root: root, value: val };
  }
  // questsCompleted: sorted quest ids, delta-varint, base64 (Export.lua:31-61).
  function decodeCompleted(b64) {
    var bin;
    try { bin = atob(b64); } catch (e) {
      refuse('dump_unparseable', 'questsCompleted is not valid base64');
    }
    var ids = [], cur = 0, shift = 0, last = 0;
    for (var k = 0; k < bin.length; k++) {
      var b = bin.charCodeAt(k);
      cur += (b & 0x7f) * Math.pow(2, shift);
      if (b & 0x80) {
        shift += 7;
        if (shift > 42) refuse('dump_unparseable', 'questsCompleted varint is malformed');
        continue;
      }
      last += cur;
      ids.push(last);
      cur = 0; shift = 0;
    }
    return ids;
  }
  // A Lua table read back as a list: array-shaped tables come back either
  // as JS arrays or keyed "1".."k"; an EMPTY table is {} — the settled
  // discrepancy (addon/DUMP-FORMAT.md): it normalizes to an empty LIST,
  // never "not captured" and never a malformed dump. A dict-shaped table
  // (string keys) is returned as-is; the renderer names it honestly.
  function toList(o) {
    if (Array.isArray(o)) return o;
    if (o && typeof o === 'object') {
      var keys = Object.keys(o);
      for (var k = 0; k < keys.length; k++) {
        if (!/^[1-9][0-9]*$/.test(keys[k])) return o;
      }
      var nums = keys.map(Number).sort(function (a, b) { return a - b; });
      return nums.map(function (k2) { return o[String(k2)]; });
    }
    return null;
  }
  function num(v) { return typeof v === 'number' && isFinite(v) ? v : null; }
  function txt(v) { return v === undefined || v === null ? null : String(v); }
  function section(ex, full, key, map) {
    var raw = (ex && ex[key] !== undefined) ? ex[key] : full[key];
    if (raw === undefined) return null; // absent = not captured, never zero
    var list = toList(raw);
    if (list === null) return null;
    if (!Array.isArray(list)) return 'unreadable'; // captured, unrenderable shape
    return list.map(map);
  }
  // The addon's recipes window section, keyed by profession name. The lean
  // export (schema 3) does not carry it — the addon's Export.lua projects a
  // fixed field list — so the full character block is the only source. A
  // dump with no recipes block yields null; the page renders that as a
  // named gap, not as "no recipes".
  function projectRecipes(ex, full) {
    var raw = (ex && ex.recipes !== undefined) ? ex.recipes
      : (full ? full.recipes : undefined);
    if (raw === undefined || raw === null) return null;
    if (typeof raw !== 'object' || Array.isArray(raw)) return 'unreadable';
    var out = {};
    for (var key in raw) {
      if (!Object.prototype.hasOwnProperty.call(raw, key)) continue;
      var prof = raw[key];
      if (!prof || typeof prof !== 'object' || Array.isArray(prof)) {
        out[key] = 'unreadable';
        continue;
      }
      var list = toList(prof.recipes);
      out[key] = {
        name: txt(prof.name) || key,
        rank: num(prof.rank),
        maxRank: num(prof.maxRank),
        capturedAt: num(prof.capturedAt),
        recipes: Array.isArray(list) ? list.map(function (r) {
          if (!r || typeof r !== 'object') return 'unreadable';
          var reagents = toList(r.reagents);
          return {
            name: txt(r.name),
            id: num(r.id),
            itemId: num(r.itemId),
            canCraft: num(r.canCraft),
            rank: num(r.rank),
            levelRequired: num(r.levelRequired),
            cooldownSeconds: num(r.cooldownSeconds),
            reagents: Array.isArray(reagents) ? reagents.map(function (rg) {
              if (!rg || typeof rg !== 'object') return 'unreadable';
              return {
                id: num(rg.id !== undefined ? rg.id : rg.itemId),
                name: txt(rg.name),
                need: num(rg.need),
                have: num(rg.have)
              };
            }) : (reagents === null ? null : 'unreadable')
          };
        }) : 'unreadable'
      };
    }
    return out;
  }
  function projectCharacter(key, full, ex) {
    var src = ex || full;
    var c = {};
    var rawHeader = (ex && ex.character) ? ex.character : full.character;
    c.header = rawHeader && typeof rawHeader === 'object' && !Array.isArray(rawHeader)
      ? rawHeader : null;
    c.dumpedAt = num(ex && ex.capturedAt !== undefined ? ex.capturedAt : full.dumpedAt);
    c.stale = full.clientUnloaded === true;
    c.suspect = (full.errors && typeof full.errors === 'object' &&
      Object.keys(full.errors).length > 0) ? Object.keys(full.errors) : [];
    c.addonVersion = txt(src.addonVersion) ||
      (full.character && txt(full.character.addonVersion));
    c.clientBuild = txt(src.clientBuild) ||
      (full.character && txt(full.character.clientBuild));
    c.equipment = section(ex, full, 'equipment', function (r) {
      return {
        slot: r && txt(r.slot), id: num(r && r.id),
        durability: num(r && r.durability), maxDurability: num(r && r.maxDurability),
        transmog: r && txt(r.transmog)
      };
    });
    c.bags = section(ex, full, 'bags', function (b) {
      var items = toList(b && b.items);
      return {
        index: num(b && b.index),
        items: Array.isArray(items) ? items.map(function (it) {
          return { slot: num(it && it.slot), id: num(it && it.id), count: num(it && it.count) };
        }) : (items === null ? null : 'unreadable')
      };
    });
    c.professions = section(ex, full, 'professions', function (p) {
      return {
        id: num(p && (p.id !== undefined ? p.id : p.skillID)),
        rank: num(p && p.rank), maxRank: num(p && p.maxRank)
      };
    });
    c.reputation = section(ex, full, 'reputation', function (r) {
      return { name: r && txt(r.name), standing: r && txt(r.standing), value: num(r && r.value) };
    });
    c.recipes = projectRecipes(ex, full);
    if (ex && ex.questsCompleted !== undefined) {
      c.questsCompleted = typeof ex.questsCompleted === 'string'
        ? decodeCompleted(ex.questsCompleted) : 'unreadable';
    } else if (full.completedQuests !== undefined) {
      var cl = toList(full.completedQuests);
      c.questsCompleted = Array.isArray(cl)
        ? cl.map(function (v) { return num(typeof v === 'number' ? v : Number(v)); })
        : 'unreadable';
    } else {
      c.questsCompleted = null;
    }
    var openRaw = (ex && ex.questsOpen !== undefined) ? ex.questsOpen : full.quests;
    if (openRaw === undefined) {
      c.questsOpen = null;
    } else {
      var ol = toList(openRaw);
      c.questsOpen = Array.isArray(ol) ? ol.map(function (q) {
        var objs = toList(q && q.objectives);
        return {
          id: num(q && q.id),
          complete: q && typeof q.complete === 'boolean' ? q.complete : null,
          objectives: Array.isArray(objs) ? objs.map(function (o) {
            return { have: num(o && o.have), need: num(o && o.need),
                     done: o && typeof o.done === 'boolean' ? o.done : null };
          }) : (objs === null ? null : 'unreadable')
        };
      }) : 'unreadable';
    }
    return c;
  }
  function project(text, filename) {
    var parsed = parseLua(text);
    var root = parsed.root, db = parsed.value;
    if (root !== 'NotthottAddonDB' && root !== 'HermesAddonDB' && root !== 'NotthottDB') {
      refuse('dump_unknown_root', 'the dump opens ' + root +
        ' — this site reads NotthottAddonDB (the current addon), HermesAddonDB ' +
        '(pre-v0.25.0) or the fixture name NotthottDB');
    }
    if (!db || typeof db !== 'object' || Array.isArray(db)) {
      refuse('dump_not_a_table', 'the top-level value is not a table');
    }
    var chars = db.characters;
    if (!chars || typeof chars !== 'object') {
      refuse('dump_no_characters', 'no characters table found');
    }
    var keys = Object.keys(chars);
    if (keys.length === 0) refuse('dump_no_characters', 'the characters table is empty');
    if (keys.length > CAPS.maxCharacters) {
      refuse('dump_too_many_characters', keys.length + ' characters, over the ' +
        CAPS.maxCharacters + ' cap');
    }
    var exRoot = db.export && typeof db.export === 'object' && !Array.isArray(db.export)
      ? db.export : null;
    // The export block is trusted only when it declares the schema the
    // format contract names (addon/DUMP-FORMAT.md: schema 3, additive,
    // addon >= 0.22.0). Any other value — including a missing one — is a
    // NAMED refusal, never a silent render of the block's contents: a
    // fabricated export block would otherwise paint its own header over
    // the real full-dump character.
    if (exRoot && exRoot.schema !== 3) {
      refuse('export-schema-unsupported',
        'the export block declares schema ' + String(exRoot.schema) +
        ' — this reader reads schema 3 only (addon/DUMP-FORMAT.md)');
    }
    var state = {
      schema: 1,
      // No savedAt: a runtime clock must not generate a stored value (the
      // founding determinism rule); storage shape is versioned separately.
      source: { filename: filename || null, addonVersion: null, clientBuild: null },
      characters: {},
      selected: null
    };
    var sorted = keys.slice().sort();
    var total = 0;
    for (var k = 0; k < sorted.length; k++) {
      var name = sorted[k];
      var full = chars[name];
      if (!full || typeof full !== 'object' || Array.isArray(full)) {
        refuse('dump_not_a_table', 'characters[' + name + '] is not a table');
      }
      var ex = exRoot && exRoot[name] && typeof exRoot[name] === 'object' &&
        !Array.isArray(exRoot[name]) ? exRoot[name] : null;
      var c = projectCharacter(name, full, ex);
      var json = JSON.stringify(c);
      if (json.length > CAPS.maxCharBytes) {
        refuse('projection_too_large', name + ': ' + json.length +
          ' bytes projected, over the ' + CAPS.maxCharBytes +
          '-byte per-character cap — refused, never truncated');
      }
      total += json.length;
      if (total > CAPS.maxTotalBytes) {
        refuse('projection_too_large', 'total projection ' + total +
          ' bytes, over the ' + CAPS.maxTotalBytes +
          '-byte cap — refused, never truncated');
      }
      state.characters[name] = c;
      if (!state.source.addonVersion && c.addonVersion) state.source.addonVersion = c.addonVersion;
      if (!state.source.clientBuild && c.clientBuild) state.source.clientBuild = c.clientBuild;
    }
    state.selected = (typeof db.last === 'string' && state.characters[db.last])
      ? db.last : sorted[0];
    return state;
  }
  // ---- storage: localStorage, never a cookie, never the network. ----
  function readState() {
    try {
      var raw = localStorage.getItem(STORE_KEY);
      return raw ? JSON.parse(raw) : null;
    } catch (e) { return null; }
  }
  function writeState(s) {
    try { localStorage.setItem(STORE_KEY, JSON.stringify(s)); }
    catch (e) {
      refuse('storage_quota_exceeded',
        'the browser refused the write (quota); your previously saved state is untouched');
    }
  }
  function clearAll() {
    localStorage.removeItem(STORE_KEY);
    state = null;
  }
  var state = readState();
  function importText(text, filename) {
    var s = project(text, filename);
    writeState(s);
    state = s;
    return s;
  }
  // ---- the KB joins: static game data fetched GET-only; a sandboxed
  // pane that kills fetch degrades to a qualified absence, never a lie. ----
  var NAMES = null, PROFS = null, NAMES_LOADED = false, PROFS_LOADED = false;
  function loadJoin(url, cb) {
    try {
      fetch(url, { method: 'GET' }).then(function (r) {
        if (!r.ok) throw new Error('status ' + r.status);
        return r.json();
      }).then(function (j) { cb(j); }).catch(function () { cb(null); });
    } catch (e) { cb(null); }
  }
  // The one item-mention builder on this page, mirroring design::item_link:
  // the anchor carries the tooltip's facts and the tier class rides the
  // inner span, so no page-scoped anchor rule can outrank the colour. The
  // join (/item-names.json) carries the name, the client quality id, the
  // palette's class and the tier word — this script spells no colour and no
  // tier name itself, and never builds markup from innerHTML.
  function itemName(id) {
    var entry = (NAMES_LOADED && NAMES) ? NAMES[String(id)] : undefined;
    if (entry !== undefined && entry !== null) {
      var name = esc(entry.name);
      var cls = entry['class'] || '';
      var tier = entry.tier || '';
      var attrs = (entry.quality === null || entry.quality === undefined) ? '' :
        ' data-quality="' + entry.quality + '"' +
        (cls ? ' data-quality-class="' + cls + '"' : '') +
        (tier ? ' data-quality-name="' + esc(tier) + '"' : '');
      var mention = cls ? '<span class="' + cls + '">[' + name + ']</span>' : '[' + name + ']';
      return '<a class="item-link" data-item-id="' + id + '" data-item-name="' + name + '"' +
        attrs + ' href="/item/' + id + '/">' + mention + '</a>';
    }
    if (!NAMES_LOADED) {
      return '<span class="absent">the KB name join did not load here — item ' +
        id + ' shown without its name</span>';
    }
    return '<span class="absent">the KB records no name for item ' + id + '</span>';
  }
  function profName(id) {
    if (PROFS_LOADED && PROFS && PROFS[String(id)] !== undefined) {
      return esc(PROFS[String(id)]);
    }
    if (!PROFS_LOADED) {
      return '<span class="absent">the profession-name join did not load here — ' +
        'skill ' + id + ' shown without its name</span>';
    }
    return '<span class="absent">the KB records no profession name for skill ' + id + '</span>';
  }
  function secState(v, what) {
    if (v === null) {
      return '<tr><td colspan="3" class="absent">Not captured — your dump holds no ' +
        what + ' block.</td></tr>';
    }
    if (v === 'unreadable') {
      return '<tr><td colspan="3" class="absent">Captured, but in a shape this page does not render.</td></tr>';
    }
    if (v.length === 0) {
      return '<tr><td colspan="3" class="absent">None — your dump captured no entries here.</td></tr>';
    }
    return null;
  }
  function money(copper) {
    if (copper === null) return '<span class="absent">not captured</span>';
    var g = Math.floor(copper / 10000), s = Math.floor((copper % 10000) / 100);
    return g + 'g ' + s + 's ' + (copper % 100) + 'c';
  }
  var HEADER_ROWS = [
    ['name', 'Name'], ['nameFull', 'Full name'], ['level', 'Level'],
    ['classToken', 'Class'], ['raceToken', 'Race'], ['faction', 'Faction'],
    ['zone', 'Zone'], ['subZone', 'Subzone'], ['realmId', 'Realm id'],
    ['moneyCopper', 'Money'], ['xp', 'XP'], ['xpMax', 'XP max'],
    ['restedXp', 'Rested XP'], ['bindLocation', 'Bind location'],
    ['mapID', 'Map id'], ['x', 'X'], ['y', 'Y'], ['maxQuests', 'Max quests']
  ];
  function provenanceLine(c) {
    return 'From your exported character state · captured ' +
      (c.dumpedAt ? new Date(c.dumpedAt * 1000).toISOString() : 'time unknown') +
      ' · addon ' + esc(c.addonVersion || 'version unknown') +
      ' · client build ' + esc(c.clientBuild || 'build unknown');
  }
  function renderSurface() {
    var surface = document.getElementById('ntt-surface');
    var picker = document.getElementById('ntt-picker');
    if (!surface) return;
    if (!state || !state.characters || Object.keys(state.characters).length === 0) {
      surface.innerHTML = '<p class="state">No character state stored. Import your addon dump above — it stays in this browser.</p>';
      if (picker) picker.hidden = true;
      return;
    }
    var keys = Object.keys(state.characters).sort();
    if (keys.indexOf(state.selected) < 0) state.selected = keys[0];
    if (picker) {
      var opts = '';
      for (var i = 0; i < keys.length; i++) {
        opts += '<option value="' + esc(keys[i]) + '"' +
          (keys[i] === state.selected ? ' selected' : '') + '>' + esc(keys[i]) + '</option>';
      }
      picker.innerHTML = opts;
      picker.hidden = keys.length < 2;
    }
    var c = state.characters[state.selected];
    var h = c.header || {};
    var out = '<h2>' + esc(state.selected) + '</h2>';
    out += '<p class="origin-note" data-origin-label="visitor">' + esc(provenanceLine(c)) + '</p>';
    if (c.stale) {
      out += '<p class="warn">This block was marked clientUnloaded — it may be stale.</p>';
    }
    if (c.suspect.length > 0) {
      out += '<p class="warn">Suspect sections (the dump recorded errors): ' +
        c.suspect.map(esc).join(', ') + '.</p>';
    }
    out += '<table><caption class="origin-note">Character</caption><tbody>';
    for (var r2 = 0; r2 < HEADER_ROWS.length; r2++) {
      var field = HEADER_ROWS[r2][0], label = HEADER_ROWS[r2][1];
      var v = h[field];
      var shown;
      if (field === 'moneyCopper') shown = money(num(v));
      else if (v === undefined || v === null) shown = '<span class="absent">not captured</span>';
      else shown = esc(String(v));
      out += '<tr><th scope="row">' + label + '</th><td data-origin="visitor">' + shown + '</td></tr>';
    }
    out += '</tbody></table>';
    out += '<h2>Equipment</h2><table><tbody>';
    var eq = secState(c.equipment, 'equipment');
    if (eq) { out += eq; }
    else {
      for (var e3 = 0; e3 < c.equipment.length; e3++) {
        var row = c.equipment[e3];
        out += '<tr><th scope="row">' + esc(row.slot || 'slot ' + (e3 + 1)) +
          '</td><td data-origin="visitor">' +
          (row.id === null ? '<span class="absent">no item id captured</span>' : itemName(row.id)) +
          '</td><td data-origin="visitor">' +
          (row.durability === null ? '<span class="absent">durability not captured</span>'
            : esc(String(row.durability)) + ' / ' +
              (row.maxDurability === null ? '?' : esc(String(row.maxDurability)))) +
          '</td></tr>';
      }
    }
    out += '</tbody></table>';
    out += '<h2>Bags</h2>';
    var bg = secState(c.bags, 'bags');
    if (bg) { out += '<table><tbody>' + bg + '</tbody></table>'; }
    else {
      out += '<table><tbody>';
      for (var b2 = 0; b2 < c.bags.length; b2++) {
        var bag = c.bags[b2];
        out += '<tr><th scope="row">Bag ' + (bag.index === null ? b2 + 1 : bag.index) +
          '</th><td colspan="2" data-origin="visitor">';
        if (bag.items === null) {
          out += '<span class="absent">Captured, but in a shape this page does not render.</span>';
        } else if (bag.items.length === 0) {
          out += '<span class="absent">Empty — no items captured in this bag.</span>';
        } else {
          var parts = [];
          for (var it = 0; it < bag.items.length; it++) {
            var item = bag.items[it];
            parts.push((item.count === null ? '' : item.count + '× ') +
              (item.id === null ? '<span class="absent">no id</span>' : itemName(item.id)));
          }
          out += parts.join(', ');
        }
        out += '</td></tr>';
      }
      out += '</tbody></table>';
    }
    out += '<h2>Professions</h2><table><tbody>';
    var pf = secState(c.professions, 'professions');
    if (pf) { out += pf; }
    else {
      for (var p2 = 0; p2 < c.professions.length; p2++) {
        var prof = c.professions[p2];
        out += '<tr><th scope="row">' + (prof.id === null ? '<span class="absent">no skill id</span>' : profName(prof.id)) +
          '</th><td data-origin="visitor">' +
          (prof.rank === null ? '<span class="absent">rank not captured</span>' : esc(String(prof.rank))) +
          ' / ' + (prof.maxRank === null ? '<span class="absent">max not captured</span>' : esc(String(prof.maxRank))) +
          '</td><td data-origin="visitor">skill id ' + (prof.id === null ? 'not captured' : esc(String(prof.id))) + '</td></tr>';
      }
    }
    out += '</tbody></table>';
    out += '<h2>Reputation</h2><table><tbody>';
    var rp = secState(c.reputation, 'reputation');
    if (rp) { out += rp; }
    else {
      for (var r4 = 0; r4 < c.reputation.length; r4++) {
        var rep = c.reputation[r4];
        out += '<tr><th scope="row">' + (rep.name === null ? '<span class="absent">name not captured</span>' : esc(rep.name)) +
          '</th><td data-origin="visitor">' + (rep.standing === null ? '<span class="absent">standing not captured</span>' : esc(rep.standing)) +
          '</td><td data-origin="visitor">' + (rep.value === null ? '<span class="absent">value not captured</span>' : esc(String(rep.value))) + '</td></tr>';
      }
    }
    out += '</tbody></table>';
    out += '<h2>Quests</h2><table><tbody>';
    out += '<tr><th scope="row">Completed</th><td data-origin="visitor">' +
      (c.questsCompleted === null
        ? '<span class="absent">Not captured — your dump holds no completed-quests block.</span>'
        : (c.questsCompleted === 'unreadable'
          ? '<span class="absent">Captured, but in a shape this page does not render.</span>'
          : (c.questsCompleted.length === 0
            ? '<span class="absent">None — your dump captured no completed quests.</span>'
            : esc(String(c.questsCompleted.length)) + ' quests completed'))) +
      '</td></tr>';
    out += '<tr><th scope="row">Open</th><td data-origin="visitor">' +
      (c.questsOpen === null
        ? '<span class="absent">Not captured — your dump holds no quest-log block.</span>'
        : (c.questsOpen === 'unreadable'
          ? '<span class="absent">Captured, but in a shape this page does not render.</span>'
          : (c.questsOpen.length === 0
            ? '<span class="absent">None — your quest log was empty.</span>'
            : esc(String(c.questsOpen.length)) + ' quests open'))) +
      '</td></tr>';
    out += '</tbody></table>';
    out += '<p class="origin-note">“What can I make” below reads the full dump’s ' +
      'recipes window section when the dump has one — the lean export does ' +
      'not carry learned recipes, so an export-only block shows a named gap ' +
      'with the next step, never an empty list.</p>';
    surface.innerHTML = out;
    if (window.NotthottCraft && window.NotthottCraft.refresh) {
      window.NotthottCraft.refresh();
    }
  }
  function setStatus(msg) {
    var s = document.getElementById('ntt-status');
    if (s) s.innerHTML = msg;
  }
  function doImport(text, filename) {
    try {
      importText(text, filename);
      setStatus('Imported ' + Object.keys(state.characters).length +
        ' character(s) — stored in this browser only (localStorage), never sent anywhere.');
    } catch (e) {
      setStatus('Refused: ' + esc(e.nttCode || 'dump_unparseable') + ' — ' + esc(e.message));
    }
    renderSurface();
  }
  function wire() {
    var file = document.getElementById('ntt-file');
    var paste = document.getElementById('ntt-paste');
    var btn = document.getElementById('ntt-import');
    var clearBtn = document.getElementById('ntt-clear');
    var picker = document.getElementById('ntt-picker');
    if (file && typeof file.addEventListener === 'function') {
      file.addEventListener('change', function () {
        var f = file.files && file.files[0];
        if (!f) return;
        if (f.size > CAPS.maxBytes) {
          setStatus('Refused: dump_too_large — ' + esc(f.name) + ' is ' + f.size +
            ' bytes, over the ' + CAPS.maxBytes + '-byte cap.');
          return;
        }
        var r = new FileReader();
        r.onload = function () { doImport(String(r.result), f.name); };
        r.onerror = function () { setStatus('Refused: dump_unparseable — the file could not be read.'); };
        r.readAsText(f);
      });
    }
    if (btn && typeof btn.addEventListener === 'function') {
      btn.addEventListener('click', function () { doImport(paste ? paste.value || '' : '', null); });
    }
    if (clearBtn && typeof clearBtn.addEventListener === 'function') {
      clearBtn.addEventListener('click', function () {
        clearAll();
        setStatus('Cleared — the stored character state is deleted from this browser.');
        renderSurface();
      });
    }
    if (picker && typeof picker.addEventListener === 'function') {
      picker.addEventListener('change', function () {
        if (state && state.characters[picker.value]) {
          state.selected = picker.value;
          writeState(state);
        }
        renderSurface();
      });
    }
    renderSurface();
  }
  wire();
  loadJoin('/item-names.json', function (j) {
    if (j) { NAMES = j; NAMES_LOADED = true; }
    renderSurface();
  });
  loadJoin('/professions.json', function (j) {
    if (j) { PROFS = j; PROFS_LOADED = true; }
    renderSurface();
  });
  var api = {
    importText: importText,
    clear: clearAll,
    state: function () { return state; },
    renderSurface: renderSurface,
    setStatus: setStatus,
    project: project,
    decodeCompleted: decodeCompleted,
    CAPS: CAPS
  };
  if (typeof window !== 'undefined') window.NotthottCharacter = api;
  return api;
})();
</script>
{script}
{omnibar_script}
</body>
</html>
"#;

fn render_character_page(model: &ReadModel) -> String {
    CHARACTER_PAGE
        .replace("{style}", &design::css_links())
        .replace("{omnibar}", design::omnibar())
        .replace("{script}", &design::tooltip_script())
        .replace("{omnibar_script}", &design::omnibar_script())
        .replace("%BUILT_AT%", &esc(model.built_at()))
        .replace("%BUILD%", &esc(model.build()))
}

/// The repository root: the nearest directory above `start` that carries the
/// about content file. The renderer runs from the repo root or from
/// site/render (the gates), and both resolve here; a build that cannot find
/// the content file fails by name instead of rendering an empty page.
fn find_repo_root(start: &Path) -> Option<PathBuf> {
    let mut dir = Some(start);
    while let Some(current) = dir {
        if current.join("content").join("about.toml").is_file() {
            return Some(current.to_path_buf());
        }
        dir = current.parent();
    }
    None
}

/// The PNG header's width and height (IHDR at bytes 16..24). The about page
/// carries them as attributes so the image reserves its box before it loads;
/// they are read from the file, not hardcoded, so a re-export cannot
/// desynchronise the attributes from the asset.
fn png_dimensions(path: &Path) -> Option<(u32, u32)> {
    let bytes = std::fs::read(path).ok()?;
    if bytes.len() < 24 || &bytes[0..8] != b"\x89PNG\r\n\x1a\n" {
        return None;
    }
    let width = u32::from_be_bytes(bytes.get(16..20)?.try_into().ok()?);
    let height = u32::from_be_bytes(bytes.get(20..24)?.try_into().ok()?);
    Some((width, height))
}
