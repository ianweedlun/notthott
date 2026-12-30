package records

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite"
)

func rankTestForever() []SpellRankInput {
	// Values transcribed from the pinned 1.60.1.71619 client SpellEffect rows
	// for Frostbolt ranks 1-3 (verified by the pinned test below).
	return []SpellRankInput{
		{SpellID: 116, Name: "Frostbolt", RankNum: 1, Level: 4, HasLevel: true, HasDamage: true, Base: 19, Variance: 0.10526315867900848, HasVariance: true, Coefficient: 0.40700000524520874, HasCoef: true},
		{SpellID: 205, Name: "Frostbolt", RankNum: 2, Level: 8, HasLevel: true, HasDamage: true, Base: 29, Variance: 0.12121211737394333, HasVariance: true, Coefficient: 0.48899999260902405, HasCoef: true},
		{SpellID: 837, Name: "Frostbolt", RankNum: 3, Level: 14, HasLevel: true, HasDamage: true, Base: 46, Variance: 0.1111111119389534, HasVariance: true, Coefficient: 0.59700000286102295, HasCoef: true},
	}
}

func rankTestClassic() []SpellRankInput {
	// Values transcribed from pinned Classic Era 1.15.9.71313 SpellEffect rows.
	return []SpellRankInput{
		{SpellID: 116, Name: "Frostbolt", RankNum: 1, Level: 4, HasLevel: true, HasDamage: true, Base: 17, DieSides: 3, Coefficient: 0.16300000250339508, HasCoef: true},
		{SpellID: 205, Name: "Frostbolt", RankNum: 2, Level: 8, HasLevel: true, HasDamage: true, Base: 30, DieSides: 5, Coefficient: 0.26899999380111694, HasCoef: true},
		{SpellID: 837, Name: "Frostbolt", RankNum: 3, Level: 14, HasLevel: true, HasDamage: true, Base: 50, DieSides: 7, Coefficient: 0.46299999952316284, HasCoef: true},
	}
}

func TestBuildSpellRankFamilyHermetic(t *testing.T) {
	fam := buildSpellRankFamily(116, "Frostbolt", rankTestForever(), rankTestClassic())
	if fam == nil {
		t.Fatal("family must build from 3 hermetic ranks")
	}
	if fam.Total != 3 || fam.Compared != 3 || fam.Changed != 3 || fam.Less != 3 || fam.More != 0 {
		t.Fatalf("counts Total=%d Compared=%d Changed=%d Less=%d More=%d", fam.Total, fam.Compared, fam.Changed, fam.Less, fam.More)
	}
	if fam.Verdict != "changed" {
		t.Errorf("Verdict = %q, want changed", fam.Verdict)
	}
	r1 := fam.Rows[0]
	if r1.Rank != 1 || r1.SpellID != 116 || r1.ClassicSpellID != 116 || r1.Href != "/spells/116" {
		t.Errorf("row1 identity = %+v", r1)
	}
	if r1.Forever == nil || r1.Forever.Text != "17 to 20" {
		t.Errorf("row1 Forever = %+v, want 17 to 20", r1.Forever)
	}
	if r1.Classic == nil || r1.Classic.Text != "18 to 20" {
		t.Errorf("row1 Classic = %+v, want 18 to 20", r1.Classic)
	}
	if r1.CoefficientText != "0.407" || r1.ClassicCoefficientText != "0.163" {
		t.Errorf("row1 coeffs = %q / %q, want 0.407 / 0.163", r1.CoefficientText, r1.ClassicCoefficientText)
	}
	if r1.Verdict != "changed" || r1.Direction != "less" {
		t.Errorf("row1 verdict/direction = %q / %q", r1.Verdict, r1.Direction)
	}
	if strings.Join(r1.ChangedFields, ",") != "damage_range,spell_power_coefficient" {
		t.Errorf("row1 changed fields = %v", r1.ChangedFields)
	}
	if !strings.Contains(fam.Summary, "Less damage (3 of 3 ranks)") {
		t.Errorf("Summary = %q, want Less damage (3 of 3 ranks)", fam.Summary)
	}
	if !strings.Contains(fam.Summary, "spell power coefficient differs on 3 of 3 ranks") {
		t.Errorf("Summary = %q, want coefficient-differs clause", fam.Summary)
	}
	if fam.ForeverBuild != SpellRankForeverBuild || fam.ClassicBuild != SpellRankClassicBuild || fam.ClassicProduct != SpellRankClassicProd {
		t.Errorf("provenance pins = %q %q %q", fam.ForeverBuild, fam.ClassicBuild, fam.ClassicProduct)
	}
	if !strings.Contains(fam.ClassicNote, "Classic Era comparison data") {
		t.Errorf("ClassicNote = %q", fam.ClassicNote)
	}

	// Rule check: Classic rank spell IDs are resolved by (name, rank), never
	// assumed equal to Forever IDs.
	classic := rankTestClassic()
	classic[0].SpellID = 900116
	fam2 := buildSpellRankFamily(116, "Frostbolt", rankTestForever(), classic)
	if fam2.Rows[0].ClassicSpellID != 900116 {
		t.Errorf("ClassicSpellID = %d, want name+rank match 900116", fam2.Rows[0].ClassicSpellID)
	}

	// Missing Classic counterpart: honest not-compared row + summary clause.
	fam3 := buildSpellRankFamily(116, "Frostbolt", rankTestForever(), rankTestClassic()[:2])
	if fam3.Compared != 2 || fam3.Total != 3 || !strings.Contains(fam3.Summary, "1 of 3 ranks have no Classic Era counterpart") {
		t.Errorf("partial family Compared=%d Total=%d Summary=%q", fam3.Compared, fam3.Total, fam3.Summary)
	}
	if fam3.Rows[2].Verdict != "not_compared" || fam3.Rows[2].Direction != "not_compared" || fam3.Rows[2].Classic != nil {
		t.Errorf("missing-classic row = %+v", fam3.Rows[2])
	}

	// Single-rank spell is not a rank family.
	if f := buildSpellRankFamily(116, "Frostbolt", rankTestForever()[:1], rankTestClassic()[:1]); f != nil {
		t.Errorf("single-rank spell must not build a family, got %+v", f)
	}
}

func TestLookupSpellRankFamilyFrostboltPinned(t *testing.T) {
	forever := "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	classic := "/home/ian/notthott-data/classicera-1.15.9.71313.sqlite"
	if _, err := os.Stat(forever); err != nil {
		t.Skip("pinned Forever client export not present")
	}
	if _, err := os.Stat(classic); err != nil {
		t.Skip("pinned Classic Era client export not present")
	}
	t.Setenv("NOTTHOTT_SPELL_BASE_SQLITE", forever)
	t.Setenv("NOTTHOTT_CLASSIC_CLIENT_DB", classic)
	spellRankIndexCache = sync.Map{}
	fam := LookupSpellRankFamily("116")
	if fam == nil {
		t.Fatal("LookupSpellRankFamily(116) = nil, want 11-rank Frostbolt family")
	}
	if fam.Total != 11 || len(fam.Rows) != 11 {
		t.Fatalf("Total=%d rows=%d, want 11", fam.Total, len(fam.Rows))
	}
	if fam.Verdict != "changed" || fam.Changed < 10 || fam.Less < 10 {
		t.Errorf("Verdict=%q Changed=%d Less=%d, want changed with >=10 differing/less", fam.Verdict, fam.Changed, fam.Less)
	}
	if fam.ChangedFields == nil || !containsStr(fam.ChangedFields, SpellRankChangeDamageRange) || !containsStr(fam.ChangedFields, SpellRankChangeCoefficient) {
		t.Errorf("ChangedFields = %v", fam.ChangedFields)
	}
	if !strings.Contains(fam.Summary, "Less damage (") {
		t.Errorf("Summary = %q, want Less damage (...) rollup", fam.Summary)
	}
	r1 := fam.Rows[0]
	if r1.Rank != 1 || r1.SpellID != 116 || r1.ClassicSpellID != 116 || r1.Level != 4 {
		t.Errorf("rank1 = %+v", r1)
	}
	if r1.Forever == nil || r1.Forever.Text != "17 to 20" || r1.Classic == nil || r1.Classic.Text != "18 to 20" {
		t.Errorf("rank1 ranges forever=%+v classic=%+v, want 17 to 20 / 18 to 20", r1.Forever, r1.Classic)
	}
	if r1.CoefficientText != "0.407" || r1.ClassicCoefficientText != "0.163" {
		t.Errorf("rank1 coefficients = %q / %q, want 0.407 / 0.163", r1.CoefficientText, r1.ClassicCoefficientText)
	}
	// Rank 4 coefficient is identical (0.706) but damage range still differs.
	r4 := fam.Rows[3]
	if r4.CoefficientText != "0.706" || r4.ClassicCoefficientText != "0.706" {
		t.Errorf("rank4 coefficients = %q / %q, want both 0.706", r4.CoefficientText, r4.ClassicCoefficientText)
	}
	last := fam.Rows[10]
	if last.Rank != 11 || last.SpellID != 25304 || last.ClassicSpellID != 25304 {
		t.Errorf("rank11 ids = %+v", last)
	}
	if last.Forever == nil || last.Forever.Text != "457 to 492" || last.Classic == nil || last.Classic.Text != "515 to 555" {
		t.Errorf("rank11 ranges forever=%+v classic=%+v", last.Forever, last.Classic)
	}
	// Every classic counterpart must be a REAL Classic Era spell id (not an
	// assumed copy of the Forever ids); the 11 rank ids here were resolved by
	// name+rank from 1.15.9.71313 (and the level-less NPC duplicates such as
	// 478/494 were excluded by the SpellLevels membership rule).
	wantClassic := []int64{116, 205, 837, 7322, 8406, 8407, 8408, 10179, 10180, 10181, 25304}
	for i, row := range fam.Rows {
		if row.ClassicSpellID != wantClassic[i] {
			t.Errorf("rank %d classic id = %d, want %d", i+1, row.ClassicSpellID, wantClassic[i])
		}
	}
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestSpellRankClassicSectionRendersTable(t *testing.T) {
	fam := buildSpellRankFamily(116, "Frostbolt", rankTestForever(), rankTestClassic())
	if fam == nil {
		t.Fatal("family nil")
	}
	var buf bytes.Buffer
	if err := SpellRankClassicSection(*fam).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{
		`data-section="spell-ranks"`, "All ranks vs Classic",
		`<th class="whitespace-nowrap">Rank</th>`, `<th class="whitespace-nowrap">Lvl</th>`,
		`<th class="whitespace-nowrap">Forever</th>`, `<th class="whitespace-nowrap">Classic</th>`,
		`<th class="whitespace-nowrap">Coeff.</th>`, `<th style="white-space:normal">Classic coeff.</th>`,
		"Less damage (3 of 3 ranks)", "17 to 20", "18 to 20", "0.407", "0.163",
		`data-rank-row="1"`, `data-rank-row="2"`, `data-rank-row="3"`,
		"Classic Era comparison data", "1.60.1.71619", "1.15.9.71313",
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("rank table HTML missing %q", needle)
		}
	}
	if n := strings.Count(html, "data-rank-row="); n != 3 {
		t.Errorf("rank rows = %d, want 3", n)
	}
}

// TestLookupKindDiffsForDetailEnrichesSpellVerdict proves the root cause and the
// fix: diff_entity stores spell 116 as "unchanged" because its spell comparison
// ignores SpellEffect rows; detail lookups enrich that verdict from the pinned
// rank-family comparison, while browse lookups (LookupKindDiffs) stay
// byte-identical on diff_entity.
func TestLookupKindDiffsForDetailEnrichesSpellVerdict(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "diff-fixture-71619.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer db.Close()
	for _, s := range []string{
		`CREATE TABLE diff_meta(key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE diff_entity(kind TEXT, entity_id TEXT, verdict TEXT, changed_fields_json TEXT)`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	meta := map[string]string{
		"live._meta.product":       "wowf",
		"live._meta.build_version": "1.60.1.71619",
		"live._meta.build_key":     "live-key",
		"live.file_name":           "wowf-1.60.1.71619.sqlite",
		"era._meta.product":        "wow_classic_era",
		"era._meta.build_version":  "1.15.9.71313",
		"era._meta.build_key":      "era-key",
	}
	for k, v := range meta {
		if _, err := db.Exec(`INSERT INTO diff_meta(key,value) VALUES (?,?)`, k, v); err != nil {
			t.Fatalf("meta: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO diff_entity(kind,entity_id,verdict,changed_fields_json) VALUES ('spell','116','unchanged','{}')`); err != nil {
		t.Fatalf("entity: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO diff_entity(kind,entity_id,verdict,changed_fields_json) VALUES ('spell','205','unchanged','{}')`); err != nil {
		t.Fatalf("entity: %v", err)
	}

	t.Setenv("NOTTHOTT_DIFF_PATH", path)
	t.Setenv("NOTTHOTT_DIFF_DB", path)
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_vs_era")
	t.Setenv("NOTTHOTT_RELEASE_INDEX", filepath.Join(dir, "no-release-index.json"))

	// Browse path keeps reading diff_entity raw (unchanged).
	browse := LookupKindDiffs(context.Background(), "spell", "1.60.1.71619", "live-key", []string{"116"})
	if browse.Status != ItemDiffStatusOK {
		t.Fatalf("browse status = %q", browse.Status)
	}
	if v := browse.VerdictFor("116"); v.Verdict != ItemVerdictUnchanged {
		t.Fatalf("browse verdict = %q, want unchanged from diff_entity", v.Verdict)
	}

	fam := buildSpellRankFamily(116, "Frostbolt", rankTestForever(), rankTestClassic())
	ctx := WithSpellRankFamilyForTest(context.Background(), map[string]*SpellRankFamily{"116": fam})
	detail := LookupKindDiffsForDetail(ctx, "spell", "1.60.1.71619", "live-key", []string{"116", "205"})
	if detail.Status != ItemDiffStatusOK {
		t.Fatalf("detail status = %q", detail.Status)
	}
	v116 := detail.VerdictFor("116")
	if v116.Verdict != ItemVerdictChanged {
		t.Errorf("detail 116 verdict = %q, want changed", v116.Verdict)
	}
	if !containsStr(v116.ChangedFields, SpellRankChangeDamageRange) || !containsStr(v116.ChangedFields, SpellRankChangeCoefficient) {
		t.Errorf("detail 116 changed fields = %v", v116.ChangedFields)
	}
	// 205 has no injected family -> stays diff_entity unchanged.
	if v205 := detail.VerdictFor("205"); v205.Verdict != ItemVerdictUnchanged {
		t.Errorf("detail 205 verdict = %q, want unchanged", v205.Verdict)
	}
	// Non-spell kinds pass through untouched.
	qdef := LookupKindDiffsForDetail(context.Background(), "quest", "1.60.1.71619", "live-key", []string{"116"})
	if qdef.Status != ItemDiffStatusOK {
		t.Errorf("quest passthrough status = %q", qdef.Status)
	}
}

// ---------------------------------------------------------------- S3 determinism
//
// Regression pins for the binding-verify REFUSE (t_f82b7637 comment #3814):
// the pinned Forever export has 591 duplicate (name, rank) groups among leveled
// spells. loadSpellRankIndex used to keep the first row per (name, rank) in Go
// map-iteration order, so /spells/20904 (Aimed Shot Rank 6) flipped between its
// own row and 1236188's row (1386 to 1613) across process restarts.
//
// aimedShotForeverInputs mirrors the pinned 1.60.1.71619 rows measured directly
// from wowf-1.60.1.71619.sqlite:
//   - 19434/20900/20901/20902/20903 = Aimed Shot Rank 1..5 (levels 20..52)
//   - 20904 / 27632 = Rank 6, level 60, Effect 121 (NOT the Effect 2
//     school-damage row the loader reads → no Forever damage range)
//   - 1236188 = Rank 6, level 0, Effect 2 base 1500 Variance 0.15066666901111603
//     → floor range 1386 to 1613 (the values amy saw leaking onto /spells/20904)
func aimedShotForeverInputs() []SpellRankInput {
	return []SpellRankInput{
		{SpellID: 19434, Name: "Aimed Shot", RankNum: 1, Level: 20, HasLevel: true},
		{SpellID: 20900, Name: "Aimed Shot", RankNum: 2, Level: 28, HasLevel: true},
		{SpellID: 20901, Name: "Aimed Shot", RankNum: 3, Level: 36, HasLevel: true},
		{SpellID: 20902, Name: "Aimed Shot", RankNum: 4, Level: 44, HasLevel: true},
		{SpellID: 20903, Name: "Aimed Shot", RankNum: 5, Level: 52, HasLevel: true},
		{SpellID: 20904, Name: "Aimed Shot", RankNum: 6, Level: 60, HasLevel: true},
		{SpellID: 27632, Name: "Aimed Shot", RankNum: 6, Level: 60, HasLevel: true},
		{SpellID: 1236188, Name: "Aimed Shot", RankNum: 6, Level: 0, HasLevel: true, HasDamage: true, Base: 1500, Variance: 0.15066666901111603, HasVariance: true, HasCoef: true, Coefficient: 0},
	}
}

// aimedShotClassicInputs mirrors the pinned Classic Era 1.15.9.71313 rows
// (measured from classicera-1.15.9.71313.sqlite): the same 8 spell IDs, where
// 1236188 is level 60 with Effect 2 base 1386 DieSides 227.
func aimedShotClassicInputs() []SpellRankInput {
	return []SpellRankInput{
		{SpellID: 19434, Name: "Aimed Shot", RankNum: 1, Level: 20, HasLevel: true},
		{SpellID: 20900, Name: "Aimed Shot", RankNum: 2, Level: 28, HasLevel: true},
		{SpellID: 20901, Name: "Aimed Shot", RankNum: 3, Level: 36, HasLevel: true},
		{SpellID: 20902, Name: "Aimed Shot", RankNum: 4, Level: 44, HasLevel: true},
		{SpellID: 20903, Name: "Aimed Shot", RankNum: 5, Level: 52, HasLevel: true},
		{SpellID: 20904, Name: "Aimed Shot", RankNum: 6, Level: 60, HasLevel: true},
		{SpellID: 27632, Name: "Aimed Shot", RankNum: 6, Level: 60, HasLevel: true},
		{SpellID: 1236188, Name: "Aimed Shot", RankNum: 6, Level: 60, HasLevel: true, HasDamage: true, Base: 1386, DieSides: 227, HasCoef: true, Coefficient: 0},
	}
}

func rankInputSignature(in SpellRankInput) string {
	return fmt.Sprintf("id=%d name=%q rank=%d lvl=%d hasLvl=%t hasDmg=%t base=%.17g var=%.17g hasVar=%t die=%d coef=%.17g hasCoef=%t",
		in.SpellID, in.Name, in.RankNum, in.Level, in.HasLevel, in.HasDamage, in.Base, in.Variance, in.HasVariance, in.DieSides, in.Coefficient, in.HasCoef)
}

func spellRankIndexSignature(idx *spellRankIndex) string {
	var b strings.Builder
	names := make([]string, 0, len(idx.families))
	for n := range idx.families {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fam := idx.families[n]
		ranks := make([]int, 0, len(fam))
		for r := range fam {
			ranks = append(ranks, r)
		}
		sort.Ints(ranks)
		for _, r := range ranks {
			fmt.Fprintf(&b, "family %q rank %d: %s\n", n, r, rankInputSignature(fam[r]))
		}
	}
	ids := make([]int64, 0, len(idx.byID))
	for id := range idx.byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		fmt.Fprintf(&b, "byID %d: %s\n", id, rankInputSignature(idx.byID[id]))
	}
	return b.String()
}

func shuffleSpellRankInputs(rng *rand.Rand, base []SpellRankInput) []SpellRankInput {
	out := append([]SpellRankInput(nil), base...)
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// TestSpellRankIndexDeterministicAcross100Shuffles: index construction must
// produce IDENTICAL output across 100 randomized shuffles of input slice order
// on BOTH the Forever and the Classic Era sides, and duplicate (name, rank)
// groups must resolve by the documented comparator (positive level first, then
// lowest spell ID ascending) — never map iteration or slice encounter order.
func TestSpellRankIndexDeterministicAcross100Shuffles(t *testing.T) {
	foreverBase := append(aimedShotForeverInputs(),
		// level-0 low ID vs levelled higher ID (measured 1.60.1.71619:
		// First Aid Rank 1 = 746:0 / 7162:40)
		SpellRankInput{SpellID: 746, Name: "First Aid", RankNum: 1, Level: 0, HasLevel: true},
		SpellRankInput{SpellID: 7162, Name: "First Aid", RankNum: 1, Level: 40, HasLevel: true},
		// case-variant names (measured: "(OLD) Magic Focus" / "(Old) Magic Focus")
		SpellRankInput{SpellID: 9001, Name: "(OLD) Magic Focus", RankNum: 1, Level: 1, HasLevel: true},
		SpellRankInput{SpellID: 9002, Name: "(Old) Magic Focus", RankNum: 1, Level: 1, HasLevel: true},
	)
	classicBase := aimedShotClassicInputs()

	foreverIdx := buildSpellRankIndex(foreverBase)
	wantForever := spellRankIndexSignature(foreverIdx)
	if got := foreverIdx.families["Aimed Shot"][6].SpellID; got != 20904 {
		t.Fatalf("Aimed Shot rank 6 Forever representative = %d, want 20904 (levelled, lowest ID)", got)
	}
	if got := foreverIdx.families["First Aid"][1].SpellID; got != 7162 {
		t.Fatalf("First Aid rank 1 Forever representative = %d, want 7162 (positive level beats 746@0)", got)
	}
	classicIdx := buildSpellRankIndex(classicBase)
	wantClassic := spellRankIndexSignature(classicIdx)
	if got := classicIdx.families["Aimed Shot"][6].SpellID; got != 20904 {
		t.Fatalf("Aimed Shot rank 6 Classic representative = %d, want 20904", got)
	}

	rng := rand.New(rand.NewSource(20261229))
	for i := 0; i < 100; i++ {
		if got := spellRankIndexSignature(buildSpellRankIndex(shuffleSpellRankInputs(rng, foreverBase))); got != wantForever {
			t.Fatalf("Forever index shuffle %d changed output:\n%s\nwant:\n%s", i, got, wantForever)
		}
		if got := spellRankIndexSignature(buildSpellRankIndex(shuffleSpellRankInputs(rng, classicBase))); got != wantClassic {
			t.Fatalf("Classic index shuffle %d changed output:\n%s\nwant:\n%s", i, got, wantClassic)
		}
	}
}

// TestSpellRankOwnRowIdentityAimedShot: for spell 20904 the returned own row
// for Rank 6 must be 20904's own row (never 1236188's 1386-1613), for 27632
// its own row, and for 1236188 its own row — across every shuffle of the input
// order on both index sides.
func TestSpellRankOwnRowIdentityAimedShot(t *testing.T) {
	foreverBase := aimedShotForeverInputs()
	classicBase := aimedShotClassicInputs()

	check := func(label string, forever, classic *spellRankIndex) {
		t.Helper()
		for _, tc := range []struct {
			id       int64
			wantText string // "" => own row must hold no Forever damage range
		}{
			{20904, ""},
			{27632, ""},
			{1236188, "1386 to 1613"},
		} {
			fam := lookupSpellRankFamilyInIndexes(forever, classic, tc.id)
			if fam == nil {
				t.Fatalf("%s: lookupSpellRankFamilyInIndexes(%d) = nil", label, tc.id)
			}
			if fam.SpellID != tc.id {
				t.Errorf("%s: family SpellID = %d, want %d", label, fam.SpellID, tc.id)
			}
			var row6 *SpellRankRow
			for i := range fam.Rows {
				if fam.Rows[i].Rank == 6 {
					row6 = &fam.Rows[i]
				}
			}
			if row6 == nil {
				t.Fatalf("%s: spell %d family has no rank 6 row", label, tc.id)
			}
			if row6.SpellID != tc.id {
				t.Errorf("%s: spell %d rank 6 row SpellID = %d, want own ID %d", label, tc.id, row6.SpellID, tc.id)
			}
			if wantHref := "/spells/" + strconv.FormatInt(tc.id, 10); row6.Href != wantHref {
				t.Errorf("%s: spell %d rank 6 Href = %q, want %q", label, tc.id, row6.Href, wantHref)
			}
			if tc.wantText == "" {
				if row6.Forever != nil {
					t.Errorf("%s: spell %d own rank 6 Forever = %+v, want nil (must not borrow another spell's damage range)", label, tc.id, row6.Forever)
				}
			} else if row6.Forever == nil || row6.Forever.Text != tc.wantText {
				t.Errorf("%s: spell %d own rank 6 Forever = %+v, want %q", label, tc.id, row6.Forever, tc.wantText)
			}
		}
		// 1236188's 1386-1613 range must never appear anywhere in 20904's family.
		fam20904 := lookupSpellRankFamilyInIndexes(forever, classic, 20904)
		for _, r := range fam20904.Rows {
			if r.SpellID == 1236188 {
				t.Errorf("%s: 20904 family contains 1236188 row: %+v", label, r)
			}
			if r.Forever != nil && r.Forever.Text == "1386 to 1613" {
				t.Errorf("%s: 20904 family contains 1236188 damage range: %+v", label, r)
			}
		}
	}

	check("fresh", buildSpellRankIndex(foreverBase), buildSpellRankIndex(classicBase))
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 100; i++ {
		check(fmt.Sprintf("shuffle-%d", i),
			buildSpellRankIndex(shuffleSpellRankInputs(rng, foreverBase)),
			buildSpellRankIndex(shuffleSpellRankInputs(rng, classicBase)))
	}
}

// TestSpellRankFamilyDeterministicAcross100Shuffles: buildSpellRankFamily
// itself must be order-independent for both Forever and Classic input slices
// (own-row identity for 20904, deterministic Classic counterpart selection).
func TestSpellRankFamilyDeterministicAcross100Shuffles(t *testing.T) {
	foreverBase := aimedShotForeverInputs()
	classicBase := aimedShotClassicInputs()
	base := buildSpellRankFamily(20904, "Aimed Shot", foreverBase, classicBase)
	if base == nil {
		t.Fatal("baseline family for 20904 = nil")
	}
	want, err := json.Marshal(base)
	if err != nil {
		t.Fatalf("marshal baseline: %v", err)
	}
	rng := rand.New(rand.NewSource(20261230))
	for i := 0; i < 100; i++ {
		fam := buildSpellRankFamily(20904, "Aimed Shot",
			shuffleSpellRankInputs(rng, foreverBase),
			shuffleSpellRankInputs(rng, classicBase))
		got, err := json.Marshal(fam)
		if err != nil {
			t.Fatalf("shuffle %d marshal: %v", i, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("family shuffle %d changed output:\n%s\nwant:\n%s", i, got, want)
		}
	}
}

// TestLookupSpellRankFamilyAimedShotPinned exercises the real pinned exports:
// own-row identity on 20904 / 27632 / 1236188 and deterministic duplicate
// representatives across both the Forever (1.60.1.71619) and Classic Era
// (1.15.9.71313) exports.
func TestLookupSpellRankFamilyAimedShotPinned(t *testing.T) {
	forever := "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	classic := "/home/ian/notthott-data/classicera-1.15.9.71313.sqlite"
	if _, err := os.Stat(forever); err != nil {
		t.Skip("pinned Forever client export not present")
	}
	if _, err := os.Stat(classic); err != nil {
		t.Skip("pinned Classic Era client export not present")
	}
	t.Setenv("NOTTHOTT_CLIENT_DB", forever)
	t.Setenv("NOTTHOTT_CLASSIC_CLIENT_DB", classic)
	spellRankIndexCache = sync.Map{}

	rank6 := func(fam *SpellRankFamily) *SpellRankRow {
		for i := range fam.Rows {
			if fam.Rows[i].Rank == 6 {
				return &fam.Rows[i]
			}
		}
		return nil
	}

	fam := LookupSpellRankFamily("20904")
	if fam == nil {
		t.Fatal("LookupSpellRankFamily(20904) = nil")
	}
	r6 := rank6(fam)
	if r6 == nil {
		t.Fatal("20904 family has no rank 6 row")
	}
	if r6.SpellID != 20904 || r6.Href != "/spells/20904" {
		t.Fatalf("20904 rank 6 own row = %+v, want SpellID 20904 / /spells/20904", r6)
	}
	if r6.Forever != nil {
		t.Fatalf("20904 rank 6 Forever = %+v, want nil (20904 has no Effect 2 damage row; never 1236188's 1386-1613)", r6.Forever)
	}
	for _, r := range fam.Rows {
		if r.SpellID == 1236188 || (r.Forever != nil && r.Forever.Text == "1386 to 1613") {
			t.Errorf("20904 family substituted another spell's row: %+v", r)
		}
	}

	fam27 := LookupSpellRankFamily("27632")
	if fam27 == nil {
		t.Fatal("LookupSpellRankFamily(27632) = nil")
	}
	if r := rank6(fam27); r == nil || r.SpellID != 27632 {
		t.Errorf("27632 rank 6 own row = %+v, want SpellID 27632", r)
	}

	fam123 := LookupSpellRankFamily("1236188")
	if fam123 == nil {
		t.Fatal("LookupSpellRankFamily(1236188) = nil")
	}
	r6b := rank6(fam123)
	if r6b == nil || r6b.SpellID != 1236188 {
		t.Fatalf("1236188 rank 6 own row = %+v, want SpellID 1236188", r6b)
	}
	if r6b.Forever == nil || r6b.Forever.Text != "1386 to 1613" {
		t.Errorf("1236188 own rank 6 Forever = %+v, want 1386 to 1613", r6b.Forever)
	}

	// Deterministic duplicate representatives on the pinned indexes.
	fidx := loadSpellRankIndex(forever, false)
	if got := fidx.families["Aimed Shot"][6].SpellID; got != 20904 {
		t.Errorf("pinned Forever Aimed Shot rank 6 representative = %d, want 20904", got)
	}
	if got := fidx.families["First Aid"][1].SpellID; got != 7162 {
		t.Errorf("pinned Forever First Aid rank 1 representative = %d, want 7162 (level 40 beats 746@0)", got)
	}
	if got := fidx.families["Shadow Protection"][2].SpellID; got != 10957 {
		t.Errorf("pinned Forever Shadow Protection rank 2 representative = %d, want 10957 (level 42 beats 7241@0)", got)
	}
	cidx := loadSpellRankIndex(classic, true)
	if got := cidx.families["Aimed Shot"][6].SpellID; got != 20904 {
		t.Errorf("pinned Classic Aimed Shot rank 6 representative = %d, want 20904", got)
	}
}
