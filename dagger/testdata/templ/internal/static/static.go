// Package static embeds the built frontend and reads its Vite manifest.
package static

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built frontend rooted at dist/.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}

// Entry returns the hashed output file for a Vite entry point.
func Entry(assets fs.FS, src string) (string, error) {
	data, err := fs.ReadFile(assets, ".vite/manifest.json")
	if err != nil {
		return "", fmt.Errorf("read manifest: %w", err)
	}
	var manifest map[string]struct {
		File string `json:"file"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return "", fmt.Errorf("parse manifest: %w", err)
	}
	entry, ok := manifest[src]
	if !ok {
		return "", fmt.Errorf("no manifest entry for %s", src)
	}
	return entry.File, nil
}
