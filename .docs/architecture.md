# Architecture
<!-- harness-template v2 -->

## System Overview

cinch is one Go binary (`main.go` at the repo root, module `cinch`) with no server, no database and
no network use beyond the self-update lookup in `selfupdate.go`. It reads a consumer repo's docs,
`cinch.yml` and source markers, and reports findings; the same binary renders the workflows and the
git-hook shims into a consumer and runs as the hook dispatcher those shims call.

| Part | Where | What it holds |
|---|---|---|
| Command switch | `main.go` | usage text, `switch os.Args[1]`, `var Version = "dev"` (stamped by `-ldflags`); logic is not here |
| Features | `internal/cinch/` | every command and check: `check.go` (the check runner and the staged-index snapshot in `staged.go`), `links.go`, `rules.go`, `plans.go`, `plantasks.go` (a plan read as tasks: the state and the task to build, the owner's and the commit's), `checks_misc.go` (commit, core, hooks), `render.go`, `init.go`, `upgrade.go`, `hook.go`, `impact.go`, `owes.go`, `next.go` (`cinch next`: the plan list, the task block, its linked sections and rule texts), `move.go`, `archive.go`, `selfupdate.go` |
| Embedded content | `internal/cinch/docs/` | the workflow templates (`templates/`) and the docs philosophy that `cinch render` writes into a consumer; product content, not this repo's own docs |
| Mechanism | `internal/gitutil`, `internal/mdscan`, `internal/semver`, `internal/concurrency`, `internal/output` | pure, silent helpers with no dependency on `cinch`'s types (`output` is terminal formatting and error printing) |
| Release | `.goreleaser.yml`, `.github/workflows/` | goreleaser builds static binaries when a `v<version>` tag is pushed; `test.yml` runs build, vet, tests and `go run . check` |

`internal/cinch` is consumed only by `main.go`; the package-boundary rule is in
[Conventions](conventions.md#package-boundaries). What cinch guarantees about itself is in
[Rules](rules.md) (`CINCH-001` and on), each bound to a test.

## How checks, hooks and render fit

- `cinch check` runs the checks (links, rules, index, plans, generated, commit, core, hooks) over
  the docs root, the source tree and `cinch.yml` (`rules.enforce: false` skips the `rules` check and
  stops `owes` and `next` from scanning markers). `--staged` checks the index snapshot, which is
  what the pre-commit hook uses.
- `cinch render` writes `.docs/workflows/*` from the embedded templates and `.githooks/*` shims,
  each stamped as generated; the `generated` check fails on a hand-edited copy or a missing hook
  shim, and does not require `.docs/workflows/` pages when absent. `cinch init` writes the hook
  shims, sets `core.hooksPath` and adds the AGENTS.md pointer; `cinch upgrade` re-renders after a
  reinstall.
- Git skips a shim without its executable bit, so while `core.hooksPath` names `paths.hooks` the
  `hooks` check fails on one, and writing the shims restores the bit (not on Windows). The
  pre-commit hook runs that check by default, but can't report its own shim: git never starts it.
- Each shim execs the installed `cinch hook <event>`. cinch runs its own checks for the event, then
  the scripts registered under `hooks.*` in `cinch.yml` (here `make check`, the squash-only test
  run, and the post-commit version bump). The pre-commit hook also prints the `owes` block, read
  from the same index snapshot as the checks; it is advisory and never moves the exit code.
- `cinch next` is print-only: it reads the live plans from the working tree through `plantasks.go`,
  and the rule texts through the same scan as `cinch rules --json`, and writes to stdout.
- cinch checks itself: this repo's `cinch.yml` and `.docs/` are the proof, and `go run . check` runs
  them from source in CI. The hooks run the installed binary, so `make install-bin` after changing
  checks or templates.

## Environment

No ports and no environment variables of its own. `cinch.yml` holds the repo's settings (and may
set `extends: <path>` to inherit one repo-local shared YAML file, loaded and merged in
`manifest.go`); the Makefile parameter block holds the binary name and `BIN_DIR`.
