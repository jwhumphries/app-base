// Tests for the app-base module, run against the fixture apps in testdata.
package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"dagger/tests/internal/dagger"
)

const (
	// renovate: datasource=docker depName=alpine
	alpineImage = "alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e"
	// renovate: datasource=docker depName=registry
	registryImage = "registry:3.1.5@sha256:b16f50434f3fc0f545c4b340b166b0d80f229c027859729bff1407396d006586"

	// renovate: datasource=docker depName=versity/versitygw
	s3Image = "versity/versitygw:v1.12.0@sha256:6c597c8e9f7aa4ea25ebc1c414349949d1b385a08eac84705e1ec2a876bb8158"

	testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

type Tests struct {
	Fixtures *dagger.Directory
	Template *dagger.Directory
}

func New(
	// +defaultPath="/dagger/testdata"
	// +ignore=["**/node_modules", "**/dist", "!**/dist/.gitkeep", "**/*_templ.go", "**/.DS_Store"]
	fixtures *dagger.Directory,
	// The spa template, the smallest app here with a SQLite database.
	// +defaultPath="/spa"
	// +ignore=["**/node_modules", "**/dist", "!**/dist/.gitkeep", "bin", "**/.DS_Store"]
	template *dagger.Directory,
) *Tests {
	return &Tests{Fixtures: fixtures, Template: template}
}

type testCase struct {
	name string
	run  func(context.Context) error
}

// All runs every test in parallel and reports every failure.
func (m *Tests) All(ctx context.Context) error {
	if err := m.warmGoCache(ctx); err != nil {
		return fmt.Errorf("warm Go cache: %w", err)
	}
	tests := []testCase{
		{"checks-pass-spa", m.ChecksPassSpa},
		{"checks-pass-templ", m.ChecksPassTempl},
		{"checks-pass-hugo", m.ChecksPassHugo},
		{"hugo-build-fails", m.HugoBuildFails},
		{"lint-go-fails", m.LintGoFails},
		{"lint-go-dev-fails", m.LintGoDevFails},
		{"test-go-fails", m.TestGoFails},
		{"test-go-dev-fails", m.TestGoDevFails},
		{"race-fails", m.RaceFails},
		{"lint-js-fails", m.LintJsFails},
		{"typecheck-fails", m.TypecheckFails},
		{"format-check-fails", m.FormatCheckFails},
		{"test-js-fails", m.TestJsFails},
		{"templ-fmt-fails", m.TemplFmtFails},
		{"check-reports-every-failure", m.CheckReportsEveryFailure},
		{"generate-templ", m.GenerateTempl},
		{"build-spa", m.BuildSpa},
		{"build-templ", m.BuildTempl},
		{"build-hugo", m.BuildHugo},
		{"release-non-root", m.ReleaseNonRoot},
		{"release-chown-data", m.ReleaseChownData},
		{"release-cross-platform", m.ReleaseCrossPlatform},
		{"litestream-off", m.LitestreamOff},
		{"litestream-refuses-to-start", m.LitestreamRefusesToStart},
		{"litestream-restores", m.LitestreamRestores},
		{"chart", m.Chart},
		{"chart-push", m.ChartPush},
		{"fmt", m.Fmt},
	}
	errs := make([]error, len(tests))
	var wg sync.WaitGroup
	for i, tc := range tests {
		wg.Go(func() {
			if err := tc.run(ctx); err != nil {
				errs[i] = fmt.Errorf("%s: %w", tc.name, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// warmGoCache compiles the standard library and shared dependencies once.
// Without it, every parallel test on a cold engine compiles its own copy.
func (m *Tests) warmGoCache(ctx context.Context) error {
	anyExit := dagger.ContainerWithExecOpts{Expect: dagger.ReturnTypeAny}
	_, err := templ(m.templSource()).GoCheckBase().
		WithEnvVariable("CGO_ENABLED", "1").
		WithExec([]string{"go", "test", "-race", "./..."}, anyExit).
		WithExec([]string{"golangci-lint", "run", "./..."}, anyExit).
		Sync(ctx)
	return err
}

func (m *Tests) spaSource() *dagger.Directory   { return m.Fixtures.Directory("spa") }
func (m *Tests) templSource() *dagger.Directory { return m.Fixtures.Directory("templ") }
func (m *Tests) hugoSource() *dagger.Directory  { return m.Fixtures.Directory("hugo") }

func spa(src *dagger.Directory) *dagger.AppBase {
	return dag.AppBase(dagger.AppBaseOpts{Source: src})
}

func templ(src *dagger.Directory) *dagger.AppBase {
	return dag.AppBase(dagger.AppBaseOpts{Source: src, Templ: true})
}

func hugo(src *dagger.Directory) *dagger.AppBase {
	return dag.AppBase(dagger.AppBaseOpts{Source: src, HugoDir: "site"})
}

func (m *Tests) ChecksPassSpa(ctx context.Context) error {
	return runCheck(ctx, spa(m.spaSource()).Check())
}

func (m *Tests) ChecksPassTempl(ctx context.Context) error {
	return runCheck(ctx, templ(m.templSource()).Check())
}

func (m *Tests) ChecksPassHugo(ctx context.Context) error {
	return runCheck(ctx, hugo(m.hugoSource()).Check())
}

func (m *Tests) HugoBuildFails(ctx context.Context) error {
	src := m.hugoSource().WithNewFile("site/layouts/home.html", "{{ .NoSuchField }}\n")
	return wantFailure(runCheck(ctx, hugo(src).Check()), "hugo-build failed", "NoSuchField")
}

func (m *Tests) LintGoFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("internal/bad/bad.go",
		"package bad\n\nimport \"os\"\n\nfunc Remove() {\n\tos.Remove(\"x\")\n}\n")
	return wantFailure(spa(src).LintGo(ctx), "lint-go failed", "errcheck")
}

func (m *Tests) LintGoDevFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("internal/bad/bad_dev.go",
		"//go:build dev\n\npackage bad\n\nimport \"os\"\n\nfunc Remove() {\n\tos.Remove(\"x\")\n}\n")
	return wantFailure(spa(src).LintGo(ctx), "lint-go -tags dev failed", "bad_dev.go", "errcheck")
}

func (m *Tests) TestGoDevFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("cmd/spa-fixture/fail_dev_test.go",
		"//go:build dev\n\npackage main\n\nimport \"testing\"\n\nfunc TestFailsInDev(t *testing.T) {\n\tt.Fatal(\"deliberate dev failure\")\n}\n")
	return wantFailure(spa(src).TestGo(ctx), "test-go -tags dev failed", "deliberate dev failure")
}

func (m *Tests) TestGoFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("cmd/spa-fixture/fail_test.go",
		"package main\n\nimport \"testing\"\n\nfunc TestFails(t *testing.T) {\n\tt.Fatal(\"deliberate failure\")\n}\n")
	return wantFailure(spa(src).TestGo(ctx), "test-go failed", "deliberate failure")
}

const racyTest = `package main

import "testing"

func TestRacy(t *testing.T) {
	n := 0
	done := make(chan struct{})
	go func() {
		n++
		close(done)
	}()
	n++
	<-done
	if n == 0 {
		t.Fatal("unreachable")
	}
}
`

func (m *Tests) RaceFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("cmd/spa-fixture/race_test.go", racyTest)
	return wantFailure(spa(src).TestGo(ctx, dagger.AppBaseTestGoOpts{Run: "TestRacy"}),
		"test-go failed", "WARNING: DATA RACE")
}

func (m *Tests) LintJsFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("frontend/src/unused.ts", "const unused = 1;\nexport {};\n")
	return wantFailure(spa(src).LintJs(ctx), "lint-js failed", "no-unused-vars")
}

func (m *Tests) TypecheckFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("frontend/src/bad.ts", "export const n: number = 'x';\n")
	return wantFailure(spa(src).Typecheck(ctx), "typecheck failed", "TS2322")
}

func (m *Tests) FormatCheckFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("frontend/src/ugly.ts", "export const   x = {a:1}\n")
	return wantFailure(spa(src).FormatCheck(ctx), "format-check failed", "src/ugly.ts")
}

const failingJsTest = `import {expect, it} from 'vitest';

it('fails on purpose', () => {
  expect(1).toBe(2);
});
`

func (m *Tests) TestJsFails(ctx context.Context) error {
	src := m.spaSource().WithNewFile("frontend/src/fail.test.ts", failingJsTest)
	return wantFailure(spa(src).TestJs(ctx), "test-js failed", "fails on purpose")
}

func (m *Tests) TemplFmtFails(ctx context.Context) error {
	src := m.templSource().WithNewFile("internal/views/ugly.templ",
		"package views\n\ntempl Ugly() {\n<p>ugly</p>\n}\n")
	return wantFailure(runCheck(ctx, templ(src).Check()), "templ-fmt failed", "internal/views/ugly.templ")
}

func (m *Tests) CheckReportsEveryFailure(ctx context.Context) error {
	src := m.templSource().
		WithNewFile("internal/bad/bad.go",
			"package bad\n\nimport \"os\"\n\nfunc Remove() {\n\tos.Remove(\"x\")\n}\n").
		WithNewFile("cmd/templ-fixture/fail_test.go",
			"package main\n\nimport \"testing\"\n\nfunc TestFails(t *testing.T) {\n\tt.Fatal(\"deliberate failure\")\n}\n").
		WithNewFile("frontend/src/bad.ts", "export const n: number = 'x';\n").
		WithNewFile("frontend/src/fail.test.ts", failingJsTest)
	return wantFailure(runCheck(ctx, templ(src).Check()),
		"test-go failed", "typecheck failed", "test-js failed", "lint-go failed")
}

func (m *Tests) GenerateTempl(ctx context.Context) error {
	out := templ(m.templSource()).Generate()
	for _, p := range []string{
		"internal/views/index_templ.go",
		"internal/static/dist/.vite/manifest.json",
		"internal/static/dist/.gitkeep",
	} {
		if _, err := out.File(p).Sync(ctx); err != nil {
			return fmt.Errorf("generate output lacks %s: %w", p, err)
		}
	}
	return nil
}

func (m *Tests) BuildSpa(ctx context.Context) error {
	bin := spa(m.spaSource()).Build(dagger.AppBaseBuildOpts{Version: "v1.2.3"})
	if err := wantVersion(ctx, bin, "v1.2.3"); err != nil {
		return err
	}
	page, err := fetch(ctx, binService(bin), "/")
	if err != nil {
		return err
	}
	return wantContains(page, `<div id="root">`, `/assets/index-`)
}

func (m *Tests) BuildTempl(ctx context.Context) error {
	bin := templ(m.templSource()).Build(dagger.AppBaseBuildOpts{Version: "v2.0.0"})
	if err := wantVersion(ctx, bin, "v2.0.0"); err != nil {
		return err
	}
	svc := binService(bin)
	page, err := fetch(ctx, svc, "/")
	if err != nil {
		return err
	}
	if err := wantContains(page, `<react-island data-name="Counter">`, `/static/assets/islands-`); err != nil {
		return err
	}
	start := strings.Index(page, "/static/assets/islands-")
	asset := page[start : start+strings.Index(page[start:], `"`)]
	js, err := fetch(ctx, svc, asset)
	if err != nil {
		return err
	}
	return wantContains(js, "island clicks")
}

func (m *Tests) BuildHugo(ctx context.Context) error {
	bin := hugo(m.hugoSource()).Build(dagger.AppBaseBuildOpts{Version: "v5.0.0"})
	if err := wantVersion(ctx, bin, "v5.0.0"); err != nil {
		return err
	}
	svc := binService(bin)
	page, err := fetch(ctx, svc, "/")
	if err != nil {
		return err
	}
	if err := wantContains(page, "hugo fixture home", `/css/main`); err != nil {
		return err
	}
	start := strings.Index(page, "/css/main")
	asset := page[start : start+strings.IndexAny(page[start:], "\" >")]
	css, err := fetch(ctx, svc, asset)
	if err != nil {
		return err
	}
	return wantContains(css, ".text-red-700")
}

func (m *Tests) ReleaseNonRoot(ctx context.Context) error {
	ctr := spa(m.spaSource()).Release(dagger.AppBaseReleaseOpts{Version: "v3.0.0"})
	uid, err := ctr.WithExec([]string{"id", "-u"}).Stdout(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(uid) == "0" {
		return errors.New("release image runs as root")
	}
	health, err := fetch(ctx, ctr.AsService(dagger.ContainerAsServiceOpts{UseEntrypoint: true}), "/healthz")
	if err != nil {
		return err
	}
	return wantContains(health, `{"status":"ok"}`)
}

func (m *Tests) ReleaseChownData(ctx context.Context) error {
	app := dag.AppBase(dagger.AppBaseOpts{Source: m.spaSource(), DataDir: "/data", ChownData: true})
	ctr := app.Release(dagger.AppBaseReleaseOpts{Version: "v3.1.0"}).
		WithMountedDirectory("/data", dag.Directory().WithNewFile("seed", "x"), dagger.ContainerWithMountedDirectoryOpts{Owner: "0:0"})
	out, err := ctr.WithExec([]string{"--version"}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).Stdout(ctx)
	if err != nil {
		return err
	}
	if err := wantContains(out, "v3.1.0"); err != nil {
		return err
	}
	owner, err := ctr.
		WithExec([]string{"--version"}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		WithExec([]string{"stat", "-c", "%U", "/data/seed"}).
		Stdout(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(owner) != "app" {
		return fmt.Errorf("/data/seed owner = %q, want app", strings.TrimSpace(owner))
	}
	return nil
}

func (m *Tests) Chart(ctx context.Context) error {
	pkg := spa(m.spaSource()).Chart("v1.4.0", "ghcr.io/jwhumphries/spa-fixture@"+testDigest)
	out, err := dag.Container().From(alpineImage).
		WithFile("/chart.tgz", pkg).
		WithExec([]string{"sh", "-c", "tar -xzOf /chart.tgz spa-fixture/Chart.yaml spa-fixture/values.yaml"}).
		Stdout(ctx)
	if err != nil {
		return err
	}
	name, err := pkg.Name(ctx)
	if err != nil {
		return err
	}
	if name != "spa-fixture-1.4.0.tgz" {
		return fmt.Errorf("chart package name = %q, want spa-fixture-1.4.0.tgz", name)
	}
	return wantContains(out, "version: 1.4.0", "appVersion: v1.4.0", "digest: "+testDigest)
}

func (m *Tests) Fmt(ctx context.Context) error {
	src := m.templSource().
		WithNewFile("internal/views/ugly.go", "package views\n\nfunc  Ugly( )  int {return 1}\n").
		WithNewFile("frontend/src/ugly.ts", "export const   x = {a:1}\n")
	changes := templ(src).Fmt()
	modified, err := changes.ModifiedPaths(ctx)
	if err != nil {
		return err
	}
	got := strings.Join(modified, ",")
	if err := wantContains(got, "internal/views/ugly.go", "frontend/src/ugly.ts"); err != nil {
		return err
	}
	if len(modified) != 2 {
		return fmt.Errorf("fmt modified %v, want only the two ugly files", modified)
	}
	return templ(changes.After()).FormatCheck(ctx)
}

func wantVersion(ctx context.Context, bin *dagger.File, want string) error {
	out, err := dag.Container().From(alpineImage).
		WithFile("/app", bin).
		WithExec([]string{"/app", "--version"}).
		Stdout(ctx)
	if err != nil {
		return err
	}
	if got := strings.TrimSpace(out); got != want {
		return fmt.Errorf("--version = %q, want %q", got, want)
	}
	return nil
}

func binService(bin *dagger.File) *dagger.Service {
	return dag.Container().From(alpineImage).
		WithFile("/app", bin).
		WithExposedPort(8080).
		AsService(dagger.ContainerAsServiceOpts{Args: []string{"/app"}})
}

func fetch(ctx context.Context, svc *dagger.Service, path string) (string, error) {
	return dag.Container().From(alpineImage).
		WithServiceBinding("app", svc).
		WithExec([]string{"wget", "-qO-", "http://app:8080" + path}).
		Stdout(ctx)
}

// runCheck runs a +check function, which Dagger hands to callers unrun.
func runCheck(ctx context.Context, c *dagger.Check) error {
	failure, err := c.Error(ctx)
	if err != nil || failure == nil {
		return err
	}
	msg, err := failure.Message(ctx)
	if err != nil {
		return err
	}
	return errors.New(msg)
}

func wantFailure(err error, wants ...string) error {
	if err == nil {
		return errors.New("passed, want a failure")
	}
	return wantContains(err.Error(), wants...)
}

func wantContains(s string, wants ...string) error {
	var missing []string
	for _, w := range wants {
		if !strings.Contains(s, w) {
			missing = append(missing, w)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("output lacks %q:\n%s", missing, tail(s, 40))
	}
	return nil
}

func tail(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

func (m *Tests) ChartPush(ctx context.Context) error {
	reg, err := dag.Container().From(registryImage).WithExposedPort(5000).AsService().Start(ctx)
	if err != nil {
		return err
	}
	defer reg.Stop(ctx)
	host, err := reg.Hostname(ctx)
	if err != nil {
		return err
	}
	host += ":5000"
	ref, err := spa(m.spaSource()).ChartPush(ctx, "v1.5.0", "x@"+testDigest, "oci://"+host+"/charts",
		dagger.AppBaseChartPushOpts{PlainHTTP: true})
	if err != nil {
		return err
	}
	return wantContains(ref, host+"/charts/spa-fixture:1.5.0@sha256:")
}

func (m *Tests) ReleaseCrossPlatform(ctx context.Context) error {
	for _, p := range []dagger.Platform{"linux/amd64", "linux/arm64"} {
		ctr := spa(m.spaSource()).Release(dagger.AppBaseReleaseOpts{Version: "v4.0.0", Platform: p})
		out, err := ctr.WithExec([]string{"--version"}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).Stdout(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if err := wantContains(out, "v4.0.0"); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		got, err := ctr.Platform(ctx)
		if err != nil {
			return err
		}
		if got != p {
			return fmt.Errorf("platform = %s, want %s", got, p)
		}
	}
	return nil
}
