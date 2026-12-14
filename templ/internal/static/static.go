// Package static embeds the Vite build and renders the tags that load it:
// hashed files from the manifest in release builds, the Vite dev server
// under the dev build tag.
package static

import (
	"embed"
	"io/fs"
	"net/http"
)

// Base is the URL prefix of every asset (vite.config.ts `base`).
const Base = "/static/"

//go:embed all:dist
var dist embed.FS

// Entries are the Vite inputs every page loads (vite.config.ts `input`).
func Entries() []string {
	return []string{"src/app.css", "src/main.ts"}
}

// Dist returns the Vite build rooted at dist/.
func Dist() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}

// AssetHandler serves the hashed files under dist/assets with immutable
// caching. Mount it at Base + "assets/*".
func AssetHandler(fsys fs.FS) (http.Handler, error) {
	assets, err := fs.Sub(fsys, "assets")
	if err != nil {
		return nil, err
	}
	files := http.StripPrefix(Base+"assets/", http.FileServerFS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		files.ServeHTTP(w, r)
	}), nil
}
