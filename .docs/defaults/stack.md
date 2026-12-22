<!-- stack: go-cli -->
# Go CLI Conventions

How a Go command-line tool is written and released. Read this before touching Go code.
Repo-specific overrides in `AGENTS.md` win.

## Starting a project

- One executable per repo unless noted otherwise.
- `main` only dispatches: parse, call one command, exit with its code (`var version = "dev"`).
  Logic lives in packages that tests can call without running the binary.
- Stdlib `testing` only, no assertion library.

## Writing and changing code

### Commands, output and exit codes

- Packages below the commands are silent: only a command writes to stdout or stderr.
- Commands return an exit code or error; only `main` calls `os.Exit`.
- Exit codes: `0` ok, `1` failure/findings, `2` usage error (usage goes to stderr).
- stdout carries command output (pipeable); progress, warnings and errors go to stderr
  (`<binary> <command>: <what went wrong>`). Single quotes around commands in messages (`'make check'`).
- Inject network/model clients as interfaces or function values so tests use fakes.
- `<binary> version` prints `<name> <version>`.

### Config and errors

- Read config in one place, validate at start, never give secrets a default, and skip loading
  config for commands that don't need it (`version`, `--help`).
- Expose sentinels or typed errors for branching (`errors.Is`/`errors.As`); wrap others with
  `fmt.Errorf("...: %w", err)`.

### Tests

- Table tests use `cases` / `tc` with `t.Run(name, ...)` and `got`/`want`.
- Use `t.TempDir()` and `t.Context()`. Capture stdout, stderr, and exit code when testing commands.
- No live network or model calls (`httptest` or fakes). New commands/checks ship with tests.

### Release

- If using goreleaser, test config changes with `goreleaser release --snapshot --clean` before tagging.
- Releases and tags are the owner's.

### Style

- **Exports:** export only what another package needs; unexported types get unexported fields.
- **Struct placement:** group types near the top after `const`/`var` blocks.
- **Paths:** name repo root `repoRoot`, docs root `docsRoot` (in order `(repoRoot, docsRoot)`).
- **Spelled-out names:** `buffer`, `temp`, `lineNumber` (keep idioms `err`, `ok`, `i`/`j`/`n`,
  `r`/`w`/`f`/`d`, `fn`, `re`, `b`).
- **`Error` suffix** for functions named after error-shaped things; sentinels are `ErrX`.
- **Imports:** one grouped `import (...)` block (stdlib, blank line, third-party and local).
