// Package webui embeds the Vue SPA static assets (single-binary delivery, PRD section 5).
package webui

import "embed"

// Embed only the four Vite output roots. A bare `all:dist` also swallowed any
// stray dist/dist copy left by an overlay build (110 MB of stale chunks).
// `all:` on the directory patterns keeps underscore-prefixed rollup helpers.
//go:embed all:dist/assets all:dist/cmaps all:dist/vditor dist/index.html
var FS embed.FS
