package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
	"github.com/spf13/afero"

	"github.com/jwhumphries/app-base/templ/internal/config"
	"github.com/jwhumphries/app-base/templ/internal/handlers"
	"github.com/jwhumphries/app-base/templ/internal/repository"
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
	dist := fstest.MapFS{"assets/main-AB.js": {Data: []byte("console.log(1)")}}
	app := &handlers.App{Repo: repo}
	e, err := newServer(logger, config.Config{Addr: ":0", LogLevel: "info", DBPath: ":memory:"}, app, dist)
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
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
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

func TestHomeRedirectsToNotes(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodGet, "/", "", nil)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/notes" {
		t.Fatalf("GET / = %d Location %q, want 303 /notes", rec.Code, rec.Header().Get("Location"))
	}
}

func TestHashedAssetsAreImmutable(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodGet, "/static/assets/main-AB.js", "", nil)

	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("asset = %d %q, want 200 and the file", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q, want immutable", got)
	}
}

func TestPagesAndAssetsAnswerHead(t *testing.T) {
	app := newTestApp(t)

	for _, path := range []string{"/notes", "/static/assets/main-AB.js"} {
		if rec := app.do(http.MethodHead, path, "", nil); rec.Code != http.StatusOK {
			t.Fatalf("HEAD %s = %d, want 200", path, rec.Code)
		}
	}
}

func TestUnknownPathIsNotFoundPage(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodGet, "/no/such/page", "", nil)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "<!doctype html>") || !strings.Contains(body, "Page not found") {
		t.Fatalf("body = %s, want the not-found page", body)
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

func TestNotesThroughMiddleware(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodPost, "/notes", url.Values{"body": {"hello"}}.Encode(), map[string]string{"HX-Request": "true"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("HX-Trigger"), "notes-changed") {
		t.Fatalf("create = %d HX-Trigger %q, want 200 and notes-changed", rec.Code, rec.Header().Get("HX-Trigger"))
	}
	rec = app.do(http.MethodGet, "/notes", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ">hello</p>") {
		t.Fatalf("list = %d %s, want the new note", rec.Code, rec.Body)
	}
	if !strings.Contains(app.logs.String(), `"msg":"request","method":"POST","path":"/notes","status":200`) {
		t.Fatalf("request log missing the create: %s", app.logs)
	}
}

func TestCSRFRejectsCrossSite(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodPost, "/notes", "body=x", map[string]string{"Sec-Fetch-Site": "cross-site"})

	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<!doctype html>") {
		t.Fatalf("body = %s, want the HTML error page", rec.Body)
	}
}

func TestBodyLimit(t *testing.T) {
	app := newTestApp(t)

	rec := app.do(http.MethodPost, "/notes", "body="+strings.Repeat("x", maxBodyBytes), nil)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized POST = %d, want 413", rec.Code)
	}
}

func TestServerErrorIsLoggedWithCause(t *testing.T) {
	app := newTestApp(t)
	if err := app.repo.Close(); err != nil {
		t.Fatal(err)
	}

	rec := app.do(http.MethodGet, "/notes", "", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "Internal Server Error") || strings.Contains(body, "list notes") {
		t.Fatalf("body = %s, want a generic error page without the cause", body)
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
