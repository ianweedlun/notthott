package askengine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------- held-backed layers
//
// These handlers read the pinned held exports (oracle items/trainers/quests and
// the world npc/quest tables) that the 13-kind PG statement model does not
// carry. All reads are deterministic and read-only.

// worldNPCByID returns the held world record for an npc id.
func worldNPCByID(id int64) (map[string]any, bool) {
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return nil, false
	}
	var name, zone, spawns, level sql.NullString
	err := db.QueryRow(`SELECT name, zone, spawns, level FROM npcs WHERE id = ?`, id).
		Scan(&name, &zone, &spawns, &level)
	if err != nil {
		return nil, false
	}
	rec := map[string]any{}
	if name.Valid {
		rec["name"] = name.String
	}
	if zone.Valid {
		if z, err := strconv.ParseInt(zone.String, 10, 64); err == nil {
			rec["zone"] = z
		}
	}
	if level.Valid {
		if l, err := strconv.Atoi(level.String); err == nil {
			rec["level"] = l
		}
	}
	if spawns.Valid {
		rec["spawns"] = spawns.String
	}
	return rec, len(rec) > 0
}

// worldQuestByID returns the held world quest record for an id.
func worldQuestByID(id int64) (map[string]any, bool) {
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return nil, false
	}
	var title, objective, description, givers, finishers, prereq, zone sql.NullString
	var level int64
	err := db.QueryRow(`SELECT title, COALESCE(objective_text,''), COALESCE(description,''),
		COALESCE(giver_npcs,''), COALESCE(finisher_npcs,''), COALESCE(prereq,''), zone, level
		FROM quests WHERE id = ?`, id).
		Scan(&title, &objective, &description, &givers, &finishers, &prereq, &zone, &level)
	if err != nil {
		return nil, false
	}
	rec := map[string]any{}
	if title.Valid {
		rec["title"] = title.String
	}
	if level != 0 {
		rec["level"] = level
	}
	if zone.Valid {
		if z, err := strconv.ParseInt(zone.String, 10, 64); err == nil {
			rec["zone"] = z
		}
	}
	// Keep the world objectives authoritative: an empty world objective is a
	// real gap and must surface as partial, not be replaced by a PG value.
	rec["objective_text"] = nullIfEmpty(objective.String)
	rec["description"] = nullIfEmpty(description.String)
	if givers.Valid {
		rec["givers"] = parseIDList(givers.String)
	}
	if finishers.Valid {
		rec["finishers"] = parseIDList(finishers.String)
	}
	if prereq.Valid {
		rec["prereq"] = parseIDList(prereq.String)
	}
	return rec, len(rec) > 0
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// mergeWorldRecord overlays held world data onto a PG record for npc/quest facts.
func mergeWorldRecord(rec *RecordData, kind string) *RecordData {
	if rec == nil {
		return rec
	}
	if kind == "npc" {
		if w, ok := worldNPCByID(rec.ID); ok {
			for k, v := range w {
				if _, exists := rec.Fields[k]; !exists || v == nil {
					rec.Fields[k] = v
				}
			}
			// The world level is authoritative when present.
			if lvl, ok := w["level"]; ok {
				rec.Fields["level"] = lvl
			}
			if zone, ok := w["zone"]; ok {
				rec.Fields["zone"] = zone
			}
		}
	}
	if kind == "quest" {
		if w, ok := worldQuestByID(rec.ID); ok {
			for k, v := range w {
				if k == "objective_text" || k == "description" || k == "title" || k == "level" || k == "zone" || k == "givers" || k == "finishers" || k == "prereq" {
					rec.Fields[k] = v
				}
			}
		}
	}
	return rec
}

// ---------------------------------------------------------------- trainers
//
// oracle_trainer_services maps spell -> trainer npc ids with the rank text and
// costs; the Python head reads the same table.

type trainerServiceRow struct {
	NPCCount int
	NPCIDs   []int64
	Ranks    []string
}

func queryTrainersForSpell(ctx context.Context, spellID int64) (*trainerServiceRow, error) {
	hl := openHeldLayers()
	db := hl.oracleDB()
	if db == nil {
		return nil, nil
	}
	rows, err := db.Query(`SELECT npc_id, rank_text FROM oracle_trainer_services WHERE spell_id = ? ORDER BY npc_id`, spellID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &trainerServiceRow{}
	seen := map[int64]bool{}
	for rows.Next() {
		var npcID int64
		var rank sql.NullString
		if err := rows.Scan(&npcID, &rank); err != nil {
			continue
		}
		if !seen[npcID] {
			seen[npcID] = true
			out.NPCIDs = append(out.NPCIDs, npcID)
		}
		if rank.Valid {
			out.Ranks = append(out.Ranks, rank.String)
		}
	}
	out.NPCCount = len(out.NPCIDs)
	return out, rows.Err()
}

// QueryTrainersTaughtBy answers "who teaches / where do I train <spell>".
func (s *Oracle2Store) QueryTrainersTaughtBy(ctx context.Context, rec *RecordData) (*Response, error) {
	if rec == nil {
		return nil, nil
	}
	tr, err := queryTrainersForSpell(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	if tr == nil || tr.NPCCount == 0 {
		return &Response{Status: "not_found", Intent: "trainers.taught_by", Reason: "trainer_not_found"}, nil
	}
	entities := make([]Entity, 0, tr.NPCCount)
	names := make([]string, 0, tr.NPCCount)
	for _, id := range tr.NPCIDs {
		name := ""
		if w, ok := worldNPCByID(id); ok {
			if n, ok := w["name"].(string); ok {
				name = n
			}
		}
		if name == "" {
			name = fmt.Sprintf("NPC %d", id)
		}
		names = append(names, name)
		entities = append(entities, Entity{Kind: "npc", ID: id, Name: name, Href: fmt.Sprintf("/npcs/%d", id)})
	}
	fields := map[string]any{
		"recorded_count": tr.NPCCount,
		"trainers":       names,
	}
	return &Response{
		Status:   "answered",
		Intent:   "trainers.taught_by",
		Entity:   &Entity{Kind: "spell", ID: rec.ID, Name: rec.Name, Href: kindHref("spell", rec.ID)},
		Entities: entities,
		Fields:   fields,
	}, nil
}

// ---------------------------------------------------------------- reputation
//
// Reputation facts combine the PG reputation entities with the oracle quest
// reputation_rewards and conflict records.

type reputationCounts struct {
	QuestCount    int
	ConflictCount int
}

func oracleReputationCounts(faction int64) reputationCounts {
	hl := openHeldLayers()
	db := hl.oracleDB()
	if db == nil {
		return reputationCounts{}
	}
	counts := reputationCounts{}
	// Quest count: the chosen-layer quests that reward the faction.
	qrows, err := db.Query(`SELECT reputation_rewards FROM quests`)
	if err != nil {
		return reputationCounts{QuestCount: reputationQuestCount(db, faction)}
	}
	defer qrows.Close()
	for qrows.Next() {
		var raw sql.NullString
		if err := qrows.Scan(&raw); err != nil {
			continue
		}
		if raw.Valid && reputationArrayHasFaction(raw.String, faction) {
			counts.QuestCount++
		}
	}
	// Conflict count: every quest reputation conflict where the faction appears
	// in either layer and the amounts differ. The other layer may carry the
	// faction even when the chosen-layer quest row omits it, so conflicts are
	// counted from the conflict rows themselves rather than only from chosen
	// quests that happen to list the faction.
	confRows, err := db.Query(`SELECT entity_id, chosen_value, other_value FROM oracle_conflicts
		WHERE kind='quest' AND field='reputation_rewards'`)
	if err != nil {
		return counts
	}
	defer confRows.Close()
	for confRows.Next() {
		var eid int64
		var chosen, other sql.NullString
		if err := confRows.Scan(&eid, &chosen, &other); err != nil {
			continue
		}
		cv, ov := chosen.String, other.String
		if !reputationArrayHasFaction(cv, faction) && !reputationArrayHasFaction(ov, faction) {
			continue
		}
		if factionAmountDiffers(cv, ov, faction) {
			counts.ConflictCount++
		}
	}
	return counts
}

func reputationQuestCount(db *sql.DB, faction int64) int {
	rows, err := db.Query(`SELECT reputation_rewards FROM quests`)
	if err != nil {
		return 0
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var raw sql.NullString
		if err := rows.Scan(&raw); err != nil {
			continue
		}
		if raw.Valid && reputationArrayHasFaction(raw.String, faction) {
			n++
		}
	}
	return n
}

// reputationArrayHasFaction reports whether a stored reputation_rewards JSON
// array contains the faction (object or [faction, amount] pair form).
func reputationArrayHasFaction(raw string, faction int64) bool {
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return false
	}
	for _, el := range arr {
		var obj map[string]any
		if json.Unmarshal(el, &obj) == nil {
			if f, ok := obj["faction"].(float64); ok && int64(f) == faction {
				return true
			}
			continue
		}
		var pair []json.RawMessage
		if json.Unmarshal(el, &pair) == nil && len(pair) >= 2 {
			var f int64
			if json.Unmarshal(pair[0], &f) == nil && f == faction {
				return true
			}
		}
	}
	return false
}

func factionAmountDiffers(chosen, other string, faction int64) bool {
	a := reputationArrayAmount(chosen, faction)
	b := reputationArrayAmount(other, faction)
	if a == nil && b == nil {
		return false
	}
	// A faction present in one layer and absent in the other is a conflict:
	// the chosen and other layers disagree about whether the quest rewards it.
	if a == nil || b == nil {
		return true
	}
	return *a != *b
}

func reputationArrayAmount(raw string, faction int64) *float64 {
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return nil
	}
	for _, el := range arr {
		var obj map[string]any
		if json.Unmarshal(el, &obj) == nil {
			if f, ok := obj["faction"].(float64); ok && int64(f) == faction {
				if a, ok := obj["amount"].(float64); ok {
					return &a
				}
			}
			continue
		}
		var pair []json.RawMessage
		if json.Unmarshal(el, &pair) == nil && len(pair) >= 2 {
			var f int64
			if json.Unmarshal(pair[0], &f) == nil && f == faction {
				var a float64
				if json.Unmarshal(pair[1], &a) == nil {
					return &a
				}
			}
		}
	}
	return nil
}

var reputationEntityRe = regexp.MustCompile(`(?i)^faction\s+#?(\d+)$`)

var reputationLeadRe = regexp.MustCompile(`(?i)^(?:which\s+)?(?:quests?|quest\s+lines?)\s+(?:give|rewards?|award|grants?|grant)\s+(?:for\s+)?(?:the\s+)?(?:faction\s+)?(?:of\s+)?`)

// normalizeReputationQuery strips a leading "which quests give ..." lead-in so a
// quest-oriented reputation question still resolves the faction by name.
func normalizeReputationQuery(target string) string {
	t := strings.TrimSpace(target)
	for {
		next := strings.TrimSpace(reputationLeadRe.ReplaceAllString(t, ""))
		if next == t {
			return t
		}
		t = next
	}
}

// QueryReputation answers a reputation query from the PG reputation entities
// plus the oracle quest/conflict counts.
func (s *Oracle2Store) QueryReputation(ctx context.Context, target string) (*Response, error) {
	target = strings.TrimSpace(target)
	if idOnly, err := strconv.ParseInt(target, 10, 64); err == nil && idOnly > 0 && idOnly < 100000 {
		target = "faction " + target
	}
	if m := reputationEntityRe.FindStringSubmatch(target); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			name := ""
			_ = s.pool.QueryRow(ctx, `SELECT value_json::text FROM statements
				WHERE kind='reputation' AND property='name' AND entity_id::bigint = $1 LIMIT 1`, id).Scan(&name)
			name = strings.Trim(name, "\"")
			rec := &RecordData{Kind: "reputation", ID: id, Name: name, Fields: map[string]any{"name": name}}
			return buildReputationResponse(ctx, rec)
		}
	}
	// Resolve by name among PG reputation entities.
	lookup := func(pattern string) ([]int64, error) {
		rows, err := s.pool.Query(ctx, `SELECT DISTINCT entity_id::bigint FROM statements
			WHERE kind='reputation' AND property='name' AND lower(replace(value_json::text, '"', '')) LIKE $1`,
			pattern)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err == nil {
				out = append(out, id)
			}
		}
		return out, rows.Err()
	}
	ids, err := lookup("%" + strings.ToLower(target) + "%")
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		// "which quests give Wildhammer Clan reputation?" captures the lead-in
		// with the faction; strip it before the name lookup so the faction
		// resolves instead of falling through to faction_not_found.
		if norm := normalizeReputationQuery(target); norm != target {
			ids, err = lookup("%" + strings.ToLower(norm) + "%")
			if err != nil {
				return nil, err
			}
		}
	}
	if len(ids) == 0 {
		// Fall back to the leading token so "Wildhammer Clan" resolves to the
		// faction whose canonical name drops the clan suffix.
		if parts := strings.Fields(target); len(parts) > 1 {
			ids, err = lookup("%" + strings.ToLower(parts[0]) + "%")
			if err != nil {
				return nil, err
			}
		}
	}
	if len(ids) == 0 {
		return &Response{Status: "not_found", Intent: "reputation", Reason: "faction_not_found"}, nil
	}
	if len(ids) > 1 {
		return &Response{Status: "ambiguous", Intent: "reputation", Reason: "faction_ambiguous", Candidates: reputationCandidates(ids)}, nil
	}
	name := ""
	if nerr := s.pool.QueryRow(ctx, `SELECT value_json::text FROM statements
		WHERE kind='reputation' AND property='name' AND entity_id::bigint = $1 LIMIT 1`, ids[0]).Scan(&name); nerr == nil {
		name = strings.Trim(name, "\"")
	}
	rec := &RecordData{Kind: "reputation", ID: ids[0], Name: name, Fields: map[string]any{"name": name}}
	return buildReputationResponse(ctx, rec)
}

func reputationCandidates(ids []int64) []Candidate {
	out := make([]Candidate, 0, len(ids))
	for _, id := range ids {
		out = append(out, Candidate{Kind: "reputation", ID: id, Href: fmt.Sprintf("/reputation/%d", id)})
	}
	return out
}

func buildReputationResponse(ctx context.Context, rec *RecordData) (*Response, error) {
	counts := oracleReputationCounts(rec.ID)
	status := "answered"
	if counts.ConflictCount > 0 {
		status = "partial"
	}
	fields := map[string]any{
		"rep_quest_count": counts.QuestCount,
		"conflict_count":  counts.ConflictCount,
	}
	return &Response{
		Status: status,
		Intent: "reputation",
		Entity: &Entity{Kind: "reputation", ID: rec.ID, Name: rec.Name, Href: kindHref("reputation", rec.ID)},
		Fields: fields,
	}, nil
}

// ---------------------------------------------------------------- rank
//
// RankItems reads the pinned oracle item table (item level, inventory type,
// required level) and returns the top items by item level.

var rankClassWordRe = regexp.MustCompile(`(?i)\b(?:weapon|weapons|armor|armour|plate|leather|mail|cloth)\b`)

func (s *Oracle2Store) RankItems(ctx context.Context, req RankRequest) (*RankResult, error) {
	if m := regexp.MustCompile(`(?i)level\s+(\d+)`).FindStringSubmatch(req.RawQuery); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			v := n
			req.MaxReqLevel = &v
		}
	}
	if req.InventoryType == nil && regexp.MustCompile(`(?i)\bchest\b`).MatchString(req.RawQuery) {
		v := 5
		req.InventoryType = &v
	}
	// Rank against the pinned client export (Item/ItemSparse), which carries
	// ClassID/SubclassID and the display fields. The PG statement model does
	// not carry item class/subclass and the held oracle items table lacks
	// them, so the held items table cannot answer class-scoped ranks. This
	// mirrors the Python head's rank query (Item JOIN ItemSparse).
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return nil, ErrLayerUnavailable
	}
	where := `s.ItemLevel IS NOT NULL AND s.Display_lang IS NOT NULL AND s.Display_lang NOT LIKE '%DEPRECATED%'`
	args := make([]any, 0, 4)
	if req.ClassID != nil {
		where += ` AND i.ClassID = ?`
		args = append(args, *req.ClassID)
	}
	if req.SubclassID != nil {
		where += ` AND i.SubclassID = ?`
		args = append(args, *req.SubclassID)
	}
	if req.InventoryType != nil {
		where += ` AND s.InventoryType = ?`
		args = append(args, *req.InventoryType)
	}
	if req.MaxReqLevel != nil {
		where += ` AND s.RequiredLevel IS NOT NULL AND s.RequiredLevel <= ?`
		args = append(args, *req.MaxReqLevel)
	}
	base := `SELECT s.ID, s.Display_lang, s.ItemLevel, s.RequiredLevel, i.InventoryType, i.ClassID, i.SubclassID
	  FROM Item i JOIN ItemSparse s ON s.ID = i.ID WHERE ` + where
	countQuery := `SELECT COUNT(*) FROM Item i JOIN ItemSparse s ON s.ID = i.ID WHERE ` + where
	var total int64
	if err := db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, err
	}
	query := base + ` ORDER BY s.ItemLevel DESC, s.ID ASC LIMIT ?`
	rows, err := db.Query(query, append(args, req.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := &RankResult{TotalMatching: int(total)}
	for rows.Next() {
		var id, ilvl, reqLevel, invType, classID, subClass sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&id, &name, &ilvl, &reqLevel, &invType, &classID, &subClass); err != nil {
			continue
		}
		fields := map[string]any{}
		if name.Valid {
			fields["name"] = name.String
		}
		if ilvl.Valid {
			fields["item_level"] = ilvl.Int64
		}
		if reqLevel.Valid {
			fields["required_level"] = reqLevel.Int64
		}
		if invType.Valid {
			fields["inventory_type"] = invType.Int64
		}
		if classID.Valid {
			fields["class_id"] = classID.Int64
		}
		if subClass.Valid {
			fields["subclass_id"] = subClass.Int64
		}
		res.Rows = append(res.Rows, RecordData{Kind: "item", ID: id.Int64, Name: name.String, Fields: fields})
	}
	return res, rows.Err()
}
