// Package static embeds the site's static assets (favicons).
package static

import "embed"

//go:embed favicon.svg favicon.ico apple-touch-icon.png
var FS embed.FS
