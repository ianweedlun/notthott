package static

import "embed"

// FS holds the self-hosted static assets (app.css, htmx.min.js, model-viewer.js,
// vendor/*) served at /static/.
//
//go:embed app.css favicon.svg htmx.min.js model-viewer.js talents.js vendor zonemap.js
var FS embed.FS
