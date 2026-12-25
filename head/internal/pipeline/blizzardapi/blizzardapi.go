// Package blizzardapi imports Blizzard API static sets (world:blizzardapi) via stdlib net/http.
package blizzardapi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	Layer                     = "world:blizzardapi"
	RequestedNamespace        = "static-forever-us"
	ExpectedResolvedNamespace = "static-1.60.1_70399-forever-us"
	ExpectedBuild             = "1.60.1_70399"
	Host                      = "https://us.api.blizzard.com"
	TokenURL                  = "https://oauth.battle.net/token"
	Locale                    = "en_US"
	GuardPath                 = "/data/wow/playable-class/index"
	DefaultRPS                = 10.0
	MaxRetries                = 5
)

var ExpectedCounts = map[string]int{
	"achievement": 176,
	"item-set":    163,
	"talent":      652,
	"talent-tree": 36,
}

// Options configures a Blizzard API import run.
type Options struct {
	CacheDir     string
	RPS          float64
	RetrievedAt  string
	ClientID     string
	ClientSecret string
	Host         string
	TokenURL     string
	SkipGuard    bool // for offline/unit tests against a mock server or cache
}

// CachedResponse matches the JSON cache format used by the pipeline.
type CachedResponse struct {
	BodyB64           string `json:"body_b64"`
	Status            int    `json:"status"`
	NamespaceResolved string `json:"namespace_resolved"`
	Schema            string `json:"schema"`
	SchemaRevision    string `json:"schema_revision"`
	RetrievedAt       string `json:"retrieved_at"`
}

// Report summarizes a Blizzard API import.
type Report struct {
	Source            string         `json:"source"`
	NamespaceRequested string        `json:"namespace_requested"`
	NamespaceResolved string         `json:"namespace_resolved"`
	Build             string         `json:"build"`
	Counts            map[string]int `json:"counts"`
	ExpectedCounts    map[string]int `json:"expected_counts"`
	Calls             int            `json:"calls"`
	CacheHits         int            `json:"cache_hits"`
	Retries429        int            `json:"retries_429"`
	RetrievedAt       string         `json:"retrieved_at"`
	StatementsLoaded  int64          `json:"statements_loaded,omitempty"`
}

type Client struct {
	httpClient *http.Client
	host       string
	tokenURL   string
	clientID   string
	secret     string
	cacheDir   string
	minSpacing time.Duration

	mu       sync.Mutex
	lastCall time.Time
	token    string

	Calls      int
	CacheHits  int
	Retries429 int
}

// NewClient creates a Blizzard API HTTP client with rate limiting and retry/backoff.
func NewClient(opts Options) *Client {
	rps := opts.RPS
	if rps <= 0 {
		rps = DefaultRPS
	}
	host := opts.Host
	if host == "" {
		host = Host
	}
	tokURL := opts.TokenURL
	if tokURL == "" {
		tokURL = TokenURL
	}
	cid := opts.ClientID
	if cid == "" {
		cid = os.Getenv("BLIZZARD_CLIENT_ID")
	}
	sec := opts.ClientSecret
	if sec == "" {
		sec = os.Getenv("BLIZZARD_CLIENT_SECRET")
	}
	return &Client{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		host:       strings.TrimRight(host, "/"),
		tokenURL:   tokURL,
		clientID:   cid,
		secret:     sec,
		cacheDir:   opts.CacheDir,
		minSpacing: time.Duration(float64(time.Second) / rps),
	}
}

func (c *Client) ensureToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" {
		return c.token, nil
	}
	if c.clientID == "" || c.secret == "" {
		return "", fmt.Errorf("BLIZZARD_CLIENT_ID and BLIZZARD_CLIENT_SECRET are required")
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(c.clientID, c.secret)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("oauth token: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oauth token status %d: %s", resp.StatusCode, string(body))
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" {
		return "", fmt.Errorf("oauth token parse failed")
	}
	c.token = tok.AccessToken
	return c.token, nil
}

func (c *Client) cachePath(path string) string {
	h := sha256.Sum256([]byte(RequestedNamespace + "\n" + Locale + "\n" + path))
	return filepath.Join(c.cacheDir, hex.EncodeToString(h[:])+".json")
}

func (c *Client) Fetch(ctx context.Context, path string, useCache bool, retrievedAt string) ([]byte, CachedResponse, error) {
	if useCache && c.cacheDir != "" {
		cp := c.cachePath(path)
		if raw, err := os.ReadFile(cp); err == nil {
			var cr CachedResponse
			if err := json.Unmarshal(raw, &cr); err == nil && cr.Status == 200 {
				decoded, err := base64.StdEncoding.DecodeString(cr.BodyB64)
				if err == nil {
					c.CacheHits++
					return decoded, cr, nil
				}
			}
		}
	}

	tok, err := c.ensureToken(ctx)
	if err != nil {
		return nil, CachedResponse{}, err
	}

	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	fullURL := c.host + path + sep + "locale=" + Locale

	for attempt := 0; attempt <= MaxRetries; attempt++ {
		c.mu.Lock()
		wait := time.Until(c.lastCall.Add(c.minSpacing))
		if wait > 0 {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, CachedResponse{}, ctx.Err()
			case <-time.After(wait):
			}
			c.mu.Lock()
		}
		c.lastCall = time.Now()
		c.Calls++
		c.mu.Unlock()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return nil, CachedResponse{}, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Battlenet-Namespace", RequestedNamespace)
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if attempt == MaxRetries {
				return nil, CachedResponse{}, err
			}
			time.Sleep(time.Duration(1<<attempt) * time.Second)
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, CachedResponse{}, readErr
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			if resp.StatusCode == http.StatusTooManyRequests {
				c.Retries429++
			}
			if attempt == MaxRetries {
				return nil, CachedResponse{}, fmt.Errorf("GET %s failed with status %d", path, resp.StatusCode)
			}
			delay := time.Duration(1<<attempt) * time.Second
			if delay > 60*time.Second {
				delay = 60 * time.Second
			}
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if sec, err := strconv.Atoi(ra); err == nil && sec > 0 {
					delay = time.Duration(sec) * time.Second
				}
			}
			select {
			case <-ctx.Done():
				return nil, CachedResponse{}, ctx.Err()
			case <-time.After(delay):
			}
			continue
		}

		if resp.StatusCode != http.StatusOK {
			return nil, CachedResponse{}, fmt.Errorf("GET %s status %d: %s", path, resp.StatusCode, string(body))
		}

		cr := CachedResponse{
			BodyB64:           base64.StdEncoding.EncodeToString(body),
			Status:            resp.StatusCode,
			NamespaceResolved: resp.Header.Get("Battlenet-Namespace"),
			Schema:            resp.Header.Get("Battlenet-Schema"),
			SchemaRevision:    resp.Header.Get("Battlenet-Schema-Revision"),
			RetrievedAt:       retrievedAt,
		}
		if c.cacheDir != "" {
			if err := os.MkdirAll(c.cacheDir, 0o755); err == nil {
				if raw, err := json.Marshal(cr); err == nil {
					_ = os.WriteFile(c.cachePath(path), raw, 0o644)
				}
			}
		}
		return body, cr, nil
	}
	return nil, CachedResponse{}, fmt.Errorf("exhausted retries for %s", path)
}

func parseBuildFromNamespace(ns string) string {
	// static-1.60.1_70399-forever-us -> 1.60.1_70399
	s := strings.TrimPrefix(ns, "static-")
	if idx := strings.Index(s, "-forever"); idx > 0 {
		return s[:idx]
	}
	return ExpectedBuild
}

// ImportToPG fetches the 4 Blizzard API static sets (using cache + live guard probe)
// and writes them straight to PostgreSQL under layer world:blizzardapi.
func ImportToPG(ctx context.Context, pool *pgxpool.Pool, opts Options) (*Report, error) {
	ret := opts.RetrievedAt
	if ret == "" {
		ret = pipeline.NowUTC()
	}
	c := NewClient(opts)

	resolvedNS := ExpectedResolvedNamespace
	if !opts.SkipGuard {
		_, cr, err := c.Fetch(ctx, GuardPath, false, ret)
		if err != nil {
			return nil, fmt.Errorf("guard probe: %w", err)
		}
		if cr.NamespaceResolved != ExpectedResolvedNamespace {
			return nil, fmt.Errorf("build guard mismatch: resolved %q != expected %q", cr.NamespaceResolved, ExpectedResolvedNamespace)
		}
		resolvedNS = cr.NamespaceResolved
	}
	build := parseBuildFromNamespace(resolvedNS)

	counts := make(map[string]int, 4)
	var stmts []oracle2.StatementInput

	addEntity := func(endpoint string, id int64, raw json.RawMessage) {
		eid := strconv.FormatInt(id, 10)
		stmts = append(stmts, oracle2.StatementInput{
			GUID:         fmt.Sprintf("blizz_%s:%s:raw:%s", endpoint, eid, Layer),
			Kind:         "blizz_" + endpoint,
			EntityID:     eid,
			Property:     "raw",
			ValueJSON:    string(raw),
			Rank:         "normal",
			Layer:        Layer,
			Source:       Layer,
			SourceCommit: nil,
			TargetBuild:  build,
			RetrievedAt:  ret,
		})
	}

	// 1-3: achievement, item-set, talent
	for _, spec := range []struct {
		endpoint string
		key      string
	}{
		{"achievement", "achievements"},
		{"item-set", "item_sets"},
		{"talent", "talents"},
	} {
		idxBody, _, err := c.Fetch(ctx, "/data/wow/"+spec.endpoint+"/index", true, ret)
		if err != nil {
			return nil, fmt.Errorf("fetch %s index: %w", spec.endpoint, err)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(idxBody, &doc); err != nil {
			return nil, err
		}
		var entries []struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(doc[spec.key], &entries); err != nil {
			return nil, fmt.Errorf("parse %s.%s: %w", spec.endpoint, spec.key, err)
		}
		counts[spec.endpoint] = len(entries)
		for _, e := range entries {
			detBody, _, err := c.Fetch(ctx, fmt.Sprintf("/data/wow/%s/%d", spec.endpoint, e.ID), true, ret)
			if err != nil {
				return nil, fmt.Errorf("fetch %s/%d: %w", spec.endpoint, e.ID, err)
			}
			addEntity(spec.endpoint, e.ID, json.RawMessage(detBody))
		}
	}

	// 4: talent-tree (spec_talent_trees + class_talent_trees)
	ttBody, _, err := c.Fetch(ctx, "/data/wow/talent-tree/index", true, ret)
	if err != nil {
		return nil, fmt.Errorf("fetch talent-tree index: %w", err)
	}
	var ttDoc struct {
		SpecTrees  []struct{ Key struct{ Href string `json:"href"` } `json:"key"`; ID int64 `json:"id"` } `json:"spec_talent_trees"`
		ClassTrees []struct{ Key struct{ Href string `json:"href"` } `json:"key"`; ID int64 `json:"id"` } `json:"class_talent_trees"`
	}
	if err := json.Unmarshal(ttBody, &ttDoc); err != nil {
		return nil, err
	}
	seenTT := make(map[string]bool)
	var ttCount int
	for _, entry := range append(ttDoc.SpecTrees, ttDoc.ClassTrees...) {
		u, err := url.Parse(entry.Key.Href)
		if err != nil || u.Path == "" {
			continue
		}
		if seenTT[u.Path] {
			continue
		}
		seenTT[u.Path] = true
		ttCount++
		detBody, _, err := c.Fetch(ctx, u.Path, true, ret)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", u.Path, err)
		}
		id := entry.ID
		if id == 0 {
			parts := strings.Split(strings.TrimRight(u.Path, "/"), "/")
			id, _ = strconv.ParseInt(parts[len(parts)-1], 10, 64)
		}
		addEntity("talent-tree", id, json.RawMessage(detBody))
	}
	counts["talent-tree"] = ttCount

	var loaded int64
	if pool != nil {
		loaded, err = oracle2.UpsertLayerStatements(ctx, pool, Layer, stmts)
		if err != nil {
			return nil, err
		}
	}

	return &Report{
		Source:             Layer,
		NamespaceRequested: RequestedNamespace,
		NamespaceResolved:  resolvedNS,
		Build:              build,
		Counts:             counts,
		ExpectedCounts:     ExpectedCounts,
		Calls:              c.Calls,
		CacheHits:          c.CacheHits,
		Retries429:         c.Retries429,
		RetrievedAt:        ret,
		StatementsLoaded:   loaded,
	}, nil
}
