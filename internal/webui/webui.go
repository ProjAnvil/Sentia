// Package webui embeds the Vue SPA static assets (single-binary delivery, PRD section 5).
package webui

import "embed"

//go:embed all:dist
var FS embed.FS
