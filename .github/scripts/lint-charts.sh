#!/usr/bin/env bash
# helm lint and helm template for each flavor's chart, in the Helm image the
# Dagger module pins, and assert the image is rendered by digest when set and
# that Recreate clears rollingUpdate.
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
image="$(sed -n 's/^[[:space:]]*helmImage = "\(.*\)"$/\1/p' "$root/dagger/images.go")"
[ -n "$image" ] || { echo "no helmImage in dagger/images.go"; exit 1; }
digest="sha256:$(printf '0%.0s' $(seq 64))"
helm() { docker run --rm -v "$root:/repo:ro" -w /repo "$image" "$@"; }

for flavor in spa templ; do
  chart="$flavor/chart"
  helm lint --strict "$chart"
  helm lint --strict "$chart" --set ingress.enabled=true --set existingSecret=app-env --set persistence.existingClaim=data
  helm template rel "$chart" > /dev/null
  out="$(helm template rel "$chart" --set image.digest="$digest" --set ingress.enabled=true --set existingSecret=app-env)"
  grep -q "image: \"ghcr.io/jwhumphries/blank-slate@$digest\"" <<< "$out" || { echo "$chart: image not rendered by digest"; exit 1; }
  grep -q "image: \"ghcr.io/jwhumphries/blank-slate:latest\"" <<< "$(helm template rel "$chart")" || { echo "$chart: tag fallback broken"; exit 1; }
  grep -A1 "type: Recreate" <<< "$out" | grep -q "rollingUpdate: null" || { echo "$chart: Recreate must null rollingUpdate for server-side apply"; exit 1; }
  echo "ok   $chart"
done
