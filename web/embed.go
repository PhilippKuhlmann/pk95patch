// Package web holds the web UI (vanilla JS single page app), embedded into the binary.
package web

import "embed"

// FS contains the web UI: ui is an unchanged copy of the PK95 Design package, OFL.txt the licence of
// its font, helpers.js is shared with PK95 Monitoring, everything else is ours.
//
//go:embed index.html helpers.js app.js common.js overview.js hosts.js host.js software.js activity.js proxmox.js policies.js settings.js patch.css OFL.txt ui
var FS embed.FS
