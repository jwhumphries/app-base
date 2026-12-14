package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/app-base/templ/internal/views"
	"github.com/jwhumphries/app-base/templ/internal/views/components"
)

const maxNoteLength = 1000

func validateNote(body string) string {
	switch {
	case body == "":
		return "Write something first."
	case len([]rune(body)) > maxNoteLength:
		return "Keep it under 1000 characters."
	default:
		return ""
	}
}

func notesMeta() views.Meta {
	return views.Meta{Title: "Notes", Description: "Short notes, newest first."}
}

// Notes renders the notes page, or the note list for htmx.
func (a *App) Notes(c *echo.Context) error {
	notes, err := a.Repo.ListNotes(c.Request().Context())
	if err != nil {
		return err
	}
	vm := views.NotesVM{Page: a.page(c, notesMeta(), views.NavNotes), Notes: notes}
	return Render(c, http.StatusOK, views.NotesPage(vm), views.NoteList(notes))
}

// CreateNote stores a note from the form. An invalid body re-renders the
// form at 422.
func (a *App) CreateNote(c *echo.Context) error {
	ctx := c.Request().Context()
	raw := c.FormValue("body")
	body := strings.TrimSpace(raw)
	if msg := validateNote(body); msg != "" {
		notes, err := a.Repo.ListNotes(ctx)
		if err != nil {
			return err
		}
		form := views.NoteFormProps{Body: raw, Error: msg}
		vm := views.NotesVM{Page: a.page(c, notesMeta(), views.NavNotes), Notes: notes, Form: form}
		return Render(c, http.StatusUnprocessableEntity, views.NotesPage(vm), views.NoteForm(form))
	}
	if _, err := a.Repo.CreateNote(ctx, body); err != nil {
		return err
	}
	a.notify(c, components.Toast{Level: components.LevelSuccess, Message: "Note added."})
	if !IsHTMX(c) {
		return Redirect(c, "/notes")
	}
	Trigger(c, views.NotesChanged, nil)
	return Fragment(c, http.StatusOK, views.NoteForm(views.NoteFormProps{}))
}

// DeleteNote removes a note and swaps in the updated list.
func (a *App) DeleteNote(c *echo.Context) error {
	ctx := c.Request().Context()
	id, err := strconv.ParseUint(c.Param("id"), 10, 0)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid note id")
	}
	if err := a.Repo.DeleteNote(ctx, uint(id)); err != nil {
		return err
	}
	a.notify(c, components.Toast{Level: components.LevelSuccess, Message: "Note deleted."})
	if !IsHTMX(c) {
		return Redirect(c, "/notes")
	}
	notes, err := a.Repo.ListNotes(ctx)
	if err != nil {
		return err
	}
	return Fragment(c, http.StatusOK, views.NoteList(notes))
}

type createNoteRequest struct {
	Body string `json:"body"`
}

// APICreateNote stores a note from a {"body": "..."} request (islands).
func (a *App) APICreateNote(c *echo.Context) error {
	var req createNoteRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	body := strings.TrimSpace(req.Body)
	if msg := validateNote(body); msg != "" {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, msg)
	}
	note, err := a.Repo.CreateNote(c.Request().Context(), body)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, note)
}
