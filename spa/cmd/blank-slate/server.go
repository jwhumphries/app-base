package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/jwhumphries/app-base/spa/internal/config"
	"github.com/jwhumphries/app-base/spa/internal/handlers"
	"github.com/jwhumphries/app-base/spa/internal/repository"
	"github.com/jwhumphries/app-base/spa/internal/static"
	"github.com/jwhumphries/app-base/spa/version"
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

	api := &handlers.API{Repo: repo}
	dist, err := static.Dist()
	if err != nil {
		return fmt.Errorf("open embedded frontend: %w", err)
	}
	e, err := newServer(logger, cfg, api, dist)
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
	}.Start(ctx, e)
}

// newServer builds Echo with its middleware and the one route table. It has
// no side effects, so tests build it too.
func newServer(logger *slog.Logger, cfg config.Config, api *handlers.API, dist fs.FS) (*echo.Echo, error) {
	e := echo.NewWithConfig(echo.Config{
		Logger:           logger,
		HTTPErrorHandler: handlers.ErrorHandler(logger),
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

	e.Use(middleware.Recover())
	e.Use(requestID)
	e.Use(requestLogger(logger))
	e.Use(bodyLimit)
	e.Use(secure)

	e.GET("/healthz", handlers.Healthz)

	apiGroup := e.Group("/api", csrf)
	apiGroup.GET("/notes", api.Notes)
	apiGroup.POST("/notes", api.CreateNote)
	apiGroup.DELETE("/notes/:id", api.DeleteNote)
	apiGroup.RouteNotFound("/*", func(*echo.Context) error { return echo.ErrNotFound })

	handlers.RegisterSPA(e, dist)
	return e, nil
}

func requestLogger(logger *slog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			if req.URL.Path == "/healthz" {
				return next(c)
			}
			// Snapshot before next: the SPA fallback may rewrite the path.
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
