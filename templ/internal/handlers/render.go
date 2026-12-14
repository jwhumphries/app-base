package handlers

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/app-base/templ/internal/views/components"
)

const (
	flashCookie = "flash"
	triggerKey  = "hxTrigger"
)

// IsHTMX reports whether htmx sent the request and wants a fragment.
func IsHTMX(c *echo.Context) bool {
	h := c.Request().Header
	return h.Get("HX-Request") == "true" && h.Get("HX-Boosted") != "true"
}

// Render serves page, or fragment to htmx, from the same URL.
func Render(c *echo.Context, status int, page, fragment templ.Component) error {
	c.Response().Header().Add(echo.HeaderVary, "HX-Request")
	if IsHTMX(c) {
		return Fragment(c, status, fragment)
	}
	return Fragment(c, status, page)
}

// Fragment renders cmp into a buffer, then writes the status and body, so
// a render error becomes a clean 500 instead of a truncated page.
func Fragment(c *echo.Context, status int, cmp templ.Component) error {
	var buf bytes.Buffer
	if err := cmp.Render(c.Request().Context(), &buf); err != nil {
		return fmt.Errorf("render: %w", err)
	}
	return c.HTMLBlob(status, buf.Bytes())
}

// Redirect ends a successful mutation: HX-Location for htmx, else 303.
func Redirect(c *echo.Context, url string) error {
	if IsHTMX(c) {
		c.Response().Header().Set("HX-Location", url)
		return c.NoContent(http.StatusOK)
	}
	return c.Redirect(http.StatusSeeOther, url)
}

// Trigger adds an event to the response's HX-Trigger header. htmx
// dispatches it on the requesting element, and it bubbles to body.
func Trigger(c *echo.Context, event string, detail any) {
	events, _ := c.Get(triggerKey).(map[string]any)
	if events == nil {
		events = map[string]any{}
		c.Set(triggerKey, events)
	}
	events[event] = detail
	if b, err := json.Marshal(events); err == nil {
		c.Response().Header().Set("HX-Trigger", string(b))
	}
}

// notify puts a toast on the one toast channel: an HX-Trigger event for
// htmx, or a flash cookie that the next full page renders.
func (a *App) notify(c *echo.Context, t components.Toast) {
	if IsHTMX(c) {
		Trigger(c, "toast", t)
		return
	}
	b, err := json.Marshal(t)
	if err != nil {
		return
	}
	c.SetCookie(a.cookie(base64.RawURLEncoding.EncodeToString(b), 60))
}

func (a *App) popFlash(c *echo.Context) *components.Toast {
	ck, err := c.Cookie(flashCookie)
	if err != nil {
		return nil
	}
	c.SetCookie(a.cookie("", -1))
	b, err := base64.RawURLEncoding.DecodeString(ck.Value)
	if err != nil {
		return nil
	}
	var t components.Toast
	if err := json.Unmarshal(b, &t); err != nil || t.Message == "" {
		return nil
	}
	return &t
}

func (a *App) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure follows secure_cookies; dev serves plain http.
		Name:     flashCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}
