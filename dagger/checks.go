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

type namedCheck struct {
	name string
	run  func(context.Context) error
}

// Check runs every check in parallel and reports every failure.
// +check
func (m *AppBase) Check(ctx context.Context) error {
	checks := []namedCheck{
		{"lint-go", m.LintGo},
		{"test-go", func(ctx context.Context) error { return m.TestGo(ctx, "", "./...") }},
	}
	if m.HugoDir != "" {
		checks = append(checks, namedCheck{"hugo-build", m.HugoBuild})
	} else {
		checks = append(checks,
			namedCheck{"lint-js", m.LintJs},
			namedCheck{"typecheck", m.Typecheck},
			namedCheck{"format-check", m.FormatCheck},
			namedCheck{"test-js", m.TestJs},
		)
	}
	if m.Templ {
		checks = append(checks, namedCheck{"templ-fmt", m.TemplFmt})
	}
	return runParallel(ctx, checks)
}

// LintGo runs golangci-lint, formatters included, using the app's config,
// once for the default build and once with -tags dev.
func (m *AppBase) LintGo(ctx context.Context) error {
	base := m.GoCheckBase()
	lint := func(name string, args ...string) namedCheck {
		cmd := append([]string{"golangci-lint", "run"}, args...)
		return namedCheck{name, func(ctx context.Context) error {
			return runCheck(ctx, name, base.WithExec(append(cmd, "./...")))
		}}
	}
	return runParallel(ctx, []namedCheck{
		lint("lint-go"),
		lint("lint-go -tags dev", "--build-tags", devTag),
	})
}

// TestGo runs the Go tests, with -race unless the race setting is off, once
// for the default build and once with -tags dev.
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
	test := func(name string, extra ...string) namedCheck {
		cmd := append(append(append([]string{}, args...), extra...), pkg)
		return namedCheck{name, func(ctx context.Context) error {
			return runCheck(ctx, name, ctr.WithExec(cmd))
		}}
	}
	return runParallel(ctx, []namedCheck{
		test("test-go"),
		test("test-go -tags dev", "-tags", devTag),
	})
}

// TemplFmt fails when `templ fmt` would change any .templ file, and lists
// those files. It does not rewrite them; use fmt for that.
func (m *AppBase) TemplFmt(ctx context.Context) error {
	return runCheck(ctx, "templ-fmt", m.withGoSource(dag.Container().From(lintImage), false).
		WithExec([]string{"sh", "-c", templFmtScript}))
}

const devTag = "dev"

const templFmtScript = `set -u
status=0
find . -name '*.templ' -not -path './node_modules/*' | sort > /tmp/templ-files
while IFS= read -r f; do
	if ! go tool templ fmt -stdin-filepath "$f" < "$f" > /tmp/templ-fmt.out; then
		echo "${f#./}: templ fmt failed"
		status=1
	elif ! cmp -s "$f" /tmp/templ-fmt.out; then
		echo "${f#./} is not formatted; run task fmt"
		status=1
	fi
done < /tmp/templ-files
exit $status
`

func runParallel(ctx context.Context, checks []namedCheck) error {
	errs := make([]error, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Go(func() { errs[i] = c.run(ctx) })
	}
	wg.Wait()
	return errors.Join(errs...)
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
