# CI

Checks run once, on the laptop, before a push. CI verifies a signed note that
says they passed on the exact tree and skips them. When there is no valid
note (Renovate, `git push --no-verify`, a new laptop key), CI runs the same
checks itself.

## End to end

1. `task setup` (once per clone) points git at `.githooks/pre-push`.
2. `git push` runs the hook. For each pushed commit, `attest run` exports
   `git archive <tree>`, runs `dagger check` there, signs a statement
   (`attest-v1`, tree, checks, Dagger module and engine, signer) with the
   machine's SSH key, stores it as a note on the **tree** under
   `refs/notes/checks`, and pushes the notes before the branch. Failed checks
   block the push. See `attest/README.md`.
3. The app's `.github/workflows/ci.yml` calls app-base's reusable
   `checks.yml` on `pull_request`. It checks out the PR head commit (not the
   merge ref), fetches `main` and `refs/notes/checks` at depth 1, and
   verifies the note for `HEAD^{tree}` against `.attest/allowed_signers`
   read from `main`, inline with git and `ssh-keygen`. The verifier comes
   from the pinned app-base workflow, never from the PR's files.
4. Valid note: the step **Skip checks (attestation verified)** runs and the
   job ends in seconds. Anything else (no signers on `main`, no note, bad
   signature, a required check missing): **Run checks (no valid
   attestation)** installs the Dagger CLI at `engineVersion` from the app's
   `dagger.json` and runs `dagger check`. The job summary says which path
   ran and why.
5. On a `v*` tag, `release.yml` verifies again for the tagged tree, so a
   squash or merge result that was never attested is checked before it is
   published.

## Inputs

`checks.yml`: `working-directory` (default `.`), `required-checks`
(`lint,test`), `allowed-signers-path` (default
`<working-directory>/.attest/allowed_signers`). Output: `verified`.

The Dagger CLI version is read from `dagger.json`'s `engineVersion`, so
Renovate's Dagger PR moves the engine and CI together.

## What a pass proves

A key listed on `main` claimed these checks passed on this tree. It does not
prove the checks ran honestly, and it is not a control against PR authors: a
PR can edit its own `ci.yml`. Branch protection and review are the control.
A missing or broken note only costs CI minutes.

## Branch protection

Protect `main`: require a pull request and the status check
`checks / checks`, and turn on "require branches to be up to date" so the
attested head tree is the tree that merges. Allow auto-merge if Renovate
should merge its own PRs.

## Renovate

Renovate does not run the hook, so its PRs have no note and CI runs
`dagger check` (cold, about 2-5 minutes). When that passes and the check is
required, auto-merge proceeds. A human PR pushed through the hook skips the
checks; the job takes about 7 seconds instead of minutes.

## Pinning

Callers pin by commit with the tag as a comment, which Renovate updates:

```yaml
uses: jwhumphries/app-base/.github/workflows/checks.yml@<40-hex sha> # vX.Y.Z
```

The template apps' callers in `spa/` and `templ/` are inert inside app-base:
GitHub only runs workflows in the repository's top-level `.github/workflows`.

## Testing the workflows

`task workflows:check` at the app-base root runs actionlint (with
shellcheck) on every workflow, including the template callers, runs the
inline verify step against throwaway repos and keys alongside `attest
verify`, and lints both charts. CI runs the same in the `workflows` job.
