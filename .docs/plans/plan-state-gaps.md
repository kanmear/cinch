# Plan state gaps

`cinch next` tells a fresh session what to commit, what to build and what waits on the owner. In two
cases its answer is wrong or incomplete. Both were found by the December 2026 reviews of `mind_palace`
and confirmed with cinch 0.21.2.

## Commit on an open task

A `**Commit:**` line means the task was verified and waits to be committed. The `plans` check accepts
one on a `[ ]` task, and `cinch next` then offers the same task for commit and for build. The check
reports it instead: a `[ ]` task with a `**Commit:**` line is one `plans` finding on that line. `[x]`
and `[?]` tasks may carry the field. `cinch next` still lists it: it reads plans as written, and the
check is what rejects them. CINCH-026 gains the case.

## Owner tasks below an open one

CINCH-027 counts a `[?]` task as waiting on the owner only when it sits above the task to build, or
when no `[ ]` task is left. A `[?]` task below a reopened one is therefore invisible, though what the
owner can check doesn't depend on what is built next. Every `[?]` task waits on the owner, in file
order. The rule text and `selectPlanTasks` both lose the position condition.

## Tasks

### T1: Refuse a commit message on an open task
**Status:** [ ]
**Files:** `internal/cinch/plans.go`, `internal/cinch/plans_test.go`, `.docs/rules.md` (CINCH-026)
**Rules:** CINCH-026
**Verify:** a `plans` check test: `[ ]` with `**Commit:**` gives one finding on the Commit line, `[x]` and `[?]` with it give none; the first case fails without the change

See [the check](#commit-on-an-open-task).

### T2: List every task that waits on the owner
**Status:** [ ]
**Files:** `internal/cinch/plantasks.go`, `internal/cinch/plantasks_test.go`, `.docs/rules.md` (CINCH-027), `README.md` if its `cinch next` text states the old condition
**Rules:** CINCH-027
**Verify:** the two cases in `plantasks_test.go` that assert the old behavior (an owner task below the first todo, and owner tasks on both sides of it) now list every `[?]` task and keep the same task to build; both fail without the change
**Owner:** release cinch with both fixes and install it; `mind_palace`'s plan `review-quick-wins` T5 waits for it

See [the listing](#owner-tasks-below-an-open-one).
