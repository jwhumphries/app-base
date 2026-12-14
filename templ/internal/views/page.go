package views

import (
	"github.com/a-h/templ"

	"github.com/jwhumphries/app-base/templ/internal/views/components"
)

const appTitle = "Blank Slate"

// Meta is the head of a page.
type Meta struct {
	Title       string
	Description string
	Canonical   string
	NoIndex     bool
}

// FullTitle is the <title>: the page title, then the app name.
func (m Meta) FullTitle() string {
	if m.Title == "" {
		return appTitle
	}
	return m.Title + " · " + appTitle
}

// Nav names the active navigation item.
type Nav string

// Navigation items.
const (
	NavNone  Nav = ""
	NavNotes Nav = "notes"
)

// Page is the request-wide data every page view model embeds.
type Page struct {
	Meta  Meta
	Nav   Nav
	Flash *components.Toast
	// Assets renders the script and stylesheet tags (internal/static); nil
	// renders none, which is what render tests want.
	Assets templ.Component
}
