package corrections

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

var publicLogAuditTSRe = regexp.MustCompile(`^([0-9]{8}T[0-9]{6}Z)-`)

// publicLogPageSize is the fixed page size of the public read-only proposal log.
const publicLogPageSize = 25

const (
	publicLogPrivacyCaption = "Public read-only proposal log. Submitter and reviewer names are not published (no public accounts). Open proposals are unreviewed user submissions and are never applied to record values automatically."
	publicLogUnavailableMsg = "Public proposal log temporarily unavailable."
	publicLogEmptyMsg       = "No public correction proposals recorded yet."
)

// publicLogEntry is one folded public proposal. Submitter and reviewer names
// (and review notes) are intentionally never carried here, for HTML or JSON.
type publicLogEntry struct {
	AuditID     string `json:"audit_id"`
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	URL         string `json:"url"`
	Field       string `json:"field"`
	Current     string `json:"current"`
	Proposed    string `json:"proposed"`
	Status      string `json:"status"`
	StatusLabel string `json:"status_label"`
	Evidence    string `json:"evidence"`
	SubmittedAt string `json:"submitted_at"`
	// RecordLabel is the HTML link/plain-text label; never serialized to JSON.
	RecordLabel string `json:"-"`
}

// publicLogSubmittedAt extracts the UTC RFC3339 submission timestamp encoded in
// the audit_id prefix (YYYYMMDDTHHMMSSZ-...), or "" when absent/unparseable.
func publicLogSubmittedAt(auditID string) string {
	m := publicLogAuditTSRe.FindStringSubmatch(auditID)
	if m == nil {
		return ""
	}
	ts, err := time.Parse("20060102T150405Z", m[1])
	if err != nil {
		return ""
	}
	return ts.UTC().Format(time.RFC3339)
}

// publicLogSubmittedDisplay formats a submitted_at value for the HTML table,
// or renders an em-dash when no timestamp could be derived.
func publicLogSubmittedDisplay(submittedAt string) string {
	if submittedAt == "" {
		return "—"
	}
	ts, err := time.Parse(time.RFC3339, submittedAt)
	if err != nil {
		return "—"
	}
	return ts.UTC().Format("2006-01-02 15:04") + " UTC"
}

// publicLogVM is the view model for the public log section.
type publicLogVM struct {
	FilterKind  string
	Page        int
	PageSize    int
	Count       int
	TotalInLog  int
	Returned    int
	Proposals   []publicLogEntry
	Unavailable bool
	Caption     string
	JSONURL     string
	PrevURL     string
	NextURL     string
	FirstURL    string
}

// emptyNote returns the truthful empty-state message for the public log:
// the empty-log claim only when the log itself is empty, a filter-specific
// note when log_kind matched nothing, and a page note when the requested
// page is out of range.
func (vm publicLogVM) emptyNote() string {
	if vm.TotalInLog == 0 {
		return publicLogEmptyMsg
	}
	if vm.FilterKind != "all" && vm.Count == 0 {
		return fmt.Sprintf("No proposals of this kind match the current filter (%d total proposals in the public log).", vm.TotalInLog)
	}
	return fmt.Sprintf("No proposals on page %d (%d proposals match the current filter).", vm.Page, vm.Count)
}

// publicLogJSONResponse documents count (total matching proposals across all
// pages) vs returned (len(proposals), the exact slice for the requested page).
type publicLogJSONResponse struct {
	Count     int              `json:"count"`
	Page      int              `json:"page"`
	PageSize  int              `json:"page_size"`
	Returned  int              `json:"returned"`
	Proposals []publicLogEntry `json:"proposals"`
}

func publicLogNormalizeKind(filterKind string) string {
	switch strings.TrimSpace(filterKind) {
	case "item":
		return "item"
	case "spell":
		return "spell"
	default:
		return "all"
	}
}

// publicLogTruncate shortens s to at most maxRunes runes including the ellipsis.
func publicLogTruncate(s string, maxRunes int) string {
	r := []rune(s)
	if maxRunes <= 0 || len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}

func publicLogStatusLabel(status string) string {
	switch status {
	case "open", "":
		return "Pending review"
	case "approved":
		return "Approved"
	case "applied":
		return "Applied"
	case "accepted":
		return "Accepted"
	case "rejected", "declined":
		return "Rejected"
	default:
		s := strings.ReplaceAll(status, "_", " ")
		r := []rune(s)
		if len(r) > 0 && r[0] >= 'a' && r[0] <= 'z' {
			r[0] -= 'a' - 'A'
		}
		return string(r)
	}
}

func publicLogPageHref(filterKind string, page int) string {
	v := url.Values{}
	v.Set("page", strconv.Itoa(page))
	if filterKind != "all" {
		v.Set("log_kind", filterKind)
	}
	return "/corrections?" + v.Encode()
}

func publicLogJSONHref(filterKind string, page int) string {
	if page < 1 {
		page = 1
	}
	v := url.Values{}
	v.Set("format", "json")
	v.Set("page", strconv.Itoa(page))
	if filterKind != "all" {
		v.Set("log_kind", filterKind)
	}
	return "/corrections?" + v.Encode()
}

// loadPublicLog reads the audit log at path, folds reviews exactly like
// handleAdminCorrections, applies the optional log_kind filter and slices out
// the requested 1-based page. Submitter/reviewer identities are never copied.
func loadPublicLog(path string, filterKind string, page int) publicLogVM {
	filterKind = publicLogNormalizeKind(filterKind)
	if page < 1 {
		page = 1
	}
	vm := publicLogVM{
		FilterKind: filterKind,
		Page:       page,
		PageSize:   publicLogPageSize,
		Proposals:  make([]publicLogEntry, 0),
		JSONURL:    publicLogJSONHref(filterKind, page),
		FirstURL:   publicLogPageHref(filterKind, 1),
	}

	records, err := ReadAuditLog(path)
	if err != nil {
		vm.Unavailable = true
		vm.Caption = publicLogUnavailableMsg
		return vm
	}

	// Parity with handleAdminCorrections' review fold: map reviews by audit_id,
	// exclude review records from proposals, override non-empty review status.
	reviews := map[string]ReviewValue{}
	var folded []AuditRecord
	for _, rec := range records {
		if rec.IsReview {
			reviews[rec.AuditID] = rec.Review
			continue
		}
		folded = append(folded, rec)
	}
	vm.TotalInLog = len(folded)

	entries := make([]publicLogEntry, 0, len(folded))
	for _, e := range folded {
		if filterKind != "all" && e.Kind != filterKind {
			continue
		}
		status := e.Status
		if status == "" {
			status = "open"
		}
		if rv, ok := reviews[e.AuditID]; ok && rv.Status != "" {
			status = rv.Status
		}

		recURL := ""
		recordLabel := e.Kind + " #" + e.ID
		switch e.Kind {
		case "item":
			recURL = "/items/" + e.ID
			recordLabel = "Item #" + e.ID
		case "spell":
			recURL = "/spells/" + e.ID
			recordLabel = "Spell #" + e.ID
		}
		entries = append(entries, publicLogEntry{
			AuditID:     e.AuditID,
			Kind:        e.Kind,
			ID:          e.ID,
			URL:         recURL,
			Field:       e.Field,
			Current:     publicLogTruncate(e.Current, 80),
			Proposed:    publicLogTruncate(e.Proposed, 80),
			Status:      status,
			StatusLabel: publicLogStatusLabel(status),
			Evidence:    publicLogTruncate(e.Evidence, 100),
			SubmittedAt: publicLogSubmittedAt(e.AuditID),
			RecordLabel: recordLabel,
		})
	}

	vm.Count = len(entries)
	start := (page - 1) * publicLogPageSize
	end := start + publicLogPageSize
	if start > vm.Count {
		start = vm.Count
	}
	if end > vm.Count {
		end = vm.Count
	}
	if start < end {
		vm.Proposals = append(vm.Proposals, entries[start:end]...)
	}
	vm.Returned = len(vm.Proposals)

	switch {
	case vm.Count == 0:
		vm.Caption = "Showing 0 of 0 proposals (0 proposals)"
	case vm.Returned == 0:
		vm.Caption = fmt.Sprintf("Showing 0 of %d proposals", vm.Count)
	default:
		first := (page-1)*publicLogPageSize + 1
		last := first + vm.Returned - 1
		vm.Caption = fmt.Sprintf("Showing %d–%d of %d proposals", first, last, vm.Count)
	}

	if page > 1 && vm.Count > 0 {
		vm.PrevURL = publicLogPageHref(filterKind, page-1)
	}
	if end < vm.Count {
		vm.NextURL = publicLogPageHref(filterKind, page+1)
	}
	return vm
}

// WritePublicLogJSON writes the public read-only proposal log JSON using the
// exact builder, query handling and encoding of GET /corrections?format=json.
// Submitter names, reviewer names and review notes are never serialized.
func WritePublicLogJSON(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := 1
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p >= 1 {
		page = p
	}
	logVM := loadPublicLog(oracle2.ResolveAuditLogPath(), q.Get("log_kind"), page)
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
}
