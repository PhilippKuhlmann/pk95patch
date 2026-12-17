// Package web holds the web UI (vanilla JS single page app), embedded into the binary.
package web

import "embed"

// FS contains index.html, app.js, style.css, theme.js, the logo, the fonts and the drawings of the login page.
//
//go:embed index.html app.js style.css theme.js logo.svg fonts plans
var FS embed.FS
