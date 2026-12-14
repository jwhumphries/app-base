package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/app-base/templ/internal/repository"
	"github.com/jwhumphries/app-base/templ/internal/views"
	"github.com/jwhumphries/app-base/templ/internal/views/components"
)

// ErrorHandler maps errors to responses and logs every 5xx with its cause:
// JSON under /api, an alert in the toast container for htmx, and an HTML
// error page otherwise.
func (a *App) ErrorHandler(logger *slog.Logger) echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
			return
		}
		code, message := status(err)
		req := c.Request()
		if code >= http.StatusInternalServerError {
			logger.Error("request failed",
				"error", err,
				"status", code,
				"method", req.Method,
				"path", req.URL.Path,
				"requestId", c.Response().Header().Get(echo.HeaderXRequestID),
			)
		}
		var sendErr error
		switch {
		case req.Method == http.MethodHead:
			sendErr = c.NoContent(code)
		case strings.HasPrefix(req.URL.Path, "/api/"):
			sendErr = c.JSON(code, map[string]string{"message": message})
		case IsHTMX(c):
			c.Response().Header().Set("HX-Retarget", "#toasts")
			c.Response().Header().Set("HX-Reswap", "beforeend")
			sendErr = Fragment(c, code, components.Alert(components.AlertProps{Level: components.LevelError, Message: message}))
		case code == http.StatusNotFound:
			page := a.page(c, views.Meta{Title: "Not found", NoIndex: true}, views.NavNone)
			sendErr = Fragment(c, code, views.NotFoundPage(views.NotFoundVM{Page: page}))
		default:
			vm := views.ErrorVM{Status: code, Message: message}
			vm.Page = a.page(c, views.Meta{Title: vm.Heading(), NoIndex: true}, views.NavNone)
			sendErr = Fragment(c, code, views.ErrorPage(vm))
		}
		if sendErr != nil {
			logger.Warn("sending error response", "error", sendErr)
			if resp, _ := echo.UnwrapResponse(c.Response()); resp == nil || !resp.Committed {
				_ = c.String(code, message)
			}
		}
	}
}

func status(err error) (int, string) {
	if errors.Is(err, repository.ErrNotFound) {
		return http.StatusNotFound, "not found"
	}
	var he *echo.HTTPError
	if errors.As(err, &he) && he.Code != 0 {
		if he.Message != "" {
			return he.Code, he.Message
		}
		return he.Code, http.StatusText(he.Code)
	}
	if code := echo.StatusCode(err); code != 0 {
		return code, http.StatusText(code)
	}
	return http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)
}
