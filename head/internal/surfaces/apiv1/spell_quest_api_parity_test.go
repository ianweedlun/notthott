package apiv1

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	_ "modernc.org/sqlite"
)

type sqClassStubStore struct {
	*fixtureStore
	lastFilter oracle2.BrowseFilter
	calls      int
}

func (s *sqClassStubStore) Browse(_ context.Context, _ string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	s.calls++
	s.lastFilter = f
	return oracle2.BrowseResult{
		Rows:     []oracle2.BrowseRow{{ID: "116", Name: "Frostbolt"}},
		Total:    1,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

func sqAPIGet(t *testing.T, h http.Handler, target string) (*httptestResponse, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return &httptestResponse{code: rec.Code, body: rec.Body.String()}, m
}

type httptestResponse struct {
	code int
	body string
}

func TestSpellQuestSliceClassFilterAndExtraHermetic(t *testing.T) {
	t.Run("API class_set and class wire and echo canonical class_set", func(t *testing.T) {
		for _, q := range []string{"class_set=3", "class=Mage", "class=mage", "class=3"} {
			st := &sqClassStubStore{fixtureStore: newFixtureStore()}
			router := platform.NewRouter(nil, Routes())
			req := httptest.NewRequest(http.MethodGet, "/api/v1/spells?"+q, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req.WithContext(WithStore(context.Background(), st)))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d (%s)", q, rec.Code, rec.Body.String())
			}
			if st.lastFilter.ClassSet != "3" {
				t.Errorf("%s BrowseFilter.ClassSet = %q, want 3", q, st.lastFilter.ClassSet)
			}
			var body map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			filters, _ := body["filters"].(map[string]any)
			if filters["class_set"] != "3" {
				t.Errorf("%s filters.class_set = %#v, want \"3\"", q, filters["class_set"])
			}
			// Synthetic fixture stores must not emit diff_* list keys (item-only test contract).
			if _, has := body["diff_status"]; has {
				t.Errorf("fixture store list must not carry diff_status for spell")
			}
		}
	})

	t.Run("invalid class filters return 400 before Browse", func(t *testing.T) {
		for _, bad := range []string{"class_set=abc", "class_set=13", "class_set=999", "class=bogus", "class_set=-1", "class_set=3&class=Warrior"} {
			st := &sqClassStubStore{fixtureStore: newFixtureStore()}
			router := platform.NewRouter(nil, Routes())
			req := httptest.NewRequest(http.MethodGet, "/api/v1/spells?"+bad, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req.WithContext(WithStore(context.Background(), st)))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s status = %d, want 400", bad, rec.Code)
			}
			if st.calls != 0 {
				t.Errorf("%s called Browse on invalid param", bad)
			}
		}
	})

	t.Run("attachSpellDetailExtra null vs omitted conventions", func(t *testing.T) {
		dir := t.TempDir()
		p := dir + "/client.sqlite"
		db, err := sql.Open("sqlite", p)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, s := range []string{
			`CREATE TABLE SpellLevels (ID INTEGER PRIMARY KEY, DifficultyID INTEGER, MaxLevel INTEGER, MaxPassiveAuraLevel INTEGER, BaseLevel INTEGER, SpellLevel INTEGER, SpellID INTEGER)`,
			`CREATE TABLE SpellClassOptions (ID INTEGER PRIMARY KEY, SpellID INTEGER, ModalNextSpell INTEGER, SpellClassSet INTEGER, SpellClassMask_0 INTEGER, SpellClassMask_1 INTEGER, SpellClassMask_2 INTEGER, SpellClassMask_3 INTEGER)`,
			`INSERT INTO SpellLevels VALUES (1, 0, 8, 0, 4, 4, 116)`,
			`INSERT INTO SpellClassOptions VALUES (1, 116, 0, 3, 1075314720, 0, 0, 0)`,
			`INSERT INTO SpellClassOptions VALUES (2, 59, 0, 13, 0, 0, 0, 0)`,
		} {
			if _, err := db.Exec(s); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("NOTTHOTT_CLIENT_DB", p)

		rec116 := map[string]any{"fields": map[string]any{"name": "Frostbolt"}}
		attachSpellDetailExtra(context.Background(), 116, rec116)
		b, _ := json.Marshal(rec116)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if m["learn_level"] != float64(4) || m["base_level"] != float64(4) || m["max_level"] != float64(8) || m["class_set"] != float64(3) || m["class_name"] != "Mage" || m["class_mask_0"] != float64(1075314720) {
			t.Errorf("116 extra payload = %s", string(b))
		}
		if _, ok := rec116["fields"].(map[string]any)["learn_level"]; ok {
			t.Errorf("additive keys must stay top-level, not inside fields")
		}

		// Spell 59 has class_set 13 (non-class): class_name must be JSON null, levels omitted.
		rec59 := map[string]any{}
		attachSpellDetailExtra(context.Background(), 59, rec59)
		b59, _ := json.Marshal(rec59)
		var m59 map[string]any
		_ = json.Unmarshal(b59, &m59)
		v, present := m59["class_name"]
		if !present || v != nil {
			t.Errorf("non-class class_name must be present JSON null, got %v (present=%v) body=%s", v, present, string(b59))
		}
		if _, has := m59["learn_level"]; has {
			t.Errorf("spell without SpellLevels row must omit learn_level")
		}

		// Unknown spell: nothing added.
		recEmpty := map[string]any{}
		attachSpellDetailExtra(context.Background(), 999999, recEmpty)
		if len(recEmpty) != 0 {
			t.Errorf("unknown spell should add zero keys, got %v", recEmpty)
		}
	})

	t.Run("OpenAPI documents additive class params and diff fields", func(t *testing.T) {
		spec := loadSpecDoc()
		spGet := spec["paths"].(map[string]any)["/api/v1/spells"].(map[string]any)["get"].(map[string]any)
		params := map[string]bool{}
		for _, raw := range spGet["parameters"].([]any) {
			params[raw.(map[string]any)["name"].(string)] = true
		}
		for _, want := range []string{"q", "power", "rank", "class", "class_set"} {
			if !params[want] {
				t.Errorf("/api/v1/spells OpenAPI missing param %q", want)
			}
		}
		schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
		spProps := schemas["SpellRecord"].(map[string]any)["allOf"].([]any)[1].(map[string]any)["properties"].(map[string]any)
		for _, k := range []string{"learn_level", "base_level", "max_level", "class_set", "class_name", "class_mask_0", "diff_verdict"} {
			if _, ok := spProps[k]; !ok {
				t.Errorf("SpellRecord OpenAPI missing %q", k)
			}
		}
		qProps := schemas["QuestRecord"].(map[string]any)["allOf"].([]any)[1].(map[string]any)["properties"].(map[string]any)
		if _, ok := qProps["diff_verdict"]; !ok {
			t.Errorf("QuestRecord OpenAPI missing diff_verdict")
		}
	})
}

func sqLiveHTMLTotal(raw string) int64 {
	re := regexp.MustCompile(`of <strong>([0-9,]+)</strong> results`)
	m := re.FindStringSubmatch(raw)
	if m == nil {
		return -1
	}
	n, _ := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	return n
}

func sqExpectedVerdict(raw string, found bool) string {
	if !found {
		return records.ItemVerdictNoVerdict
	}
	switch raw {
	case "only_live":
		return records.ItemVerdictNew
	case "changed":
		return records.ItemVerdictChanged
	default:
		return records.ItemVerdictUnchanged
	}
}

func TestSpellQuestSliceParityLiveAPIGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	base := gatekit.StartServer(t)
	ctx := context.Background()

	diffPath := records.ItemDiffDBPath()
	ddb, err := sql.Open("sqlite", "file:"+diffPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open diff sqlite: %v", err)
	}
	defer ddb.Close()
	cdb, err := sql.Open("sqlite", "file:"+oracle2.ClientSpellDBPath()+"?mode=ro")
	if err != nil {
		t.Fatalf("open client sqlite: %v", err)
	}
	defer cdb.Close()

	// 1. Spell 116 + named class examples + missing-row omission/null convention.
	code, d116 := gatekit.GetJSONStatus(t, base, "/api/v1/spells/116")
	if code != http.StatusOK {
		t.Fatalf("/api/v1/spells/116 status = %d", code)
	}
	for k, want := range map[string]any{"learn_level": float64(4), "base_level": float64(4), "max_level": float64(8), "class_set": float64(3), "class_name": "Mage"} {
		if d116[k] != want {
			t.Errorf("spell116 %s = %#v, want %#v", k, d116[k], want)
		}
	}
	_, d133 := gatekit.GetJSONStatus(t, base, "/api/v1/spells/133")
	_, d403 := gatekit.GetJSONStatus(t, base, "/api/v1/spells/403")
	if d133["class_name"] != "Mage" || d133["class_set"] != float64(3) {
		t.Errorf("133 class = %#v / %#v", d133["class_name"], d133["class_set"])
	}
	if d403["class_name"] != "Shaman" || d403["class_set"] != float64(11) {
		t.Errorf("403 class = %#v / %#v", d403["class_name"], d403["class_set"])
	}
	// Find a served spell without SpellLevels row.
	slSet := map[int64]bool{}
	lrows, err := cdb.Query(`SELECT SpellID FROM SpellLevels`)
	if err != nil {
		t.Fatal(err)
	}
	for lrows.Next() {
		var id int64
		_ = lrows.Scan(&id)
		slSet[id] = true
	}
	lrows.Close()
	checkedNoLv := false
	for _, cand := range []string{"1", "3", "4", "5", "7", "12", "13", "15"} {
		cid, _ := strconv.ParseInt(cand, 10, 64)
		if slSet[cid] {
			continue
		}
		st, body := gatekit.GetJSONStatus(t, base, "/api/v1/spells/"+cand)
		if st == http.StatusOK {
			if _, has := body["learn_level"]; has {
				t.Errorf("spell %s lacks SpellLevels row but API returned learn_level=%v", cand, body["learn_level"])
			}
			checkedNoLv = true
			break
		}
	}
	if !checkedNoLv {
		t.Fatal("no served no-SpellLevels spell verified")
	}
	// Non-class set -> class_name JSON null.
	ncRows, err := cdb.Query(`SELECT SpellID FROM SpellClassOptions WHERE SpellClassSet IN (0,1,13) ORDER BY SpellClassSet, SpellID LIMIT 20`)
	if err != nil {
		t.Fatal(err)
	}
	ncChecked := false
	for ncRows.Next() {
		var sid int64
		_ = ncRows.Scan(&sid)
		st, body := gatekit.GetJSONStatus(t, base, "/api/v1/spells/"+strconv.FormatInt(sid, 10))
		if st == http.StatusOK {
			if v, present := body["class_name"]; !present || v != nil {
				t.Errorf("non-class spell %d class_name = %#v (present=%v), want JSON null", sid, v, present)
			}
			ncChecked = true
			break
		}
	}
	ncRows.Close()
	if !ncChecked {
		t.Fatal("no non-class-set spell verified")
	}

	// 2. class_set=3 API total == independent sqlite∩PG count == HTML total; aliases & 400s.
	var ids3 []string
	r3, err := cdb.Query(`SELECT DISTINCT SpellID FROM SpellClassOptions WHERE SpellClassSet = 3`)
	if err != nil {
		t.Fatal(err)
	}
	for r3.Next() {
		var id int64
		_ = r3.Scan(&id)
		ids3 = append(ids3, strconv.FormatInt(id, 10))
	}
	r3.Close()
	var srcCnt int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM public.entities WHERE kind='spell' AND id = ANY($1::text[])`, ids3).Scan(&srcCnt); err != nil {
		t.Fatal(err)
	}
	_, j3 := gatekit.GetJSONStatus(t, base, "/api/v1/spells?class_set=3")
	_, hraw := gatekit.RawGet(t, base, "/spells?class_set=3")
	htot := sqLiveHTMLTotal(hraw)
	if int64(j3["total"].(float64)) != srcCnt || htot != srcCnt {
		t.Fatalf("class_set=3 totals mismatch: api=%v html=%d source=%d", j3["total"], htot, srcCnt)
	}
	_, jMage := gatekit.GetJSONStatus(t, base, "/api/v1/spells?class=Mage")
	if jMage["total"] != j3["total"] {
		t.Errorf("class=Mage total %v != class_set=3 total %v", jMage["total"], j3["total"])
	}
	for _, bad := range []string{"class_set=abc", "class_set=999", "class=bogus", "class_set=13"} {
		if st, _ := gatekit.RawGet(t, base, "/api/v1/spells?"+bad); st != http.StatusBadRequest {
			t.Errorf("API /api/v1/spells?%s status = %d, want 400", bad, st)
		}
	}
	_, ju := gatekit.GetJSONStatus(t, base, "/api/v1/spells?page_size=5")
	if int64(ju["total"].(float64)) != 33200 {
		t.Errorf("unfiltered /api/v1/spells total = %v, want 33200", ju["total"])
	}
	for _, bf := range []oracle2.BrowseFilter{{Power: "Mana"}, {Rank: "1"}} {
		wantRes, err := oracle2.QueryBrowseRecords(ctx, pool, "spell", bf)
		if err != nil {
			t.Fatal(err)
		}
		u := "/api/v1/spells?"
		if bf.Power != "" {
			u += "power=" + bf.Power
		} else {
			u += "rank=" + bf.Rank
		}
		_, jb := gatekit.GetJSONStatus(t, base, u)
		if int64(jb["total"].(float64)) != wantRes.Total {
			t.Errorf("%s total = %v, want %d", u, jb["total"], wantRes.Total)
		}
	}
	t.Logf("class_set=3 totals: HTML=%d API=%d source=%d (unfiltered 33200 OK)", htot, int64(j3["total"].(float64)), srcCnt)

	// 3. Browse HTML vs API vs direct diff sqlite verdicts (100% of rows on sampled pages).
	for _, cfg := range []struct {
		kind, plural string
		size         int
	}{
		{"spell", "spells", 40}, {"quest", "quests", 50},
	} {
		checkedRows := 0
		sawNew, sawUnch := false, false
		for _, page := range []int{1, 2, 3, 5, 10} {
			_, aj := gatekit.GetJSONStatus(t, base, fmt.Sprintf("/api/v1/%s?page=%d&page_size=%d", cfg.plural, page, cfg.size))
			if aj["diff_status"] != records.ItemDiffStatusOK {
				t.Fatalf("/api/v1/%s diff_status = %v, want ok", cfg.plural, aj["diff_status"])
			}
			if aj["diff_build_pair"] == nil {
				t.Errorf("/api/v1/%s missing diff_build_pair", cfg.plural)
			}
			// Default /spells HTML is the curated player-facing view (internal
			// and template rows hidden, duplicate names collapsed), while the
			// API and the raw listing stay unfiltered. Compare the raw HTML
			// view (?all=1) against the raw API so exact row-by-row
			// HTML↔API parity is still asserted on the full unfiltered set.
			// /quests has no curated view; its default HTML is already raw.
			htmlTarget := fmt.Sprintf("/%s?page=%d", cfg.plural, page)
			if cfg.kind == "spell" {
				htmlTarget = fmt.Sprintf("/%s?all=1&page=%d", cfg.plural, page)
			}
			_, hraw := gatekit.RawGet(t, base, htmlTarget)
			hdoc, err := goquery.NewDocumentFromReader(strings.NewReader(hraw))
			if err != nil {
				t.Fatal(err)
			}
			var htmlVerdicts []string
			hdoc.Find("ul.results li, table.browse-table > tbody > tr").Each(func(_ int, s *goquery.Selection) {
				v, _ := s.Attr("data-diff-verdict")
				htmlVerdicts = append(htmlVerdicts, v)
			})
			results := aj["results"].([]any)
			if len(results) != len(htmlVerdicts) {
				t.Fatalf("%s page %d row count HTML %d != API %d", cfg.plural, page, len(htmlVerdicts), len(results))
			}
			for i, r := range results {
				rm := r.(map[string]any)
				eid := strconv.FormatInt(int64(rm["id"].(float64)), 10)
				var rawV string
				qerr := ddb.QueryRow(`SELECT verdict FROM diff_entity WHERE kind=? AND entity_id=?`, cfg.kind, eid).Scan(&rawV)
				want := sqExpectedVerdict(rawV, qerr == nil)
				gotV, _ := rm["diff_verdict"].(string)
				if gotV != want || htmlVerdicts[i] != want {
					t.Errorf("%s page %d id %s verdict API=%q HTML=%q want=%q", cfg.plural, page, eid, gotV, htmlVerdicts[i], want)
				}
				// Verify badge label text matches verdict semantics.
				li := hdoc.Find("ul.results li, table.browse-table > tbody > tr").Eq(i)
				btxt := strings.TrimSpace(li.Find(".diff-verdict-badge").Text())
				if want == records.ItemVerdictNew && btxt != "New in Forever" {
					t.Errorf("%s %s new badge label = %q", cfg.plural, eid, btxt)
				}
				if want == records.ItemVerdictChanged && btxt != "Changed" {
					t.Errorf("%s %s changed badge label = %q", cfg.plural, eid, btxt)
				}
				if want == records.ItemVerdictUnchanged || want == records.ItemVerdictNoVerdict {
					if li.Find(".diff-verdict-badge, .diff-no-verdict").Length() != 0 {
						t.Errorf("%s %s unchanged/no_verdict rendered badge/note", cfg.plural, eid)
					}
				}
				if want == records.ItemVerdictNew {
					sawNew = true
				}
				if want == records.ItemVerdictUnchanged {
					sawUnch = true
				}
				checkedRows++
			}
			if sawNew && sawUnch && page == 1 {
				// keep sampling remaining pages for breadth
			}
		}
		if !sawNew || !sawUnch {
			t.Errorf("%s sampled pages missing new or unchanged verdicts (new=%v unch=%v)", cfg.plural, sawNew, sawUnch)
		}
		t.Logf("/%s checked %d browse rows HTML==API==diff_entity (new & unchanged present)", cfg.plural, checkedRows)
	}

	// 3b. Default /spells HTML (no ?all=1) is the curated player-facing view:
	// page 1 must be clean, deduped player spell names, and must differ from
	// the raw unfiltered page 1.
	spellDefaultNames := func(raw string) (names, hrefs []string) {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		doc.Find("ul.results li, table.browse-table > tbody > tr").Each(func(_ int, s *goquery.Selection) {
			if s.Is("tr") && s.Find("td a[href]").Length() == 0 {
				return
			}
			var name string
			s.Find("a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
				if txt := strings.TrimSpace(a.Text()); txt != "" {
					name = txt
					if h, ok := a.Attr("href"); ok {
						hrefs = append(hrefs, h)
					}
					return false
				}
				return true
			})
			name = strings.TrimSuffix(strings.TrimPrefix(name, "["), "]")
			names = append(names, name)
		})
		return names, hrefs
	}
	_, defSpellsRaw := gatekit.RawGet(t, base, "/spells")
	_, rawSpellsRaw := gatekit.RawGet(t, base, "/spells?all=1")
	defSpellNames, defSpellHrefs := spellDefaultNames(defSpellsRaw)
	_, rawSpellHrefs := spellDefaultNames(rawSpellsRaw)
	if len(defSpellNames) < 40 {
		t.Errorf("default /spells page 1 parsed %d rows, want >= 40", len(defSpellNames))
	}
	curatedJunkRe := regexp.MustCompile(`(?i)(test|placeholder|\[ph|dnt|unused|deprecated|do not translate|on map dungeon)`)
	curatedVersionRe := regexp.MustCompile(`^[0-9]+\.[0-9]`)
	curatedDiceRe := regexp.MustCompile(`^[0-9]+d[0-9]+`)
	curatedNegPctRe := regexp.MustCompile(`^-[0-9.]+%`)
	seenCurated := map[string]bool{}
	for i, name := range defSpellNames {
		lower := strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			t.Errorf("default /spells page 1 row %d: empty name", i)
			continue
		}
		alnum := 0
		for _, r := range name {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				alnum++
			}
		}
		if alnum < 2 {
			t.Errorf("default /spells page 1 row %d: name with <2 alphanumerics %q", i, name)
		}
		if curatedJunkRe.MatchString(name) || curatedVersionRe.MatchString(name) ||
			strings.Contains(name, "1.60.0") || strings.Contains(name, "1.50 Sound") ||
			curatedDiceRe.MatchString(name) || curatedNegPctRe.MatchString(lower) ||
			strings.HasPrefix(lower, "ab ") || strings.HasPrefix(lower, "ab_") || strings.HasPrefix(lower, "about to") {
			t.Errorf("default /spells page 1 row %d: dev/junk name leaked into curated view: %q", i, name)
		}
		if seenCurated[lower] {
			t.Errorf("default /spells page 1 row %d: duplicate curated name %q", i, name)
		}
		seenCurated[lower] = true
	}
	if len(defSpellHrefs) == len(rawSpellHrefs) && len(defSpellHrefs) > 0 && strings.Join(defSpellHrefs, ",") == strings.Join(rawSpellHrefs, ",") {
		t.Errorf("default /spells page 1 hrefs equal raw ?all=1 page 1 hrefs; curated default filter is not applied")
	}

	// 4. Detail API & HTML badges match for only_live / changed / unchanged.
	for _, tc := range []struct{ kind, plural, id, wantV string }{
		{"quest", "quests", "100360", records.ItemVerdictNew},
		{"quest", "quests", "5", records.ItemVerdictUnchanged},
	} {
		_, dj := gatekit.GetJSONStatus(t, base, "/api/v1/"+tc.plural+"/"+tc.id)
		_, hb := gatekit.RawGet(t, base, "/"+tc.plural+"/"+tc.id)
		if dj["diff_verdict"] != tc.wantV || !strings.Contains(hb, `data-diff-verdict="`+tc.wantV+`"`) {
			t.Errorf("/%s/%s detail verdict mismatch: API=%v HTMLcontains=%v", tc.plural, tc.id, dj["diff_verdict"], strings.Contains(hb, tc.wantV))
		}
	}
	// Dynamic only_live spell & changed spell IDs from diff sqlite verified on server.
	for _, v := range []string{"only_live", "changed"} {
		rows, err := ddb.Query(`SELECT entity_id FROM diff_entity WHERE kind='spell' AND verdict=? ORDER BY entity_id LIMIT 50`, v)
		if err != nil {
			t.Fatal(err)
		}
		var cands []string
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			cands = append(cands, s)
		}
		rows.Close()
		wantV := records.ItemVerdictNew
		if v == "changed" {
			wantV = records.ItemVerdictChanged
		}
		found := false
		for _, eid := range cands {
			st, dj := gatekit.GetJSONStatus(t, base, "/api/v1/spells/"+eid)
			if st == http.StatusOK {
				if dj["diff_verdict"] != wantV {
					t.Errorf("spell detail %s (%s) diff_verdict = %v, want %s", eid, v, dj["diff_verdict"], wantV)
				}
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no held PG spell found among first 50 diff %s candidates", v)
		}
	}

	// SQL diff count cross-check for quest only_live (raw diff store count and PG-held overlap).
	var qOnlyLive int
	if err := ddb.QueryRow(`SELECT COUNT(*) FROM diff_entity WHERE kind='quest' AND verdict='only_live'`).Scan(&qOnlyLive); err != nil {
		t.Fatal(err)
	}
	var qIDs []string
	qr, err := ddb.Query(`SELECT entity_id FROM diff_entity WHERE kind='quest' AND verdict='only_live'`)
	if err != nil {
		t.Fatal(err)
	}
	for qr.Next() {
		var s string
		_ = qr.Scan(&s)
		qIDs = append(qIDs, s)
	}
	qr.Close()
	var pgQuestOnlyLive int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM public.entities WHERE kind='quest' AND id = ANY($1::text[])`, qIDs).Scan(&pgQuestOnlyLive); err != nil {
		t.Fatal(err)
	}
	t.Logf("diff_entity quest only_live SQL count = %d; of those held as PG quest winners = %d", qOnlyLive, pgQuestOnlyLive)
}
