package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Deterministic NPC service-flag intents:
//
//	"is <npc> a vendor?" / "is <npc> an innkeeper?"   -> npc.service_flag
//	"what services does <npc> offer?" / "services of <npc>" -> npc.services
//
// Data comes from the held annot:foreverfraddons npc.service_flags statements
// (server npcflag-derived flags). No LLM, no realization guessing. Absence of a
// flag is NEVER asserted as "the NPC is not X": server npcflag data can be
// incomplete, so an absent flag answers status=partial with explicit
// non-absence wording.

const (
	intentNPCServicesFlag = "npc.service_flag"
	intentNPCServices     = "npc.services"

	npcServiceLayer      = "annot:foreverfraddons"
	npcServiceBuild      = "1.60.1.71542"
	npcServiceSource     = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc"
	npcServiceDerivation = "server_npcflag"
)

var (
	npcServiceFlagPattern  = regexp.MustCompile(`(?i)^is\s+(.+?)\s+(?:a|an)\s+(vendor|repairs?|innkeeper|banker|auctioneer|flight\s+master|stable\s+master|trainer|quest\s+giver)\s*\??$`)
	npcServiceListPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^what\s+services\s+does\s+(.+?)\s+(?:offer|have)\s*\??$`),
		regexp.MustCompile(`(?i)^services\s+(?:of|at)\s+(.+?)\s*\??$`),
	}
)

// npcServiceRoleCode maps the matched role phrase onto the machine service code
// used in npc.service_flags. ok=false for an unrecognized phrase (never guessed).
func npcServiceRoleCode(role string) (string, bool) {
	r := strings.Join(strings.Fields(strings.ToLower(role)), " ")
	switch r {
	case "vendor":
		return "vendor", true
	case "repair", "repairs":
		return "repair", true
	case "innkeeper":
		return "innkeeper", true
	case "banker":
		return "banker", true
	case "auctioneer":
		return "auctioneer", true
	case "flight master":
		return "flight_master", true
	case "stable master":
		return "stable_master", true
	case "trainer":
		return "trainer", true
	case "quest giver":
		return "quest_giver", true
	}
	return "", false
}

// npcServicesFromRecord extracts the parsed npc.service_flags payload from a
// resolved NPC record (decoded from v_field_provenance into RecordData.Fields).
func npcServicesFromRecord(rec *RecordData) (*oracle2.HeldNPCServices, bool) {
	if rec == nil {
		return nil, false
	}
	raw, ok := rec.Fields["service_flags"]
	if !ok || raw == nil {
		return nil, false
	}
	switch v := raw.(type) {
	case string:
		return oracle2.ParseNPCServicesValue(v)
	case map[string]any:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, false
		}
		return oracle2.ParseNPCServicesValue(string(b))
	}
	return nil, false
}

// npcServicesPreDispatch routes the anchored specific-NPC service phrasings.
// Runs early in dispatch (before broad NPC/fallback matchers) and fail-closes
// with its own intent once a pattern matches.
func npcServicesPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(text)
	if m := npcServiceFlagPattern.FindStringSubmatch(trimmed); m != nil {
		role, ok := npcServiceRoleCode(m[2])
		if !ok {
			return nil, false
		}
		target := cleanExTarget(leadingNPCWordRe.ReplaceAllString(cleanExTarget(m[1]), ""))
		if target == "" {
			return nil, false
		}
		resp := npcServiceFlagAnswer(ctx, store, target, role)
		resp.Query = trimmed
		return &resp, true
	}
	for _, pat := range npcServiceListPatterns {
		if m := pat.FindStringSubmatch(trimmed); m != nil {
			target := cleanExTarget(leadingNPCWordRe.ReplaceAllString(cleanExTarget(m[1]), ""))
			if target == "" {
				return nil, false
			}
			resp := npcServicesListAnswer(ctx, store, target)
			resp.Query = trimmed
			return &resp, true
		}
	}
	return nil, false
}

func npcResolveForServices(ctx context.Context, store Store, intent, target string) (*RecordData, *Response) {
	rec, cands, st := resolveExpandExact(ctx, store, "npc", strings.TrimSpace(target))
	if st == "ambiguous" {
		return nil, &Response{Status: "ambiguous", Intent: intent, Reason: "npc_ambiguous", Candidates: cands}
	}
	if st != "ok" || rec == nil {
		return nil, &Response{
			Status:      "not_found",
			Intent:      intent,
			Reason:      "npc_not_found",
			Suggestions: exSuggestRecords(ctx, store, "npc", target),
		}
	}
	return rec, nil
}

func npcServiceDisplayName(rec *RecordData) string {
	if rec != nil && strings.TrimSpace(rec.Name) != "" {
		return strings.TrimSpace(rec.Name)
	}
	if rec != nil {
		return fmt.Sprintf("NPC %d", rec.ID)
	}
	return "NPC"
}

func npcServiceProvenanceValues(svc *oracle2.HeldNPCServices) (layer, derivation, attribution, targetBuild, source string) {
	layer, derivation, attribution, targetBuild, source = npcServiceLayer, npcServiceDerivation,
		oracle2.ForeverFraddonsAttribution, npcServiceBuild, npcServiceSource
	if svc != nil {
		if svc.Derivation != "" {
			derivation = svc.Derivation
		}
		if svc.Attribution != "" {
			attribution = svc.Attribution
		}
		if svc.TargetBuild != "" {
			targetBuild = svc.TargetBuild
		}
		if svc.Source != "" {
			source = svc.Source
		}
		if svc.Layer != "" {
			layer = svc.Layer
		}
	}
	return
}

func npcServiceFields(rec *RecordData, svc *oracle2.HeldNPCServices) map[string]any {
	layer, derivation, attribution, targetBuild, source := npcServiceProvenanceValues(svc)
	return map[string]any{
		"npc_id":       rec.ID,
		"npc_name":     npcServiceDisplayName(rec),
		"layer":        layer,
		"derivation":   derivation,
		"attribution":  attribution,
		"target_build": targetBuild,
		"source":       source,
	}
}

func npcServiceListEntries(svc *oracle2.HeldNPCServices) []map[string]any {
	if svc == nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(svc.Services))
	for _, code := range svc.Services {
		out = append(out, map[string]any{"code": code, "label": oracle2.NPCServiceLabel(code)})
	}
	return out
}

// npcServiceFlagAnswer answers "is <npc> a <role>?". A recorded flag is
// status=answered; an absent flag (or no service_flags row) is status=partial
// with explicit non-absence wording — never a flat "no".
func npcServiceFlagAnswer(ctx context.Context, store Store, target, roleCode string) Response {
	const intent = intentNPCServicesFlag
	rec, fail := npcResolveForServices(ctx, store, intent, target)
	if fail != nil {
		return *fail
	}
	ent := entityFromRecord(rec)
	svc, hasRow := npcServicesFromRecord(rec)
	fields := npcServiceFields(rec, svc)
	label := oracle2.NPCServiceLabel(roleCode)
	fields["service"] = roleCode
	fields["service_label"] = label
	present := false
	total := 0
	if hasRow && svc != nil {
		total = len(svc.Services)
		for _, code := range svc.Services {
			if code == roleCode {
				present = true
				break
			}
		}
		fields["services_total"] = total
		fields["services"] = npcServiceListEntries(svc)
	} else {
		fields["services_total"] = 0
		fields["services"] = []map[string]any{}
	}
	fields["service_present"] = present

	ls := newLayerSet()
	layer, _, _, targetBuild, source := npcServiceProvenanceValues(svc)
	ls.add(layer, targetBuild, source)
	if !present {
		reason := "service_flag_not_recorded"
		if !hasRow {
			reason = "service_flags_not_recorded"
		}
		return Response{
			Status: "partial", Intent: intent, Reason: reason,
			Entity: &ent, Fields: fields,
			Provenance: ls.provenance(), Layers: ls.refs(),
		}
	}
	return Response{
		Status: "answered", Intent: intent,
		Entity: &ent, Fields: fields,
		Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

// npcServicesListAnswer answers "what services does <npc> offer?".
func npcServicesListAnswer(ctx context.Context, store Store, target string) Response {
	const intent = intentNPCServices
	rec, fail := npcResolveForServices(ctx, store, intent, target)
	if fail != nil {
		return *fail
	}
	ent := entityFromRecord(rec)
	svc, hasRow := npcServicesFromRecord(rec)
	fields := npcServiceFields(rec, svc)
	ls := newLayerSet()
	layer, _, _, targetBuild, source := npcServiceProvenanceValues(svc)
	ls.add(layer, targetBuild, source)
	if !hasRow || svc == nil || len(svc.Services) == 0 {
		fields["services_total"] = 0
		fields["services"] = []map[string]any{}
		return Response{
			Status: "partial", Intent: intent, Reason: "service_flags_not_recorded",
			Entity: &ent, Fields: fields,
			Provenance: ls.provenance(), Layers: ls.refs(),
		}
	}
	fields["services_total"] = len(svc.Services)
	fields["services"] = npcServiceListEntries(svc)
	fields["flags"] = svc.Flags
	return Response{
		Status: "answered", Intent: intent,
		Entity: &ent, Fields: fields,
		Provenance: ls.provenance(), Layers: ls.refs(),
	}
}

func npcServiceFlagHeadline(resp Response) (string, string) {
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	name := exStr(f["npc_name"])
	if name == "" && resp.Entity != nil {
		name = resp.Entity.Name
	}
	label := exStr(f["service_label"])
	build := exStr(f["target_build"])
	if build == "" {
		build = npcServiceBuild
	}
	attr := exStr(f["attribution"])
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	derivation := exStr(f["derivation"])
	if derivation == "" {
		derivation = npcServiceDerivation
	}
	if resp.Status != "answered" {
		main := fmt.Sprintf("No %s flag is recorded for %s in held server service-flag data", label, name)
		body := fmt.Sprintf("That is not proof the NPC lacks the service: server npcflag data can be incomplete. Checked annot:foreverfraddons nsvc (derivation %s, target build %s; %s). Server-derived flags, not a player-observed census in Forever.", derivation, build, attr)
		return main, body
	}
	main := fmt.Sprintf("Yes — recorded as a %s for %s (server service-flag data).", label, name)
	body := fmt.Sprintf("Flag recorded in annot:foreverfraddons nsvc (derivation %s, target build %s; %s). Server-derived flags, not a player-observed census in Forever.", derivation, build, attr)
	return main, body
}

func npcServicesHeadline(resp Response) (string, string) {
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	name := exStr(f["npc_name"])
	if name == "" && resp.Entity != nil {
		name = resp.Entity.Name
	}
	build := exStr(f["target_build"])
	if build == "" {
		build = npcServiceBuild
	}
	attr := exStr(f["attribution"])
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	derivation := exStr(f["derivation"])
	if derivation == "" {
		derivation = npcServiceDerivation
	}
	total := exIntDefault(f["services_total"], 0)
	entries := fieldRowList(f["services"])
	labels := make([]string, 0, len(entries))
	for _, e := range entries {
		if l := exStr(e["label"]); l != "" {
			labels = append(labels, l)
		}
	}
	if resp.Status != "answered" {
		main := fmt.Sprintf("No server service-flag data is held for %s", name)
		body := fmt.Sprintf("No service_flags row is recorded in annot:foreverfraddons nsvc (derivation %s, target build %s; %s) — that is not proof the NPC has no services, since server npcflag data can be incomplete. Server-derived flags, not a player-observed census in Forever.", derivation, build, attr)
		return main, body
	}
	main := fmt.Sprintf("%s — %d recorded service flag(s): %s", name, total, strings.Join(labels, ", "))
	body := fmt.Sprintf("Service flags from annot:foreverfraddons nsvc (derivation %s, target build %s; %s): %s. Server-derived flags, not a player-observed census in Forever.", derivation, build, attr, strings.Join(labels, ", "))
	return main, body
}
