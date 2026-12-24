"""Ordered route registry and request dispatch for the Notthott HTTP server."""

from __future__ import annotations

import re
import sqlite3
from dataclasses import dataclass
from typing import Any, Callable


@dataclass
class RequestContext:
    """Shared request context passed to every surface route handler."""

    handler: Any
    path: str
    qs: dict[str, list[str]]
    conn: sqlite3.Connection | None = None
    fts_conn: sqlite3.Connection | None = None


@dataclass(frozen=True)
class Route:
    """Single ordered route entry in ``ROUTES``."""

    name: str
    matcher: Callable[[str], bool]
    handler: Callable[[RequestContext], None]
    requires_db: bool = True


def _build_routes() -> list[Route]:
    from . import (
        api_surface,
        ask_surface,
        coverage_surface,
        diff_surface,
        index_surface,
        misc_surface,
        records_surface,
        reputation_surface,
        search_surface,
        static_surface,
        trainers_surface,
        vendors_surface,
        zones_surface,
    )

    _icons_re = re.compile(r"/icons/(\d+)\.png")
    _vendor_re = re.compile(r"/vendor/((?:addons/(?:loaders|utils)/)?[A-Za-z0-9_.-]+\.js)")
    _map_art_re = re.compile(r"/map-art/(\d+)\.(?:png|webp)")

    return [
        # Pre-DB static routes (no DB dependency)
        Route("api.openapi", lambda p: p == "/api/v1/openapi.json", static_surface.handle_openapi_json, requires_db=False),
        Route("static.embed_js", lambda p: p == "/embed/tooltips.js", static_surface.handle_embed_js, requires_db=False),
        Route("static.embed_page", lambda p: p == "/embed", static_surface.handle_embed_page, requires_db=False),
        # DB-connected routes in exact first-match order
        Route("static.icons", lambda p: bool(_icons_re.fullmatch(p)), static_surface.handle_icon),
        Route("static.model_files", lambda p: p.startswith("/model-files/"), static_surface.handle_model_file),
        Route("static.vendor_js", lambda p: bool(_vendor_re.fullmatch(p)), static_surface.handle_vendor_js),
        Route("coverage.models", lambda p: p in ("/models/coverage", "/models/coverage/"), coverage_surface.handle_models_coverage),
        Route("coverage.page", lambda p: p in ("/coverage", "/coverage/"), coverage_surface.handle_coverage),
        Route("static.map_art", lambda p: bool(_map_art_re.fullmatch(p)), static_surface.handle_map_art),
        Route("misc.home", lambda p: p == "/", misc_surface.handle_home),
        Route("misc.dungeons_index", lambda p: p in ("/dungeons", "/dungeons/"), misc_surface.handle_dungeons_index),
        Route("vendors.index", lambda p: p in ("/vendors", "/vendors/"), vendors_surface.handle_vendors_index),
        Route("vendors.page", lambda p: p.startswith("/vendors/"), vendors_surface.handle_vendor_page),
        Route("trainers.index", lambda p: p in ("/trainers", "/trainers/"), trainers_surface.handle_trainers_index),
        Route("trainers.page", lambda p: p.startswith("/trainers/"), trainers_surface.handle_trainer_page),
        Route("reputation.index", lambda p: p in ("/reputation", "/reputation/"), reputation_surface.handle_reputation_page),
        Route("reputation.faction", lambda p: p.startswith("/factions/"), reputation_surface.handle_faction_page),
        Route("index.plurals", index_surface.match_index_path, index_surface.handle_index_page),
        Route("ask.page", lambda p: p == "/ask", ask_surface.handle_ask_page),
        Route("search.page", lambda p: p == "/search", search_surface.handle_search_page),
        Route("api.reputation", lambda p: p == "/api/v1/reputation", api_surface.handle_api_reputation),
        Route("api.factions", lambda p: p.startswith("/api/v1/factions/"), api_surface.handle_api_factions),
        Route("api.search", lambda p: p == "/api/v1/search", api_surface.handle_api_search),
        Route("api.vendors", lambda p: p == "/api/v1/vendors", vendors_surface.handle_api_vendors),
        Route("api.vendor", lambda p: p.startswith("/api/v1/vendors/"), vendors_surface.handle_api_vendor_record),
        Route("api.trainers", lambda p: p == "/api/v1/trainers", trainers_surface.handle_api_trainers),
        Route("api.trainer", lambda p: p.startswith("/api/v1/trainers/"), trainers_surface.handle_api_trainer_record),
        Route("api.coverage", lambda p: p == "/api/v1/coverage", api_surface.handle_api_coverage),
        Route("api.manifest", lambda p: p == "/api/v1/manifest", api_surface.handle_api_manifest),
        Route("api.ask", lambda p: p == "/api/v1/ask", api_surface.handle_api_ask),
        Route("api.browse_list", lambda p: p.rstrip("/") in ("/api/v1/quests", "/api/v1/items"), api_surface.handle_api_browse_list),
        Route("api.item_or_spell", lambda p: p.startswith("/api/v1/items/") or p.startswith("/api/v1/spells/"), api_surface.handle_api_item_or_spell),
        Route("api.quest", lambda p: p.startswith("/api/v1/quests/"), api_surface.handle_api_quest),
        Route("api.npc_or_object", lambda p: p.startswith("/api/v1/npcs/") or p.startswith("/api/v1/objects/"), api_surface.handle_api_npc_or_object),
        Route("api.dungeon", lambda p: p.startswith("/api/v1/dungeons/"), api_surface.handle_api_dungeon),
        Route("api.zone", lambda p: p.startswith("/api/v1/zones/"), api_surface.handle_api_zone),
        Route("api.item_set", lambda p: p.startswith("/api/v1/item-sets/"), api_surface.handle_api_item_set),
        Route("api.diff", lambda p: p == "/api/v1/diff" or p.startswith("/api/v1/diff/"), diff_surface.handle_api_diff),
        Route("api.data_releases", lambda p: p == "/api/v1/data-releases" or p.startswith("/api/v1/data-releases/"), diff_surface.handle_api_data_releases),
        Route("api.not_found", lambda p: p.startswith("/api/v1/"), api_surface.handle_api_not_found),
        Route("records.item_or_spell", lambda p: p.startswith("/items/") or p.startswith("/spells/"), records_surface.handle_item_or_spell_page),
        Route("zones.page", lambda p: p.startswith("/zones/"), zones_surface.handle_zone_page),
        Route("records.quest", lambda p: p.startswith("/quests/"), records_surface.handle_quest_page),
        Route("records.npc_or_object", lambda p: p.startswith("/npcs/") or p.startswith("/objects/"), records_surface.handle_npc_or_object_page),
        Route("records.dungeon", lambda p: p.startswith("/dungeons/"), records_surface.handle_dungeon_page),
        Route("records.item_sets_index", lambda p: p == "/item-sets", records_surface.handle_item_sets_page),
        Route("records.item_set", lambda p: p.startswith("/item-sets/"), records_surface.handle_item_set_page),
        Route("misc.corrections", lambda p: p == "/corrections", misc_surface.handle_corrections_page),
        Route("misc.admin_corrections", lambda p: p == "/admin/corrections", misc_surface.handle_admin_corrections_page),
        Route("diff.page", lambda p: p == "/diff", diff_surface.handle_diff_page),
        Route("releases.index", lambda p: p == "/data-releases", diff_surface.handle_data_releases_page),
        Route("releases.detail", lambda p: p.startswith("/data-releases/"), diff_surface.handle_data_release_detail_page),
        Route("misc.not_found", lambda _p: True, misc_surface.handle_not_found),
    ]


ROUTES: list[Route] = _build_routes()


def dispatch_pre_db(ctx: RequestContext) -> bool:
    """Dispatch pre-DB static routes. Returns True if a route handled the request."""
    for route in ROUTES:
        if not route.requires_db and route.matcher(ctx.path):
            route.handler(ctx)
            return True
    return False


def dispatch_db(ctx: RequestContext) -> bool:
    """Dispatch DB-connected routes in exact order. Returns True if handled."""
    for route in ROUTES:
        if route.requires_db and route.matcher(ctx.path):
            route.handler(ctx)
            return True
    return False
