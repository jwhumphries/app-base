package main

import (
	"fmt"
	"regexp"

	"dagger/app-base/internal/dagger"
)

const litestreamEntrypoint = "/usr/local/bin/with-litestream"

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// The credentials stay out of the file: Litestream reads AWS_ACCESS_KEY_ID
// and AWS_SECRET_ACCESS_KEY itself.
const litestreamConfig = `snapshot:
  retention: 168h
heartbeat-url: '${LITESTREAM_HEARTBEAT_URL}'
dbs:
  - path: '${%s}'
    restore-if-db-not-exists: true
    replica:
      type: s3
      bucket: '${BUCKET_NAME}'
      path: '${LITESTREAM_PATH}'
      endpoint: '${AWS_ENDPOINT_URL_S3}'
      region: '${AWS_REGION}'
`

// Litestream expands an unset variable to nothing, so check them first. It
// splits -exec like a shell, so quote the arguments.
const litestreamScript = `#!/bin/sh
set -eu
app='%s'
if [ "${LITESTREAM_DISABLED:-}" = true ]; then
  echo "with-litestream: LITESTREAM_DISABLED=true, running WITHOUT backups" >&2
  exec "$app" "$@"
fi
missing=
for name in %s BUCKET_NAME LITESTREAM_PATH AWS_ENDPOINT_URL_S3 AWS_REGION AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY; do
  [ -n "$(printenv "$name")" ] || missing="$missing $name"
done
if [ -n "$missing" ]; then
  echo "with-litestream: refusing to start without backups; not set:$missing (LITESTREAM_DISABLED=true runs without backups)" >&2
  exit 1
fi
for arg; do
  app="$app '$(printf %%s "$arg" | sed "s/'/'\\\\''/g")'"
done
exec litestream replicate -config /etc/litestream.yml -exec "$app"
`

func withLitestream(ctr *dagger.Container, platform dagger.Platform, binPath, dbVar string) (*dagger.Container, error) {
	if !envName.MatchString(dbVar) {
		return nil, fmt.Errorf("litestreamDbVar %q: want the name of an environment variable, such as MY_APP_DB_PATH", dbVar)
	}
	bin := dag.Container(dagger.ContainerOpts{Platform: platform}).From(litestreamImage).
		File("/usr/local/bin/litestream")
	return ctr.
		WithFile("/usr/local/bin/litestream", bin, dagger.ContainerWithFileOpts{Permissions: 0o755}).
		WithNewFile("/etc/litestream.yml", fmt.Sprintf(litestreamConfig, dbVar), dagger.ContainerWithNewFileOpts{Permissions: 0o644}).
		WithNewFile(litestreamEntrypoint, fmt.Sprintf(litestreamScript, binPath, dbVar), dagger.ContainerWithNewFileOpts{Permissions: 0o755}), nil
}
