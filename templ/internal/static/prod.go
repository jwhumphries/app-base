//go:build !dev

package static

import (
	"context"
	"log/slog"

	"github.com/a-h/templ"
)

// Dev reports whether this is a dev build.
const Dev = false

// Tags reads the embedded manifest once and returns the tags for the
// entries. It fails when the binary was built without the frontend, so
// call it at startup rather than on the first request.
func Tags(entries ...string) (templ.Component, error) {
	fsys, err := Dist()
	if err != nil {
		return nil, err
	}
	m, err := ReadManifest(fsys)
	if err != nil {
		return nil, err
	}
	tags, err := m.Tags(entries...)
	if err != nil {
		return nil, err
	}
	return rawHTML(tags), nil
}

// Check reports whether the embedded build has every entry.
func Check(entries ...string) error {
	_, err := Tags(entries...)
	return err
}

// Ready is a no-op outside dev builds.
func Ready(context.Context, *slog.Logger, string) {}
