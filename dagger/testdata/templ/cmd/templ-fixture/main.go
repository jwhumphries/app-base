package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/labstack/echo/v5"

	"github.com/jwhumphries/templ-fixture/internal/static"
	"github.com/jwhumphries/templ-fixture/internal/views"
	"github.com/jwhumphries/templ-fixture/version"
)

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := (echo.StartConfig{Address: *addr}).Start(ctx, newServer(static.Dist())); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newServer(assets fs.FS) *echo.Echo {
	e := echo.New()
	e.GET("/healthz", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	e.GET("/", func(c *echo.Context) error {
		entry, err := static.Entry(assets, "src/islands/main.tsx")
		if err != nil {
			return err
		}
		c.Response().Header().Set(echo.HeaderContentType, echo.MIMETextHTMLCharsetUTF8)
		return views.Index("/static/"+entry).Render(c.Request().Context(), c.Response())
	})
	e.StaticFS("/static", assets)
	return e
}
