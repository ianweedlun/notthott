package static

import "embed"

// FS holds the self-hosted static assets (app.css, htmx.min.js) served at /static/.
//
//go:embed app.css htmx.min.js
var FS embed.FS
