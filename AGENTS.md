# AGENTS.md

cinch is a Go command-line tool that checks the operational docs governing a repository (links,
numbered rules bound to tests, plans, git hook shims, commit shapes) and writes the git hooks that keep
them honest; it runs on its own repo. One binary (`main.go` plus `internal/`), no server, published as
GitHub releases built by goreleaser from a `v<version>` tag.

## Working here

- **Never commit to `main`.** Every change is made on a topic branch off `main` (`feature/`, `fix/`,
  `refactor/`, `perf/`, `ui/`, `chore/` or `docs/`) and lands with `make merge`, a squash
  ([Landing](.docs/landing.md)). A session that starts on `main` creates a branch and says so.
- **Releasing is the owner's.** `make release` and `make ship` push `main` and a tag, and the tag push
  publishes the GitHub release. When a change needs a release, say so in an `**Owner:**` line on the task.
- **Numbered rules are enforced.** What cinch guarantees is in `.docs/rules.md` (`CINCH-nnn`). The test
  that enforces a rule carries a `cinch:rule <ID>` comment. Changing a behavior a rule describes updates
  the rule and its test together; a new invariant a reader couldn't recover from the code gets a new rule.
- **The hooks run the installed `cinch`**, not the source: after changing a check or a template, run
  `make install-bin` to test them against the new build.
- Run `cinch init` on a fresh clone to enable the git hooks.

## Exceptions

- **Approved dependencies:** `golang.org/x/term`, `gopkg.in/yaml.v3` and `golang.org/x/sys` (indirect).
  Anything else needs the owner's approval first.
- **`var Version`, exported,** in `main.go`, where the defaults have `var version`.

## Docs

- `.docs/architecture.md`: the packages, the commands, how checks, hooks and render fit, and the code
  conventions the defaults don't cover
- `.docs/rules.md`: cinch's own numbered rules
- `.docs/testing.md`: the suites, test structure, rule markers
- `.docs/landing.md`: branches, hooks, version, releases
- `.docs/roadmap.md`: decisions, milestones and what was cut
- `.docs/defaults/`: synced defaults (general and Go CLI conventions)
- `.docs/plans/`: live plans (`cinch next`); `archive/` holds finished ones from before the task format
