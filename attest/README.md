# attest

A small, tested Go tool that signs and verifies check attestations: an SSH
signature over the git tree a pre-push run checked, stored as a git note, and
verified in CI so attested pushes skip re-running checks.
