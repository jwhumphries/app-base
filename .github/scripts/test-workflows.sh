#!/usr/bin/env bash
# Tests the reusable workflows' inline attestation steps: the checks job must be
# identical in checks.yml and release.yml, and its fetch and verify scripts,
# extracted with yq and run as GitHub runs them, must agree with `attest verify`
# on valid, missing, tampered and wrong-key notes. The release settings step
# must accept only vX.Y.Z tags, and every job that installs Dagger must log in
# to Docker Hub first. Dagger secrets must name a scheme. Needs git, ssh-keygen, yq (mikefarah), go.
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
wf="$root/.github/workflows"
fails=0

if ! diff <(yq '.jobs.checks' "$wf/checks.yml") <(yq '.jobs.checks' "$wf/release.yml"); then
  echo "FAIL: jobs.checks differs between checks.yml and release.yml"
  fails=1
fi

# Every job that installs Dagger logs in to Docker Hub first, so the engine's
# docker.io pulls are not anonymous when the caller passes the secrets.
for f in checks.yml release.yml ci.yml; do
  missing="$(yq '.jobs | to_entries[] | select(.value.steps[]?.uses // "" | test("^dagger/dagger-for-github@"))
    | select(([.value.steps[] | select(.uses // "" | test("^(docker/login-action|dagger/dagger-for-github)@")) | .uses][0] // "")
      | test("^docker/login-action@") | not) | .key' "$wf/$f")"
  if [ -n "$missing" ]; then
    echo "FAIL: $f jobs install Dagger without a Docker Hub login first: ${missing//$'\n'/ }"
    fails=1
  fi
done

# Dagger 1.0 rejects secrets without a full scheme, and only a release runs them.
if grep -nE -- '--token +"?(env|file|cmd):([^/]|/[^/])' "$wf"/*.yml; then
  echo "FAIL: Dagger secrets need a scheme such as env://NAME"
  fails=1
fi

t="$(mktemp -d)"
trap 'rm -rf "$t"' EXIT
mkdir "$t/home"
export HOME="$t/home" GIT_CONFIG_GLOBAL="$t/gitconfig" GIT_CONFIG_NOSYSTEM=1
unset SSH_AUTH_SOCK GIT_DIR GIT_WORK_TREE
git config --global user.name test
git config --global user.email test@example.com
git config --global init.defaultBranch main
git config --global commit.gpgsign false
git config --global tag.gpgsign false

go build -C "$root/attest" -o "$t/attest" .
step() { yq ".jobs.checks.steps[] | select(.name == \"$1\") | .run" "$wf/checks.yml" > "$t/$2.sh"; }
step "Fetch attestations and main's signers" fetch
step "Verify attestation" verify
NS="$(yq '.jobs.checks.steps[] | select(.id == "verify") | .env.NS' "$wf/checks.yml")"
SIG_BEGIN="$(yq '.jobs.checks.steps[] | select(.id == "verify") | .env.SIG_BEGIN' "$wf/checks.yml")"
export NS SIG_BEGIN

mkdir "$t/keys"
for k in dev attacker; do ssh-keygen -q -t ed25519 -N "" -C "$k" -f "$t/keys/$k"; done
git init -q --bare "$t/remote.git"
git clone -q "$t/remote.git" "$t/dev" 2>/dev/null
cd "$t/dev"
mkdir .attest
printf '# trusted keys\ndev namespaces="%s" %s\n' "$NS" "$(cat "$t/keys/dev.pub")" > .attest/allowed_signers
echo base > app.txt
git add -A && git commit -qm base && git push -q origin main

sign() { "$t/attest" sign --rev HEAD --key "$t/keys/$1" --identity "$2" --checks "$3" 2>/dev/null; }
push() { git push -q origin "HEAD:refs/heads/$1"; "$t/attest" push-notes --remote origin >/dev/null 2>&1; }
branch() { git checkout -q -b "$1" main; echo "$1" > app.txt; git commit -qam "$1"; }

branch valid; sign dev dev lint,test; push valid
branch missing; push missing
branch tampered; sign dev dev lint,test
tree="$(git rev-parse 'HEAD^{tree}')"
git notes --ref=checks show "$tree" | sed 's/^time .*/time 2000-01-01T00:00:00Z/' > "$t/tampered"
git notes --ref=checks add -f -C "$(git hash-object -w "$t/tampered")" "$tree" 2>/dev/null
push tampered
branch wrongkey; sign attacker dev lint,test; push wrongkey
branch branchkey
printf 'attacker namespaces="%s" %s\n' "$NS" "$(cat "$t/keys/attacker.pub")" >> .attest/allowed_signers
git commit -qam "add attacker key"; sign attacker attacker lint,test; push branchkey
branch lintonly; sign dev dev lint; push lintonly

ci() {
  local name="$1" want="$2" dir="$t/ci-$1" got tool
  git init -q "$dir"
  (
    cd "$dir"
    git remote add origin "$t/remote.git"
    git fetch -q --depth=1 origin "refs/heads/$name"
    git checkout -q FETCH_HEAD
    : > out; : > summary
    WORKDIR=. REQUIRED=lint,test ALLOWED_PATH='' GITHUB_OUTPUT=out GITHUB_STEP_SUMMARY=summary \
      bash --noprofile --norc -eo pipefail "$t/fetch.sh" >log 2>&1
    WORKDIR=. REQUIRED=lint,test ALLOWED_PATH='' GITHUB_OUTPUT=out GITHUB_STEP_SUMMARY=summary \
      bash --noprofile --norc -eo pipefail "$t/verify.sh" >>log 2>&1
  )
  got="$(sed -n 's/^verified=//p' "$dir/out")"
  tool=false
  (cd "$dir" && "$t/attest" verify --require-checks lint,test >/dev/null 2>&1) && tool=true
  if [ "$got" = "$want" ] && [ "$tool" = "$want" ]; then
    echo "ok   $name: verified=$got ($(sed -n 's/^reason=//p' "$dir/out"))"
  else
    echo "FAIL $name: workflow verified=$got, attest verify=$tool, want $want"
    sed 's/^/     /' "$dir/log"
    fails=1
  fi
}

ci valid true
ci missing false
ci tampered false
ci wrongkey false
ci branchkey false
ci lintonly false

# Revoking every key on main makes the same valid note fall through.
cd "$t/dev" && git checkout -q main
echo "# trusted keys" > .attest/allowed_signers
git commit -qam "revoke keys" && git push -q origin main
git push -q origin "valid:refs/heads/revoked"
ci revoked false

# The release settings step, run in each flavor as GitHub would.
yq '.jobs.publish.steps[] | select(.id == "settings") | .run' "$wf/release.yml" > "$t/settings.sh"
settings() {
  local flavor="$1" tag="$2" want="$3" got
  : > "$t/out"
  got="$(cd "$root/$flavor" && REF_TYPE=tag TAG="$tag" OWNER=JWHumphries IMAGE="" CHART_REGISTRY="" GITHUB_OUTPUT="$t/out" \
    bash --noprofile --norc -eo pipefail "$t/settings.sh" >/dev/null 2>&1 && grep -E '^(tags|image)=' "$t/out" | cut -d= -f2- | paste -sd' ' - || echo error)"
  if [ "$got" = "$want" ]; then echo "ok   settings $flavor $tag: $got"; else echo "FAIL settings $flavor $tag: got $got, want $want"; fails=1; fi
}
for flavor in spa templ; do
  settings "$flavor" v1.2.3 "v1.2.3,latest ghcr.io/jwhumphries/blank-slate"
  settings "$flavor" v1.2.3-rc.1 "v1.2.3-rc.1 ghcr.io/jwhumphries/blank-slate"
  settings "$flavor" 1.2.3 error
done

exit "$fails"
