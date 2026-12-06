# Plan Execution

Use this to work through the tasks of an existing plan file under `{{paths.docs}}/plans/`.

Plans come from `{{paths.docs}}/workflows/dev-plan-feature.md` (`plans/<slug>.md`) and
`{{paths.docs}}/workflows/dev-fix-bug.md` (`plans/fix/<slug>.md`).

## Per task

Start from `cinch next`: it names the task to build, the tasks waiting on the owner, and the
tasks waiting for a commit. A session does the one task it names.

1. In a new session, run the project's test command (see AGENTS.md or the project's own docs)
   before you change anything, so a later failure is known to be yours.
2. When the task names a rule, write its test first and watch it fail.
3. Make the change. Run the task's Verify, then the project's test command; both must pass.
4. Someone other than the builder runs the gate and the Verify, and checks that each named rule's
   test fails without the change.
5. Set the task to `**Status:** [x]`, or to `[?]` when it has an `**Owner:**` line.
6. Write a `**Commit:**` field under the task with the proposed message. Don't run `git commit`
   unless the user asked you to. Whoever commits removes the line in that commit.

Then stop. The plan carries no handoff: the next session starts from `cinch next`.

## Commit messages

If `cinch.yml` sets `commit.pattern`, the subject must match it: `cinch check` rejects one that
doesn't. Otherwise follow the convention the project's docs state, or its recent `git log`.

## Completion

When every task is `[x]`:

- The project's full test suite passes and `cinch check` is green.
- Move what must outlive the plan into the docs. If behavior or interfaces changed, run
  `{{paths.docs}}/workflows/docs-sync.md`.
- Delete the plan in a commit whose body says how it ended: done, or what was cut and why. Git
  history is the archive.
