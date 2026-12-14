// Package static embeds the built frontend.
package static

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the Vite build rooted at dist/.
func Dist() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
