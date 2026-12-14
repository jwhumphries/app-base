package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"dagger/app-base/internal/dagger"
)

var (
	digestLine = regexp.MustCompile(`(?m)^(\s+digest:).*$`)
	digestRef  = regexp.MustCompile(`sha256:[0-9a-f]{64}`)
)

// Chart packages the Helm chart with the chart version and appVersion set
// to version and image.digest in values.yaml set to the image digest.
func (m *AppBase) Chart(
	ctx context.Context,
	version string,
	// An image digest or digest reference (image@sha256:...).
	imageDigest string,
) (*dagger.File, error) {
	ctr, err := m.helmPackage(ctx, version, imageDigest)
	if err != nil {
		return nil, err
	}
	files, err := ctr.Directory("/out").Glob(ctx, "*.tgz")
	if err != nil {
		return nil, err
	}
	if len(files) != 1 {
		return nil, fmt.Errorf("helm package produced %d archives", len(files))
	}
	return ctr.File("/out/" + files[0]), nil
}

// ChartPush packages the chart and pushes it to an OCI registry, returning
// the pushed reference with its digest.
func (m *AppBase) ChartPush(
	ctx context.Context,
	version string,
	imageDigest string,
	// e.g. oci://ghcr.io/jwhumphries/charts
	registry string,
	// +optional
	username string,
	// +optional
	token *dagger.Secret,
	// Use HTTP instead of HTTPS (local test registries).
	// +optional
	plainHTTP bool,
) (string, error) {
	ctr, err := m.helmPackage(ctx, version, imageDigest)
	if err != nil {
		return "", err
	}
	flags := ""
	if plainHTTP {
		flags = " --plain-http"
	}
	if token != nil {
		host, _, _ := strings.Cut(strings.TrimPrefix(registry, "oci://"), "/")
		ctr = ctr.
			WithSecretVariable("REGISTRY_TOKEN", token).
			WithEnvVariable("REGISTRY_USER", username).
			WithEnvVariable("REGISTRY_HOST", host).
			WithExec([]string{"sh", "-c", `printenv REGISTRY_TOKEN | helm registry login "$REGISTRY_HOST" -u "$REGISTRY_USER" --password-stdin` + flags})
	}
	out, err := ctr.
		WithEnvVariable("REGISTRY", registry).
		WithExec([]string{"sh", "-c", `helm push /out/*.tgz "$REGISTRY"` + flags + ` 2>&1`}).
		Stdout(ctx)
	if err != nil {
		return "", err
	}
	var pushed, digest string
	for line := range strings.Lines(out) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "Pushed:"); ok {
			pushed = strings.TrimSpace(rest)
		}
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "Digest:"); ok {
			digest = strings.TrimSpace(rest)
		}
	}
	if pushed == "" || digest == "" {
		return "", fmt.Errorf("unexpected helm push output:\n%s", out)
	}
	return pushed + "@" + digest, nil
}

func (m *AppBase) helmPackage(ctx context.Context, version, imageDigest string) (*dagger.Container, error) {
	digest := digestRef.FindString(imageDigest)
	if digest == "" {
		return nil, fmt.Errorf("image digest %q has no sha256 digest", imageDigest)
	}
	chart := m.Source.Directory(m.ChartDir)
	values, err := chart.File("values.yaml").Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s/values.yaml: %w", m.ChartDir, err)
	}
	loc := digestLine.FindStringSubmatchIndex(values)
	if loc == nil {
		return nil, fmt.Errorf("%s/values.yaml has no image digest key", m.ChartDir)
	}
	values = values[:loc[3]] + " " + digest + values[loc[1]:]
	chartVersion := strings.TrimPrefix(version, "v")
	return dag.Container().From(helmImage).
		WithDirectory("/chart", chart.WithNewFile("values.yaml", values)).
		WithExec([]string{"helm", "package", "/chart", "--version", chartVersion, "--app-version", version, "--destination", "/out"}), nil
}
