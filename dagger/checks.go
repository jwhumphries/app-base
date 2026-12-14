package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"dagger/app-base/internal/dagger"
)

const failureTailLines = 80

// Check runs every check in parallel and reports every failure.
// +check
func (m *AppBase) Check(ctx context.Context) error {
	checks := []struct {
		name string
		run  func(context.Context) error
	}{
		{"lint-go", m.LintGo},
		{"test-go", func(ctx context.Context) error { return m.TestGo(ctx, "", "./...") }},
		{"lint-js", m.LintJs},
		{"typecheck", m.Typecheck},
		{"format-check", m.FormatCheck},
		{"test-js", m.TestJs},
	}
	errs := make([]error, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Go(func() { errs[i] = c.run(ctx) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

// LintGo runs golangci-lint, formatters included, using the app's config.
func (m *AppBase) LintGo(ctx context.Context) error {
	return runCheck(ctx, "lint-go", m.GoCheckBase().
		WithExec([]string{"golangci-lint", "run", "./..."}))
}

// TestGo runs the Go tests, with -race unless the race setting is off.
func (m *AppBase) TestGo(
	ctx context.Context,
	// Only run tests matching this regexp.
	// +optional
	run string,
	// +default="./..."
	pkg string,
) error {
	args := []string{"go", "test", "-timeout=5m"}
	ctr := m.GoCheckBase()
	if m.Race {
		args = append(args, "-race")
		ctr = ctr.WithEnvVariable("CGO_ENABLED", "1")
	}
	if run != "" {
		args = append(args, "-run", run)
	}
	return runCheck(ctx, "test-go", ctr.WithExec(append(args, pkg)))
}

// LintJs runs `bun run lint`.
func (m *AppBase) LintJs(ctx context.Context) error {
	return runCheck(ctx, "lint-js", m.bunScript("lint"))
}

// Typecheck runs `bun run typecheck`.
func (m *AppBase) Typecheck(ctx context.Context) error {
	return runCheck(ctx, "typecheck", m.bunScript("typecheck"))
}

// FormatCheck runs `bun run format:check`.
func (m *AppBase) FormatCheck(ctx context.Context) error {
	return runCheck(ctx, "format-check", m.bunScript("format:check"))
}

// TestJs runs `bun run test`.
func (m *AppBase) TestJs(ctx context.Context) error {
	return runCheck(ctx, "test-js", m.bunScript("test"))
}

func (m *AppBase) bunScript(script string) *dagger.Container {
	return m.BunBase().WithExec([]string{"bun", "run", script})
}

func runCheck(ctx context.Context, name string, ctr *dagger.Container) error {
	_, err := ctr.Sync(ctx)
	if err == nil {
		return nil
	}
	var execErr *dagger.ExecError
	if !errors.As(err, &execErr) {
		return fmt.Errorf("%s: %w", name, err)
	}
	out := strings.TrimSpace(execErr.Stdout + "\n" + execErr.Stderr)
	return fmt.Errorf("%s failed (exit %d):\n%s", name, execErr.ExitCode, tail(out, failureTailLines))
}

func tail(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}
