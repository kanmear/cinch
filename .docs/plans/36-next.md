# 36. `cinch next` and the task-format plan

## Why

A fresh session has to learn where the work is. Today that is written by hand in at least eight
places per repo: the roadmap's status line and Next list, the milestone table, each plan's status
line, each task's status, the Handoff section, `manual-checks.md` and the agent's own notes. `next`
is the second of the three state-derived views accepted as a direction on 2026-12-05 (`next`,
`here`, `owes`; [plan 35](35-owes.md) built `owes`). It reads the task marks and prints what is
waiting, and the plan format shrinks to what that reader needs.

The design and the survey behind it are in the artifact
[Agent workflow on one page](https://claude.ai/artifact/TX6DyT1YvZTs9k4kZ7c7U8), which is the
`next` third of [What Cinch Already Knows](https://claude.ai/artifact/35Vav1nfV6jDQxvbDMPAtg)
carried through to the plan format. Four findings from that survey (2026-12-06, ten repos, 154
plans, 836 tasks) shape this plan:

- The first task that is not `[x]`, top to bottom, equals the hand-written `Resume at` in 8 of the
  8 live plans that have one. Order alone is enough; `Depends on` adds nothing a reader uses.
- The written status word and the state the task marks give disagree in 8 of 18 live plans (two
  say `in-progress` with every task done, two say `planned` with tasks done, four say
  `planned` and have no tasks).
- A prototype of the reader found 189 departures from the format below in those 18 plans, and
  every one is a deletion: 81 `Depends on`, 41 Layers, 18 status lines, 15 Handoff sections, 11
  Rules and 11 Test Plan sections, 12 others. No task mark needs changing.
- Four of seven live plans read in full end in a task that waits on the owner or on time (50
  live captures, two weeks of output, a week of use). Today such a task is `[ ]` and looks
  buildable.

Plan 35's note on the roadmap's "no agent-facing surface" position holds here too: every line
`next` prints is derived from files cinch already checks, and it is print-only.

## Decisions

Confirmed by the owner on 2026-12-06.

- **A plan is a title, prose and `## Tasks`.** No status line: the plan's state is computed from
  the task marks, so it cannot be wrong. No Handoff, Rules or Test Plan section;
  the prose states the design in the present tense.
- **Three task marks.** `[ ]` to build, `[?]` waiting on the owner, `[x]` done. A check only the
  owner can make is an `**Owner:**` line on the task, and the task waits at `[?]` until the owner
  answers. A `[?]` task holds no later task up. A task that is the owner's from the start is
  written at `[?]`. A choice a builder makes beyond the plan in an unattended run is a `[?]` with
  an Owner line asking to confirm it.
- **Six task fields:** Status, Files, Rules, Verify, Owner, Commit. Only Status is required.
  Commit is written by the builder and removed in the commit that uses it. A note for a task is
  plain text under it, with no field of its own.
- **File order is run order.** No `Depends on`.
- **A task can link to a section of the plan's prose**, and `next` prints that section with the
  task.
- **A finished plan is deleted**; git keeps it, as it already does for fix plans. Under the new
  format `plans/archive/` is not read. `cinch plan archive` is left as it is in this plan.
- **A repo switches by itself:** `plans.lifecycle: tasks` beside today's `enforce`, which keeps
  working until a later plan removes it.
- **All nine findings of the grammar check**, as CINCH-026 lists them.
- **The three workflow files that print a plan shape render by mode.** Deleting whole workflows
  is a later plan, after the trial.
- **cinch's own repo switches in this plan** (T5), before any release.
- **A fix that fits one session and changes no rule needs no plan.** It must owe nothing
  (`cinch owes`). The `tasks` variant of the bug-fix workflow says so.
- **The format grows by adding** (confirmed 2026-12-07). A field, a mark or a line of `next`'s
  output is never renamed or removed without one release that accepts both spellings; plans in
  flight finish and are deleted during it, so the old spelling drains by itself. A repo that
  starts using an addition raises its `require.cinch` floor. Plans carry no version line, and a
  new format gets no mode value of its own.

Decided in planning, not put to the owner; each is cheap to change in its task:

- **`plans.gate`** is an optional list in `cinch.yml` (`[make check, make test]`). `next` prints it
  as one `gate` line and prints no such line without the key. Alternative: derive it from the
  pre-commit hook entries, which name wrapper scripts and not the commands.
- **With several plans in progress and no name given, `next` prints the list and no task block.**
  Alternative: pick by file name order, which hides the choice.
- **`next` writes to stdout**, since its text is piped to a builder as the brief. `owes` writes
  to stderr because the hook prints it.
- **Anchors follow GitHub's heading slugs**, and only links to the same file from inside a task
  are resolved. The links check still leaves anchors alone everywhere else.
- **The last line of `next` is fixed text** naming the steps of one unit. It stands in for the
  plan-execution workflow in a brief.

Left out on purpose: `here` and a `cinch status`; removing `enforce`, `cinch plan archive` or any
workflow; anything in another repo (see [After this plan](#after-this-plan)).

## The format

```markdown
# Voice input

The why and the design, in prose, with any headings.

## The worker
One pass at start, on a nudge after each upload and every 5 minutes.

## Tasks

### T5: The mic
**Status:** [?]
**Files:** frontend/src/lib/recorder.ts, MicButton.svelte
**Rules:** PWA-007
**Verify:** `make test-frontend`
**Owner:** on the phone: the permission prompt, a real recording
**Commit:** feat [front]: the mic, recordings sent or queued

### T6: The transcriber
**Status:** [ ]
**Files:** backend/voice/, backend/config/config.go
**Rules:** VOICE-003, VOICE-004
**Verify:** `make test-backend`

See [the worker](#the-worker).
```

A task block runs from its heading to the next heading of level three or higher. A field is a
line that starts at column 0 with a bold name and a colon; its value is the rest of that line and
the lines after it up to the next field, blank line or heading.

## Output

`cinch next [NAME]` prints to stdout. One header line per live plan, in file name order, fix
plans after the others:

```
voice-input   in progress   4 of 9 done
relay         draft
doctor        planned       0 of 3 done
```

Under the header of each plan in progress, what is waiting, in this order:

```
commit  T5  feat [front]: the mic, recordings sent or queued
yours   T5  on the phone: the permission prompt, a real recording
build   T6  The transcriber
```

A plan whose tasks are all `[x]` prints `close it` after its counts. When exactly one plan is in
progress, or `NAME` matches one plan's file name without `.md`, the task to build follows in full:

```
### T6: The transcriber
**Files:** backend/voice/, backend/config/config.go
**Rules:** VOICE-003, VOICE-004
**Verify:** `make test-backend`

See [the worker](#the-worker).

## The worker
One pass at start, on a nudge after each upload and every 5 minutes.

VOICE-003  A recording becomes at most one capture: when speech to text returns …
           .docs/domain/voice.md:24
VOICE-004  (no test yet) A recording's status moves only pending → done|failed|dismissed …
           .docs/domain/voice.md:26

gate    make check · make test
then    build this task only · run the gate · set the mark · leave a Commit line · stop
```

The block is the task as written, without its Status line. A rule that has an ignore and no
marker prints `(no test yet)`. A rule ID no rule doc defines prints `not found in any rule doc`
in place of the text. A named plan that is `planned` prints its first task the same way: naming
it is how the owner starts it. With nothing live, `next` prints one line saying so.

The rules are CINCH-026 (the grammar check), CINCH-027 (state from the marks) and CINCH-028
(`cinch next`) in [Rules](../rules.md), tested on scratch repos from `gitTestHelper`; the grammar
cases follow the seeded-defect pattern. CINCH-017 keeps its meaning for `enforce`, and the
unknown-value finding names both values. CINCH-019 is untouched: under `tasks` no plan has a
status word, so `cinch plan archive` refuses as it does for a plan without one. CINCH-005 (link
syntax in inline code is not a link) holds for a task's links, CINCH-014 bounds the rule text
`next` prints, CINCH-010 keeps its output order stable and CINCH-011 covers its working-tree
scan. CINCH-001 and CINCH-002 cover the rendered variants: a repo that changes mode gets the other
variant on the next render, and a hand edit is still a finding.

## Tasks

### T1: The plan reader
**Status:** [x]
**Files:** `internal/cinch/plantasks.go` (new: parse a plan into tasks with `mdscan`'s fence-aware
line walk: heading, mark, fields, block lines; the state and the three selections of CINCH-027),
`internal/cinch/plantasks_test.go` (new), `.docs/rules.md` (add `internal/cinch/plantasks.go` to
`owns:`; delete CINCH-027's ignore line).
**Rules:** CINCH-027
**Verify:** `make test TESTFLAGS='-run TestPlanTasks'`, then `make check` and `cinch check`. The
table in the test plan is the proof; each row must fail if the selection it names is changed.

### T2: `cinch next`
**Status:** [x]
**Files:** `internal/cinch/next.go` (new: `CmdNext`, the header and waiting lines, the block, rule
texts from `scanRuleDocs` with the marker scan for `(no test yet)`, linked sections through a
heading slugger, `plans.gate`, the fixed last line), `main.go` (the `next` case and the usage
line), `internal/cinch/manifest.go` if `plans.gate` has to be declared there,
`internal/cinch/next_test.go` (new: the goldens and exit codes), `README.md` (the command list, a
passage beside `cinch owes`, the `plans.gate` key), `.docs/architecture.md` (name `next.go` and
`plantasks.go`), `.docs/rules.md` (`owns:`; delete CINCH-028's ignore line).
**Rules:** CINCH-028, CINCH-010
**Verify:** `make test TESTFLAGS='-run "TestNext|TestCmdNext"'`, then `make check` and
`cinch check`; by hand, `make run ARGS='next'` on this repo prints plan 35 with T5 to build (it
is still `[ ]` until T5 of this plan restates it).

### T3: The `tasks` grammar check
**Status:** [x]
**Files:** `internal/cinch/plans.go` (`plans.lifecycle: tasks`: the nine findings of CINCH-026 on
T1's reader, the rule inventory for rule IDs and ignore reasons, T2's slugger or its own copy
moved to a shared place for anchors; `enforce` unchanged; the unknown-value message),
`internal/cinch/plans_test.go` (the seeded-defect cases with catch-matrix comments, the edges),
`README.md` (the `plans` row of the checks table and the `cinch.yml` reference),
`.docs/rules.md` (delete CINCH-026's ignore line).
**Rules:** CINCH-026, CINCH-017, CINCH-005
**Verify:** `make test TESTFLAGS='-run "TestCheckPlans|TestSeededDefectPlans"'`, then
`make check` and `cinch check`. Each seeded case is run once with its defect removed and must
then give no finding.

### T4: Workflows render by mode
**Status:** [x]
**Files:** `internal/cinch/docs/templates/` (a `tasks` variant of `dev-plan-feature.md`,
`dev-execute-plan.md` and `dev-fix-bug.md`), `internal/cinch/render.go` (pick the variant by
`plans.lifecycle`; the rendered file names do not change), `internal/cinch/render_test.go`,
`internal/cinch/templates_test.go` (the cross-reference and denylist tests cover the variants).
What the variants say:
- Planning: the plan shape of [The format](#the-format). What proves a task is decided here, with
  the owner: a rule gets a test, named in Verify; what is judged by eye gets an Owner line and no
  test written to stand in for it. A task is as large as one Verify covers.
- Execution: start from `cinch next`. Build the one task. Someone other than the builder runs
  the gate and the Verify, and checks that each named rule's test fails without the change. Set
  `[x]`, or `[?]` when the task has an Owner line. Leave the Commit line; whoever commits removes
  it in that commit. When every task is `[x]`: move what must outlive the plan into the docs,
  delete the plan in a commit whose body says how it ended.
- Bug fix: a fix that fits one session and changes no rule needs no plan and must owe nothing;
  otherwise it is a plan in the same shape under `plans/fix/`.
**Rules:** CINCH-001, CINCH-002
**Verify:** `make test TESTFLAGS='-run "TestRender|TestWorkflow"'`, then `make check` and
`cinch check` (this repo is still on `enforce`, so its own rendered files must not change).

### T5: This repo on `tasks`
**Status:** [x]
**Files:** `cinch.yml` (`plans.lifecycle: tasks`, `plans.gate`), `.docs/workflows/` (re-rendered),
`.docs/plans/35-owes.md` and this file restated in the new format (plan 35's T5 becomes `[?]`
with an Owner line; this plan's T6 the same), `AGENTS.md` (the every-session reading list and the
Sessions paragraph give way to "run `cinch next`"), `.docs/manual-checks.md` (removed; it holds
no check) and its link in `.docs/testing.md`, `.docs/roadmap.md` (rows 35 and 36; one sentence
under `cinch context` in "Cut, and why": `next` prints only what the task marks and rule bindings
give, and is not that report restored).
**Verify:** `make install-bin`, then `cinch check` is green on this repo under `tasks`, and
`cinch next` lists plan 35 with its T5 under `yours` and this plan with T6 under `yours`.
`make test` and `make check`.

The work is on `feature/next` in `~/code/cinch-wt/plan-36-next`, branched from
`docs/plan-36-next` (the plan commit, not merged), so one `make merge` from `feature/next` lands
both.

### T6: A release, forum, then the next plan
**Status:** [?]
**Files:** `.docs/roadmap.md` (the next plan, or the decision not to go on).
**Owner:** cut a release; after forum's switch and about two weeks of use, decide the next plan

After the release, forum restates its live plans and switches to `tasks` (a task in forum, not
here). After about two weeks of use there and here: did sessions
start from `cinch next` without opening the plan, did any `[?]` go unanswered for more than a
week, did the grammar check block anything it should not have. Then decide the next plan:
removing `enforce`, `cinch plan archive` and the workflow files nobody opens.

## After this plan

In other repos, each with its own plan there:

- **harness-template:** the session-start hook becomes one call to `cinch next`; the seeded
  `AGENTS.md` and roadmap lose the reading list and the status ledgers; `git-conventions.md`
  becomes a managed file.
- **`~/.claude`:** `/next` and `/nextshot` read `cinch next` in place of the Handoff: commit what
  has a Commit line, build what `build` names, stop at a task that is the owner's.
- **limen:** `cinch next | limen -f -` replaces the hand-written builder brief.
- **Each consumer:** restate the live plans (a deletion pass), then switch the key.

