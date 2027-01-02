package render

import (
	"strings"

	"github.com/a-h/templ"
)

// houseStyleCSS holds the Spellbook Pages (Night) tokens and component rules
// adapted from overhaul-research/mockup/house.css. House component classes are
// scoped under .sp (the page sheet root) so un-migrated surfaces and daisyUI
// defaults outside .sp are not restyled globally.
const houseStyleCSS = `/* Notthott — Spellbook Pages (Night) house tokens + components */
@font-face {
  font-family: "Source Serif 4";
  font-weight: 400 700;
  font-style: normal;
  font-display: swap;
  src: url('/static/fonts/source-serif-4-latin.woff2') format('woff2');
}
:root {
  --desk:#0c0a07;
  --leather:#1c130d;
  --leather-2:#241811;
  --page:#201a14;
  --page-2:#191410;
  --rule:#3a2e1e;
  --rule-2:#4e3b22;
  --ink:#ead9b8;
  --ink-2:#a3927a;
  --ink-3:#93816a;
  --gold:#c9a86a;
  --gold-2:#e3c794;
  --ox:#a33a22;
  --ox-2:#d37258;
  --link:#e3c794;
  --note:#d9b361;
  --note-bg:#2a2112;
  --note-bd:#5a4a26;
  --q-poor:#9d9d9d;
  --q-common:#ffffff;
  --q-uncommon:#1eff00;
  --q-rare:#4a9eff;
  --q-epic:#b06ae8;
  --q-legendary:#ff8000;
  --serif: "Source Serif 4", Georgia, "Times New Roman", serif;
  --sans: system-ui, "Segoe UI", Tahoma, sans-serif;
  --mono: ui-monospace, SFMono-Regular, Menlo, monospace;
}
html{background-color:var(--desk)}
body{background-color:var(--desk);color:var(--ink);font-family:var(--serif);font-size:16px;line-height:1.45}

/* Keyboard focus and first-focusable skip link */
a:focus-visible,button:focus-visible,summary:focus-visible,select:focus-visible{outline:2px solid var(--gold);outline-offset:2px}
.sp-skip{position:absolute;left:12px;top:-72px;z-index:200;display:inline-block;padding:10px 16px;background-color:var(--ox);color:#f6e9d4;font-family:var(--sans);font-size:13px;font-weight:700;line-height:1.2;border:1px solid var(--gold);border-radius:3px;text-decoration:none;box-sizing:border-box}
.sp-skip:focus,.sp-skip:focus-visible{top:10px;color:#f6e9d4;text-decoration:none;outline:2px solid var(--gold);outline-offset:2px}

/* Page sheet (.sp) */
.sp{display:flex;align-items:flex-start;max-width:1280px;width:calc(100% - 48px);margin:20px auto 0;padding:26px 46px 24px 52px;box-sizing:border-box;background:linear-gradient(180deg,var(--page),var(--page-2));border:1px solid var(--rule);border-radius:3px 0 0 3px;box-shadow:0 18px 44px rgba(0,0,0,.6);color:var(--ink);font-family:var(--serif);font-size:16px;line-height:1.45;min-width:0}
.sp > main,.sp .sp-main{flex:1 1 auto;min-width:0;width:100%;margin:0;padding:0;background:transparent;border:none;box-shadow:none;outline:none}
.sp a{color:var(--link);text-decoration:underline;text-decoration-color:rgba(227,199,148,.4);text-underline-offset:3px}
.sp a:hover{color:var(--gold-2);text-decoration-color:var(--gold)}
.sp input:focus-visible,.sp select:focus-visible,.sp textarea:focus-visible{outline:2px solid var(--gold);outline-offset:2px}
.sp img{max-width:100%}
.sp small,.sp .small{font-size:12px}

/* Type */
.sp .krow{font-family:var(--sans);font-size:12px;font-weight:700;letter-spacing:.14em;color:var(--ink-2);text-transform:uppercase;overflow-wrap:break-word}
.sp h1{font-family:var(--serif);font-weight:700;font-size:38px;line-height:1.08;letter-spacing:-.01em;max-width:900px;margin:6px 0 8px;color:var(--ink);overflow-wrap:break-word}
.sp h1.hero{font-size:56px;max-width:760px;letter-spacing:-.015em}
.sp .lbl{font-family:var(--sans);font-size:12px;font-weight:700;letter-spacing:.13em;text-transform:uppercase;color:var(--ox-2);margin:0 0 8px}
.sp h2.sec{font-family:var(--sans);font-size:13px;font-weight:700;letter-spacing:.12em;text-transform:uppercase;color:var(--gold);margin:22px 0 10px}
.sp .meta{font-family:var(--sans);font-size:13px;color:var(--ink-2);display:flex;flex-wrap:wrap;gap:6px 14px;align-items:center}
.sp .meta strong{color:var(--ink);font-weight:600}
.sp .rule{height:1px;background:linear-gradient(90deg,var(--gold),#7d6a45 55%,rgba(201,168,106,0));margin:14px 0 18px;border:none}
.sp .lead{font-size:18px;line-height:1.5;max-width:70ch;color:var(--ink);overflow-wrap:break-word}
.sp .count{font-family:var(--mono);font-variant-numeric:tabular-nums;color:var(--ink-2);font-size:13px}

/* Columns */
.sp .cols{display:flex;gap:40px;align-items:flex-start;min-width:0}
.sp .main{flex:1 1 auto;min-width:0}
.sp .margin{flex:0 1 320px;min-width:0;border-left:1px solid var(--rule);padding-left:26px}
.sp .stack>*+*{margin-top:14px}

/* Stats / effect / note */
.sp .stats{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:4px 26px;font-size:17px;font-weight:600;margin-bottom:8px;color:var(--ink);background:transparent;border:none;padding:0}
.sp .stats i{font-style:normal;color:var(--ink-2);font-weight:400}
.sp .dmg{font-size:15px;color:var(--ink-2);margin-bottom:18px}
.sp .effect{border-left:3px solid var(--gold);padding:2px 0 2px 16px;margin:4px 0 18px}
.sp .effect p{font-size:16px;line-height:1.5;max-width:64ch;margin:0}
.sp .effect em{font-style:normal;font-weight:700;color:var(--gold-2)}
.sp .note{font-family:var(--sans);font-size:13px;color:var(--note);background-color:var(--note-bg);border:1px solid var(--note-bd);display:inline-block;padding:6px 10px;border-radius:2px}
.sp .note.inline{margin-top:12px}

/* Tables (scoped .grid under .sp beats daisyUI .table) */
.sp .grid,.sp table.grid{width:100%;max-width:100%;border-collapse:collapse;font-size:14.5px;color:var(--ink);background-color:transparent;background-image:none;border:none;border-radius:0}
.sp .grid th,.sp table.grid th{font-family:var(--sans);font-size:12px;font-weight:700;letter-spacing:.08em;text-transform:uppercase;color:var(--ink-2);text-align:left;padding:6px 10px 6px 0;border:none;border-bottom:1px solid var(--rule-2);background-color:transparent;background-image:none}
.sp .grid td,.sp table.grid td{padding:7px 10px 7px 0;border:none;border-bottom:1px dotted var(--rule);vertical-align:top;background-color:transparent;color:var(--ink)}
.sp .grid tbody tr:hover td,.sp table.grid tbody tr:hover td{background-color:rgba(201,168,106,.045)}
.sp .grid td.num,.sp .grid th.num,.sp table.grid td.num,.sp table.grid th.num{text-align:right;font-family:var(--mono);font-variant-numeric:tabular-nums}
.sp .grid td.muted,.sp table.grid td.muted{color:var(--ink-2)}

/* Reset legacy Tailwind .grid{display:grid} on house tables (later rule wins cascade) */
.sp table.grid, .sp .grid:is(table) { display: table; width: 100%; border-collapse: collapse; }
/* Default internal table roles kept in a low-priority cascade layer so unlayered page rules
   (e.g. .diff-sp @media column-hide) always win regardless of selector specificity, while the
   literal selectors keep pre-existing display-pin tests satisfied without amendments. */
@layer sp-table-role-defaults {
  .sp table.grid > thead { display: table-header-group; }
  .sp table.grid > tbody { display: table-row-group; }
  .sp table.grid tr { display: table-row; }
  .sp table.grid th, .sp table.grid td { display: table-cell; }
}
:where(.sp table.grid > thead) { display: table-header-group; }
:where(.sp table.grid > tbody) { display: table-row-group; }
:where(.sp table.grid tr) { display: table-row; }
:where(.sp table.grid th), :where(.sp table.grid td) { display: table-cell; }
.sp .icon{width:22px;height:22px;border-radius:3px;border:1px solid var(--rule-2);background-color:#221b11;display:inline-block;vertical-align:-4px;margin-right:8px}
.sp .icon.lg{width:56px;height:56px;border-radius:4px}
.sp .hero-row{display:flex;gap:16px;align-items:center;flex-wrap:wrap;min-width:0}

/* Where to obtain / map plate */
.sp .ob{display:flex;flex-direction:column;gap:12px}
.sp .obrow{border-bottom:1px dotted var(--rule);padding-bottom:10px}
.sp .obrow .lbl{margin-bottom:3px;color:var(--ink-2);letter-spacing:.1em}
.sp .obrow a{font-size:16px;font-weight:600}
.sp .obrow .sub{font-family:var(--sans);font-size:12px;color:var(--ink-2)}
.sp .map{margin-top:6px;background-color:#221b11;border:1px solid var(--rule);border-radius:2px;height:130px;position:relative;overflow:hidden}
.sp .map svg{position:absolute;inset:0;width:100%;height:100%}
.sp .pin{position:absolute;left:58%;top:36%;width:12px;height:12px;border-radius:50%;background-color:var(--ox);box-shadow:0 0 0 3px rgba(211,114,88,.3)}
.sp .pincol{position:absolute;left:58%;top:36%;width:1px;height:56px;background-color:rgba(211,114,88,.45)}
.sp .mappt{position:absolute;right:8px;bottom:6px;font-family:var(--mono);font-size:12px;color:var(--ink-2)}

/* Chips, buttons, cards, kv, pager cut lines */
.sp .pfoot{margin-top:26px;border-top:1px solid var(--rule);padding-top:10px;display:flex;flex-wrap:wrap;justify-content:space-between;gap:10px;font-family:var(--sans);font-size:12.5px;color:var(--ink-2)}
.sp .chips{display:flex;flex-wrap:wrap;gap:8px}
.sp .chip,.sp a.chip{display:inline-block;font-family:var(--sans);font-size:13px;color:var(--ink-2);border:1px solid var(--rule-2);border-radius:999px;padding:6px 12px;background-color:#221a12;background-image:none;text-decoration:none;box-shadow:none}
.sp .chip:hover,.sp a.chip:hover{color:var(--ink);border-color:var(--gold);text-decoration:none}
.sp .chip.on,.sp .chip[aria-current="true"]{background-color:var(--ox);color:#f6e9d4;border-color:#5c1f12}
.sp .btn,.sp a.btn,.sp button.btn{display:inline-block;font-family:var(--sans);font-size:13px;font-weight:700;line-height:1.35;background-color:var(--ox);background-image:none;color:#f6e9d4;padding:9px 16px;min-height:40px;height:auto;border:1px solid #5c1f12;border-radius:3px;text-decoration:none;box-shadow:none;--btn-color:var(--ox);--btn-bg:var(--ox);--btn-fg:#f6e9d4;--btn-border:#5c1f12;--btn-shadow:none;--btn-inset:none}
.sp .btn:hover,.sp a.btn:hover,.sp button.btn:hover{background-color:var(--ox);background-image:none;color:#f6e9d4;border-color:var(--gold);box-shadow:none;text-decoration:none}
.sp .btn:active,.sp a.btn:active,.sp button.btn:active{background-color:var(--ox);background-image:none;color:#f6e9d4;translate:none}
.sp .btn.ghost,.sp a.btn.ghost,.sp button.btn.ghost{background-color:transparent;background-image:none;border:1px solid var(--rule-2);color:var(--ink);--btn-bg:transparent;--btn-color:var(--ink);--btn-fg:var(--ink)}
.sp .btn.ghost:hover,.sp a.btn.ghost:hover{background-color:var(--leather-2);border-color:var(--gold);color:var(--gold-2)}
.sp .card{display:block;border:1px solid var(--rule);background-color:#1b1610;background-image:none;padding:16px 18px;border-radius:3px;box-shadow:none;outline:none;color:var(--ink);text-decoration:none}
.sp a.card{text-decoration:none;color:var(--ink)}
.sp a.card:hover{border-color:var(--rule-2);color:var(--ink);text-decoration:none}
.sp .card h3{font-family:var(--serif);font-size:19px;margin:0 0 4px;color:var(--ink)}
.sp .card p{color:var(--ink-2);font-size:14.5px;margin:0}
.sp .grid3{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:16px}
.sp .grid4{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px}
.sp .kv{display:flex;justify-content:space-between;gap:12px;padding:4px 0;border-bottom:1px dotted var(--rule);font-size:14.5px}
.sp .kv span:first-child{color:var(--ink-2)}
.sp .kv span:last-child{font-family:var(--mono);color:var(--ink);text-align:right;overflow-wrap:anywhere}
.sp .q-legendary{color:var(--q-legendary)}.sp .q-epic{color:var(--q-epic)}.sp .q-rare{color:var(--q-rare)}
.sp .q-uncommon{color:var(--q-uncommon)}.sp .q-common{color:var(--q-common)}.sp .q-poor{color:var(--q-poor)}

/* Filter bar */
.sp .filters{display:flex;flex-wrap:wrap;gap:10px;align-items:center;border:1px solid var(--rule);background-color:#1b1610;padding:12px 14px;border-radius:3px;margin:14px 0;min-width:0}
.sp .filters label{font-family:var(--sans);font-size:12px;text-transform:uppercase;letter-spacing:.08em;color:var(--ink-2);display:flex;flex-direction:column;gap:4px;max-width:100%;min-width:0}
.sp .filters select,.sp .filters input{font-family:var(--sans);font-size:13px;background-color:#241c14;border:1px solid var(--rule-2);color:var(--ink);padding:6px 8px;border-radius:2px;max-width:100%;min-width:0;height:auto;box-shadow:none}

/* Page-tab rail (reusable PageTabRail component) */
.sp .tabrail{flex:0 0 auto;display:flex;flex-direction:column;gap:4px;padding-top:34px;margin-right:-46px}
.sp .tab,.sp a.tab{display:block;width:auto;min-width:96px;max-width:150px;padding:11px 12px 11px 14px;font-family:var(--sans);font-size:12px;font-weight:600;line-height:1.25;color:var(--ink-2);background-color:#2a2218;background-image:none;border:1px solid var(--rule);border-left:none;border-radius:0 5px 5px 0;white-space:normal;overflow-wrap:break-word;text-decoration:none;box-shadow:none;box-sizing:border-box}
.sp .tab:hover,.sp a.tab:hover{color:var(--ink);background-color:#2a2218;text-decoration:none}
.sp .tab.on,.sp a.tab.on,.sp .tab[aria-current="page"]{background-color:var(--ox);color:#f6e9d4;border-color:#5c1f12;font-weight:700;text-decoration:none}
.sp .tab.on:hover,.sp a.tab.on:hover{background-color:var(--ox);color:#f6e9d4}
.sp .tab small{display:block;font-family:var(--mono);font-size:12px;color:inherit;opacity:.85;margin-top:2px}

/* Night dropdown computed palette (keeps legacy inline style hooks untouched) */
#nav-omni-listbox{background-color:#201a14 !important;border-color:var(--rule-2) !important;border-radius:8px !important;color:var(--ink) !important}

/* House footer */
.sp-foot{max-width:1280px;width:calc(100% - 48px);margin:18px auto 0;padding:12px 24px 26px;box-sizing:border-box;font-family:var(--sans);font-size:12px;color:var(--ink-3);text-align:left;background:transparent;border:none;display:block}
.sp-foot .sp-footline{margin:0 0 6px;font-family:var(--sans);font-size:12.5px;line-height:1.5;color:var(--ink-2)}
.sp-foot .sp-footline a{white-space:nowrap}
.sp-foot a{color:var(--ink-2);text-decoration:none;border:none}
.sp-foot a:hover{color:var(--gold-2);text-decoration:underline}
.sp-foot .sp-disclaimer{margin:10px 0 0;padding-top:10px;border-top:1px solid var(--rule);font-family:var(--sans);font-size:12px;line-height:1.5;color:var(--ink-3);max-width:88ch}
.sp-foot .footer-trust{margin-top:8px;font-family:var(--sans);font-size:12px;line-height:1.5;color:var(--ink-3)}
.sp-foot .w-full{max-width:none;width:100%;margin:0;padding:0}
.sp-foot .space-y-3 > * + *{margin-top:6px}
.sp-foot .footer-surfaces-details > .footer-flat{justify-content:flex-start;margin-top:6px}
.sp-foot .footer-flat{justify-content:flex-start;gap:4px 12px}

@media (max-width:1000px){
  .sp{flex-direction:column;width:calc(100% - 24px);margin-top:14px;padding:20px 20px 18px;border-radius:3px}
  .sp .tabrail{flex-direction:row;flex-wrap:wrap;padding-top:0;padding-bottom:12px;margin-right:0;flex:0 0 auto;width:100%}
  .sp .tab,.sp a.tab,.sp .tab.on,.sp a.tab.on{width:auto;border-radius:5px;border-left:1px solid var(--rule)}
  .sp .cols{flex-direction:column;gap:22px}
  .sp .margin{flex:1 1 auto;border-left:none;border-top:1px solid var(--rule);padding-left:0;padding-top:16px;width:100%}
  .sp .grid3,.sp .grid4{grid-template-columns:repeat(2,minmax(0,1fr))}
  .sp h1{font-size:30px}
  .sp h1.hero{font-size:38px}
  .sp-foot{width:calc(100% - 24px);padding:10px 12px 20px}
}
@media (max-width:640px){
  .sp .grid3,.sp .grid4{grid-template-columns:minmax(0,1fr)}
  .sp .stats{grid-template-columns:minmax(0,1fr)}
}
`

// HouseStyle renders the Spellbook Pages (Night) <style> block. Shell renders it
// after /static/app.css and NavChromeStyle so house rules win the cascade.
func HouseStyle() templ.Component {
	return templ.Raw("<style type=\"text/css\">\n" + houseStyleCSS + "\n</style>")
}

// chromeBuild returns the build string shown in house chrome (build metadata
// from PageMeta when set, falling back to the pinned served client build).
func chromeBuild(build string) string {
	if b := strings.TrimSpace(build); b != "" {
		return b
	}
	return "1.60.1.71619"
}
