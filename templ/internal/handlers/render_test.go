package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"
)

func TestFragmentRenderErrorIsNotWritten(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
	broken := templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, _ = io.WriteString(w, "<p>half a page")
		return errors.New("boom")
	})

	err := Fragment(c, http.StatusOK, broken)

	if err == nil {
		t.Fatal("Fragment returned nil for a failed render")
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("wrote %q before the render finished", rec.Body)
	}
}

func TestRedirect(t *testing.T) {
	tests := []struct {
		name         string
		htmx         bool
		wantStatus   int
		wantHeader   string
		wantLocation string
	}{
		{name: "plain is 303", wantStatus: http.StatusSeeOther, wantHeader: "Location", wantLocation: "/notes"},
		{name: "htmx is HX-Location", htmx: true, wantStatus: http.StatusOK, wantHeader: "HX-Location", wantLocation: "/notes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/notes", nil)
			if tt.htmx {
				req.Header.Set("HX-Request", "true")
			}
			rec := httptest.NewRecorder()

			if err := Redirect(echo.New().NewContext(req, rec), "/notes"); err != nil {
				t.Fatal(err)
			}

			if rec.Code != tt.wantStatus || rec.Header().Get(tt.wantHeader) != tt.wantLocation {
				t.Fatalf("got %d %s=%q, want %d %q", rec.Code, tt.wantHeader, rec.Header().Get(tt.wantHeader), tt.wantStatus, tt.wantLocation)
			}
		})
	}
}

func TestTriggerMergesEvents(t *testing.T) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)

	Trigger(c, "a-changed", nil)
	Trigger(c, "toast", map[string]string{"message": "hi"})

	if got := rec.Header().Get("HX-Trigger"); got != `{"a-changed":null,"toast":{"message":"hi"}}` {
		t.Fatalf("HX-Trigger = %s", got)
	}
}

func TestIsHTMXIgnoresBoosted(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Boosted", "true")

	if IsHTMX(echo.New().NewContext(req, httptest.NewRecorder())) {
		t.Fatal("a boosted request wants a full page")
	}
}
