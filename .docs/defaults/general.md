# General Conventions

Shared defaults synced from `mind_palace` (`make sync`). Repo-specific overrides belong in
`AGENTS.md`.

Stack choices and project layouts are defaults for new work. In an established project, follow its
existing architecture and dependencies unless the task explicitly changes them. A conventions
update is not a migration request.

## Scope

- Don't introduce multi-user infrastructure (`users`/`roles` tables, `user_id` columns) into a
  single-owner application unless requested.

## Git

**Commit subjects:** conventional commits with optional scope:

```
<type>[!] [<scope>]: <description>
```

Types: `feat`, `fix`, `ui`, `docs`, `style`, `refactor`, `test`, `chore`, `perf`. `!` marks a
breaking change. Scope is optional, lowercase letters, `+` and `-` only.

- Small changes on personal repos can land directly on `main`; multi-task plans use a topic branch
  (`<type>/<slug>`) and squash-merge (`git merge --squash`) or open a PR/MR per `AGENTS.md`.
- Never push or deploy without asking.
- Never bump a version by hand in a feature commit. When it is bumped, at a release or by a hook when
  a branch lands on `main`, is the repo's choice.

## Commands

- Always use `make <target>` from the project root for checking, testing, formatting, building
  and running the dev server; never invoke the underlying tools (`go`, `bun`, `bunx`, `flutter`,
  `dart`, `gradlew`) directly. `cinch` and `git` are called directly.
- `make check`: static and read-only (no tests, no file rewrites).
- `make test`: test suites.
- `make format`: writes formatting changes.

## Dependencies

No new runtime or dev dependency without explicit user approval (asked at the plan checkpoint);
prefer a focused package over hand-rolling >300 lines of solved plumbing.
