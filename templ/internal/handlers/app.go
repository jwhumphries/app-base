// Package handlers holds the HTTP handlers, the render helpers and the
// central error handler.
package handlers

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/app-base/templ/internal/repository"
	"github.com/jwhumphries/app-base/templ/internal/views"
)

// App holds the dependencies shared by the handlers. Build it as a literal.
type App struct {
	Repo *repository.Repo
	// Assets renders the frontend's head tags (static.Tags).
	Assets        templ.Component
	SecureCookies bool
}

// Healthz reports liveness only; it does not touch the database.
func Healthz(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// Home sends the browser to the notes.
func Home(c *echo.Context) error {
	return c.Redirect(http.StatusSeeOther, "/notes")
}

// page builds the request-wide part of a view model. A full page takes the
// pending flash; an htmx fragment leaves it for the next page.
func (a *App) page(c *echo.Context, meta views.Meta, nav views.Nav) views.Page {
	p := views.Page{Meta: meta, Nav: nav, Assets: a.Assets}
	if !IsHTMX(c) {
		p.Flash = a.popFlash(c)
	}
	return p
}
