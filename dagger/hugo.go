package main

import (
	"context"

	"dagger/app-base/internal/dagger"
)

// Hugo builds the site in hugoDir and returns its public directory.
func (m *AppBase) Hugo() *dagger.Directory {
	return m.hugoBase().
		WithExec([]string{"hugo", "--gc", "--minify", "--destination", "/tmp/hugo-out"}).
		Directory("/tmp/hugo-out")
}

// HugoBuild fails when the Hugo site does not build.
func (m *AppBase) HugoBuild(ctx context.Context) error {
	return runCheck(ctx, "hugo-build", m.hugoBase().
		WithExec([]string{"hugo", "--gc", "--minify", "--destination", "/tmp/hugo-out"}))
}

// hugoBase is the official Hugo image, which brings Go (Hugo modules),
// Node.js and npm, with the site in /src/<hugoDir> and its packages
// installed. Hugo only reads node_modules below the site.
func (m *AppBase) hugoBase() *dagger.Container {
	dir := srcDir + "/" + m.HugoDir
	site := m.Source.Directory(m.HugoDir).Filter(dagger.DirectoryFilterOpts{
		Exclude: []string{"node_modules", "public", "resources", "packages", "package-lock.json", ".hugo_build.lock"},
	})
	return dag.Container().From(hugoImage).
		WithEnvVariable("NPM_CONFIG_CACHE", hugoCache+"/npm").
		WithMountedCache(hugoCache, dag.CacheVolume("app-base-hugo-image"), dagger.ContainerWithMountedCacheOpts{Owner: hugoUser}).
		WithDirectory(dir, site, dagger.ContainerWithDirectoryOpts{Owner: hugoUser}).
		WithWorkdir(dir).
		WithExec([]string{"hugo", "mod", "npm", "pack"}).
		WithExec([]string{"npm", "install", "--no-audit", "--no-fund"})
}
