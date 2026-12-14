package handlers

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/app-base/templ/internal/repository"
)

func newTestApp(t *testing.T) (*echo.Echo, *App) {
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
	app := &App{Repo: repo}
	e := echo.New()
	e.HTTPErrorHandler = app.ErrorHandler(slog.New(slog.DiscardHandler))
	e.GET("/notes", app.Notes)
	e.POST("/notes", app.CreateNote)
	e.DELETE("/notes/:id", app.DeleteNote)
	e.POST("/api/notes", app.APICreateNote)
	return e, app
}

type request struct {
	method, path string
	form         url.Values
	json         string
	htmx         bool
	cookies      []*http.Cookie
}

func serve(e *echo.Echo, r request) *httptest.ResponseRecorder {
	var body string
	req := httptest.NewRequest(r.method, r.path, nil)
	switch {
	case r.form != nil:
		body = r.form.Encode()
		req = httptest.NewRequest(r.method, r.path, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	case r.json != "":
		req = httptest.NewRequest(r.method, r.path, strings.NewReader(r.json))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	if r.htmx {
		req.Header.Set("HX-Request", "true")
	}
	for _, c := range r.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func mustContain(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Fatalf("body does not contain %q:\n%s", want, body)
		}
	}
}

func mustNotContain(t *testing.T, body string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(body, u) {
			t.Fatalf("body contains %q:\n%s", u, body)
		}
	}
}

func TestNotesFullPageOrFragment(t *testing.T) {
	e, app := newTestApp(t)
	if _, err := app.Repo.CreateNote(t.Context(), "buy milk"); err != nil {
		t.Fatal(err)
	}

	page := serve(e, request{method: http.MethodGet, path: "/notes"})
	frag := serve(e, request{method: http.MethodGet, path: "/notes", htmx: true})

	if page.Code != http.StatusOK || frag.Code != http.StatusOK {
		t.Fatalf("status page=%d fragment=%d, want 200", page.Code, frag.Code)
	}
	mustContain(t, page.Body.String(), "<!doctype html>", "<title>Notes · Blank Slate</title>", `id="note-form"`, `id="notes"`, "buy milk")
	mustContain(t, frag.Body.String(), `<section id="notes"`, "buy milk", "1 note")
	mustNotContain(t, frag.Body.String(), "<html", `id="note-form"`)
	if got := frag.Header().Get(echo.HeaderVary); got != "HX-Request" {
		t.Fatalf("Vary = %q, want HX-Request", got)
	}
}

func TestCreateNoteInvalid(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		htmx    bool
		want    []string
		notWant []string
	}{
		{name: "htmx empty", body: "   ", htmx: true, want: []string{`id="note-form"`, "Write something first.", `aria-invalid="true"`}, notWant: []string{"<html"}},
		{name: "htmx too long", body: strings.Repeat("x", 1001), htmx: true, want: []string{"Keep it under 1000 characters."}},
		{name: "plain form", body: "", want: []string{"<!doctype html>", "Write something first.", `id="notes"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, app := newTestApp(t)

			rec := serve(e, request{method: http.MethodPost, path: "/notes", form: url.Values{"body": {tt.body}}, htmx: tt.htmx})

			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", rec.Code)
			}
			mustContain(t, rec.Body.String(), tt.want...)
			mustNotContain(t, rec.Body.String(), tt.notWant...)
			if notes, _ := app.Repo.ListNotes(t.Context()); len(notes) != 0 {
				t.Fatalf("stored %d notes, want none", len(notes))
			}
		})
	}
}

func TestCreateNoteHTMX(t *testing.T) {
	e, app := newTestApp(t)

	rec := serve(e, request{method: http.MethodPost, path: "/notes", form: url.Values{"body": {"  water plants "}}, htmx: true})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	mustContain(t, rec.Body.String(), `id="note-form"`)
	mustNotContain(t, rec.Body.String(), "water plants")
	trigger := rec.Header().Get("HX-Trigger")
	mustContain(t, trigger, `"notes-changed":null`, `"toast":{"level":"success","message":"Note added."}`)
	notes, err := app.Repo.ListNotes(t.Context())
	if err != nil || len(notes) != 1 || notes[0].Body != "water plants" {
		t.Fatalf("notes = %+v (err %v), want the trimmed note", notes, err)
	}
}

func TestCreateNotePlainRedirectsWithFlash(t *testing.T) {
	e, _ := newTestApp(t)

	rec := serve(e, request{method: http.MethodPost, path: "/notes", form: url.Values{"body": {"call mum"}}})

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/notes" {
		t.Fatalf("create = %d Location %q, want 303 /notes", rec.Code, rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != flashCookie || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookies = %+v, want one HttpOnly SameSite=Lax flash cookie", cookies)
	}

	next := serve(e, request{method: http.MethodGet, path: "/notes", cookies: cookies})

	mustContain(t, next.Body.String(), "Note added.", "call mum")
	cleared := next.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != flashCookie || cleared[0].MaxAge >= 0 {
		t.Fatalf("cookies after the flash = %+v, want it cleared", cleared)
	}
}

func TestFragmentKeepsTheFlash(t *testing.T) {
	e, _ := newTestApp(t)
	rec := serve(e, request{method: http.MethodPost, path: "/notes", form: url.Values{"body": {"x"}}})

	frag := serve(e, request{method: http.MethodGet, path: "/notes", htmx: true, cookies: rec.Result().Cookies()})

	mustNotContain(t, frag.Body.String(), "Note added.")
	if len(frag.Result().Cookies()) != 0 {
		t.Fatal("an htmx fragment consumed the flash")
	}
}

func TestDeleteNote(t *testing.T) {
	e, app := newTestApp(t)
	keep, err := app.Repo.CreateNote(t.Context(), "keep me")
	if err != nil {
		t.Fatal(err)
	}
	gone, err := app.Repo.CreateNote(t.Context(), "gone soon")
	if err != nil {
		t.Fatal(err)
	}
	path := "/notes/" + strconv.FormatUint(uint64(gone.ID), 10)

	rec := serve(e, request{method: http.MethodDelete, path: path, htmx: true})

	if rec.Code != http.StatusOK {
		t.Fatalf("delete = %d, want 200", rec.Code)
	}
	mustContain(t, rec.Body.String(), `<section id="notes"`, keep.Body)
	mustNotContain(t, rec.Body.String(), gone.Body)
	mustContain(t, rec.Header().Get("HX-Trigger"), "Note deleted.")

	rec = serve(e, request{method: http.MethodDelete, path: path, htmx: true})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second delete = %d, want 404", rec.Code)
	}
	if rec.Header().Get("HX-Retarget") != "#toasts" || rec.Header().Get("HX-Reswap") != "beforeend" {
		t.Fatalf("headers = %v, want the alert retargeted to #toasts", rec.Header())
	}
	mustContain(t, rec.Body.String(), `role="alert"`, "alert-error", "not found")
	mustNotContain(t, rec.Body.String(), "<html")
}

func TestDeleteNotePlainRedirects(t *testing.T) {
	e, app := newTestApp(t)
	note, err := app.Repo.CreateNote(t.Context(), "x")
	if err != nil {
		t.Fatal(err)
	}

	rec := serve(e, request{method: http.MethodDelete, path: "/notes/" + strconv.FormatUint(uint64(note.ID), 10)})

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d, want 303", rec.Code)
	}
}

func TestDeleteNoteRejectsBadID(t *testing.T) {
	e, _ := newTestApp(t)

	rec := serve(e, request{method: http.MethodDelete, path: "/notes/abc"})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	mustContain(t, rec.Body.String(), "<!doctype html>", "Bad Request", "invalid note id")
}

func TestAPICreateNote(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "stores trimmed body", body: `{"body":"  buy milk  "}`, wantStatus: http.StatusCreated, wantBody: `"body":"buy milk"`},
		{name: "empty body", body: `{"body":"   "}`, wantStatus: http.StatusUnprocessableEntity, wantBody: `{"message":"Write something first."}`},
		{name: "malformed JSON", body: `{"body":`, wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid request body"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := newTestApp(t)

			rec := serve(e, request{method: http.MethodPost, path: "/api/notes", json: tt.body})

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			mustContain(t, rec.Body.String(), tt.wantBody)
		})
	}
}
