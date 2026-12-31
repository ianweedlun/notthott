package corrections

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Data source: the Python head keeps corrections in an append-only JSONL
// audit log (`--audit`, default `corrections.jsonl`) — there is no database
// table. This surface reads and appends that same audit log
// (`NOTTHOTT_AUDIT_LOG`, default `corrections.jsonl`); a record page is never
// rewritten in place and nothing applies on its own.

var itemFields = map[string]bool{
	"class_id": true, "subclass_id": true, "material": true, "icon_id": true,
	"inventory_type": true, "name": true, "description": true,
	"item_level": true, "required_level": true, "quality_id": true,
}

var spellFields = map[string]bool{
	"name": true, "subtext": true, "description": true,
	"aura_description": true, "power_cost": true,
}

// sortedAllowedFields formats the accepted field names for the on-page hint so
// it can never drift from the validation maps above.
func sortedAllowedFields(fields map[string]bool) string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

// Querier abstracts build meta + current-value lookups for tests.
type Querier interface {
	QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	QueryFieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (for unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func getQuerier(ctx context.Context) Querier {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q
	}
	return nil
}

type pgQuerier struct{}

func (pgQuerier) QueryBuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return oracle2.BuildMeta{}, fmt.Errorf("database pool not configured")
	}
	return oracle2.QueryBuildMeta(ctx, pool)
}

func (pgQuerier) QueryFieldProvenance(ctx context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, fmt.Errorf("database pool not configured")
	}
	return oracle2.QueryFieldProvenance(ctx, pool, kind, entityID)
}

// Routes exports the corrections surface's HTTP routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/corrections", Handler: handleCorrections},
		{Method: http.MethodPost, Pattern: "/corrections", Handler: handleCorrectionsPost},
		{Method: http.MethodGet, Pattern: "/admin/corrections", Handler: handleAdminCorrections},
		{Method: http.MethodPost, Pattern: "/admin/corrections/{id}/review", Handler: handleAdminReviewPost},
	}
}

// Audit log path (env-resolved per request so the path is honest in tests/
// deployments without a shared-file flag change).

// CorrectionParams carries pre-filled form values from a record page link.
type CorrectionParams struct {
	Kind     string
	ID       string
	Field    string
	Current  string
	Proposed string
	Evidence string
	Notes    string
	// ErrorMsg, when set, renders an inline alert above the form while
	// echoing the submitted values back (400 validation re-render).
	ErrorMsg string
	// Log is the optional public read-only proposal log rendered below the form.
	Log *publicLogVM
}

// RecordedViewModel is the confirmation page after a proposal is appended.
type RecordedViewModel struct {
	Meta     render.PageMeta
	AuditID  string
	Kind     string
	ID       int64
	Field    string
	Current  string
	Proposed string
}

// AdminViewModel is the review queue page.
type AdminViewModel struct {
	Meta  render.PageMeta
	Rows  []AdminRow
	Count int
}

func buildMetaFor(ctx context.Context) oracle2.BuildMeta {
	if q := getQuerier(ctx); q != nil {
		if m, err := q.QueryBuildMeta(ctx); err == nil {
			return m
		}
		return oracle2.BuildMeta{}
	}
	if pool := platform.PoolFromContext(ctx); pool != nil {
		if m, err := oracle2.QueryBuildMeta(ctx, pool); err == nil {
			return m
		}
	}
	return oracle2.BuildMeta{}
}

func pageMetaFor(ctx context.Context, title string) render.PageMeta {
	m := buildMetaFor(ctx)
	return render.PageMeta{Title: title, Build: m.TargetBuild, StatementCount: m.StatementCount}
}

func handleCorrections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := strings.TrimSpace(q.Get("kind"))
	if kind == "" {
		kind = "item"
	}
	if kind != "item" && kind != "spell" {
		kind = "item"
	}
	params := CorrectionParams{
		Kind:  kind,
		ID:    strings.TrimSpace(q.Get("id")),
		Field: strings.TrimSpace(q.Get("field")),
	}
	page := 1
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p >= 1 {
		page = p
	}
	logVM := loadPublicLog(oracle2.ResolveAuditLogPath(), q.Get("log_kind"), page)
	if q.Get("format") == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if logVM.Unavailable {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "log_unavailable"})
			return
		}
		_ = json.NewEncoder(w).Encode(publicLogJSONResponse{
			Count:     logVM.Count,
			Page:      logVM.Page,
			PageSize:  logVM.PageSize,
			Returned:  logVM.Returned,
			Proposals: logVM.Proposals,
		})
		return
	}
	params.Log = &logVM
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := CorrectionsPage(pageMetaFor(r.Context(), "Corrections"), params).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// AuditEntry is one correction record in the append-only JSONL audit log.
type AuditEntry struct {
	AuditID   string `json:"audit_id"`
	Timestamp string `json:"timestamp"`
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	Field     string `json:"field"`
	Current   string `json:"current"`
	Proposed  string `json:"proposed"`
	Evidence  string `json:"evidence"`
	Notes     string `json:"notes"`
	Status    string `json:"status"`
	Submitter string `json:"submitter"`
}

// ReviewEntry is the review record appended to the audit log.
type ReviewEntry struct {
	AuditID string      `json:"audit_id"`
	Review  ReviewValue `json:"review"`
}

// ReviewValue is the review payload.
type ReviewValue struct {
	Status    string `json:"status"`
	Reviewer  string `json:"reviewer"`
	Timestamp string `json:"timestamp"`
	Note      string `json:"note"`
}

// AuditRecord is a parsed log line (correction or review, whichever it is).
type AuditRecord struct {
	AuditID  string
	Kind     string
	ID       string
	Field    string
	Current  string
	Proposed string
	Status   string
	Evidence string
	Notes    string
	IsReview bool
	Review   ReviewValue
}

// ReadAuditLog parses the append-only JSONL audit log. A missing file is an
// honest empty log; malformed lines are skipped (matching the Python head).
func ReadAuditLog(path string) ([]AuditRecord, error) {
	fh, err := os.Open(filepath.Clean(path))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer fh.Close()
	var out []AuditRecord
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			continue
		}
		rec := AuditRecord{}
		parseStr := func(k string) string {
			var s string
			if v, ok := raw[k]; ok {
				_ = json.Unmarshal(v, &s)
			}
			return s
		}
		rec.AuditID = parseStr("audit_id")
		rec.Kind = parseStr("kind")
		if v, ok := raw["id"]; ok {
			var num int64
			if err := json.Unmarshal(v, &num); err == nil {
				rec.ID = strconv.FormatInt(num, 10)
			} else {
				var s string
				if err := json.Unmarshal(v, &s); err == nil {
					rec.ID = s
				}
			}
		}
		rec.Field = parseStr("field")
		rec.Current = parseStr("current")
		rec.Proposed = parseStr("proposed")
		rec.Status = parseStr("status")
		rec.Evidence = parseStr("evidence")
		rec.Notes = parseStr("notes")
		if rv, ok := raw["review"]; ok && string(rv) != "null" {
			var review ReviewValue
			if err := json.Unmarshal(rv, &review); err == nil {
				rec.IsReview = true
				rec.Review = review
			}
		}
		out = append(out, rec)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05+00:00")
}

func newAuditID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
}

func appendAuditLine(path string, entry any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	fh, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer fh.Close()
	b, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = fh.Write(append(b, '\n'))
	return err
}

func fieldValueString(raw string) string {
	if v, ok := oracle2.DecodeJSONString(raw); ok {
		return v
	}
	return strings.TrimSpace(raw)
}

func errorPage(w http.ResponseWriter, r *http.Request, status int, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = ErrorPage(pageMetaFor(r.Context(), title), title, message).Render(r.Context(), w)
}

// correctionFormErrorPage re-renders the proposal form with an inline error
// banner (HTTP 400), preserving every typed value in params. Mirrors the GET
// render (public log page 1, kind "all") so the page below the form is identical.
func correctionFormErrorPage(w http.ResponseWriter, r *http.Request, params CorrectionParams, message string) {
	params.ErrorMsg = message
	logVM := loadPublicLog(oracle2.ResolveAuditLogPath(), "all", 1)
	params.Log = &logVM
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	if err := CorrectionsPage(pageMetaFor(r.Context(), "Corrections"), params).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// parseRecordRef extracts a positive record ID (and, when the input is a
// record link, the record kind) from the "ID or link" field. Plain digits
// return an empty kind so the form's kind handling applies unchanged; a
// pasted path or absolute URL must be exactly /<items|spells>/<digits> with
// an optional trailing slash (query/fragment are stripped by URL parsing).
// Only item/spell are supported kinds on this surface, so /quests/ and
// /npcs/ links are rejected like any other malformed reference.
func parseRecordRef(raw string) (id string, kind string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", fmt.Errorf("empty record reference")
	}
	isDigits := func(v string) bool {
		if v == "" {
			return false
		}
		for _, c := range v {
			if c < '0' || c > '9' {
				return false
			}
		}
		return true
	}
	positiveID := func(digits string) (string, error) {
		n, perr := strconv.ParseInt(digits, 10, 64)
		if perr != nil || n <= 0 {
			return "", fmt.Errorf("invalid record ID %q", digits)
		}
		return strconv.FormatInt(n, 10), nil
	}
	if isDigits(s) {
		id, err := positiveID(s)
		return id, "", err
	}
	var path string
	switch {
	case strings.Contains(s, "://"):
		u, perr := url.Parse(s)
		if perr != nil || u.Scheme == "" || u.Host == "" {
			return "", "", fmt.Errorf("invalid record link %q", raw)
		}
		path = u.Path
	case strings.HasPrefix(s, "/"):
		u, perr := url.Parse(s)
		if perr != nil {
			return "", "", fmt.Errorf("invalid record link %q", raw)
		}
		path = u.Path
	default:
		return "", "", fmt.Errorf("invalid record reference %q", raw)
	}
	parts := strings.Split(path, "/")
	// Strict shape: ["", "<plural>", "<digits>"] with optional trailing "".
	if len(parts) < 3 || parts[0] != "" || (len(parts) != 3 && !(len(parts) == 4 && parts[3] == "")) {
		return "", "", fmt.Errorf("invalid record link %q", raw)
	}
	switch parts[1] {
	case "items":
		kind = "item"
	case "spells":
		kind = "spell"
	default:
		return "", "", fmt.Errorf("invalid record link %q", raw)
	}
	if !isDigits(parts[2]) {
		return "", "", fmt.Errorf("invalid record link %q", raw)
	}
	id, err = positiveID(parts[2])
	if err != nil {
		return "", "", err
	}
	return id, kind, nil
}

func handleCorrectionsPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		errorPage(w, r, http.StatusBadRequest, "Bad request", "Malformed form submission.")
		return
	}
	// Echo params carry the raw submitted strings so a 400 re-render shows
	// exactly what was typed; validation below keeps using trimmed values.
	echoParams := CorrectionParams{
		Kind:     strings.TrimSpace(r.FormValue("kind")),
		ID:       r.FormValue("id"),
		Field:    r.FormValue("field"),
		Current:  r.FormValue("current"),
		Proposed: r.FormValue("proposed"),
		Evidence: r.FormValue("evidence"),
		Notes:    r.FormValue("notes"),
	}
	kind := strings.TrimSpace(r.FormValue("kind"))
	if kind == "" {
		kind = "item"
	}
	if kind != "item" && kind != "spell" {
		correctionFormErrorPage(w, r, echoParams, "Kind must be item or spell.")
		return
	}
	idStr, urlKind, err := parseRecordRef(r.FormValue("id"))
	if err != nil {
		correctionFormErrorPage(w, r, echoParams, "Record ID must be an integer.")
		return
	}
	// A pasted record link names its kind explicitly; it wins over the
	// kind select so the proposal is filed against the linked record.
	if urlKind != "" {
		kind = urlKind
		echoParams.Kind = kind
	}
	ident, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		correctionFormErrorPage(w, r, echoParams, "Record ID must be an integer.")
		return
	}
	field := strings.TrimSpace(r.FormValue("field"))
	allowed := itemFields
	if kind == "spell" {
		allowed = spellFields
	}
	if !allowed[field] {
		correctionFormErrorPage(w, r, echoParams, "Unknown field for this record kind.")
		return
	}
	proposed := strings.TrimSpace(r.FormValue("proposed"))
	evidence := strings.TrimSpace(r.FormValue("evidence"))
	notes := strings.TrimSpace(r.FormValue("notes"))
	currentRaw := r.FormValue("current")
	if proposed == "" {
		correctionFormErrorPage(w, r, echoParams, "Proposed value is required.")
		return
	}
	if evidence == "" {
		correctionFormErrorPage(w, r, echoParams, "Evidence is required.")
		return
	}

	ctx := r.Context()
	q := getQuerier(ctx)
	if q == nil {
		pool := platform.PoolFromContext(ctx)
		if pool == nil {
			errorPage(w, r, http.StatusServiceUnavailable, "Unavailable", "Database unavailable.")
			return
		}
		q = pgQuerier{}
	}
	rows, err := q.QueryFieldProvenance(ctx, kind, strconv.FormatInt(ident, 10))
	if err != nil {
		errorPage(w, r, http.StatusServiceUnavailable, "Unavailable", "Database unavailable.")
		return
	}
	current := ""
	found := false
	for _, row := range rows {
		if row.Property == field {
			found = true
			current = fieldValueString(row.ValueJSON)
			break
		}
	}
	if !found && len(rows) == 0 {
		errorPage(w, r, http.StatusNotFound, "Not available", fmt.Sprintf("No %s record with ID %d.", kind, ident))
		return
	}
	if currentRaw != "" && current != currentRaw {
		correctionFormErrorPage(w, r, echoParams,
			fmt.Sprintf("Current value does not match the record (current: %s).", current))
		return
	}
	if proposed == current {
		correctionFormErrorPage(w, r, echoParams, "Proposed value equals the current value.")
		return
	}

	entry := AuditEntry{
		AuditID:   newAuditID(),
		Timestamp: nowISO(),
		Kind:      kind,
		ID:        ident,
		Field:     field,
		Current:   current,
		Proposed:  proposed,
		Evidence:  evidence,
		Notes:     notes,
		Status:    "open",
		Submitter: "local",
	}
	if err := appendAuditLine(oracle2.ResolveAuditLogPath(), entry); err != nil {
		errorPage(w, r, http.StatusInternalServerError, "Unavailable", "Could not append to the audit log.")
		return
	}
	vm := RecordedViewModel{
		Meta:     pageMetaFor(ctx, "Correction recorded"),
		AuditID:  entry.AuditID,
		Kind:     kind,
		ID:       ident,
		Field:    field,
		Current:  current,
		Proposed: proposed,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := RecordedPage(vm).Render(ctx, w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// AdminRow is one correction row in the review queue.
type AdminRow struct {
	AuditID  string
	Record   string
	Current  string
	Proposed string
	Status   string
	Evidence string
	// Review is the human decision attached to this proposal (or "—" when the
	// queue is showing an undecided proposal). The audit log keeps the full
	// record; this is the decision the reviewer is looking at.
	Review string
}

func handleAdminCorrections(w http.ResponseWriter, r *http.Request) {
	records, err := ReadAuditLog(oracle2.ResolveAuditLogPath())
	if err != nil {
		errorPage(w, r, http.StatusInternalServerError, "Unavailable", "Corrections audit log unreadable.")
		return
	}
	reviews := map[string]ReviewValue{}
	var corrections []AuditRecord
	for _, rec := range records {
		if rec.IsReview {
			reviews[rec.AuditID] = rec.Review
			continue
		}
		corrections = append(corrections, rec)
	}
	rows := make([]AdminRow, 0, len(corrections))
	for _, e := range corrections {
		status := e.Status
		if status == "" {
			status = "open"
		}
		if rv, ok := reviews[e.AuditID]; ok && rv.Status != "" {
			status = rv.Status
		}
		kind := e.Kind
		if kind == "" {
			kind = "—"
		}
		id := e.ID
		if id == "" {
			id = "—"
		}
		field := e.Field
		if field == "" {
			field = "—"
		}
		current := e.Current
		if current == "" {
			current = "—"
		}
		proposed := e.Proposed
		if proposed == "" {
			proposed = "—"
		}
		evidence := e.Evidence
		if evidence == "" {
			evidence = "—"
		}
		auditID := e.AuditID
		if auditID == "" {
			auditID = "—"
		}
		reviewText := "—"
		if rv, ok := reviews[e.AuditID]; ok && rv.Status != "" {
			parts := []string{rv.Status}
			if rv.Reviewer != "" {
				parts = append(parts, rv.Reviewer)
			}
			reviewText = strings.Join(parts, " — ")
			if rv.Note != "" {
				reviewText += " — " + rv.Note
			}
		}
		rows = append(rows, AdminRow{
			AuditID: auditID, Record: kind + " " + id + " / " + field,
			Current: current, Proposed: proposed, Status: status, Evidence: evidence,
			Review: reviewText,
		})
	}
	vm := AdminViewModel{
		Meta:  pageMetaFor(r.Context(), "Corrections"),
		Rows:  rows,
		Count: len(corrections),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := AdminPage(vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleAdminReviewPost(w http.ResponseWriter, r *http.Request) {
	auditID := platform.URLParam(r, "id")
	if err := r.ParseForm(); err != nil {
		errorPage(w, r, http.StatusBadRequest, "Bad request", "Malformed form submission.")
		return
	}
	records, err := ReadAuditLog(oracle2.ResolveAuditLogPath())
	if err != nil {
		errorPage(w, r, http.StatusInternalServerError, "Unavailable", "Corrections audit log unreadable.")
		return
	}
	exists := false
	for _, rec := range records {
		if !rec.IsReview && rec.AuditID == auditID {
			exists = true
			break
		}
	}
	if !exists {
		errorPage(w, r, http.StatusNotFound, "Not found", "Correction not found.")
		return
	}
	status := strings.TrimSpace(r.FormValue("status"))
	if status != "approved" && status != "rejected" {
		errorPage(w, r, http.StatusBadRequest, "Bad request", "Status must be approved or rejected.")
		return
	}
	entry := ReviewEntry{
		AuditID: auditID,
		Review: ReviewValue{
			Status:    status,
			Reviewer:  "local",
			Timestamp: nowISO(),
			Note:      r.FormValue("note"),
		},
	}
	if err := appendAuditLine(oracle2.ResolveAuditLogPath(), entry); err != nil {
		errorPage(w, r, http.StatusInternalServerError, "Unavailable", "Could not append to the audit log.")
		return
	}
	http.Redirect(w, r, "/admin/corrections", http.StatusSeeOther)
}
