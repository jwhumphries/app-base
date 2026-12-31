package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"dagger/tests/internal/dagger"
)

const litestreamDBVar = "BLANK_SLATE_DB_PATH"

func (m *Tests) litestreamRelease() *dagger.Container {
	return dag.AppBase(dagger.AppBaseOpts{
		Source: m.Template, AppName: "blank-slate", DataDir: "/data", ChownData: true, LitestreamDbVar: litestreamDBVar,
	}).Release()
}

// LitestreamOff checks that nothing of Litestream is in a default image.
func (m *Tests) LitestreamOff(ctx context.Context) error {
	ctr := spa(m.spaSource()).Release()
	entrypoint, err := ctr.Entrypoint(ctx)
	if err != nil {
		return err
	}
	if got := strings.Join(entrypoint, " "); got != "/usr/local/bin/spa-fixture" {
		return fmt.Errorf("entrypoint = %q, want the app", got)
	}
	out, err := ctr.WithExec([]string{"ls", "/usr/local/bin", "/etc"}).Stdout(ctx)
	if err != nil {
		return err
	}
	if strings.Contains(out, "litestream") {
		return fmt.Errorf("image has Litestream files:\n%s", out)
	}
	return nil
}

func (m *Tests) LitestreamRefusesToStart(ctx context.Context) error {
	ctr := m.litestreamRelease().WithEnvVariable(litestreamDBVar, "/data/app.db").WithEnvVariable("BUCKET_NAME", "backups")
	version := []string{"--version"}
	failed := ctr.WithExec(version, dagger.ContainerWithExecOpts{UseEntrypoint: true, Expect: dagger.ReturnTypeFailure})
	msg, err := failed.Stderr(ctx)
	if err != nil {
		return err
	}
	if err := wantContains(msg, "refusing to start without backups",
		"not set: LITESTREAM_PATH AWS_ENDPOINT_URL_S3 AWS_REGION AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY"); err != nil {
		return err
	}
	optedOut := ctr.WithEnvVariable("LITESTREAM_DISABLED", "true").
		WithExec(version, dagger.ContainerWithExecOpts{UseEntrypoint: true})
	out, err := optedOut.Stdout(ctx)
	if err != nil {
		return err
	}
	warning, err := optedOut.Stderr(ctx)
	if err != nil {
		return err
	}
	return wantContains(out+warning, "blank-slate version dev", "WITHOUT backups")
}

// LitestreamRestores writes a row, stops the app, and reads the row back from
// a second container that starts with an empty /data.
func (m *Tests) LitestreamRestores(ctx context.Context) (err error) {
	const key, secret, note = "test-key", "test-secret", "survives a lost volume"
	s3, err := dag.Container().From(s3Image).
		WithEnvVariable("ROOT_ACCESS_KEY", key).
		WithEnvVariable("ROOT_SECRET_KEY", secret).
		WithExposedPort(7070).
		AsService(dagger.ContainerAsServiceOpts{Args: []string{
			"sh", "-c", "mkdir -p /s3/backups && exec versitygw --port :7070 --region auto posix /s3",
		}}).Start(ctx)
	if err != nil {
		return err
	}
	defer func() { _, stopErr := s3.Stop(ctx); err = errors.Join(err, stopErr) }()

	app := m.litestreamRelease().
		WithServiceBinding("s3", s3).
		WithEnvVariable(litestreamDBVar, "/data/app.db").
		WithEnvVariable("BUCKET_NAME", "backups").
		WithEnvVariable("LITESTREAM_PATH", "app").
		WithEnvVariable("AWS_ENDPOINT_URL_S3", "http://s3:7070").
		WithEnvVariable("AWS_REGION", "auto").
		WithEnvVariable("AWS_ACCESS_KEY_ID", key).
		WithEnvVariable("AWS_SECRET_ACCESS_KEY", secret).
		// Without this Dagger may reuse the write below from an earlier session.
		WithEnvVariable("TEST_RUN", time.Now().String())
	useEntrypoint := dagger.ContainerAsServiceOpts{UseEntrypoint: true}

	first, err := app.AsService(useEntrypoint).Start(ctx)
	if err != nil {
		return err
	}
	// Litestream opens a new database up to a second after the app creates it,
	// so wait for the first upload; stopping uploads the rest.
	_, err = app.WithServiceBinding("app", first).
		WithExec([]string{
			"wget", "-qO-", "--header", "Content-Type: application/json", "--header", "Sec-Fetch-Site: same-origin",
			"--post-data", `{"body":"` + note + `"}`, "http://app:8080/api/notes",
		}).
		WithExec([]string{
			"timeout", "60", "sh", "-c", "until litestream ltx -level all /data/app.db | grep -q '^[0-9]'; do sleep 0.2; done",
		}).
		Sync(ctx)
	if _, stopErr := first.Stop(ctx); err != nil || stopErr != nil {
		return errors.Join(err, stopErr)
	}

	// The variable makes this a new service with its own empty /data.
	second := app.WithEnvVariable("TEST_CONTAINER", "2").AsService(useEntrypoint)
	notes, err := fetch(ctx, second, "/api/notes")
	if err != nil {
		return err
	}
	return wantContains(notes, note)
}
