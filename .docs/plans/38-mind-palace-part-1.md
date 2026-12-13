# 38. mind_palace part 1

## Why

Every repository's harness now lives in `mind_palace` (skills, session hook, synced scripts and
conventions), and repos are cut one by one to a short setup with no `.docs/workflows/` directory,
per-profile rule enforcement (`rules=none` on personal apps), and shared `cinch` settings kept
equal by `make sync`.

Four blockers in cinch prevent cutting the first repo:

1. `cinch check` refuses a repository whose `.githooks/` shims are in place without `.docs/workflows/`
   pages (`generated` reports every workflow file missing).
2. `cinch init` renders `.docs/workflows/` pages, so a fresh clone whose session hook activates
   hooks via `cinch init` would recreate deleted workflow pages.
3. There is no switch to turn off rule-marker enforcement for `rules=none` repos across manual
   `cinch check`, pre-commit hooks, `--only rules`, `cinch owes` and `cinch next`.
4. `cinch.yml` cannot inherit shared settings (`commit.pattern`, `commit.squash`, `commit.merge`,
   `plans`) from a synced file, forcing every repo to duplicate them.

Nothing is removed from cinch in this plan (`render`, `upgrade`, `workflow(s)`, `index`, etc. stay
until part 2, after every consumer repo is cut).

## Design

### Optional workflow pages in `generated`

`renderAll` continues to produce both `.docs/workflows/*` pages and `.githooks/*` shims, marking
workflow pages optional. `checkGenerated` skips an optional file when it is absent (`fs.ErrNotExist`
or omitted from the staged index). A workflow page that IS present is still checked byte-for-byte
against a fresh render, and an orphaned generated workflow page is still reported. Hook shims
remain required: a missing or edited hook shim is a `generated` finding.

### `cinch init` writes hook shims only

`cinch init` writes `cinch.yml` (if absent), writes only the hook shims under `paths.hooks`, sets
`core.hooksPath` in a git repo, ensures the `AGENTS.md` pointer (unless `agents.pointer: false`),
and prints its closing summary without a workflow count. It never creates `.docs/workflows/` and
never deletes existing workflow pages in an uncut repo. `cinch render` and `cinch upgrade` stay
unchanged.

### `rules.enforce: false`

`rules.enforce` is a boolean setting in `cinch.yml` (default `true`; `false` disables enforcement,
matching `agents.pointer: false`). When `rules.enforce: false`:

- Every `cinch check` run (manual, `--staged`, `--changed`, `--only rules`, and `pre-commit`) skips
  the `rules` check with a `skip` line and zero findings, without scanning markers.
- `cinch owes` and the pre-commit hook's `owes` block print nothing and exit 0 without scanning
  markers.
- `cinch next` does not scan markers and does not tag rules `(no test yet)`; if a task happens to
  name a rule ID, `next` reads its text from rule docs only.

### Shared settings file (`extends`)

`cinch.yml` may set a top-level `extends: <path>` key naming one shared YAML file relative to the
repo root (inside the repository, via `filepath.IsLocal`). Cinch loads that file as the base
manifest and overlays `cinch.yml`'s own keys on top:

- Mappings merge key by key (because the manifest flattens mappings to dotted keys).
- A scalar or list in `cinch.yml` replaces the base file's value for that key.
- One level only: if the shared file itself sets `extends`, manifest loading fails.
- A missing or unreadable shared file fails manifest loading and surfaces as a `cinch check`
  failure.
- In staged mode (`--staged` and `pre-commit`), the shared file is read from the index snapshot,
  and an untracked shared file forces a snapshot just like an untracked `cinch.yml`.

## Tasks

### T1: `cinch check` stops requiring `.docs/workflows/` pages
**Status:** [x]
**Files:** `internal/cinch/render.go` (`renderFile.optional` set on workflow pages, false on hook
shims), `internal/cinch/checks_misc.go` (`checkGenerated` skips absent optional files),
`internal/cinch/checks_misc_test.go` (missing hook shim still caught; missing workflow dir/page is
clean; present hand-edited workflow still caught), `internal/cinch/staged_test.go` (staged missing
hook shim caught; staged repo without workflows passes), `.docs/rules.md` (update CINCH-001),
`.docs/architecture.md`, `README.md`.
**Rules:** CINCH-001, CINCH-002, CINCH-006
**Verify:** `make test TESTFLAGS='-run "TestSeededDefectGenerated|TestCheckGenerated|TestStaged"'`,
then `make check` and `make test`.

See [optional workflow pages in `generated`](#optional-workflow-pages-in-generated).

### T2: `cinch init` stops rendering `.docs/workflows/` pages
**Status:** [x]
**Files:** `internal/cinch/init.go` (`CmdInit` writes only `buildHookShims` via
`writeRenderedFiles` instead of calling `CmdRender`; `printInitSummary` drops the workflow count),
`internal/cinch/init_test.go` (verify `init` writes hook shims and never creates
`.docs/workflows/`, leaves existing workflow pages alone, updates summary assertion, add
`CINCH-029` test), `main.go` (help line for `init`), `.docs/rules.md` (CINCH-029),
`.docs/architecture.md`, `README.md`.
**Rules:** CINCH-029, CINCH-003, CINCH-008
**Verify:** `make test TESTFLAGS='-run "TestCmdInit|TestCmdRender"'`, then `make check` and
`make test`.

See [`cinch init` writes hook shims only](#cinch-init-writes-hook-shims-only).

### T3: `rules.enforce: false` switch for `rules=none` repos
**Status:** [x]
**Files:** `internal/cinch/rules.go` (`rulesEnforceKey`, `rulesEnforced`),
`internal/cinch/check.go` (skip `rules` check when `!rulesEnforced(m)`),
`internal/cinch/owes.go` (`CmdOwes` and `hookOwes` no-op when `!rulesEnforced(m)`),
`internal/cinch/next.go` (`nextRules` reads rule docs without marker scan or `(no test yet)` when
`!rulesEnforced(m)`), `internal/cinch/check_test.go`, `internal/cinch/owes_test.go`,
`internal/cinch/next_test.go` (`CINCH-030` tests across manual check, `--only rules`, pre-commit,
`owes`, `hookOwes`, `next`), `.docs/rules.md` (`owns:` adds `internal/cinch/check.go`; CINCH-030),
`.docs/architecture.md`, `README.md`.
**Rules:** CINCH-030
**Verify:** `make test TESTFLAGS='-run "TestRulesEnforce|TestCheck|TestOwes|TestCmdNext"'`, then
`make check` and `make test`.

See [`rules.enforce: false`](#rulesenforce-false).

### T4: Shared settings file (`extends: cinch.shared.yml`)
**Status:** [x]
**Files:** `internal/cinch/manifest.go` (`extends` key loading, `IsLocal` check, one-level-only
guard, missing-file error, key-by-key map merge with scalar/list replacement),
`internal/cinch/staged.go` (fast-path guard when the extended file is untracked on disk),
`internal/cinch/manifest_test.go`, `internal/cinch/check_test.go`, `internal/cinch/staged_test.go`
(`CINCH-031` tests), `.docs/rules.md` (`owns:` adds `internal/cinch/manifest.go`; delete
CINCH-031's ignore line), `.docs/architecture.md`, `README.md`.
**Rules:** CINCH-031
**Verify:** `make test TESTFLAGS='-run "TestManifest|TestExtends|TestCheck|TestStaged"'`, then
`make check` and `make test`.

See [shared settings file (`extends`)](#shared-settings-file-extends).

### T5: Cut a release for `mind_palace`
**Status:** [?]
**Files:** `VERSION` (bumped on merge).
**Owner:** cut a release (`make ship`) with these changes so `mind_palace`'s seed can require it
in `require.cinch` and repo cuts can begin.
