package embed

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestMountTitleTooltipKindsAndExamples(t *testing.T) {
	router := newEmbedRouter(t)
	script := get(t, router, http.MethodGet, "/embed/tooltips.js").Body.String()
	kinds := regexp.MustCompile(`var KINDS = \{([^}]+)\}`).FindStringSubmatch(script)
	if len(kinds) != 2 {
		t.Fatal("served script has no KINDS table")
	}
	if !regexp.MustCompile(`mount: 'mounts'`).MatchString(kinds[1]) {
		t.Errorf("KINDS missing mount: 'mounts': %s", kinds[1])
	}
	if !regexp.MustCompile(`title: 'titles'`).MatchString(kinds[1]) {
		t.Errorf("KINDS missing title: 'titles': %s", kinds[1])
	}
	for _, branch := range []string{"kind === 'mount'", "kind === 'title'"} {
		if !strings.Contains(script, "} else if ("+branch+") {") {
			t.Errorf("factsFor missing %s branch", branch)
		}
	}
	if !strings.Contains(script, `.replace(/%s/g, '')`) {
		t.Error("title display path must strip the percent-s placeholder")
	}
	if strings.Contains(script, `f.name = `) {
		t.Error("tooltip script must not mutate fields.name")
	}

	rec := get(t, router, http.MethodGet, "/embed")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /embed status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	for _, want := range []string{"mount:45", "title:144"} {
		if doc.Find(`a[data-notthott="`+want+`"]`).Length() != 1 {
			t.Errorf("/embed missing live example anchor data-notthott=%q", want)
		}
	}
	snippet := doc.Find("pre code").Text()
	if strings.Count(snippet, "<script") != 1 || strings.Count(snippet, "/embed/tooltips.js") != 1 {
		t.Errorf("example snippet must reference tooltips.js in exactly one script tag: %q", snippet)
	}
	if !strings.Contains(snippet, `data-notthott="mount:45"`) || !strings.Contains(snippet, `data-notthott="title:144"`) {
		t.Errorf("example snippet missing mount/title hooks: %q", snippet)
	}
}

// TestMountTitleTooltipJSNode executes the served script in Node with a minimal
// DOM shim to verify real factsFor + render behavior for mount and title records.
// Hermetic tests skip cleanly when Node is unavailable.
func TestMountTitleTooltipJSNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available")
	}
	hooked := strings.Replace(tooltipsJS,
		"  if (document.readyState === 'loading') {",
		"  globalThis.__nt = { factsFor: factsFor, render: render, parseSpec: parseSpec, tip: tip };\n  if (document.readyState === 'loading') {",
		1)
	if hooked == tooltipsJS {
		t.Fatal("could not inject test hook into tooltipsJS")
	}
	shim := `
function makeEl(tag) {
  var el = {
    tagName: String(tag || '').toUpperCase(), children: [], style: {}, attrs: {},
    className: '', _text: '', hidden: false, offsetWidth: 240, offsetHeight: 90,
    setAttribute(k, v) { this.attrs[k] = String(v); },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    removeAttribute(k) { delete this.attrs[k]; },
    appendChild(c) { this.children.push(c); return c; },
    getBoundingClientRect() { return { left: 10, right: 110, top: 10, bottom: 30, width: 100, height: 20 }; },
    addEventListener() {}, remove() {}, contains() { return false; }
  };
  Object.defineProperty(el, 'textContent', {
    get() { return this._text; },
    set(v) { this._text = String(v); if (v === '') this.children = []; }
  });
  return el;
}
globalThis.document = {
  currentScript: { src: 'https://notthott.bot/embed/tooltips.js' },
  head: makeEl('head'), body: makeEl('body'), readyState: 'complete',
  createElement: makeEl, addEventListener() {}
};
globalThis.window = {
  location: { origin: 'https://notthott.bot' }, innerWidth: 1024, innerHeight: 768,
  addEventListener() {}, matchMedia() { return { matches: false }; }
};
function textOf(n) {
  var s = (n.children && n.children.length) ? '' : (n.textContent || '');
  (n.children || []).forEach(function (c) { s += (s ? ' ' : '') + textOf(c); });
  return s.trim();
}
`
	cases := `
var api = globalThis.__nt;
var mountAnchor = makeEl('a');
mountAnchor.setAttribute('data-notthott', 'mount:45');
var specM = api.parseSpec(mountAnchor);
api.render({ id: 45, availability: 'available', fields: { name: 'Nightsaber', name_recorded: true, icon_id: 132225, source_text: 'Vendor', speed: '+100%', speed_derived: true, mount_type_id: '469' } }, specM, mountAnchor);
var namedMount = api.tip;
var mountTexts = namedMount.children.map(function (c) { return c.className + '=' + textOf(c); });
var mountHead = namedMount.children.filter(function (c) { return c.className === 'nt-head'; })[0];
var mountImg = (mountHead.children || []).filter(function (c) { return c.tagName === 'IMG'; })[0];
var mountIconSrc = mountImg ? mountImg.src : '';
var mountProv = namedMount.children.filter(function (c) { return c.className === 'nt-prov'; })[0];
var mountLinkHref = mountProv && mountProv.children[0] ? mountProv.children[0].href : '';

var unrecAnchor = makeEl('a');
unrecAnchor.setAttribute('data-notthott', 'mount:77');
api.render({ id: 77, availability: 'available', fields: { name: '', name_recorded: false, icon_id: null, source_text: '', speed: null } }, { kind: 'mount', id: '77' }, unrecAnchor);
var unrecTexts = api.tip.children.map(function (c) { return c.className + '=' + textOf(c); });

var titleFields = { name: 'Bloodsail Admiral %s', how_to_earn_recorded: false };
var titleFacts = api.factsFor({ fields: titleFields }, 'title');
api.render({ id: 144, availability: 'available', fields: titleFields }, { kind: 'title', id: '144' }, makeEl('a'));
var titleTexts = api.tip.children.map(function (c) { return c.className + '=' + textOf(c); });
console.log(JSON.stringify({
  specM: specM, mountTexts: mountTexts, unrecTexts: unrecTexts,
  mountIconSrc: mountIconSrc, mountLinkHref: mountLinkHref,
  titleTexts: titleTexts, titleFacts: titleFacts,
  titleNameAfter: titleFields.name
}));
`
	path := filepath.Join(t.TempDir(), "mount_title_tooltip.js")
	if err := os.WriteFile(path, []byte(shim+"\n"+hooked+"\n"+cases), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, path)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node tooltip harness failed: %v\n%s", err, stderr.String())
	}
	var got struct {
		SpecM         map[string]string `json:"specM"`
		MountTexts    []string          `json:"mountTexts"`
		UnrecTexts    []string          `json:"unrecTexts"`
		MountIconSrc  string            `json:"mountIconSrc"`
		MountLinkHref string            `json:"mountLinkHref"`
		TitleTexts    []string          `json:"titleTexts"`
		TitleFacts    struct {
			Facts []string `json:"facts"`
		} `json:"titleFacts"`
		TitleNameAfter string `json:"titleNameAfter"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode node output %q: %v", out, err)
	}
	if got.SpecM["kind"] != "mount" || got.SpecM["id"] != "45" {
		t.Errorf("parseSpec mount = %v", got.SpecM)
	}
	joinedMount := strings.Join(got.MountTexts, " | ")
	if !strings.Contains(joinedMount, "nt-head=Nightsaber") ||
		!strings.Contains(joinedMount, "Speed (derived): +100%") ||
		!strings.Contains(joinedMount, "Source: Vendor") ||
		!strings.Contains(joinedMount, "nt-prov=Notthott") ||
		strings.Contains(joinedMount, "469") || strings.Contains(joinedMount, "mount_type_id") {
		t.Errorf("named mount tooltip output = %q", joinedMount)
	}
	if got.MountIconSrc != "https://notthott.bot/icons/132225.png" {
		t.Errorf("mount icon src = %q, want icon_id 132225 image", got.MountIconSrc)
	}
	if got.MountLinkHref != "https://notthott.bot/mounts/45" {
		t.Errorf("mount provenance link href = %q, want /mounts/45", got.MountLinkHref)
	}
	joinedUnrec := strings.Join(got.UnrecTexts, " | ")
	if !strings.Contains(joinedUnrec, "Mount #77 — name not recorded") {
		t.Errorf("unrecorded mount header must state name not recorded: %q", joinedUnrec)
	}
	joinedTitle := strings.Join(got.TitleTexts, " | ")
	if !strings.Contains(joinedTitle, "nt-head=Bloodsail Admiral") || strings.Contains(joinedTitle, "%s") {
		t.Errorf("title header must strip %%s cleanly: %q", joinedTitle)
	}
	if got.TitleNameAfter != "Bloodsail Admiral %s" {
		t.Errorf("fields.name mutated to %q", got.TitleNameAfter)
	}
	for _, fact := range got.TitleFacts.Facts {
		if strings.Contains(strings.ToLower(fact), "quest") {
			t.Errorf("title tooltip must not fabricate quest linkage: %q", fact)
		}
	}
}
