# Bug Fix

Use this when a bug crosses layers, needs more than one session, or comes from a missing or ambiguous rule.

Otherwise fix it directly (reproduce, write a regression test that fails, fix, see it pass), but
still do the missing-rule step (step 3). A fix that fits one session and changes no rule needs no
plan, and must owe nothing: `cinch owes` lists no `owed` rule when you are done. Switch to this
workflow as soon as a direct fix turns out to cross layers, spread beyond a few lines, or need a
rule.

The output is a fix plan, `{{paths.docs}}/plans/fix/<bug-slug>.md`, confirmed by the user before
the fix is written. Rule docs are any doc under `{{paths.docs}}/` with numbered `ID-NNN` items;
`cinch rules --json` lists every rule with its file, line, and markers.

## 1. Reproduce

Record the expected behavior, the actual behavior, the steps, and any errors or logs. Reproduce it,
with a failing test if you can, otherwise by running the software. If it doesn't reproduce, report
what you tried and ask for more detail. Don't fix what you can't see.

## 2. Root cause

Trace inward from the symptom, reading only the files on the trace path, until you reach a
`file:line` or the missing logic. Then check the tests: `cinch impact <file>` names the rules that
cover that code, and `cinch rules --json` shows where each rule's marked test lives. A marked test
that didn't catch this bug asserts too little; fix its assertion as part of the fix.

## 3. Missing-rule step

If the bug broke an invariant no rule states, write that rule as part of the fix; the regression
test carries its `cinch:rule <ID>` marker. The Admission Test ([Doc Philosophy](docs-philosophy.md))
decides what counts. If a rule exists but reads two ways, clarify it. Rule changes go through
`{{paths.docs}}/workflows/docs-maintain-domain.md`.

## 4. Regression test

One test that sets up the minimal state, exercises the failing path, and asserts the correct
behavior. It must fail before the fix and pass after. It carries the `cinch:rule <ID>` marker of the
rule the bug broke.

## 5. ⛔ Checkpoint

Present in one message: the reproduction, the root cause (`file:line`), the rule the bug breaks or
the rule you propose, the regression test, and any weak test you will fix. Ask whether this is the
bug and the right fix. Wait for confirmation.

## 6. Plan file and tasks

Most fixes are one task: the test and the fix together. Split only when each part passes the
project's test command (see AGENTS.md or the project's own docs) on its own, such as a rule, then
its enforcement, then a consumer's handling.

A fix plan has the shape of a feature plan (see `{{paths.docs}}/workflows/dev-plan-feature.md`,
"Plan file"): a title, prose, and `## Tasks`, with no status line.

```markdown
# Fix: <bug>

<steps, expected, actual>; <file:line> — <what is wrong>; rule <ID> (existing, or new in <doc path>).

## Tasks

### T1: <title>
**Status:** [ ]
**Files:** <paths and what changes>
**Rules:** <ID the regression test carries>
**Verify:** <the regression test, run with the project's test command>
```

Work through the tasks with `{{paths.docs}}/workflows/dev-execute-plan.md`; a fix plan is deleted
when done. If the diagnosis was non-obvious, record it via `{{paths.docs}}/workflows/docs-sync.md`.
