# attest

Signs and verifies check attestations. A pre-push hook runs the checks on the
exact git tree being pushed, signs a short statement with an SSH key, and
stores it as a git note on that tree under `refs/notes/checks`. CI verifies the
note and skips the checks it vouches for. Standard library only; it shells out
to `git` and `ssh-keygen`.

## What a valid note proves

Someone holding a key listed in `.attest/allowed_signers` **on `main`** said
that the named checks passed on exactly this tree, with this Dagger module and
engine. The note is keyed by tree, so merges, squashes, tags and message-only
amends with the same content reuse it.

It does not prove the checks ran honestly or in a clean environment, and it is
not a control against PR authors: a PR can edit its own workflow. Branch
protection and review are the control. The aim is skipping duplicate work.
A missing or invalid note is always safe: CI runs the checks.

## Commands

```
attest run         [--rev HEAD] [--remote origin] [--check-cmd "dagger check"]
attest sign        [--rev HEAD | --tree SHA] [--key K] [--identity ID] [--checks lint,test]
attest verify      [--rev HEAD | --tree SHA] [--allowed-from origin/main | --allowed-signers FILE]
                   [--require-checks lint,test] [--module M]
attest push-notes  [--remote origin]
attest init        [--key K.pub] [--identity ID] [--write]
common: --dir (app directory in the repo), --notes-ref, --namespace app-base-checks
```

- `run` is the hook's work for one pushed commit. If the tree already has a
  valid note, it only makes sure the notes are on the remote. Otherwise it
  extracts `git archive <tree>` (never the working directory), runs the check
  command there, signs, and pushes the notes. Failed checks exit 1, which
  blocks the push. A missing key or a signing failure only warns.
- `push-notes` fetches the remote notes into `refs/notes/checks-remote`,
  merges them with `-s ours` (two notes on one tree are both valid; `union`
  would make one invalid note), pushes with `--no-verify`, and retries.
- `verify` reads `allowed_signers` from `--allowed-from` (default
  `origin/main`), never from the commit being checked.

Exit codes for `verify`: **0** valid, **1** present but invalid, **2** no
note, **3** error (no `allowed_signers`, bad flags). One line on stderr says
why. `run` exits 0 when the push may go ahead, 1 when checks failed, 3 on error.

Settings come from flags, then repo-local git config: `attest.key`
(`$ATTEST_KEY`), `attest.identity` (`$ATTEST_IDENTITY`, else `user.email`),
`attest.checks`, `attest.checkCmd`, `attest.dir`, `attest.allowedFrom`,
`attest.bin`.

## One-time setup per machine

`attest init` prints these steps:

```sh
ssh-keygen -t ed25519 -C "attest $(hostname -s)" -f ~/.ssh/attest_ed25519
ssh-add --apple-use-keychain ~/.ssh/attest_ed25519
git config attest.key ~/.ssh/attest_ed25519.pub   # sign through the agent
git config attest.identity you@example.com
```

Then commit its `allowed_signers` line to `.attest/allowed_signers` on `main`
(`attest init --write` appends it to the working tree). Use a dedicated key,
not the commit signing key: it can be revoked by deleting one line.

## In an app

Apps pin the tool in `go.mod` and run it with `go tool attest`:

```sh
go get -tool github.com/jwhumphries/app-base/attest@v0.1.0
task setup
```

The module lives in a subdirectory, so its versions are tags named
`attest/vX.Y.Z`; the plain `vX.Y.Z` app-base tags do not version it. Until such
a tag exists, a pseudo-version of a `main` commit works
(`go get -tool github.com/jwhumphries/app-base/attest@main`). The template
apps in this repo have no tool directive, because a `replace ../attest` would
break `go mod download` inside Dagger, which only sees the app directory.
There, `task setup` builds `../attest` into `bin/attest` and sets
`attest.bin`.

## CI

CI checks out the PR head SHA (not the merge ref), fetches `main` and
`refs/notes/checks` at depth 1, and verifies `HEAD^{tree}` against `main`'s
`allowed_signers`. The verify step runs inline in app-base's reusable workflow
with `git` and `ssh-keygen`, so the verifier never comes from the PR checkout.
Anything but a valid note runs the checks.

## Tests

`go test ./...` builds throwaway repos, a bare remote and ed25519 keys in temp
directories, with `GIT_CONFIG_GLOBAL=/dev/null` and no `SSH_AUTH_SOCK`. The
hook tests run `../spa/.githooks/pre-push` and `../templ/.githooks/pre-push`.
