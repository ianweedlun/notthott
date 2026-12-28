// Package developers serves the house-styled HTML Developer & API guide.
package developers

import (
	"net/http"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// buildVersion is the client build verified from /api/v1/manifest on this
// branch base. The served manifest remains the live source of truth.
const buildVersion = "1.60.1.71619"

// Routes exports the HTML Developer & API guide route. The API itself lives
// under /api/v1 (apiv1.Routes); this page is HTML only.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/developers", Handler: handleDevelopers},
	}
}

type endpointDoc struct {
	Path    string
	Returns string
	Example string
}

// endpointDirectory lists only endpoints that exist on this branch base and
// are verified to return HTTP 200 for the given example URL on preview.
var endpointDirectory = []endpointDoc{
	{"/api/v1/manifest", "Served build version, build_key, statement_count, release id, and available layers.", "/api/v1/manifest"},
	{"/api/v1/openapi.json", "The OpenAPI 3.1 JSON specification served live by this server.", "/api/v1/openapi.json"},
	{"/api/v1/coverage", "Machine-readable coverage matrix across kinds and surfaces.", "/api/v1/coverage"},
	{"/api/v1/search", "Ranked cross-kind search hits (query parameter q, limit up to 20).", "/api/v1/search?q=Frostbolt"},
	{"/api/v1/ask", "Deterministic single-turn answers as typed JSON envelopes (query parameter q).", "/api/v1/ask?q=mana+cost+of+Frostbolt"},
	{"/api/v1/items", "Item browse list; supports class, quality, slot, level filters and pagination.", "/api/v1/items?class=9"},
	{"/api/v1/items/{itemId}", "Item record fields with per-field provenance statements.", "/api/v1/items/2589"},
	{"/api/v1/spells/{spellId}", "Spell record fields with per-field provenance statements.", "/api/v1/spells/116"},
	{"/api/v1/quests", "Quest browse list; supports side, level and zone filters and pagination.", "/api/v1/quests"},
	{"/api/v1/quests/{questId}", "Quest record fields, objectives, links and provenance.", "/api/v1/quests/5"},
	{"/api/v1/npcs/{npcId}", "NPC record fields and provenance by NPC ID.", "/api/v1/npcs/3"},
	{"/api/v1/objects/{objectId}", "Game object record fields and provenance by object ID.", "/api/v1/objects/31"},
	{"/api/v1/zones/{zoneId}", "Zone record details by map or area ID.", "/api/v1/zones/12"},
	{"/api/v1/mounts", "Mount collection with optional q filter, limit and offset.", "/api/v1/mounts"},
	{"/api/v1/titles", "Title collection with optional q filter, limit and offset.", "/api/v1/titles"},
	{"/api/v1/pet-families", "Pet family collection with optional q filter, limit and offset.", "/api/v1/pet-families"},
	{"/api/v1/trainers", "Trainer index with zone filter and pagination (page_size up to 200).", "/api/v1/trainers"},
	{"/api/v1/trainers/{npcId}", "Spells taught by a specific trainer NPC ID.", "/api/v1/trainers/542"},
	{"/api/v1/vendors", "Vendor index with pagination (page_size up to 200).", "/api/v1/vendors"},
	{"/api/v1/travel/flights", "Measured flight durations from the InFlight layer (from, to, limit, offset).", "/api/v1/travel/flights?from=2&to=4"},
	{"/api/v1/diff", "Build or live_vs_era diff report; directional view with mode=build.", "/api/v1/diff?mode=build&view=directional"},
	{"/api/v1/compare", "Side-by-side field comparison of two records of one kind (kind, a, b).", "/api/v1/compare?kind=spell&a=116&b=133"},
	{"/api/v1/reputation", "Faction reputation overview (view=factions by default).", "/api/v1/reputation"},
	{"/api/v1/reputation?view=quests", "Reputation quest view filtered by faction and conflict flag.", "/api/v1/reputation?view=quests&faction=72&conflict=1"},
}

func handleDevelopers(w http.ResponseWriter, r *http.Request) {
	meta := render.PageMeta{
		Title:       "Developer & API guide",
		Description: "Free, keyless public JSON API documentation, OpenAPI specification link, endpoint directory, provenance and licensing for Notthott.",
		Build:       buildVersion,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DevelopersPage(meta).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
