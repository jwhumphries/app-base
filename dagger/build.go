package main

import (
	"context"
	"fmt"
	"strings"

	"dagger/app-base/internal/dagger"
)

const (
	appUser = "app"
	appUID  = "10001"
	appPort = 8080
)

// Frontend runs the Vite build and returns the dist directory.
func (m *AppBase) Frontend() *dagger.Directory {
	ctr := m.BunBase()
	if m.Templ {
		// Tailwind scans templ files outside the Vite root.
		ctr = ctr.WithDirectory(srcDir, m.Source.Filter(dagger.DirectoryFilterOpts{
			Include: []string{"**/*.templ"},
			Exclude: []string{m.FrontendDir},
		}))
	}
	return ctr.WithExec([]string{"bun", "run", "build"}).Directory(srcDir + "/" + m.DistPath)
}

// web is the directory Go embeds at distPath: the Hugo site when hugoDir
// is set, otherwise the Vite build.
func (m *AppBase) web() *dagger.Directory {
	if m.HugoDir != "" {
		return m.Hugo()
	}
	return m.Frontend()
}

// Generate returns the generated files: templ output (when templ is on)
// and the Vite or Hugo build at distPath. Export it over the app to apply.
func (m *AppBase) Generate() *dagger.Directory {
	out := dag.Directory().WithDirectory(m.DistPath, m.web())
	if m.Templ {
		templ := m.GoBuildBase().Directory(srcDir).Filter(dagger.DirectoryFilterOpts{
			Include: []string{"**/*_templ.go"},
		})
		out = out.WithDirectory(".", templ)
	}
	return out
}

// Build compiles a static binary with the frontend embedded. The version
// is stamped in the final link only.
func (m *AppBase) Build(
	ctx context.Context,
	// +default="dev"
	version string,
	// Target platform, e.g. linux/amd64; defaults to the engine's.
	// +optional
	platform dagger.Platform,
) (*dagger.File, error) {
	mod, err := m.modulePath(ctx)
	if err != nil {
		return nil, err
	}
	name := m.name(mod)
	ctr := m.GoBuildBase().WithDirectory(srcDir+"/"+m.DistPath, m.web())
	if len(m.Hook) > 0 {
		ctr = ctr.WithExec(m.Hook)
	}
	ctr = ctr.WithEnvVariable("CGO_ENABLED", "0")
	if platform != "" {
		goos, goarch, _ := strings.Cut(string(platform), "/")
		goarch, _, _ = strings.Cut(goarch, "/")
		ctr = ctr.WithEnvVariable("GOOS", goos).WithEnvVariable("GOARCH", goarch)
	}
	out := "/out/" + name
	ldflags := fmt.Sprintf("-s -w -X %s/%s=%s", mod, m.VersionVar, version)
	return ctr.
		WithExec([]string{"go", "build", "-trimpath", "-ldflags", ldflags, "-o", out, m.cmd(name)}).
		File(out), nil
}

const chownEntrypoint = `#!/bin/sh
set -e
chown -R ` + appUser + `:` + appUser + ` "$DATA_DIR"
exec su-exec ` + appUser + ` "$APP_BIN" "$@"
`

// Release is the runtime image: alpine, the binary, a non-root user.
func (m *AppBase) Release(
	ctx context.Context,
	// +default="dev"
	version string,
	// +optional
	platform dagger.Platform,
) (*dagger.Container, error) {
	mod, err := m.modulePath(ctx)
	if err != nil {
		return nil, err
	}
	name := m.name(mod)
	bin, err := m.Build(ctx, version, platform)
	if err != nil {
		return nil, err
	}
	binPath := "/usr/local/bin/" + name
	ctr := dag.Container(dagger.ContainerOpts{Platform: platform}).From(alpineImage)
	if m.ChownData && m.DataDir != "" {
		ctr = ctr.WithExec([]string{"apk", "add", "--no-cache", "su-exec"})
	}
	ctr = ctr.
		WithExec([]string{"addgroup", "-S", "-g", appUID, appUser}).
		WithExec([]string{"adduser", "-S", "-D", "-H", "-u", appUID, "-G", appUser, appUser}).
		WithFile(binPath, bin, dagger.ContainerWithFileOpts{Permissions: 0o755}).
		WithLabel("org.opencontainers.image.version", version).
		WithExposedPort(appPort)
	if m.DataDir != "" {
		ctr = ctr.
			WithExec([]string{"install", "-d", "-o", appUser, "-g", appUser, m.DataDir}).
			WithEnvVariable("DATA_DIR", m.DataDir)
	}
	start := binPath
	if m.LitestreamDBVar != "" {
		if ctr, err = withLitestream(ctr, platform, binPath, m.LitestreamDBVar); err != nil {
			return nil, err
		}
		start = litestreamEntrypoint
	}
	if m.ChownData && m.DataDir != "" {
		return ctr.
			WithEnvVariable("APP_BIN", start).
			WithNewFile("/usr/local/bin/entrypoint", chownEntrypoint, dagger.ContainerWithNewFileOpts{Permissions: 0o755}).
			WithEntrypoint([]string{"/usr/local/bin/entrypoint"}), nil
	}
	return ctr.WithUser(appUser).WithEntrypoint([]string{start}), nil
}

// Publish pushes the release image under each tag and returns the
// digest reference (image@sha256:...).
func (m *AppBase) Publish(
	ctx context.Context,
	// Image name without tag, e.g. ghcr.io/jwhumphries/app.
	image string,
	// +default=["latest"]
	tags []string,
	// +default="dev"
	version string,
	// One image per platform, combined into an index.
	// +optional
	platforms []dagger.Platform,
	// +optional
	username string,
	// +optional
	token *dagger.Secret,
) (string, error) {
	if len(platforms) == 0 {
		platforms = []dagger.Platform{""}
	}
	variants := make([]*dagger.Container, 0, len(platforms))
	for _, p := range platforms {
		ctr, err := m.Release(ctx, version, p)
		if err != nil {
			return "", err
		}
		variants = append(variants, ctr)
	}
	pusher := dag.Container()
	if len(variants) == 1 {
		pusher, variants = variants[0], nil
	}
	if token != nil {
		host, _, _ := strings.Cut(image, "/")
		pusher = pusher.WithRegistryAuth(host, username, token)
	}
	var digest string
	for _, tag := range tags {
		ref, err := pusher.Publish(ctx, image+":"+tag, dagger.ContainerPublishOpts{PlatformVariants: variants})
		if err != nil {
			return "", fmt.Errorf("publish %s:%s: %w", image, tag, err)
		}
		_, d, ok := strings.Cut(ref, "@")
		if !ok {
			return "", fmt.Errorf("publish %s:%s returned no digest: %s", image, tag, ref)
		}
		digest = d
	}
	return image + "@" + digest, nil
}
