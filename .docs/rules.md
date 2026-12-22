---
rule_prefix: CINCH
owns:
  - internal/cinch/check.go
  - internal/cinch/checks_misc.go
  - internal/cinch/manifest.go
  - internal/cinch/render.go
  - internal/cinch/init.go
  - internal/cinch/links.go
  - internal/cinch/staged.go
  - internal/cinch/hook.go
  - internal/cinch/rules.go
  - internal/cinch/plans.go
  - internal/cinch/move.go
  - internal/cinch/archive.go
  - internal/cinch/owes.go
  - internal/cinch/plantasks.go
  - internal/cinch/next.go
  - install.sh
---

# Cinch rules

Behaviour cinch guarantees about itself. Each rule is bound by a
`cinch:rule` marker on the test that enforces it; `cinch check` runs on this
repository, so an unbound rule or a stray marker fails CI.

1. **CINCH-001** A rendered file edited by hand is a `generated` finding. Missing
   workflow pages under `<docs>/workflows/` are not findings, while workflow pages
   that are present and all hook shims are checked (a missing hook shim is a finding).
2. **CINCH-002** A header-stamped file the current render no longer produces
   is a finding, and `cinch render` removes it.
3. **CINCH-003** `cinch init` never overwrites a `core.hooksPath` another tool
   set, and refuses before writing any file.
4. **CINCH-004** Render rewrites an exact `require.cinch` pin and never
   changes a range pin, `any`, or an unset pin.
5. **CINCH-005** Link syntax inside inline code is not a link.
6. **CINCH-006** The pre-commit hook checks staged content; unstaged edits
   neither block nor excuse a commit.
7. **CINCH-007** Cinch sends no repository content over the network.
   <!-- cinch:ignore: a negative property; the only network call is the release lookup in selfupdate.go, verified by review -->
8. **CINCH-008** `cinch init` writes a `>=` floor pin at the installed
   version. `cinch upgrade` raises a floor only when its rendered output
   changed, and never lowers one.
9. **CINCH-009** The marker scan skips binary files (a NUL byte in the first
   8 KB, git's own test), so a marker-shaped string inside one binds nothing.
10. **CINCH-010** Marker locations are reported in file-then-line order, so
    the same tree always gives the same `cinch rules --json` output.
11. **CINCH-011** `cinch check` scans the working tree as it is: a tracked file
    deleted from disk is skipped, not a scan error.
12. **CINCH-012** Inside a pre-commit hook, a script's plain `cinch check`
    checks the staged content.
13. **CINCH-013** A failing hook step doesn't stop later steps, and the hook's
    last lines name every step's result.
14. **CINCH-014** A rule item ends at the next heading or unindented paragraph,
    so a `cinch:ignore` outside its rule's item binds nothing.
15. **CINCH-015** While `$GIT_DIR/SQUASH_MSG` exists, the commit subject is
    checked against `commit.squash.<branch>` for the checked-out branch. A
    branch with no entry, a manifest without `commit.squash`, or no
    `SQUASH_MSG` falls back to `commit.pattern` as for any commit.
16. **CINCH-016** While `$GIT_DIR/MERGE_HEAD` exists, `commit.merge: exempt`
    passes the subject unchecked, `commit.merge: reject` fails it
    (CINCH-020), and any other value is a pattern that replaces
    `commit.pattern`; without the key a merge commit is checked like any
    other, and the key is ignored outside a merge.
17. **CINCH-017** With `plans.lifecycle: enforce` in `cinch.yml`, every `.md`
    file directly in `<docs>/plans/` or `<docs>/plans/fix/` has a
    `**Status:**` line in its first 15 lines whose status word is `planned`
    or `in-progress`, and every `.md` file in `<docs>/plans/archive/` has one
    whose status word is `complete` or `cut`. The status word is the text
    after `**Status:** ` up to the first whitespace or the end of the line.
    Each violation is one `plans` finding; files in other subfolders of
    `plans/` are not checked. Without the key the check enforces nothing.
18. **CINCH-018** `cinch mv` moves a `.md` file under the docs root to a
    target under the docs root that doesn't exist yet. Afterwards every
    relative link in the docs that resolved to the file, and every relative
    link inside it, still resolves. A refusal changes no file.
19. **CINCH-019** `cinch plan archive` moves only a plan whose status word is
    `complete` or `cut`, and only from directly in `<docs>/plans/`, into
    `<docs>/plans/archive/`, with CINCH-018's guarantees. A refusal changes
    no file.
20. **CINCH-020** With `commit.merge: reject`, every commit made while
    `$GIT_DIR/MERGE_HEAD` exists fails the `commit` check, whatever its
    subject, and the finding names `make merge` as the way to land a branch.
21. **CINCH-021** With `commit.protect: [<branch>…]` in `cinch.yml`, a commit
    on a listed branch passes the `commit` check's branch guard only while
    `$GIT_DIR/SQUASH_MSG` exists, or while `$GIT_DIR/MERGE_HEAD` exists and
    `commit.merge` isn't `reject`. The first commit on an unborn branch and
    a commit on a detached HEAD pass the guard. A `--no-verify` commit (the
    version bump's amend) isn't checked, by git's design. Without the key
    the guard does nothing.
22. **CINCH-022** `install.sh` takes its target from `CINCH_VERSION` (a tag,
    with or without the `v`; latest when unset) and `CINCH_INSTALL_DIR` (when
    unset: `/usr/local/bin` if writable, else `~/.local/bin`). It creates the
    install directory when it's missing, whichever way the directory was
    chosen. Every `cinch upgrade` already released runs the `install.sh` on
    `main`, so these two variables keep their meaning.
23. **CINCH-023** `cinch owes` compares the staged content with a base: the
    merge-base of HEAD and the first `commit.protect` branch. The base is
    HEAD when there is no such branch, when HEAD is on it, or when the two
    share no history. `--base REF` names another.
24. **CINCH-024** A rule with a marker is owed when its item text differs
    between the base and the staged content and no file carrying its marker
    differs between them. A difference in whitespace only (a re-wrapped item) is not a text
    change. A rule that is new in the staged content is owed when it has a
    marker and none of its markers sits in a file that differs.
25. **CINCH-025** `owes` is advisory: the pre-commit hook's exit code is the
    same with and without it, and `cinch owes` exits 0 unless the scan itself
    fails.
26. **CINCH-026** With `plans.lifecycle: tasks` in `cinch.yml`, the `plans`
    check reads every `.md` file directly in `<docs>/plans/` or
    `<docs>/plans/fix/` as a task plan and reads nothing in
    `<docs>/plans/archive/`. Each of these is one `plans` finding: a
    `**Status:**` line above `## Tasks`; a `###` heading under `## Tasks`
    that is not `### T<n>: <title>`; a task ID used twice; a task whose
    `**Status:**` line is missing or holds anything but `[ ]`, `[?]` or
    `[x]`; a `[?]` task with no `**Owner:**` line; a line in a task that
    starts with a bold `**<name>:**` other than Status, Files, Rules, Verify,
    Owner and Commit; a rule ID on a `**Rules:**` line that no rule doc
    defines; a link in a task to an anchor of the same file that no heading
    of the file produces; a `[x]` task that a rule's ignore reason
    `test lands in <plan> T<n>` still names, `<plan>` being the plan's file
    name without `.md`. Text inside a fenced code block is none of these. A
    plan with no `## Tasks` section has no findings.
27. **CINCH-027** A plan's state and its waiting work are computed from the
    task marks alone, in file order. A plan with no task is a `draft`; with
    every task `[ ]` it is `planned`; with every task `[x]` it is `done`;
    otherwise it is `in progress`. The task to build is the first `[ ]`
    task. The tasks waiting on the owner are the `[?]` tasks above it, or
    every `[?]` task when no `[ ]` task is left. The tasks waiting to be
    committed are those with a `**Commit:**` line.
28. **CINCH-028** `cinch next` reads the working tree, changes no file, and
    exits 0 unless the scan itself fails. With the task to build it prints
    the task's block as written, the item text of each rule the task names,
    each section of the plan the task links to, and the `plans.gate`
    commands when that key is set. It reads plans the same way under either
    `plans.lifecycle` value and without the key.
29. **CINCH-029** `cinch init` writes only the hook shims under `paths.hooks`
    and never creates `<docs>/workflows/` pages; any workflow pages already
    present are left untouched. `cinch render` keeps rendering workflows and
    hook shims.
30. **CINCH-030** With `rules.enforce: false` in `cinch.yml`, every `cinch check`
    (manual, pre-commit, `--only`) skips the `rules` check, `cinch owes` and the
    pre-commit `owes` block print nothing and exit 0, and `cinch next` does not
    scan markers or tag rules `(no test yet)`. Without the key, enforcement stays on.
    Any value but `true` or `false` fails `cinch check`.
31. **CINCH-031** With `extends: <path>` in `cinch.yml` (relative to the repo root
    and inside the repository; no URLs), cinch loads that file as the base manifest
    and overlays `cinch.yml`'s keys on top: mappings merge key by key, and a scalar
    or list in `cinch.yml` replaces the base's; an empty scalar (a bare `commit:`)
    is absent and keeps the base's. One level only (`extends` in the
    shared file is rejected); a missing or unparsable shared file fails `cinch check`.
32. **CINCH-032** While `core.hooksPath` names cinch's hooks directory, a hook
    shim git can't execute is a `hooks` finding, and `cinch init` restores its
    executable bit. Windows is exempt.
