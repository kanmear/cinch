# cinch

cinch is a Go CLI that checks a repo's docs against the repo. It runs from
git hooks and fails the commit when:

- a relative markdown link points at a file that doesn't exist
- a rule in the docs has no test marker and no stated reason for lacking one
- a test marker names a rule that doesn't exist
- a file cinch generated from `cinch.yml` was edited by hand

It also ships a set of workflow docs (planning a feature, fixing a bug,
syncing docs, auditing rule coverage) written for a person or a coding agent
to follow step by step.

## Install

```
curl -fsS https://raw.githubusercontent.com/kanmear/cinch/main/install.sh | bash
```

To pin a version, set `CINCH_VERSION=vX.Y.Z` before running the script. It
installs a prebuilt binary from
[Releases](https://github.com/kanmear/cinch/releases) to `/usr/local/bin`, or
to `~/.local/bin` if the first isn't writable. On Windows, download the `.zip`
from Releases.

To build from source: `make build` (output in `bin/cinch`).

## Quick start

In the repo you want to check:

```
cinch init     # writes cinch.yml, writes the hook shims, sets core.hooksPath
cinch check    # exit 0 clean, 1 findings, 2 usage error
```

`init` asks a few questions when run in a terminal (docs path, hooks path,
commit pattern, version pin, extra pre-commit scripts) and uses defaults
otherwise. It won't overwrite a `core.hooksPath` that another tool already set.

`init` also adds a short section to AGENTS.md pointing agents at the docs
(skipped if AGENTS.md already mentions cinch).

From then on, every commit runs the checks. To update later, run
`cinch upgrade`. It offers to install the latest release, re-renders, updates
an exact `require.cinch` pin (or raises a `>=` floor when the rendered files
changed), and runs the checks.

## Rules and markers

A rule is a numbered list item whose first token is a bold ID:

```markdown
---
rule_prefix: AUTH
owns:
  - src/auth
---

# Auth rules

1. **AUTH-001** Sessions expire after 24 hours.
2. **AUTH-002** Passwords are never logged.
   <!-- cinch:ignore: covered by log review, not a unit test -->
```

Each rule needs one of two things:

- a `cinch:rule AUTH-001` comment in the code or test that enforces it. The
  comment leader can be `//`, `#`, `--`, `<!--`, `/*`, `%` or `;`, so most
  languages work.
- a `<!-- cinch:ignore: <reason> -->` line under the rule, saying why it
  can't be tested.

The front matter is optional. `owns` lists the code paths the doc's rules
cover (prefix match, not globs; `src/auth` and `src/auth/` mean the same).
`cinch impact` reads `owns:`: a change under an owned path names that doc's
rules, and a file no doc owns is named as such when you run it yourself.

Here's what `cinch check` prints for the doc above with one mistyped marker:

```
rules: 2 findings
rules error .docs/domain/auth.md:9: AUTH-001: no // cinch:rule marker (or cinch:ignore declaration)
rules error src/auth/s_test.go:1: // cinch:rule AUTH-01 does not resolve to any rule ID (did you mean AUTH-001 or AUTH-002?)
```

Duplicate rule IDs are also findings.

### What this doesn't prove

The check only confirms a marker with the right ID exists somewhere in the
tracked files, or that an ignore exists. It can't tell whether the marked test
actually asserts the rule, whether the marker is above the right function, or
whether an ignore's reason holds up. All of those are cheap to fake.

It also can't find a rule nobody wrote. A behavior the docs never state, such as
who receives a realtime event, has no ID to check, so `cinch check` stays green.
The planning and bug-fix workflows ask you to name missing rules; nothing
mechanical does.

What you do get: a rule nobody accounted for fails loudly, by ID, instead of
drifting quietly. Whether the tests really enforce the rules is a question for
code review and the `docs-audit-coverage` workflow.

## Checks

`cinch check` runs these and prints `ok`, `skip`, or findings for each:

| check | fails when |
|---|---|
| `links` | a relative markdown link under the docs root doesn't resolve |
| `rules` | a rule has no marker or ignore; a marker names an unknown rule; a rule ID appears twice. Also scans `rules.roots` if set. Skipped when `rules.enforce: false` |
| `index` | a doc outside `plans/` has no `# ` title |
| `plans` | (opt-in) with `plans.lifecycle: enforce`, a plan's `**Status:**` line (first 15 lines) is missing or its word doesn't match its folder: `planned`/`in-progress` in `plans/` and `plans/fix/`, `complete`/`cut` in `plans/archive/`. With `tasks`, the plans in `plans/` and `plans/fix/` (never `archive/`) are read as task plans: no status line above `## Tasks`, every `###` under it is `### T<n>: <title>` with a unique ID, each task has a `**Status:**` of `[ ]`, `[?]` or `[x]` (`[?]` needs an `**Owner:**`), no `**Commit:**` on a `[ ]` task, only the fields Status, Files, Rules, Verify, Owner, Commit, every rule ID named on a `**Rules:**` line exists, a task's `#anchor` links resolve, and no `[x]` task is still named by a rule's `test lands in <plan> T<n>` ignore |
| `generated` | a hook shim is missing or differs, or a present workflow page differs from what `cinch render` would write now (missing workflow pages are not findings) |
| `hooks` | a hook shim isn't executable while `core.hooksPath` names `paths.hooks`, so git would skip it (`cinch init` restores the bit). An unset or different `core.hooksPath` is a skip; Windows is exempt |
| `commit` | (opt-in) the commit subject doesn't match `commit.pattern`; mid squash-merge, `commit.squash.<branch>` for the current branch; mid merge, `commit.merge` (`exempt`, `reject` or a pattern); a plain commit on a `commit.protect` branch |
| `core` | the installed cinch doesn't satisfy `require.cinch` (`init` writes a `>=` floor; `any` disables) |

The pre-commit hook and `cinch check --staged` check the content being
committed, not your working tree: an unstaged edit can't block a commit, and
an unstaged or untracked marker can't let a broken one through.
`cinch check --changed` limits the run to files with unstaged changes.
`--only links,rules` runs just the named checks.

## Commands

```
cinch init              set up cinch.yml, write hook shims, activate hooks
cinch check [MSGFILE]   run all checks (MSGFILE = in-progress commit message)
cinch check --changed [--only NAMES] [MSGFILE]
                        only check unstaged files / only run the named checks
cinch check --staged [--only NAMES] [MSGFILE]
                        check the staged content, as the pre-commit hook does
cinch render            re-render workflows and hook shims from cinch.yml
cinch upgrade           install the latest release, re-render, sync the pin, check
cinch hook EVENT [ARGS] git-hook dispatcher (called by the generated shims)
cinch workflows         print the workflow table
cinch workflow NAME     print one rendered workflow
cinch index             print every doc's path and title
cinch index --links-to PATH
                        docs that link to PATH
cinch index --links-from PATH
                        docs that PATH links to
cinch ignores           list every cinch:ignore and its reason
cinch rules --json      rule inventory as JSON (rules, markers, ignores, owns)
cinch impact [FILES]    rule IDs a change may affect (default: staged files)
cinch owes [--base REF] rules a branch changed without their tests
cinch next [NAME]       what waits in the live plans, and the task to build in full
cinch mv SRC DST        move a .md file under the docs root, rewriting links to and in it
cinch plan archive FILE...
                        move complete or cut plans into plans/archive/
cinch version
cinch help
```

A few notes:

- **`hook`**: for `pre-commit` and `commit-msg`, it runs the checks and then
  every script registered under `hooks.<event>` in `cinch.yml` whose `when`
  prefixes match the changed files. cinch only runs these scripts; whether
  they're correct is up to you. The checks and the hook's `owes` block read
  the staged content; these scripts see your working tree. When the tree
  differs from the commit, `pre-commit` warns once, with the file counts.
  Scripts get `CINCH_HOOK=<event>` in their environment, and inside
  `pre-commit` a plain `cinch check` then checks the staged content, as
  `--staged` does (`--changed` still reads the working tree). A failing script
  doesn't stop the ones after it; the hook ends with one line per step,
  `checks` first, so a failure can't be buried under a later script's output.
- **`impact`**: lists rules from docs whose `owns` covers a changed file, plus
  rules whose marker is in a changed file. Run directly, it lists every changed
  file and every rule ID. It never fails a commit, and the pre-commit hook
  does not print it: the hook prints the `owes` block instead.
- **`owes`**: compares the staged content with the branch's merge-base with
  the first `commit.protect` branch (HEAD when there is none, or `--base REF`),
  so a rule edited in one commit and its test in the next count as one change.
  A rule is `owed` when its text changed, or it is new, and no file holding its
  marker differs; whitespace and renumbering don't count. Notes follow: rules
  that changed with their test, new rules with an ignore, lost markers, owned
  code that changed while no marker file did, and the rules whose marker files
  differ while their text did not. It prints nothing when there is nothing to
  say and exits 0 unless the scan fails. The pre-commit hook prints the same
  block on every commit, with the last list capped at three and a `+N more`; it
  never changes the hook's exit code, and a scan error inside it prints nothing.
- **`next`**: reads the plans directly in `plans/` and `plans/fix/` (never
  `plans/archive/`) from the working tree, so an unstaged mark change shows, and
  prints to stdout so the text can be piped as a brief. One header line per plan
  (file name order, fix plans after, named `fix/<slug>`): its state, `N of M
  done`, and `close it` when every task is `[x]`. Under a plan in progress come
  its `commit` lines (tasks with a `**Commit:**` line), the `yours` tasks (`[?]`,
  waiting on the owner) and the `build` task (the first `[ ]`); a finished
  plan still lists its `commit` lines. When exactly one plan is in progress, or
  `NAME` is a plan's file name without `.md` (`fix/<slug>`, or the bare slug of a
  fix plan), the task to build follows in full: its block without the `Status`
  line, the sections of the plan it links with `#anchor` (GitHub's heading
  slugs), the text and `path:line` of each rule on its `**Rules:**` line (`(no
  test yet)` for a rule with an ignore and no marker, `not found in any rule doc`
  for an unknown ID) and the `plans.gate` commands. A named `planned` plan prints
  its first task. A `NAME` that is no live plan is a usage error naming the live
  plans. It exits 0 unless the scan fails, reads plans the same way whatever
  `plans.lifecycle` says, and changes no file.
- **`index --links-to` / `--links-from`**: reuses the link check's path
  resolution, so it knows which of several `architecture.md` files a given
  `../architecture.md` refers to, which grep can't. A bare basename matches
  every doc with that name; a path with a directory matches exactly. Unlike
  plain `index`, the link graph includes `plans/`.
- **`mv` / `plan archive`**: take paths relative to the repo root. `mv` moves
  a `.md` file to a path that doesn't exist yet, both inside the docs root,
  and rewrites every link to it from the other docs and every relative link
  inside it that resolved, so they still resolve from the new place. It parses
  links as the `links` check does: link syntax in inline code or a fenced block
  is left alone, and a `#fragment` or title is kept. `plan archive` moves plans
  whose `**Status:**` word is `complete` or `cut`, from directly in `plans/`
  to `plans/archive/`, the same way. Both check everything first and refuse
  without changing a file. They don't use `git mv` and don't stage anything.
  Links from outside the docs root (`README.md`, `AGENTS.md`, code comments)
  aren't rewritten; each command ends with a line naming the old path to grep
  for.

## Workflows

`cinch render` writes these into `<paths.docs>/workflows/`, filling in values
from `cinch.yml`. The `generated` check fails if you edit them by hand. To
change them, change `cinch.yml`. Render removes files it generated earlier
that it no longer produces; files without cinch's header are never touched.
With `plans.lifecycle: tasks`, render writes the `tasks` variant of
`dev-plan-feature.md`, `dev-execute-plan.md` and `dev-fix-bug.md` under the same names.

| workflow | use it when | what it does |
|---|---|---|
| `dev-plan-feature.md` | the change spans more than one layer or session, or adds or changes a rule | Finds the rules the feature touches, names the invariants no rule states yet, plans a test per rule, and splits the work into tasks. One checkpoint before any code. Writes `<docs>/plans/<slug>.md`. Smaller changes skip it but still do the missing-rule step. |
| `dev-fix-bug.md` | a bug crosses layers or sessions, or comes from a missing or ambiguous rule | Reproduce, find the root cause, write the missing rule if there is one, plan a regression test that carries its marker. One checkpoint before the fix. Writes `<docs>/plans/fix/<slug>.md`. Smaller bugs are fixed directly. |
| `dev-execute-plan.md` | a plan exists | Work through the tasks in order, verifying each with the project's own test command and leaving a handoff note so the next session can pick up. |
| `docs-maintain-domain.md` | adding, changing, retiring, or moving a rule | Where a rule goes, how to number it, how to mark or ignore it, how to retire it. |
| `docs-sync.md` | after a code change | Checks the rules `cinch impact` names, then updates the non-rule docs that own what changed. |
| `docs-audit-coverage.md` | periodically | Starts from `cinch rules --json`, derives which test enforces which rule before reading the markers, and reports each rule as covered, contradicted, missing, or not applicable, with evidence. |
| `docs-audit-quality.md` | periodically | Prunes what fails the Admission Test, then reviews the docs for duplication, bloat, and staleness. |
| `docs-philosophy.md` | (reference) | The Admission Test and the principles the other workflows cite. |

The marker check can be satisfied mechanically. The audits exist to check
whether the markers mean anything.

## `cinch.yml`

```yaml
# Optional: inherit defaults from one repo-relative YAML file (one level only,
# no URLs or ".." escaping the repo). Maps merge key by key; a scalar or list
# here replaces the shared one, and an empty key (a bare `commit:`) keeps it.
#extends: cinch.shared.yml

paths:
  docs: .docs            # docs root; workflows are rendered to <docs>/workflows/
  hooks: .githooks       # where hook shims go; must match core.hooksPath
  # Optional: files the cinch:rule marker scan skips, such as test fixtures
  # holding marker-shaped strings. An entry ending in / is a directory prefix;
  # any other entry is a glob on the repo-relative path (* doesn't cross /).
  # Docs scanning (links, index, rule docs) is not affected.
  #exclude: [testdata/, internal/*_test.go]

# Optional: rule-marker settings. `enforce: false` (only true or false) skips the `rules` check in
# every `cinch check` run and stops `owes` and `next` from scanning markers.
# `roots` lists other repos to scan for cinch:rule markers (for a docs repo
# that sits next to the code it describes). Paths may use "..", but can't be
# absolute. Missing roots are skipped.
#rules:
#  enforce: false
#  roots: [../backend, ../frontend]

# Scripts to run at each hook event. `when` is a list of path prefixes (not
# globs) matched against staged files (pre-commit) or committed files
# (post-commit). Leave it out to always run. commit-msg scripts get the
# message file as $1.
#
# pre-commit-checks / commit-msg-checks change which checks the hooks run.
# Defaults: pre-commit [links, rules, index, plans, generated, core, hooks],
# commit-msg [commit]. An empty list (`[]`) turns that hook's built-in checks
# off; leaving the key out keeps the defaults.
hooks:
  #pre-commit-checks: [links, index, generated, core]
  #commit-msg-checks: [commit]
  pre-commit:
    error-codes:
      run: scripts/check_error_codes.sh
      when: [frontend/src/lib/api/, backend/errors/]
  post-commit:
    notify:
      run: scripts/notify.sh

# Optional: commit subjects must match this regexp. While git is mid
# squash-merge ($GIT_DIR/SQUASH_MSG) the entry for the current branch under
# squash: applies instead, and a branch with no entry falls back to pattern.
# While git is mid merge ($GIT_DIR/MERGE_HEAD), merge: exempt passes the
# subject unchecked, merge: reject fails every merge commit (land branches as a
# squash with make merge) and merge: '<regexp>' replaces pattern; leave it out
# and a merge commit is checked like any other.
#commit:
#  pattern: '^\[[a-z-]+\] .+'
#  squash:
#    dev: '^merge: (feature|fix)/.+'
#  merge: exempt   # or reject, or a regexp

# Optional: `enforce` makes the plans check require every plan's `**Status:**` line to match its folder;
# `tasks` checks plans written as `## Tasks` of `### T<n>:` blocks (status lines, field names, marks, rule IDs, anchors).
#plans:
#  lifecycle: enforce   # or tasks (also renders the tasks variant of three workflows)
#  gate: [make check, make test]   # `cinch next` prints these as its `gate` line

# Optional: set to false to stop `cinch init` from writing the AGENTS.md pointer.
#agents:
#  pointer: false

# Required cinch version: a floor ('>=0.1.0', what `cinch init` writes),
# exact (0.1.0), or any to disable the check. Quote a floor: a bare > starts
# a YAML block scalar.
#require:
#  cinch: '>=0.1.0'
```

## Development

```
make build        # build to bin/cinch (version-stamped)
make check        # go vet and gofmt, read-only
make test         # go test ./...
make install-bin  # go install the stamped binary onto PATH
make help         # every target
```

Cinch checks itself: this repo has its own `cinch.yml`, and CI runs `go run . check`.

Plans for upcoming work, and notes on features that were removed and why, are
in [`.docs/roadmap.md`](.docs/roadmap.md) and [`.docs/plans/`](.docs/plans/).

## License

[MIT](LICENSE)
