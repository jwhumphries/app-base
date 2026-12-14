package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/jwhumphries/app-base/templ/internal/config"
	"github.com/jwhumphries/app-base/templ/internal/handlers"
	"github.com/jwhumphries/app-base/templ/internal/repository"
	"github.com/jwhumphries/app-base/templ/internal/static"
	"github.com/jwhumphries/app-base/templ/version"
)

const maxBodyBytes = 64 * 1024

func runServer(ctx context.Context, cfg config.Config) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.Level()}))

	repo, err := repository.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := repo.Close(); err != nil {
			logger.Error("closing database", "error", err)
		}
	}()

	if err := static.Check(static.Entries()...); err != nil {
		return fmt.Errorf("frontend assets: %w", err)
	}
	assets, err := static.Tags(static.Entries()...)
	if err != nil {
		return err
	}
	dist, err := static.Dist()
	if err != nil {
		return fmt.Errorf("open embedded frontend: %w", err)
	}
	app := &handlers.App{Repo: repo, Assets: assets, SecureCookies: cfg.SecureCookies}
	e, err := newServer(logger, cfg, app, dist)
	if err != nil {
		return err
	}

	logger.Info("starting server", "addr", cfg.Addr, "version", version.Version)
	return echo.StartConfig{
		Address:         cfg.Addr,
		HideBanner:      true,
		HidePort:        true,
		GracefulTimeout: 10 * time.Second,
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 10 * time.Second
			return nil
		},
		ListenerAddrFunc: func(net.Addr) {
			static.Ready(ctx, logger, cfg.DevReloadURL)
		},
	}.Start(ctx, e)
}

// newServer builds Echo with its middleware and the one route table. It has
// no side effects, so tests build it too.
func newServer(logger *slog.Logger, cfg config.Config, app *handlers.App, dist fs.FS) (*echo.Echo, error) {
	e := echo.NewWithConfig(echo.Config{
		Logger:           logger,
		HTTPErrorHandler: app.ErrorHandler(logger),
		IPExtractor:      echo.ExtractIPFromXFFHeader(),
	})

	requestID, err := middleware.RequestIDConfig{}.ToMiddleware()
	if err != nil {
		return nil, err
	}
	bodyLimit, err := middleware.BodyLimitConfig{LimitBytes: maxBodyBytes}.ToMiddleware()
	if err != nil {
		return nil, err
	}
	secureCfg := middleware.DefaultSecureConfig
	if cfg.SecureCookies {
		secureCfg.HSTSMaxAge = int((365 * 24 * time.Hour).Seconds())
	}
	secure, err := secureCfg.ToMiddleware()
	if err != nil {
		return nil, err
	}
	csrf, err := middleware.CSRFConfig{
		CookiePath:     "/",
		CookieSameSite: http.SameSiteLaxMode,
		CookieSecure:   cfg.SecureCookies,
		CookieHTTPOnly: true,
	}.ToMiddleware()
	if err != nil {
		return nil, err
	}
	assets, err := static.AssetHandler(dist)
	if err != nil {
		return nil, err
	}

	e.Use(middleware.Recover())
	e.Use(requestID)
	e.Use(requestLogger(logger))
	e.Use(bodyLimit)
	e.Use(secure)
	e.Use(csrf)

	getOrHead := []string{http.MethodGet, http.MethodHead}
	e.GET("/healthz", handlers.Healthz)
	e.Match(getOrHead, static.Base+"assets/*", echo.WrapHandler(assets))

	e.Match(getOrHead, "/", handlers.Home)
	e.Match(getOrHead, "/notes", app.Notes)
	e.POST("/notes", app.CreateNote)
	e.DELETE("/notes/:id", app.DeleteNote)

	api := e.Group("/api")
	api.POST("/notes", app.APICreateNote)
	api.RouteNotFound("/*", func(*echo.Context) error { return echo.ErrNotFound })
	return e, nil
}

func requestLogger(logger *slog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			if req.URL.Path == "/healthz" {
				return next(c)
			}
			method, path, start := req.Method, req.URL.Path, time.Now()
			err := next(c)
			_, status := echo.ResolveResponseStatus(c.Response(), err)
			logger.Info("request",
				"method", method,
				"path", path,
				"status", status,
				"duration", time.Since(start).String(),
				"requestId", c.Response().Header().Get(echo.HeaderXRequestID),
			)
			return err
		}
	}
}
