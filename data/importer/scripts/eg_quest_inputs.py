#!/usr/bin/env python3
"""Rebuild the read model's quest-entity and quest-client-fact inputs from
Efficient Games' public EG Link output for World of Warcraft: Forever.

The producers of `quest-entities.json` and `quest-facts.json` lived in the
lost wow-leveling tree. Both files' public upstream is pinned and live:
`JIVESCORP/eg-link-output-wowf` (data from Efficient Games,
https://efficient.games, CC BY 4.0) — the same source the polestar
`forever-db` NOTICE.md credits. The clone is staged host-local at the commit
`vendor/MANIFEST.json` pins; this producer reduces it deterministically into
the two inputs the read model reads (`wow-sync/databases/polestar/data/forever/`),
each with a `*.source.json` manifest carrying the produced bytes' sha256, so a
file that drifts from its manifest refuses the join in `wow_read_build.py`
(the same corruption class as the quest merge and the durability extract).

What each input is reduced to:

- `quest-entities.json` — a name and giver authority behind an id, not a
  quest row. `names` comes from the EG `npcs` dataset (every NPC and object
  players opened a window at), `object_details.<locale>` (the server's cache
  answer for objects) and `item_hotfixes.<locale>` (names for items the
  client files lack); `links` comes from the `npcs` dataset's `offers`
  (quests given) and `takes` (quests ended) per NPC and object. A quest the
  merge leaves an empty start/end block on is exactly what the fallback
  links answer; a giver no player walked up to stays an honest absence.
- `quest-facts.json` — the client's own quest record: flavour text
  (`objectivesText`, `description`, `completionText`), `flags`, and the
  items `item_uses` saw the quest hand over. The client outranks the merge
  per AGENTS.md; within the client family, a newer client build outranks an
  older one of the same cache, and the loser of a disagreement is kept in
  `stale`, never merged or dropped (the predecessor ladder's shape, with the
  EG snapshots as the only cache tier this rebuild has).
- `npc-vendors.json` (`--vendors`) — the vendor stock the game's own caches
  recorded: which NPC sold which item, at what copper cost, in what stack
  size (`vendors` dataset, newest build wins per NPC). This is the only
  vendor-stock source left after the CMaNGOS retirement — the client tables
  carry no vendor list (`docs/data-precedence.md`, the census paragraph) and
  the read model joins it for the NPC pages' "what do they sell" section.

Determinism: input iteration is sorted by client build ascending, winners
are the newest non-empty value, ties are impossible (one file per build),
and the output is serialised with sorted keys. No clock is sampled — ages
come from the datasets' own `meta.collectedOn.last`. Two runs over the same
pinned clone produce byte-identical files and manifests.
"""
import json
import os
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
VENDOR_MANIFEST = REPO_ROOT / 'vendor/MANIFEST.json'
PRODUCT = 'wow_classic_beta'
# The vendors dataset is published for the live Forever product, whose build
# directories live under `data/wowf/` — not the classic-beta product the
# quest caches read. A build number is only comparable within its product.
VENDOR_PRODUCT = 'wowf'
LOCALE = 'enUS'
CLONE_NAME = 'eg-link-output-wowf'

# field maps: EG quest-cache field -> the facts record's field
QUEST_FIELDS = (
    ('objectivesText', 'objectives_text'),
    ('description', 'description'),
    ('completionText', 'completion_text'),
    ('flags', 'flags'),
)

ATTRIBUTION = ('Data from Efficient Games (https://efficient.games), '
               'licensed under CC BY 4.0.')

# Module flag: emit() writes npc-vendors.json only when a --vendors run set
# it. Default-off keeps the historical two-file emit byte-stable for the
# callers that pin it (importer_suite, byte_equality).
VENDORS_MODE = False


def sha(path):
    h = __import__('hashlib').sha256()
    with open(path, 'rb') as handle:
        for block in iter(lambda: handle.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


def clone_root(override=None):
    """The pinned EG clone's root, from the argument or the vendor pin."""
    if override:
        root = Path(override).expanduser()
        if not root.is_dir():
            raise SystemExit(f'eg_quest_inputs FAIL: {root} is not a directory')
        return root
    try:
        manifest = json.loads(VENDOR_MANIFEST.read_text(encoding='utf-8'))
    except (OSError, ValueError) as exc:
        raise SystemExit(f'eg_quest_inputs FAIL: vendor manifest unreadable: {exc}')
    for clone in manifest.get('clones') or []:
        if clone.get('name') == CLONE_NAME:
            root = REPO_ROOT / clone['path']
            if not root.is_dir():
                raise SystemExit(
                    f'eg_quest_inputs FAIL: the pinned {CLONE_NAME} clone is '
                    f'absent at {root} — stage it from {clone.get("upstream")} '
                    f'at {clone.get("commit")} (named absence, not a fallback)')
            head = (root / '.git/HEAD').exists() or (root / 'HEAD').exists()
            if not head:
                raise SystemExit(
                    f'eg_quest_inputs FAIL: {root} is not a git checkout')
            return root
    raise SystemExit(f'eg_quest_inputs FAIL: no "{CLONE_NAME}" clone in '
                     f'{VENDOR_MANIFEST}')


def builds(root):
    """The clone's client-build directories for the product, ascending."""
    base = root / 'data' / PRODUCT
    if not base.is_dir():
        raise SystemExit(f'eg_quest_inputs FAIL: no data/{PRODUCT} in the clone')
    found = sorted((p for p in base.iterdir() if p.is_dir()),
                   key=lambda p: tuple(int(part) for part in p.name.split('.')))
    if not found:
        raise SystemExit(f'eg_quest_inputs FAIL: no client builds under {base}')
    return found


def load(path):
    return json.loads(path.read_text(encoding='utf-8'))


def _newest_value(per_build):
    """(winner, loser) over {build: value}: newest non-empty wins, the newest
    differing value before it is the loser. Deterministic: builds ascend."""
    winner = loser = None
    for build in sorted(per_build, key=lambda b: tuple(
            int(part) for part in b.split('.'))):
        value = per_build[build]
        if value in (None, '', {}):
            continue
        if winner is None:
            winner = (build, value)
        elif value != winner[1]:
            loser = winner[1]  # the value the newest build displaced
            winner = (build, value)
    return winner, loser


def build_entities(root):
    """(document, facts) for quest-entities.json from the pinned clone."""
    names = {'npc': {}, 'object': {}, 'item': {}}
    links = {}
    collected = []
    for build_dir in builds(root):
        build = build_dir.name
        npcs_doc = None
        npcs_path = build_dir / 'npcs.json'
        if npcs_path.is_file():
            npcs_doc = load(npcs_path)
            collected.append(('npcs', build,
                              (npcs_doc.get('meta') or {}).get('collectedOn', {})
                              .get('last', '')))
            # Facts take the newest value: later builds overwrite earlier.
            for npc_id, rec in sorted((npcs_doc.get('npcs') or {}).items(),
                                      key=lambda kv: int(kv[0])):
                if rec.get('name'):
                    names['npc'][str(npc_id)] = rec['name']
                _absorb_links(links, rec, str(npc_id), 'npc')
            for obj_id, rec in sorted((npcs_doc.get('objects') or {}).items(),
                                      key=lambda kv: int(kv[0])):
                if rec.get('name'):
                    names['object'][str(obj_id)] = rec['name']
                _absorb_links(links, rec, str(obj_id), 'object')
            for obj_id, rec in sorted((npcs_doc.get('approached') or {}).items(),
                                      key=lambda kv: int(kv[0])):
                if rec.get('name'):
                    names['object'][str(obj_id)] = rec['name']
        details_path = build_dir / f'object_details.{LOCALE}.json'
        if details_path.is_file():
            doc = load(details_path)
            collected.append(('object_details', build,
                              (doc.get('meta') or {}).get('collectedOn', {})
                              .get('last', '')))
            for obj_id, rec in sorted((doc.get('objects') or {}).items(),
                                      key=lambda kv: int(kv[0])):
                if rec.get('name'):
                    names['object'][str(obj_id)] = rec['name']
        hotfix_path = build_dir / f'item_hotfixes.{LOCALE}.json'
        if hotfix_path.is_file():
            doc = load(hotfix_path)
            collected.append(('item_hotfixes', build,
                              (doc.get('meta') or {}).get('collectedOn', {})
                              .get('last', '')))
            for item_id, rec in sorted((doc.get('items') or {}).items(),
                                       key=lambda kv: int(kv[0])):
                if rec.get('status') == 'valid' and rec.get('name'):
                    names['item'][str(item_id)] = rec['name']
    document = {
        'about': 'A name and giver authority behind an id: entity names and '
                 'quest start/end links reduced from the pinned EG Link '
                 'output. Not a quest row: the quest itself still comes from '
                 'the KB or the merge, and both are stamped on the row.',
        'licence': 'CC BY 4.0',
        'attribution': ATTRIBUTION,
        'producer': 'data/importer/scripts/eg_quest_inputs.py --entities',
        'product': PRODUCT,
        'locale': LOCALE,
        'names': names,
        'links': links,
    }
    facts = {'collected': collected,
             'counts': {kind: len(found) for kind, found in names.items()},
             'links': len(links)}
    return document, facts


def _absorb_links(links, rec, entity_id, kind):
    """Union one record's offers/takes into the quest links index."""
    for field, side in (('offers', 'start'), ('takes', 'end')):
        for quest_id in sorted((rec.get(field) or {}), key=int):
            entry = links.setdefault(str(quest_id), {'start': [], 'end': []})
            pair = [kind, int(entity_id)]
            if pair not in entry[side]:
                entry[side].append(pair)
                entry[side].sort()


def build_facts(root):
    """(document, facts) for quest-facts.json from the pinned clone."""
    fields = {}     # quest id -> field -> {build: value}
    provided = {}   # quest id -> {item id}
    sources = {}
    collected = []
    for build_dir in builds(root):
        build = build_dir.name
        quests_path = build_dir / f'quests.{LOCALE}.json'
        if quests_path.is_file():
            doc = load(quests_path)
            meta = doc.get('meta') or {}
            collected.append(('quests', build, meta.get('collectedOn', {})
                              .get('last', '')))
            sources[f'snapshot/{CLONE_NAME}/{build}'] = {
                'build': build,
                'locale': meta.get('locale', LOCALE),
                'collected_last': meta.get('collectedOn', {}).get('last', ''),
                'attribution': meta.get('attribution', ATTRIBUTION),
            }
            for quest_id, rec in sorted((doc.get('quests') or {}).items(),
                                        key=lambda kv: int(kv[0])):
                per_quest = fields.setdefault(str(quest_id), {})
                for source_field, target_field in QUEST_FIELDS:
                    if source_field in rec:
                        per_quest.setdefault(target_field, {})[build] = \
                            rec[source_field]
        uses_path = build_dir / 'item_uses.json'
        if uses_path.is_file():
            doc = load(uses_path)
            collected.append(('item_uses', build,
                              (doc.get('meta') or {}).get('collectedOn', {})
                              .get('last', '')))
            for quest_id, items in sorted((doc.get('quests') or {}).items(),
                                          key=lambda kv: int(kv[0])):
                held = provided.setdefault(str(quest_id), set())
                for item_id in sorted(items, key=int):
                    held.add(int(item_id))
    quests_out = {}
    for quest_id in sorted(fields, key=int):
        per_quest = fields[quest_id]
        record = {}
        stale = {}
        winning_builds = []
        for _, target_field in QUEST_FIELDS:
            winner, loser = _newest_value(per_quest.get(target_field) or {})
            if winner is None:
                continue
            build, value = winner
            record[target_field] = value
            if loser is not None:
                stale[target_field] = loser
            winning_builds.append(build)
        if stale:
            record['stale'] = stale
        if winning_builds:
            # the row's source of record: the newest build that supplied
            # any carried field
            record['source'] = f'snapshot/{CLONE_NAME}/{max(
                winning_builds, key=lambda b: tuple(
                    int(part) for part in b.split(".")))}'
        if provided.get(quest_id):
            record['provided'] = sorted(provided[quest_id])
        if record:
            quests_out[str(quest_id)] = record
    document = {
        'about': 'The client’s own quest record — flavour text, completion '
                 'log, flags and the item a quest hands over — reduced from '
                 'the pinned EG Link output (the game’s caches of the '
                 'server’s answers, one file per client build). The client '
                 'outranks the merge; a newer build outranks an older one; '
                 'the loser of a disagreement is kept in `stale`.',
        'licence': 'CC BY 4.0',
        'attribution': ATTRIBUTION,
        'producer': 'data/importer/scripts/eg_quest_inputs.py --facts',
        'product': PRODUCT,
        'locale': LOCALE,
        'sources': sources,
        'scope': {'quests': len(quests_out),
                  'with_provided': sum(1 for r in quests_out.values()
                                       if r.get('provided')),
                  'with_stale': sum(1 for r in quests_out.values()
                                    if r.get('stale'))},
        'quests': quests_out,
    }
    facts = {'collected': collected, 'rows': len(quests_out)}
    return document, facts


def build_vendors(root):
    """(document, facts) for npc-vendors.json from the pinned clone.

    The `vendors` dataset is keyed per client build under the product's own
    directory (`data/wowf/` — the Forever product, not the classic-beta one
    the quest caches read). The NEWEST build is the whole answer: an NPC's
    stock in an older build is not merged into it (the entries carry no
    per-row build, so mixing builds would stamp old prices as new — the
    19-build union dropped 121 of the 177 current vendors and added 148
    older-build-only ones). Every entry keeps its cost map's own currency
    key: `6` is the dataset's primary price, and an entry recorded only
    under another standing keeps that key so the page can say which one it
    read. A record with no item id is counted and skipped, never guessed.
    """
    vendors = {}
    collected = []
    skipped_no_item = 0
    base = root / 'data' / VENDOR_PRODUCT
    if not base.is_dir():
        raise SystemExit(
            f'eg_quest_inputs FAIL: no data/{VENDOR_PRODUCT} in the clone')
    builds = sorted((p for p in base.iterdir() if p.is_dir()),
                    key=lambda p: tuple(
                        int(part) for part in p.name.split('.')))
    for build_dir in builds:
        path = build_dir / 'vendors.json'
        if not path.is_file():
            continue
        doc = load(path)
        meta = doc.get('meta') or {}
        collected.append(('vendors', build_dir.name,
                          (meta.get('collectedOn') or {}).get('last', '')))
    if not builds:
        raise SystemExit('eg_quest_inputs FAIL: no vendor build directories')
    build_dir = builds[-1]
    path = build_dir / 'vendors.json'
    doc = load(path)
    build = build_dir.name
    for npc_id, record in sorted((doc.get('vendors') or {}).items(),
                                 key=lambda kv: int(kv[0])):
        entries = []
        for key, entry in sorted((record.get('entries') or {}).items()):
            item_id = entry.get('itemId')
            if item_id is None:
                skipped_no_item += 1
                continue
            costs = entry.get('costs') or {}
            if '6' in costs:
                cost, currency = int(costs['6']), '6'
            elif costs:
                first = sorted(costs)[0]
                cost, currency = int(costs[first]), first
            else:
                cost, currency = None, None
            entries.append({'item': int(item_id), 'cost': cost,
                            'stack': entry.get('stack'),
                            'cost_currency': currency})
        vendors[str(int(npc_id))] = entries
    vendors = {npc: entries for npc, entries in vendors.items() if entries}
    document = {
        'about': 'Vendor stock as the game client cached it, reduced from '
                 f'the pinned public {CLONE_NAME} clone; the read model '
                 'refuses these bytes when the manifest\'s declared sha256 '
                 'disagrees with the file.',
        'attribution': ATTRIBUTION,
        'producer': 'data/importer/scripts/eg_quest_inputs.py --vendors',
        'product': PRODUCT,
        'build': build,
        'sources': collected,
        'scope': {'vendors': len(vendors),
                  'entries': sum(len(e) for e in vendors.values()),
                  'skipped_no_item': skipped_no_item},
        'vendors': vendors,
    }
    facts = {'collected': collected, 'rows': len(vendors), 'build': build}
    return document, facts


def write_json(path, document):
    """Sorted-key, one-space-indent UTF-8 JSON + newline; returns the sha256."""
    text = json.dumps(document, indent=1, sort_keys=True,
                      ensure_ascii=False) + '\n'
    path.write_text(text, encoding='utf-8')
    return sha(path)


def vendor_manifest(document, facts, data_sha, upstream_commit):
    """The `.source.json` for npc-vendors.json.

    Shared by the full `emit` and the `--vendors` mode so a vendors-only
    run can never leave the read model with data and no declared sha
    (which would render every vendor cell as a named absence).
    """
    return {
        'about': f'Reduced from the pinned public {CLONE_NAME} clone by '
                 'eg_quest_inputs.py; the read model refuses these bytes '
                 'when this declared sha256 disagrees with the file.',
        'licence': 'CC BY 4.0',
        'licence_url': 'https://creativecommons.org/licenses/by/4.0/',
        'attribution': ATTRIBUTION,
        'producer': document['producer'],
        'upstream': f'https://github.com/JIVESCORP/{CLONE_NAME}',
        'upstream_commit': upstream_commit,
        'product': PRODUCT,
        'locale': LOCALE,
        'collected_last': max((date for _, _, date in facts['collected']),
                              default=''),
        'rows': facts['rows'],
        'client_build': facts['build'],
        'scope': document['scope'],
        'sha256': data_sha,
    }


def emit(root, out_dir):
    """Write both inputs and their manifests; returns a summary dict."""
    out_dir = Path(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    summary = {}
    builders = (('quest-entities.json', build_entities),
                ('quest-facts.json', build_facts))
    if VENDORS_MODE:
        builders += (('npc-vendors.json', build_vendors),)
    for name, builder in builders:
        document, facts = builder(root)
        data_path = out_dir / name
        data_sha = write_json(data_path, document)
        upstream_commit = _clone_commit(root)
        manifest = {
            'about': f'Reduced from the pinned public {CLONE_NAME} clone by '
                     'eg_quest_inputs.py; the read model refuses these bytes '
                     'when this declared sha256 disagrees with the file.',
            'licence': 'CC BY 4.0',
            'licence_url': 'https://creativecommons.org/licenses/by/4.0/',
            'attribution': ATTRIBUTION,
            'producer': document['producer'],
            'upstream': f'https://github.com/JIVESCORP/{CLONE_NAME}',
            'upstream_commit': upstream_commit,
            'product': PRODUCT,
            'locale': LOCALE,
            'collected_last': max((date for _, _, date in facts['collected']),
                                  default=''),
        }
        if name == 'quest-entities.json':
            manifest['rows'] = sum(facts['counts'].values()) + facts['links']
            manifest['counts'] = facts['counts']
            manifest['quest_links'] = facts['links']
        elif name == 'npc-vendors.json':
            manifest = vendor_manifest(document, facts, data_sha, upstream_commit)
        else:
            manifest['rows'] = facts['rows']
        manifest['sha256'] = data_sha
        manifest_path = out_dir / name.replace('.json', '.source.json')
        write_json(manifest_path, manifest)
        summary[name] = {'sha256': data_sha, 'manifest': str(manifest_path),
                         **{k: v for k, v in manifest.items()
                            if k in ('rows', 'counts', 'quest_links')}}
    return summary


def _clone_commit(root):
    """The checkout's commit, from .git (deterministic: the pinned one)."""
    git_head = Path(root) / '.git'
    if not git_head.exists():
        return ''
    try:
        head = (git_head / 'HEAD').read_text(encoding='utf-8').strip()
        if head.startswith('ref: '):
            ref = git_head / head[5:]
            return ref.read_text(encoding='utf-8').strip()
        return head
    except OSError:
        return ''


def _write_synthetic_clone(root):
    """A tiny synthetic EG clone for the hermetic self-test."""
    data = root / 'data' / PRODUCT
    b1, b2 = data / '1.60.1.70001', data / '1.60.1.70002'
    b1.mkdir(parents=True)
    b2.mkdir(parents=True)
    (b1 / f'quests.{LOCALE}.json').write_text(json.dumps({
        'meta': {'collectedOn': {'last': '2026-01-01'},
                 'attribution': ATTRIBUTION, 'locale': LOCALE},
        'quests': {'7': {'objectivesText': 'old text', 'flags': 8,
                         'description': 'old desc'},
                   '9': {'objectivesText': 'nine text'}}}, indent=1,
        sort_keys=True) + '\n', encoding='utf-8')
    (b2 / f'quests.{LOCALE}.json').write_text(json.dumps({
        'meta': {'collectedOn': {'last': '2026-02-01'},
                 'attribution': ATTRIBUTION, 'locale': LOCALE},
        'quests': {'7': {'objectivesText': 'new text', 'flags': 8}}},
        indent=1, sort_keys=True) + '\n', encoding='utf-8')
    (b1 / 'npcs.json').write_text(json.dumps({
        'meta': {'collectedOn': {'last': '2026-01-01'}},
        'npcs': {'265': {'name': 'Farley', 'offers': {'7': {'title': 'x'}},
                         'takes': {'9': {}}}},
        'objects': {}, 'approached': {}}, indent=1, sort_keys=True) + '\n',
        encoding='utf-8')
    (b2 / 'npcs.json').write_text(json.dumps({
        'meta': {'collectedOn': {'last': '2026-02-01'}},
        'npcs': {'265': {'name': 'Innkeeper Farley'}},
        'objects': {'398': {'name': 'A Chest', 'offers': {'7': {}}}},
        'approached': {}}, indent=1, sort_keys=True) + '\n', encoding='utf-8')
    (b2 / 'item_uses.json').write_text(json.dumps({
        'meta': {'collectedOn': {'last': '2026-02-01'}},
        'quests': {'7': {'16333': {'uses': 1}}}}, indent=1,
        sort_keys=True) + '\n', encoding='utf-8')
    return b1, b2


def _self_test_mode() -> int:
    """Hermetic: ranking, links union, provided union, determinism."""
    checks = 0
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        b1, b2 = _write_synthetic_clone(root)
        doc, _ = build_facts(root)
        quest7 = doc['quests']['7']
        assert quest7['objectives_text'] == 'new text', quest7
        checks += 1
        assert quest7['stale'] == {'objectives_text': 'old text'}, quest7
        checks += 1
        assert quest7['flags'] == 8, quest7
        # description exists only in the older build: the older value is
        # still the newest non-empty answer, so it is carried un-staled
        assert quest7['description'] == 'old desc' \
            and 'stale' in quest7 and 'description' not in quest7['stale'], \
            quest7
        checks += 1
        assert quest7['provided'] == [16333], quest7
        checks += 1
        assert quest7['source'] == f'snapshot/{CLONE_NAME}/1.60.1.70002', quest7
        checks += 1
        # quest 9 exists only in the older build: its record still answers
        assert doc['quests']['9']['objectives_text'] == 'nine text'
        assert doc['quests']['9']['source'] == \
            f'snapshot/{CLONE_NAME}/1.60.1.70001'
        checks += 1
        edoc, _ = build_entities(root)
        assert edoc['names']['npc']['265'] == 'Innkeeper Farley'
        assert edoc['names']['object']['398'] == 'A Chest'
        checks += 1
        assert edoc['links']['7']['start'] == [['npc', 265], ['object', 398]]
        assert edoc['links']['9']['end'] == [['npc', 265]]
        checks += 1
        # Vendor reduction: the NEWEST build is the whole answer — an NPC that
        # exists only in an older build must not appear, and an older price
        # must not replace a newer one. Entries keep their cost map's own
        # currency key (6 is primary; another standing is kept, not dropped)
        # and an entry with no cost is a named absence (null), never skipped
        # or guessed. A record with no item id is counted and skipped.
        w1 = root / 'data' / VENDOR_PRODUCT / '1.60.1.70001'
        w2 = root / 'data' / VENDOR_PRODUCT / '1.60.1.70002'
        w1.mkdir(parents=True)
        w2.mkdir(parents=True)
        (w2 / 'vendors.json').write_text(
            json.dumps({
                'meta': {'collectedOn': {'last': '2026-02-01'}},
                'vendors': {'265': {'entries': {
                    'item:159': {'itemId': 159, 'costs': {'6': 23}, 'stack': 5},
                    'item:2512': {'itemId': 2512, 'costs': {'6': 9}},
                    'item:7': {'itemId': 7, 'costs': {'9': 100}},
                    'item:300': {'itemId': 300, 'costs': {}},
                    'item:400': {'costs': {'6': 5}},
                }}},
            }, indent=1, sort_keys=True) + '\n', encoding='utf-8')
        (w1 / 'vendors.json').write_text(
            json.dumps({
                'meta': {'collectedOn': {'last': '2026-01-01'}},
                'vendors': {
                    '265': {'entries': {
                        'item:159': {'itemId': 159, 'costs': {'6': 99},
                                     'stack': 5},
                    }},
                    '999': {'entries': {'item:159': {'itemId': 159,
                                                     'costs': {'6': 1}}}},
                },
            }, indent=1, sort_keys=True) + '\n', encoding='utf-8')
        vdoc, _ = build_vendors(root)
        assert vdoc['build'] == '1.60.1.70002', vdoc['build']
        assert vdoc['vendors']['265'] == [
            {'item': 159, 'cost': 23, 'stack': 5, 'cost_currency': '6'},
            {'item': 2512, 'cost': 9, 'stack': None, 'cost_currency': '6'},
            {'item': 300, 'cost': None, 'stack': None, 'cost_currency': None},
            {'item': 7, 'cost': 100, 'stack': None, 'cost_currency': '9'},
        ], vdoc['vendors']['265']
        assert '999' not in vdoc['vendors'], 'an older-build-only NPC leaked in'
        assert vdoc['scope']['skipped_no_item'] == 1, vdoc['scope']
        checks += 1
        # --vendors alone writes the manifest too (the reader refuses an
        # unmanifested data file and would render every cell as absent).
        out = root / 'out'
        rc = main(['--eg-root', str(root), '--out-dir', str(out), '--vendors'])
        assert rc == 0, rc
        assert (out / 'npc-vendors.json').is_file()
        manifest = json.loads((out / 'npc-vendors.source.json').read_text(
            encoding='utf-8'))
        assert manifest['sha256'] == sha(out / 'npc-vendors.json'), manifest
        assert manifest['rows'] == 1, manifest
        checks += 1
        # determinism: two emits over the same clone are byte-identical
        out1, out2 = root / 'out1', root / 'out2'
        first = emit(root, out1)
        second = emit(root, out2)
        for name in ('quest-entities.json', 'quest-facts.json'):
            assert (out1 / name).read_bytes() == (out2 / name).read_bytes(), \
                f'{name} is not byte-stable across runs'
            manifest = name.replace('.json', '.source.json')
            declared = json.loads((out1 / manifest).read_text(
                encoding='utf-8'))['sha256']
            assert declared == sha(out1 / name), \
                f'{manifest} does not declare the produced bytes'
        checks += 1
        def stable(summary):
            return {name: {k: v for k, v in info.items() if k != 'manifest'}
                    for name, info in summary.items()}
        assert stable(first) == stable(second), 'emit summary is not stable'
        checks += 1
    print(f'eg_quest_inputs self-test: {checks} checks passed '
          '(newest-build ranking, stale loser, provided union, '
          'entity link union, byte-identical double emit, '
          'manifest declares the produced sha)')
    return 0


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    if '--self-test' in argv:
        return _self_test_mode()
    override = None
    out_dir = REPO_ROOT / ('wow-sync/databases/polestar/data/forever')
    modes = [arg for arg in argv if arg in ('--entities', '--facts', '--vendors')]
    global VENDORS_MODE
    VENDORS_MODE = '--vendors' in modes
    if not modes:
        modes = ['--entities', '--facts']
    index = 0
    while index < len(argv):
        if argv[index] == '--eg-root' and index + 1 < len(argv):
            override = argv[index + 1]
            index += 2
        elif argv[index] == '--out-dir' and index + 1 < len(argv):
            out_dir = Path(argv[index + 1])
            index += 2
        else:
            index += 1
    root = clone_root(override)
    if modes == ['--entities']:
        document, facts = build_entities(root)
        out = Path(out_dir)
        out.mkdir(parents=True, exist_ok=True)
        data_sha = write_json(out / 'quest-entities.json', document)
        print(f'quest-entities.json sha256 {data_sha} '
              f'({facts["counts"]}, {facts["links"]} quest links)')
        return 0
    if modes == ['--facts']:
        document, facts = build_facts(root)
        out = Path(out_dir)
        out.mkdir(parents=True, exist_ok=True)
        data_sha = write_json(out / 'quest-facts.json', document)
        print(f'quest-facts.json sha256 {data_sha} ({facts["rows"]} rows)')
        return 0
    if modes == ['--vendors']:
        document, facts = build_vendors(root)
        out = Path(out_dir)
        out.mkdir(parents=True, exist_ok=True)
        data_sha = write_json(out / 'npc-vendors.json', document)
        manifest = vendor_manifest(document, facts, data_sha,
                                  _clone_commit(root))
        write_json(out / 'npc-vendors.source.json', manifest)
        print(f'npc-vendors.json sha256 {data_sha} '
              f'({facts["rows"]} vendors at build {facts["build"]})')
        return 0
    summary = emit(root, out_dir)
    for name, info in sorted(summary.items()):
        extra = (f' rows={info["rows"]}' if 'rows' in info
                 else f' counts={info["counts"]}')
        print(f'{name}: sha256 {info["sha256"]}{extra}')
    return 0


if __name__ == '__main__':
    sys.exit(main())
