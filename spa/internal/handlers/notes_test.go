package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/app-base/spa/internal/model"
	"github.com/jwhumphries/app-base/spa/internal/repository"
)

func newNotesAPI(t *testing.T) (*echo.Echo, *API) {
	t.Helper()
	repo, err := repository.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	api := &API{Repo: repo}
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(slog.New(slog.DiscardHandler))
	e.GET("/api/notes", api.Notes)
	e.POST("/api/notes", api.CreateNote)
	e.DELETE("/api/notes/:id", api.DeleteNote)
	return e, api
}

func serve(e *echo.Echo, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestCreateNote(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "stores trimmed body", body: `{"body":"  buy milk  "}`, wantStatus: http.StatusCreated, wantBody: `"body":"buy milk"`},
		{name: "empty body", body: `{"body":"   "}`, wantStatus: http.StatusBadRequest, wantBody: `{"message":"body is required"}`},
		{name: "too long", body: `{"body":"` + strings.Repeat("x", 1001) + `"}`, wantStatus: http.StatusBadRequest, wantBody: "longer than 1000"},
		{name: "malformed JSON", body: `{"body":`, wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid request body"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := newNotesAPI(t)

			rec := serve(e, http.MethodPost, "/api/notes", tt.body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("body = %s, want it to contain %s", rec.Body, tt.wantBody)
			}
		})
	}
}

func TestNotesListsNewestFirst(t *testing.T) {
	e, api := newNotesAPI(t)
	for _, body := range []string{"first", "second"} {
		if _, err := api.Repo.CreateNote(t.Context(), body); err != nil {
			t.Fatalf("CreateNote: %v", err)
		}
	}

	rec := serve(e, http.MethodGet, "/api/notes", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var notes []model.Note
	if err := json.Unmarshal(rec.Body.Bytes(), &notes); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(notes) != 2 || notes[0].Body != "second" {
		t.Fatalf("notes = %+v, want second first", notes)
	}
}

func TestNotesEmptyListIsJSONArray(t *testing.T) {
	e, _ := newNotesAPI(t)

	rec := serve(e, http.MethodGet, "/api/notes", "")

	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("body = %s, want []", got)
	}
}

func TestDeleteNote(t *testing.T) {
	e, api := newNotesAPI(t)
	note, err := api.Repo.CreateNote(t.Context(), "gone soon")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	path := "/api/notes/" + strconv.FormatUint(uint64(note.ID), 10)

	if rec := serve(e, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("first delete status = %d, want 204", rec.Code)
	}

	rec := serve(e, http.MethodDelete, path, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want 404", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"message":"not found"}` {
		t.Fatalf("body = %s, want the not-found JSON", got)
	}
}

func TestDeleteNoteRejectsBadID(t *testing.T) {
	e, _ := newNotesAPI(t)

	if rec := serve(e, http.MethodDelete, "/api/notes/abc", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
