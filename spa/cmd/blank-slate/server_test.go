package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
	"github.com/spf13/afero"

	"github.com/jwhumphries/app-base/spa/internal/config"
	"github.com/jwhumphries/app-base/spa/internal/handlers"
	"github.com/jwhumphries/app-base/spa/internal/repository"
)

type testApp struct {
	e    *echo.Echo
	repo *repository.Repo
	logs *bytes.Buffer
}

func newTestApp(t *testing.T) testApp {
	t.Helper()
	repo, err := repository.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	dist := fstest.MapFS{"index.html": {Data: []byte("<html>app shell</html>")}}
	e, err := newServer(logger, config.Config{Addr: ":0", LogLevel: "info", DBPath: ":memory:"}, &handlers.API{Repo: repo}, dist)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	return testApp{e: e, repo: repo, logs: logs}
}

// do sends a request with the fetch metadata a same-origin browser sends.
func (a testApp) do(method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if body != "" {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	a.e.ServeHTTP(rec, req)
	return rec
}

func TestHealthz(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodGet, "/healthz", "", nil)

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("healthz = %d %s, want 200 {\"status\":\"ok\"}", rec.Code, rec.Body)
	}
	if got := rec.Header().Get(echo.HeaderXContentTypeOptions); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if strings.Contains(app.logs.String(), "/healthz") {
		t.Fatalf("healthz was request-logged: %s", app.logs)
	}
}

func TestUnknownAPIPathIsJSON404(t *testing.T) {
	app := newTestApp(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := app.do(method, "/api/nope", "", nil)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s /api/nope status = %d, want 404", method, rec.Code)
		}
		if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationJSON) {
			t.Fatalf("%s /api/nope Content-Type = %q, want JSON", method, ct)
		}
	}
}

func TestSPAFallbackServesIndex(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodGet, "/notes/42", "", nil)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "app shell") {
		t.Fatalf("GET /notes/42 = %d %s, want index.html", rec.Code, rec.Body)
	}
}

func TestNotesThroughMiddleware(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodPost, "/api/notes", `{"body":"hello"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	rec = app.do(http.MethodGet, "/api/notes", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"body":"hello"`) {
		t.Fatalf("list = %d %s, want the new note", rec.Code, rec.Body)
	}
	if !strings.Contains(app.logs.String(), `"msg":"request","method":"POST","path":"/api/notes","status":201`) {
		t.Fatalf("request log missing the create: %s", app.logs)
	}
}

func TestCSRFRejectsCrossSite(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodPost, "/api/notes", `{"body":"x"}`, map[string]string{"Sec-Fetch-Site": "cross-site"})

	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST = %d, want 403", rec.Code)
	}
}

func TestBodyLimit(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodPost, "/api/notes", `{"body":"`+strings.Repeat("x", maxBodyBytes)+`"}`, nil)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized POST = %d, want 413", rec.Code)
	}
}

func TestServerErrorIsLoggedWithCause(t *testing.T) {
	app := newTestApp(t)
	if err := app.repo.Close(); err != nil {
		t.Fatal(err)
	}

	rec := app.do(http.MethodGet, "/api/notes", "", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"message":"Internal Server Error"}` {
		t.Fatalf("body = %s, want a generic message", got)
	}
	logs := app.logs.String()
	if !strings.Contains(logs, `"msg":"request failed"`) || !strings.Contains(logs, "list notes") {
		t.Fatalf("5xx not logged with its cause: %s", logs)
	}
}

func TestVersionFlag(t *testing.T) {
	cmd := newRootCmd(afero.NewMemMapFs())
	out := &bytes.Buffer{}
	cmd.SetOut(out)
	cmd.SetArgs([]string{"--version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("--version: %v", err)
	}
	if got := out.String(); got != "blank-slate version dev\n" {
		t.Fatalf("--version printed %q", got)
	}
}
