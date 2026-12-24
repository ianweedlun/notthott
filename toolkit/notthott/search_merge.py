"""Score and merge search candidates across kinds.

The old implementation fetched items first and returned as soon as it hit the
result cap, so a short ID, an item with no sparse row, or a spell could be
hidden behind twenty item name matches. This module scores candidates by
ID/name specificity, de-duplicates by entity, merges all kinds, and keeps a
balanced (fair-share) share of each kind present.

Kind order extends owner decision D1 (items-first across tiers) to the world
kinds: ``item < spell < quest < npc < vendor < object < zone < faction < reputation
< item_set < dungeon`` (QA-UX-ROUND-39 YELLOW-1: ``vendor`` is the
world:eglink observed-vendor kind over the Oracle vendor index and sits
immediately after its parent ``npc`` kind).
Zones take the same tiering as every other kind (exact ID > exact name >
prefix > substring within the kind order, and exact-ID across kinds per
D1); the fair-share reserve guarantees a zone hit a slot on the capped
page alongside the other kinds.
Factions take the same tiering. ``reputation`` is the hub-view alias kind
over the same client ``Faction`` records (the ``/reputation`` hub lists
factions and each faction record page carries its reputation projection),
so both kinds resolve to ``/factions/{id}``; the fair-share reserve
guarantees each kind a slot on the capped page when it has a hit.
``vendor`` likewise resolves to ``/vendors/{npc_id}`` (the vendor record
page); its fair-share slot keeps an observed vendor hit visible even when
the same NPC name also hits the world ``npc`` kind.
"""

KIND_ORDER = ("item", "spell", "quest", "npc", "vendor", "object", "zone", "faction", "reputation", "item_set", "dungeon")


def _score(name: str | None, ident: int, query: str) -> int:
    """Higher is better: exact ID > exact name > prefix > substring > ID-only."""
    q = query.casefold()
    if str(ident) == query:
        return 4
    if not name:
        return 0
    folded = name.casefold()
    if folded == q:
        return 3
    if folded.startswith(q):
        return 2
    if q in folded:
        return 1
    return 0


def _deprecated(name: str | None) -> int:
    folded = (name or "").casefold()
    return 1 if folded.startswith("deprecated") or " deprecated" in folded else 0


def merge_search_rows(
    item_candidates: list[tuple[str | None, int]] | dict[str, list[tuple[str | None, int]]] | None = None,
    spell_candidates: list[tuple[str | None, int]] | None = None,
    query: str | None = None,
    limit: int | None = None,
    *,
    quest_candidates: list[tuple[str | None, int]] | None = None,
    npc_candidates: list[tuple[str | None, int]] | None = None,
    vendor_candidates: list[tuple[str | None, int]] | None = None,
    object_candidates: list[tuple[str | None, int]] | None = None,
    zone_candidates: list[tuple[str | None, int]] | None = None,
    faction_candidates: list[tuple[str | None, int]] | None = None,
    reputation_candidates: list[tuple[str | None, int]] | None = None,
    item_set_candidates: list[tuple[str | None, int]] | None = None,
    dungeon_candidates: list[tuple[str | None, int]] | None = None,
    candidates_by_kind: dict[str, list[tuple[str | None, int]]] | None = None,
) -> list[tuple[str, int, str | None]]:
    """Return (kind, id, name) rows capped at *limit*.

    Backwards-compatible call forms:

    * ``merge_search_rows(item_candidates, spell_candidates, query, limit)``
      (the original item/spell signature, unchanged behaviour), and
    * ``merge_search_rows({kind: candidates, ...}, None, query, limit)`` or
      ``merge_search_rows(..., candidates_by_kind={...})`` for all kinds.

    Ordering: exact-ID matches of any kind first, then kind order
    (item < spell < quest < npc < object), then tier (exact name > prefix >
    substring, deprecated names demoted inside their tier), then ID.

    Fair share: with ``n`` kinds having at least one candidate, each reserves
    ``max(1, limit // n)`` slots in rank order; remaining slots fill from the
    global rank order; the final list is re-sorted by the rank key and capped
    at ``limit``. For two kinds this is identical to the historical half-split.
    """
    # Resolve the flexible signature.
    by_kind: dict[str, list[tuple[str | None, int]]] = {}
    if isinstance(item_candidates, dict):
        by_kind.update(item_candidates)
        item_candidates = by_kind.get("item")
    if candidates_by_kind:
        by_kind.update(candidates_by_kind)
    if item_candidates is not None:
        by_kind.setdefault("item", list(item_candidates))
    if spell_candidates is not None:
        by_kind.setdefault("spell", list(spell_candidates))
    if quest_candidates is not None:
        by_kind.setdefault("quest", list(quest_candidates))
    if npc_candidates is not None:
        by_kind.setdefault("npc", list(npc_candidates))
    if vendor_candidates is not None:
        by_kind.setdefault("vendor", list(vendor_candidates))
    if object_candidates is not None:
        by_kind.setdefault("object", list(object_candidates))
    if zone_candidates is not None:
        by_kind.setdefault("zone", list(zone_candidates))
    if faction_candidates is not None:
        by_kind.setdefault("faction", list(faction_candidates))
    if reputation_candidates is not None:
        by_kind.setdefault("reputation", list(reputation_candidates))
    if item_set_candidates is not None:
        by_kind.setdefault("item_set", list(item_set_candidates))
    if dungeon_candidates is not None:
        by_kind.setdefault("dungeon", list(dungeon_candidates))
    if query is None or limit is None:
        raise TypeError("merge_search_rows requires query and limit")

    kind_index = {kind: idx for idx, kind in enumerate(KIND_ORDER)}

    best: dict[tuple[str, int], tuple[int, int, str, str | None]] = {}
    for kind in KIND_ORDER:
        for name, ident in by_kind.get(kind, ()):  # type: ignore[union-attr]
            row = (_score(name, int(ident), query), int(ident), kind, name)
            key = (row[2], row[1])
            if key not in best or row[0] > best[key][0]:
                best[key] = row
    # Any non-standard kind still merges, after the known kinds.
    for kind, candidates in by_kind.items():
        if kind in kind_index:
            continue
        for name, ident in candidates:
            row = (_score(name, int(ident), query), int(ident), kind, name)
            key = (row[2], row[1])
            if key not in best or row[0] > best[key][0]:
                best[key] = row

    def _rank(row: tuple[int, int, str, str | None]) -> tuple[int, int, int, int, int]:
        return (
            0 if row[0] == 4 else 1,          # exact-ID matches outrank kind
            kind_index.get(row[2], len(KIND_ORDER)),
            -row[0],                          # exact name > prefix > substring
            _deprecated(row[3]),
            row[1],                           # stable ID within a tier
        )

    scored = sorted(best.values(), key=_rank)
    present = [kind for kind in KIND_ORDER if kind in by_kind and by_kind[kind]]
    # Also count unknown kinds present (defensive; not used by the server).
    present += [k for k in by_kind if k not in kind_index and by_kind[k]]
    if not present:
        return []
    share = max(1, limit // len(present))

    selected: list[tuple[int, int, str, str | None]] = []
    seen: set[tuple[str, int]] = set()
    for kind in present:
        kind_sorted = [row for row in scored if row[2] == kind]
        for row in kind_sorted[:share]:
            key = (row[2], row[1])
            if key not in seen:
                selected.append(row)
                seen.add(key)
    for row in scored:
        if len(selected) >= limit:
            break
        key = (row[2], row[1])
        if key not in seen:
            selected.append(row)
            seen.add(key)

    selected.sort(key=_rank)
    return [(row[2], row[1], row[3]) for row in selected[:limit]]
