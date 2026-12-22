# Landing and releasing

How work gets onto `main`, how the version moves and how a release is made.

## Branches

Trunk with tags: `main` is the only long-lived branch.

- Every change, however small, is made on a topic branch off `main` (`feature/`, `fix/`, `refactor/`,
  `perf/`, `ui/`, `chore/` or `docs/`), one per change. A hotfix is a `fix/` branch. A session that
  starts on `main`, or is assigned it as its working branch, creates a topic branch and says so.
- `make merge`, run from the topic branch, squashes it onto `main` as one commit `merge: <branch>`,
  runs the hooks on it, and leaves you on `main`. The topic branch is kept.
- Nothing else is committed on `main`. A conflicting squash stops on `main` with the files listed:
  resolve, `git add`, then `git commit -m "merge: <branch>"`.
- `make prune` lists local topic branches whose squash already landed on `main`; `make prune confirm=1`
  deletes them.

Commits on a topic branch follow the shared pattern (`.docs/defaults/general.md`). This repo uses few
scopes (for example `plans`, `harness`); the hook accepts any scope of the right shape.

## Hooks

`.githooks/*` are shims that `cinch init` writes; never edit them. They call `cinch hook <event>`, which
runs cinch's own checks and then the entries under `hooks.*` in `cinch.yml`. A fresh clone, a cloud
session included, has no hooks until `make install` or `cinch init` has run.

cinch runs on itself, so the message shapes below are its own `commit` check (CINCH-015, CINCH-016,
CINCH-020, CINCH-021). The shims exec the installed `cinch`: after changing a check or a template, run
`make install-bin` so they use the new build.

- **`pre-commit`** runs `cinch check`, then `make check`. A squash also runs `make test`
  (`scripts/pre-commit-merge-test.sh` does nothing unless `$GIT_DIR/SQUASH_MSG` exists).
- **`commit-msg`** checks the subject. On `main` it accepts only a squash named `merge: <branch>`
  (`commit.squash.main`, `commit.protect`), and nowhere a merge commit (`commit.merge: reject`), so no
  version bump is lost to a commit with two parents. The first commit on an unborn `main` and a commit
  on a detached HEAD pass.
- **`post-commit`** runs `scripts/post-commit-version-bump.sh`, which bumps the version and folds it into
  the squash with an `--amend --no-verify`; that amend runs no hooks.

## Version

One version, tag `v<x.y.z>`, in the root `VERSION` file. `scripts/version.sh` reads and writes it; never
edit it by hand. `make version` prints it. `make build`, `make run` and `make install-bin` stamp it into
`main.Version` (`VERSION_VAR` in the Makefile). goreleaser can't read make variables, so
`.goreleaser.yml` names the same variable in its `-X`: change both together. An unstamped build reads
`dev`.

The hook bumps only on `main`, only for a `merge: <prefix>/...` squash, and only if the squash touches a
path `cinch.yml` passes to the script (`main.go`, `internal/*`, `go.mod`, `go.sum`). The binary is
`main.go` plus `internal/`, the embedded non-`.go` templates included, so a change there bumps; docs, the
Makefile and CI do not.

| Squash subject | Bump |
|---|---|
| `merge: feature/...` | minor |
| `merge: fix/...`, `refactor/...`, `perf/...`, `ui/...` | patch |
| `merge: chore/...`, `docs/...` | none |
| major | by hand: `make version-major` |

A minor bump resets patch; a major bump resets both.

## Release

A release is the owner's to run.

```
make release     # tag v<version> on main, push main and the tag to origin
make ship        # the same: for cinch the release is the whole delivery
```

`make release` (`scripts/release.sh`) refuses to run off `main`, with uncommitted changes to tracked
files, or with a merge or squash in progress. It can be rerun: a tag already on `HEAD` is reported and
the push still happens; a tag on an older commit means nothing version-relevant has landed since, so
nothing is tagged and `main` is still pushed. It is a `make` target and not a git hook because a hook
would silently mint a near-permanent tag.

The `v<version>` tag push runs `.github/workflows/release.yml`, which runs goreleaser
(`.goreleaser.yml`): static binaries for linux, darwin and windows, archives, `checksums.txt` and a
changelog, published as the GitHub release that `install.sh` and `cinch upgrade` install from. The
workflow needs `contents: write` and the default `GITHUB_TOKEN`, no other secret. CI builds with the Go
version in `go.mod`, so bump it there. Test a config change with `goreleaser release --snapshot --clean`,
which publishes nothing.

`make merge` prints one line per step and a closing summary, and `make ship` a `==>` line per stage. A
failed step shows the tail of its log. `V=1` shows the full output; logs are kept in `.git/make-logs/`
(newest 50).
