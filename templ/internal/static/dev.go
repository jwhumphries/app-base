//go:build dev

package static

import (
	"context"
	"log/slog"

	"github.com/a-h/templ"
)

// Dev reports whether this is a dev build.
const Dev = true

// Tags points the page at the Vite dev server.
func Tags(entries ...string) (templ.Component, error) {
	return rawHTML(DevTags(entries...)), nil
}

// Check has nothing to check in dev: Vite serves the sources.
func Check(...string) error { return nil }

// Ready asks Vite to reload the browser now that the rebuilt server is up.
func Ready(ctx context.Context, logger *slog.Logger, url string) {
	if url == "" {
		return
	}
	go func() {
		if err := NotifyReload(ctx, url); err != nil {
			logger.Warn("vite reload ping failed", "error", err)
		}
	}()
}
