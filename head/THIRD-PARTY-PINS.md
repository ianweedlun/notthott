# Third-party frontend & routing pins (head/)

All runtime assets are self-hosted from `head/static/` (zero runtime CDN, zero Node at runtime).
Build-time CSS generation uses the pinned Tailwind standalone CLI (not committed to git).

| Asset / Package | Version | License | SHA-256 / Pin | Location / Usage |
|---|---|---|---|---|
| `tailwindcss-linux-x64` | v4.3.5 | MIT | `e47695cee3f0d90623a91f3939b08bdee610eb5ad99340adff9d4145b284d6cc` | Build-time CLI via `$TAILWIND_BIN` (default `/home/ian/notthott-data/third-party-pins/tailwindcss-4.3.5/tailwindcss-linux-x64`); compiles `head/assets/app.css` → `head/static/app.css` |
| `daisyui` | 5.8.3 | MIT | tarball `cd3c574e09feedf221b1d479c390f516ca69e2497ef54c7d345e0f38c9607399` | Vendored prebuilt CSS (`base/*.css`, `theme/{light,dark}.css`, `components/*.css`) in `head/assets/daisyui/` |
| `htmx.org` (`htmx.min.js`) | 2.0.11 | 0BSD | `d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717` | Vendored at `head/static/htmx.min.js`, served at `/static/htmx.min.js` |
| `github.com/go-chi/chi/v5` | v5.5.0 | MIT | `head/go.mod` / `head/go.sum` | HTTP router + middleware in `head/internal/platform/router.go` |
