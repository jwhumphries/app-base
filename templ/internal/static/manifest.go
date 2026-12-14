package static

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"slices"
	"strings"

	"github.com/a-h/templ"
)

// Chunk is one entry of Vite's .vite/manifest.json.
type Chunk struct {
	File    string   `json:"file"`
	Src     string   `json:"src"`
	IsEntry bool     `json:"isEntry"`
	CSS     []string `json:"css"`
	Imports []string `json:"imports"`
}

// Manifest maps a source path, such as src/main.ts, to its build output.
type Manifest map[string]Chunk

// ReadManifest reads .vite/manifest.json from a Vite build.
func ReadManifest(fsys fs.FS) (Manifest, error) {
	b, err := fs.ReadFile(fsys, ".vite/manifest.json")
	if err != nil {
		return nil, fmt.Errorf("read vite manifest (run task generate before go build): %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("parse vite manifest: %w", err)
	}
	return m, nil
}

// Tags returns the HTML that loads the entries: stylesheets, then
// modulepreloads for their static imports, then the entry scripts. Dynamic
// imports (island chunks) are left to the browser.
func (m Manifest) Tags(entries ...string) (string, error) {
	var css, preload, scripts []string
	seen := map[string]bool{}
	var walk func(key string, entry bool) error
	walk = func(key string, entry bool) error {
		if seen[key] {
			return nil
		}
		seen[key] = true
		c, ok := m[key]
		if !ok {
			return fmt.Errorf("vite manifest has no entry %q", key)
		}
		for _, f := range c.CSS {
			css = appendOnce(css, f)
		}
		for _, imp := range c.Imports {
			if err := walk(imp, false); err != nil {
				return err
			}
		}
		switch {
		case strings.HasSuffix(c.File, ".css"):
			css = appendOnce(css, c.File)
		case entry:
			scripts = append(scripts, c.File)
		default:
			preload = appendOnce(preload, c.File)
		}
		return nil
	}
	for _, e := range entries {
		if err := walk(e, true); err != nil {
			return "", err
		}
	}
	var sb strings.Builder
	for _, f := range css {
		fmt.Fprintf(&sb, `<link rel="stylesheet" href="%s">`, attr(Base+f))
	}
	for _, f := range preload {
		fmt.Fprintf(&sb, `<link rel="modulepreload" href="%s">`, attr(Base+f))
	}
	for _, f := range scripts {
		fmt.Fprintf(&sb, `<script type="module" src="%s"></script>`, attr(Base+f))
	}
	return sb.String(), nil
}

// DevTags returns the HTML that loads the entries from the Vite dev server,
// which fronts the app on the same origin.
func DevTags(entries ...string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<script type="module" src="%s"></script>`, attr(Base+"@vite/client"))
	for _, e := range entries {
		if strings.HasSuffix(e, ".css") {
			fmt.Fprintf(&sb, `<link rel="stylesheet" href="%s">`, attr(Base+e))
		} else {
			fmt.Fprintf(&sb, `<script type="module" src="%s"></script>`, attr(Base+e))
		}
	}
	return sb.String()
}

// rawHTML is a component that writes trusted, prebuilt tags.
func rawHTML(s string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	})
}

func attr(s string) string {
	return html.EscapeString(s)
}

func appendOnce(s []string, v string) []string {
	if slices.Contains(s, v) {
		return s
	}
	return append(s, v)
}
