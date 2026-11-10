// Package webui 内嵌 Vue SPA 静态资源（单二进制交付，PRD 第 5 节）。
package webui

import "embed"

//go:embed all:dist
var FS embed.FS
