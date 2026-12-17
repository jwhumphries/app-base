package main

import (
	"context"

	"dagger/app-base/internal/dagger"
)

// Hugo builds the site in hugoDir and returns its public directory.
func (m *AppBase) Hugo() *dagger.Directory {
	return m.hugoBase().
		WithExec([]string{"hugo", "--gc", "--minify", "--destination", "/out"}).
		Directory("/out")
}

// HugoBuild fails when the Hugo site does not build.
func (m *AppBase) HugoBuild(ctx context.Context) error {
	return runCheck(ctx, "hugo-build", m.hugoBase().
		WithExec([]string{"hugo", "--gc", "--minify", "--destination", "/tmp/hugo-out"}))
}

// hugoBase is the dev image with Hugo and Node.js (Hugo runs Tailwind with
// node --permission and a registerHooks import, which bun lacks), the site in /src/<hugoDir> and its packages installed
// by bun. Hugo only reads node_modules below the site, and rejects bun's
// default isolated store, hence --linker hoisted.
func (m *AppBase) hugoBase() *dagger.Container {
	dir := srcDir + "/" + m.HugoDir
	site := m.Source.Directory(m.HugoDir).Filter(dagger.DirectoryFilterOpts{
		Exclude: []string{"node_modules", "public", "resources", "packages", ".hugo_build.lock"},
	})
	return dag.Container().From(devImage).
		WithExec([]string{"apk", "add", "--no-cache", "nodejs"}).
		WithFile("/usr/local/bin/hugo", dag.Container().From(hugoImage).File("/usr/bin/hugo")).
		WithEnvVariable("GOMODCACHE", goModCache).
		WithEnvVariable("BUN_INSTALL_CACHE_DIR", bunCache).
		WithEnvVariable("HUGO_CACHEDIR", hugoCache).
		WithMountedCache(goModCache, dag.CacheVolume("app-base-go-mod")).
		WithMountedCache(bunCache, dag.CacheVolume("app-base-bun")).
		WithMountedCache(hugoCache, dag.CacheVolume("app-base-hugo")).
		WithWorkdir(dir).
		WithDirectory(dir, site).
		WithExec([]string{"hugo", "mod", "npm", "pack"}).
		WithExec([]string{"bun", "install", "--linker", "hoisted"}).
		WithEnvVariable("PATH", dir+"/node_modules/.bin:${PATH}", dagger.ContainerWithEnvVariableOpts{Expand: true})
}
