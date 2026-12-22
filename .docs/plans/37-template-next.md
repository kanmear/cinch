# 37. harness-template on the task format

The work happens in `harness-template` (now `mind_palace`), and its rules are in that repo's `README.md`. The
plan lives here, like [33](archive/33-harness-alignment.md) and
[34](archive/34-harness-template-gaps.md), because cinch is where the harness plans are kept.
The `gate` line `cinch next` prints for this plan is cinch's own; the gate of the work is the
template's `make check`, named in each task's Verify.

## Why

[Plan 36](36-next.md) gave a repo a second plan format, switched on with `plans.lifecycle: tasks`,
and `cinch next` to read it. Three repos run on it: cinch, forum and pugio. The template still
assumes the old format in two places.

- **The session-start hook.** `.claude/hooks/inject-agents.sh` is a managed file, the same in
  every repo. It lists a plan by a status line in its first 15 lines. A plan in the task format
  has none, so the hook prints `active plans: none with a status line`, or, when the first task
  sits that high in the file, prints that task's mark as if it were the plan's status. A session
  in a switched repo starts with nothing or with something wrong.
- **What a new repo is seeded with.** `cinch.yml` says `enforce`, `AGENTS.md` sends a session to
  the roadmap and a plan's handoff, and the docs skeleton describes a plan with layers, a test
  plan and a manual tier. A repo created today has to be switched by hand the day it is made,
  the way forum and pugio were.

No cinch rule covers this and none is added: the template has no rule docs, and its tests live
in its own repo, out of reach of a marker here. What the hook must do is stated below and proven
by the template's `make check`.

## The hook

The hook prints the branch, then the plans, then its confirmation line. Only the middle part
changes.

It reads `plans.lifecycle` from `cinch.yml` the way it already reads `paths.docs`: inside the
`plans:` block only, so the word in a comment or under another key does not count.

- **`tasks`:** it runs `cinch next` and prints the first paragraph of the output, the lines up to
  the first blank one. That is one header per live plan with its `commit`, `yours` and `build`
  lines, or the single line `cinch next` prints when nothing is live. One fixed line after it
  says that `cinch next` prints the task to build in full.
- **Anything else** (`enforce`, no key, no `cinch.yml`): today's listing, unchanged.

The task block is left out on purpose. Every session pays for what the hook prints, including one
that only answers a question, and the block with its rule texts is the brief for the one session
that builds. That session gets it by running `cinch next`, which is where `AGENTS.md` and `/next`
both start.

The hook never stops a session. With no `cinch` on PATH it prints one line saying so. When
`cinch next` exits non-zero (a cinch older than 0.20.0, a broken `cinch.yml`) it prints one line
with the exit code and nothing of what cinch wrote. Either way the hook exits 0 and the
confirmation line is still last.

`tests/hook.sh` proves it in scratch directories with a stub `cinch` on PATH, so the template's
`make check` still needs no cinch installed. The cases:

- a `tasks` repo, the stub printing a list, a blank line and a block: the list is printed and no
  line of the block is;
- a `tasks` repo, the stub printing the nothing-live line: that line is printed;
- a `tasks` repo with no `cinch` on PATH: one line, exit 0;
- a `tasks` repo, the stub writing to stderr and exiting 2: one line with the code, none of the
  stub's text, exit 0;
- an `enforce` repo with a plan that has a status line: today's line for it, and the stub was
  not called;
- no `cinch.yml`: today's output;
- `lifecycle: tasks` under another top-level key, and in a comment: today's listing;
- in every case the confirmation line is the last line.

## A new repo

`apply` seeds a repo that is on the task format from its first commit. The template version goes
from 3 to 4.

- **`cinch.yml`:** `plans.lifecycle: tasks`, `plans.gate: [make check, make test]` (both targets
  are in every stack's make contract), `require.cinch: ">=0.20.0"`, and comments that say so.
- **`AGENTS.md`:** the four passages forum and pugio changed by hand, in the same words. A
  session runs `cinch next` first and then reads the roadmap, architecture and conventions.
  Planning decides what proves each task. The session-start paragraph says what the hook prints
  now. A session builds the one task `cinch next` names, sets its mark, leaves a `**Commit:**`
  line and stops, with no handoff to write.
- **`conventions.md`:** the section on plan task vocabulary goes. A task declares no layer, and
  the layers are already in the stack conventions. The `LAYERS` variable goes with it.
- **`testing.md`:** the test tiers move here from that section, as `{{TEST_TIERS}}` under
  Commands, and each stack's value loses its `manual` tier. One sentence says that what only a
  person can check is an `**Owner:**` line on the plan task, and that how to check it is written
  under Manual Verification.
- **`manual-checks.md`** is no longer seeded. An owed check is a `[?]` task, which `cinch next`
  lists under `yours`; a second list of them is the kind of hand-kept ledger the task format
  removes.
- **`roadmap.md`:** the Milestones table loses its Status column. A milestone's state is its
  plan's, and `cinch next` computes it.
- **Stack files:** every stack's `PRODUCTION_NOTE` and the three stack conventions that say "in
  your handoff" name the `**Owner:**` line or the session's report.
- **`README.md`:** the variables table, the layout, and the list of what a repo gets.

## Existing repos

A managed file reaches a repo through `make sync REPO=`, so every repo gets the new hook the next
time it is synced, and a repo on `enforce` sees no difference. Seeded files are the repo's own
after creation: nothing above reaches an existing repo, and `make diff REPO=` will show the new
skeleton as drift until the repo switches.

cinch, forum and pugio are synced in this plan, because each carries a sentence in its
`AGENTS.md` saying the hook lists no plans until the template changes. That sentence becomes
false with the sync and is rewritten in the same commit.

## Left out

- Switching limen, verus and the other repos. Each switch is that repo's own change, as forum's
  and pugio's were.
- `git-conventions.md` as a managed file.
- Anything in cinch. The hook cuts the output at the first blank line; a short form of `next`
  would be a cinch change, and nothing here needs one.
- The existing repos' `manual-checks.md` files. They hold open checks, and moving those onto
  tasks is each repo's call.

## Tasks

### T1: The hook prints what `cinch next` lists
**Status:** [x]
**Files:** in `harness-template`: `common/.claude/hooks/inject-agents.sh` (read
`plans.lifecycle`; the `tasks` branch; the two failure lines), `tests/hook.sh` (new, the cases
above), `Makefile` (`check` runs it), `README.md` (the layout list, and what the hook prints
under "Managed and seeded").
**Verify:** `make check` in `harness-template`. Each case of `tests/hook.sh` is run once
against the hook as it is today and must fail there, except the three that describe today's
listing.

See [the hook](#the-hook).

### T2: A new repo starts on the task format
**Status:** [x]
**Files:** in `harness-template`: `common/cinch.yml`, `common/AGENTS.md`,
`common/.docs/conventions.md`, `common/.docs/testing.md`, `common/.docs/roadmap.md`,
`common/.docs/manual-checks.md` (removed), `stacks/*/vars.txt` (`LAYERS` removed, `TEST_TIERS`
without `manual`, `PRODUCTION_NOTE`), `stacks/go/conventions.md`,
`stacks/go-cli/conventions.md`, `stacks/go-svelte/backend-conventions.md`, any `files.txt` that
lists a removed path, `tests/apply.sh` (a fresh apply of each stack has the three `cinch.yml`
values and no `manual-checks.md`), `README.md`, `VERSION` (4).
**Verify:** `make check` in `harness-template`. Then in a scratch directory: apply the
`go-cli` stack, `git init -b main`, `cinch init`; `cinch next` prints its nothing-live line,
`cinch check` reports `plans: ok`, and `bash .claude/hooks/inject-agents.sh` prints that same
line between the branch and the confirmation.

See [a new repo](#a-new-repo).

### T3: The switched repos take the hook
**Status:** [?]
**Files:** in `~/Projects/Tools/cinch`, `~/Projects/Personal/forum` and `~/Projects/Personal/pugio`, each on a `chore/` branch:
`.claude/hooks/inject-agents.sh` (by `make sync REPO=<repo>` from the template; in the other
managed files it changes only the version stamp line, 3 to 4; `.harness` keeps the version the
repo was seeded at), `AGENTS.md` (the session-start sentence says what the hook prints now).
**Verify:** in each of the three: `bash .claude/hooks/inject-agents.sh` prints the first paragraph
of that repo's `cinch next`, and `cinch check` is green. In `~/Projects/Personal/limen`, read-only and without
syncing: the template's hook run there prints the same listing as limen's own copy.
**Owner:** start a fresh session in forum and one in limen and read the orientation block: is it
what a session should see first?

See [existing repos](#existing-repos).
