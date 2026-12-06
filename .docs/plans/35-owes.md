# 35. `cinch owes`: what a change obliges

**Status:** in-progress

## Why

cinch holds a checked graph (rule, marker, code path) and uses it for one question at commit
time: is everything still tied together? `owes` asks the same graph about one change: what
does this diff oblige? It is the first of three state-derived views (`next`, `here`, `owes`)
accepted as a direction on 2026-12-05; the study and a prototype run on limen, forum and pugio
are in the artifact [What Cinch Already Knows](https://claude.ai/artifact/35Vav1nfV6jDQxvbDMPAtg).

Two findings from that run shape this plan:

- Of the 61 `fix/` and `ui/` merges since 2026-11-01 in five repos, 59 owe nothing. A contract
  on the diff is proportional without anyone choosing a workflow.
- `cinch check` passes a rule whose text changed while its test did not, because a marker
  still exists somewhere. That pattern was 15 of 93 rule edits in limen, 51 of 120 in forum and
  7 of 12 in pugio (it includes plan-first `docs/` merges whose test lands later).

This reverses part of the roadmap's "no agent-facing surface" position. It stays inside the
exception that position names: the surface is workflow-timed (the pre-commit hook), and every
line it prints is derived from bindings.

## Decisions

Confirmed by the owner on 2026-12-05.

- **The change is the branch against the trunk.** The staged content is compared with the
  merge-base of HEAD and the first `commit.protect` branch, so a rule edited in one commit and
  its test in the next count as one change, and a squash onto the trunk is the whole branch.
- **Print-only.** `owes` never changes an exit code in this plan. Blocking is a later plan,
  decided after about two weeks of output in limen and forum (T5).
- **It replaces the impact advisory in the pre-commit hook.** One block per commit. `cinch
  impact` stays as a command.
- **Three rules**, as written in [Rules](../rules.md): the base, when a rule is owed, advisory
  only.

Decided in T4:

- **`buildImpact` and `printImpact`'s `capped` flag are gone.** Only the hook called the wrapper
  and passed `capped` true, so `impact.go` keeps `buildImpactReport`, an uncapped `printImpact`,
  `capList` and `maxImpactListed` (the owes block uses the last two). Alternative: keep the
  dead flag and wrapper. Removed because the plan says to remove what only the hook used, and
  the capped goldens would have tested code nothing runs.
- **The hook's block is `hookOwes` in `owes.go`, not inline in `hook.go`.** It resolves the base
  from `cinch.yml` as the command does, swallows every error including a failed base
  resolution, and prints nothing then. Alternative: inline it in `cmdHookPreCommit`. Chosen to
  keep `hook.go` the size it was and the swallow rule in one commented place.
- **The hook half of CINCH-025 is tested in `owes_test.go` on `owesRuleRepo`, with four cases:**
  an owed rule printed with the same exit code as without; a failing check giving the same exit
  with and without an owed rule; an unstaged edit left out of the block; an `owes` scan error
  printing nothing. Alternative: one case per old impact test. The old two tests could not stay, since they called `buildImpact`.

Left out on purpose: failing a commit, a "wording only" escape (it is needed only once `owes`
can block), the `next` and `here` views, and a `cinch status` that prints all three.

## Output

`cinch owes` and the hook print the same block to stderr. Owed lines come first, sorted by rule
ID, then notes. A change that owes nothing and has no notes prints nothing.

```
cinch owes: against main (merge-base 1a2b3c4), 9 files differ
  owed  OPS-002 changed its text; no file holding its marker differs (backend/tests/backup/backup_test.go)
  owed  AUTH-019 is new; its marker is in a file that does not differ (backend/tests/auth/token_test.go)
  note  REM-009 changed with its test (backend/tests/handlers/reminders_test.go)
  note  HARN-025 is new and has no test (ignored: test lands in local-config T2)
  note  TUI-008 lost a marker (tests/tui/git_test.go); 3 remain
  note  files under .docs/domain/push.md's owns: differ and no file holding a marker does
  note  files that differ hold 6 rules whose text did not change: PWA-002, PWA-003, PWA-004 +3 more
```

Notes, in this order:

- a rule changed together with a file holding its marker;
- a new rule that has an ignore and no marker;
- a rule that kept its item and lost a marker, with the count that remain;
- per rule doc, files under its `owns:` differ and no marker-carrying file differs anywhere in
  the change;
- the rules whose markers sit in files that differ and whose text did not change (what the
  impact advisory's marker lines say today), capped in the hook as `printImpact` caps now and
  uncapped from the command.

cinch has no notion of a test file. "A file holding a marker" stands in for it everywhere above.

## Rules

- Existing: CINCH-006 and CINCH-012 — the hook's `owes` reads the same index snapshot as the
  checks. CINCH-010 — marker order is stable, and the block's order must be too. CINCH-013 —
  the hook's last lines still name every step. CINCH-014 — where a rule item ends, which is
  what "the rule's text" means here.
- New: CINCH-023, CINCH-024, CINCH-025 — written in [Rules](../rules.md), each with an ignore
  line naming the task that adds its test.

## Test Plan

All in `internal/cinch/owes_test.go`, on scratch repos from `gitTestHelper`.

- [x] CINCH-023: on a topic branch two commits ahead of `main` with `commit.protect: [main]`,
  the base is the merge-base and the change set holds files from both commits and the index.
- [x] CINCH-023: the base is HEAD with no `commit.protect`, on the protected branch itself, and
  for a branch that shares no history with it; `--base` overrides each.
- [x] CINCH-023 (edge): an unborn HEAD compares against the empty tree, so every staged file
  differs.
- [x] CINCH-024: a rule's text changed and its marker file untouched is owed; the same change
  with the marker file also changed is a note.
- [x] CINCH-024: a re-wrapped item (whitespace only) is neither owed nor noted.
- [x] CINCH-024: a new rule with a marker in an untouched file is owed; with its marker in a
  changed file it is a note; with an ignore and no marker it is a note.
- [x] CINCH-024 (edge): a rule moved to another doc with the same text is not a text change.
- [x] CINCH-025: `cinch owes` exits 0 with owed lines printed, and nonzero on malformed front
  matter (as `cinch impact` does).
- [x] CINCH-025: the pre-commit hook exits the same with an owed rule staged as without it, and
  a scan error inside `owes` prints nothing and moves nothing.
- [x] Output: one golden test of the block above, capped and uncapped.

## Tasks

### T1: The base and the change set
**Status:** [x]
**Depends on:** —
**Files:** `internal/cinch/owes.go` (new: resolve the base from `commit.protect`, `--base`, HEAD
or the empty tree; list the files that differ between the base and the index),
`internal/cinch/owes_test.go` (new), `.docs/rules.md` (add `internal/cinch/owes.go` to `owns:`;
delete CINCH-023's ignore line).
**Rules:** CINCH-023
**Verify:** `make test TESTFLAGS='-run TestOwesBase'`, then `make check` and `cinch check`.

### T2: Which rules are owed
**Status:** [x]
**Depends on:** T1
**Files:** `internal/cinch/owes.go` (rule items of each rule doc that differs, parsed at the base
with `git show` and in the snapshot with `parseRuleItems`; text compared with whitespace
collapsed; owed lines and the five notes computed from the change set, the snapshot's marker
scan and `owns:`), `internal/cinch/owes_test.go`, `.docs/rules.md` (delete CINCH-024's ignore
line).
**Rules:** CINCH-024
**Verify:** `make test TESTFLAGS='-run TestOwes'`, then `make check` and `cinch check`.

### T3: The command and its output
**Status:** [x]
**Depends on:** T2
**Files:** `internal/cinch/owes.go` (`CmdOwes`, the printer), `main.go` (the `owes` case and the
usage line), `internal/cinch/owes_test.go` (golden output, exit codes), `README.md` (the command
list and a short passage beside `cinch impact`'s), `.docs/architecture.md` (name `owes.go`),
`.docs/rules.md` (delete CINCH-025's ignore line; the command half of its test lands here).
**Rules:** CINCH-025
**Verify:** `make test TESTFLAGS='-run "TestOwes|TestCmdOwes"'`, then `make check` and
`cinch check`; by hand, `make run ARGS='owes --base HEAD~3'` on this repo prints a block.

### T4: The pre-commit hook prints `owes`
**Status:** [x]
**Depends on:** T3
**Files:** `internal/cinch/hook.go` (the `buildImpact`/`printImpact` call in
`cmdHookPreCommit` gives way to `owes` on the same snapshot, capped, errors swallowed as now),
`internal/cinch/impact.go` and its tests (remove what only the hook used),
`internal/cinch/hook_test.go` and `internal/cinch/owes_test.go` (the hook half of CINCH-025),
`README.md` and `.docs/architecture.md` where they describe what the hook prints.
**Rules:** CINCH-025, CINCH-006
**Verify:** `make test`, `make check`, `cinch check`; then `make install-bin` and one commit on a
scratch branch that edits a rule's text without its test shows the owed line and still commits.

### T5: Two weeks of output, then decide on blocking
**Status:** [ ]
**Depends on:** T4, and a release (the owner's)
**Files:** this plan's Handoff with the counts; `.docs/roadmap.md` (the next plan, or the
decision not to block).
**Rules:** —
**Verify:** the owner's. After the release reaches limen and forum: how many commits printed an
owed line, how many of those were real, how many were rewording, and whether agents acted on
them. Then decide whether owed lines fail the squash, and what the "wording only" escape is.

## Handoff

**Last completed:** T4 — the pre-commit hook prints the `owes` block (`hookOwes` in
`internal/cinch/owes.go`, called from `cmdHookPreCommit` on the snapshot it already has, capped,
every error swallowed) in place of the impact advisory. `buildImpact` and `printImpact`'s `capped`
flag are removed from `impact.go`; `cinch impact` is unchanged in behavior. README and
`.docs/architecture.md` describe the hook's `owes` block.
**Verified:** `TestCmdHookPreCommitOwes` in `internal/cinch/owes_test.go` (not `hook_test.go`:
`cinch.yml` excludes that file from marker scans, so a marker there binds nothing). Its four
subtests carry the `cinch:rule CINCH-025` markers: an owed line prints with the same exit code as
without; a failing check exits 1 with or without an owed rule; an edit to one rule staged and
another left unstaged names only the staged one (the block reads the index); a scan error inside
`owes` prints nothing and exits 0. Mutations that surface the scan error, and that read the working
tree in `hookOwes`, each fail it. `cinch rules --json` lists CINCH-025's markers in `owes_test.go`.
`make test`, `make check`, `cinch check`; `make install-bin`, then a commit in a throwaway clone
that edited a rule's text without its test printed the owed line and still committed.
**Resume at:** T5, which waits on the owner's release and two weeks of output in limen and forum.
The code is done; T5 is counting and deciding.
**Notes:**
- Work is on `feature/owes`, branched from `docs/plan-35-owes` (which holds the plan commit and
  is not merged yet), so one `make merge` from `feature/owes` lands both.
- A release is the owner's (`make release`); until then no consumer repo prints the block.
- T5's counts come from the hook's stderr: `owed` lines, and whether the commit after one touched
  a marker file. `cinch owes --base REF` reproduces a past commit's block.
- A plan may not contain a numbered item that starts with a bold rule ID, or a marker-shaped
  comment: cinch parses plans as docs.
