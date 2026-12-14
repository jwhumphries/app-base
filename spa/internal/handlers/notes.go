package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"
)

const maxNoteLength = 1000

type createNoteRequest struct {
	Body string `json:"body"`
}

// Notes lists every note, newest first.
func (a *API) Notes(c *echo.Context) error {
	notes, err := a.Repo.ListNotes(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, notes)
}

// CreateNote stores a note from a {"body": "..."} request.
func (a *API) CreateNote(c *echo.Context) error {
	var req createNoteRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	body := strings.TrimSpace(req.Body)
	if body == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "body is required")
	}
	if len([]rune(body)) > maxNoteLength {
		return echo.NewHTTPError(http.StatusBadRequest, "body is longer than 1000 characters")
	}
	note, err := a.Repo.CreateNote(c.Request().Context(), body)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, note)
}

// DeleteNote removes a note by ID.
func (a *API) DeleteNote(c *echo.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 0)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid note id")
	}
	if err := a.Repo.DeleteNote(c.Request().Context(), uint(id)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
