package main

import (
	"dagger/app-base/internal/dagger"
)

const (
	srcDir     = "/src"
	goModCache = "/go/pkg/mod"
	goBuild    = "/cache/go-build"
	lintCache  = "/cache/golangci-lint"
	bunCache   = "/cache/bun"
	hugoCache  = "/cache"
	hugoUser   = "hugo:hugo"
)

// GoSource is the subset of the source that Go compiles, tests and lints.
func (m *AppBase) GoSource() *dagger.Directory {
	include := []string{
		"go.mod", "go.sum", "**/*.go", "**/*.templ", "**/testdata/**",
		".golangci.yml", ".golangci.yaml", m.DistPath + "/.gitkeep",
	}
	exclude := []string{m.FrontendDir, "**/*_templ.go"}
	if m.HugoDir != "" {
		exclude = append(exclude, m.HugoDir)
	}
	return m.Source.Filter(dagger.DirectoryFilterOpts{
		Include: append(include, m.GoInclude...),
		Exclude: exclude,
	})
}

// FrontendSource is the frontend directory alone.
func (m *AppBase) FrontendSource() *dagger.Directory {
	return m.Source.Directory(m.FrontendDir).Filter(dagger.DirectoryFilterOpts{
		Exclude: []string{"node_modules", "dist"},
	})
}

// GoCheckBase is the golangci-lint image (its Go matches the linter) with
// build-base for -race, modules downloaded, and the Go source in /src.
func (m *AppBase) GoCheckBase() *dagger.Container {
	ctr := dag.Container().From(lintImage).
		WithExec([]string{"apk", "add", "--no-cache", "build-base"})
	return m.withGoSource(ctr, true)
}

// GoBuildBase is the dev image with modules downloaded and the Go source in
// /src, used by Generate and Build.
func (m *AppBase) GoBuildBase() *dagger.Container {
	return m.withGoSource(dag.Container().From(devImage), true)
}

func (m *AppBase) withGoSource(ctr *dagger.Container, generate bool) *dagger.Container {
	src := m.GoSource()
	ctr = ctr.
		WithEnvVariable("GOMODCACHE", goModCache).
		WithEnvVariable("GOCACHE", goBuild).
		WithEnvVariable("GOLANGCI_LINT_CACHE", lintCache).
		WithEnvVariable("GOFLAGS", "-mod=readonly").
		WithEnvVariable("GOTOOLCHAIN", "local").
		WithMountedCache(goModCache, dag.CacheVolume("app-base-go-mod")).
		WithMountedCache(goBuild, dag.CacheVolume("app-base-go-build")).
		WithMountedCache(lintCache, dag.CacheVolume("app-base-golangci-lint")).
		WithWorkdir(srcDir).
		WithFile(srcDir+"/go.mod", src.File("go.mod")).
		WithFile(srcDir+"/go.sum", src.File("go.sum")).
		WithExec([]string{"go", "mod", "download"}).
		WithDirectory(srcDir, src)
	if generate && m.Templ {
		ctr = ctr.WithExec([]string{"go", "generate", "./..."})
	}
	return ctr
}

// BunBase is the dev image with frontend dependencies installed from
// package.json and bun.lock before the frontend source is copied.
func (m *AppBase) BunBase() *dagger.Container {
	fe := m.FrontendSource()
	dir := srcDir + "/" + m.FrontendDir
	return dag.Container().From(devImage).
		WithEnvVariable("BUN_INSTALL_CACHE_DIR", bunCache).
		WithMountedCache(bunCache, dag.CacheVolume("app-base-bun")).
		WithWorkdir(dir).
		WithFile(dir+"/package.json", fe.File("package.json")).
		WithFile(dir+"/bun.lock", fe.File("bun.lock")).
		WithExec([]string{"bun", "install", "--frozen-lockfile"}).
		WithDirectory(dir, fe)
}
