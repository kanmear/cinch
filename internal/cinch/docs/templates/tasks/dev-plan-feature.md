# Feature Planning

Use this when the change spans more than one layer, more than one session, or adds or changes a rule.

Otherwise make the change directly, but still do the missing-rule step (step 2).

The output is a plan file, `{{paths.docs}}/plans/<feature-slug>.md`, confirmed by the user before
any implementation code is written. Rule docs are any doc under `{{paths.docs}}/` with numbered
`ID-NNN` items; `cinch rules --json` lists every rule with its file, line, and markers.

## 1. Find the rules that apply

- Run `cinch impact <files you expect to touch>`: it names the rules whose doc `owns:` those
  paths or whose markers sit in them.
- Search the rule docs for the feature's nouns and verbs, and read each candidate rule in full.
- When rules from more than one doc apply, check each pair for a case neither one decides. Each
  such case is a gap for step 2.

Reference rules by ID only. Never copy a rule's numbered item into the plan: cinch parses every
doc under `{{paths.docs}}/`, plans included, so a copied item becomes a duplicate rule ID.

## 2. Missing-rule step

List the invariants this feature introduces or relies on that no rule states. Apply the Admission
Test ([Doc Philosophy](docs-philosophy.md)): anything a code change could violate and a reader
couldn't recover from the source becomes a new rule before any code is written. Example: who may
receive a realtime event that carries restricted content.

Also list rules that read two ways for this feature; each needs clarifying before it can be tested.

## 3. What proves each task

There is no test-plan section. Decide here, with the user, what proves each task:

- A rule gets a test, named in the task's Verify. The test that enforces a rule carries a
  `cinch:rule <ID>` comment above it.
- What only a person can judge, by eye or on a device, gets an `**Owner:**` line saying what to
  look at. Write no test to stand in for it.

A task is as large as one Verify covers: once it is done, the Verify passes and proves the task's
part works. Split by what can pass on its own (a query, then the handler that calls it, then the
UI that consumes it). Keep several layers in one task only when splitting would leave a state that
doesn't build or run, and say so in the task.

## 4. ⛔ Checkpoint

Present in one message: the existing rules that apply (by ID), the gaps and ambiguities from steps
1–2 with the rule text you propose for each, and what proves each task. Ask whether the rules are
complete and correct and whether the proofs cover what matters. Wait for confirmation. A corrected
rule means revised Verify lines.

Then write the confirmed new or changed rules via `{{paths.docs}}/workflows/docs-maintain-domain.md`.

A new rule has no test yet, and `cinch check` fails a rule without a marker. Put
`<!-- cinch:ignore: test lands in <plan> T<n> -->` directly under it; the task that adds the test
removes that line (details in docs-maintain-domain.md, "Write it").

## 5. Plan file

A plan is a title, prose stating the design in the present tense (under any headings you like),
and a `## Tasks` section. It has no status line and no Rules, Test Plan or Handoff section, and a
task names no other task it waits for: the order of the file is the order of the work, and
`cinch next` reads the state from the task marks.

```markdown
# <Feature>

The why and the design, in prose.

## <A part of the design>
What it does, in the present tense.

## Tasks

### T1: <title>
**Status:** [ ]
**Files:** <paths and what changes>
**Rules:** <IDs this task enforces>
**Verify:** <the tests that prove it, run with the project's test command>

See [the part](#a-part-of-the-design).

### T2: <title>
**Status:** [?]
**Verify:** <what can be run>
**Owner:** <what the owner checks, and where>
```

A task block runs from its heading to the next heading of level three or higher. Only
`**Status:**` is required:

- `[ ]` is to build, `[?]` waits on the owner, `[x]` is done. A task that is the owner's from the
  start is written at `[?]`. A `[?]` task holds no later task up.
- `Files`, `Rules`, `Verify`, `Owner` and `Commit` are the other fields. `Commit` is written
  during execution (see dev-execute-plan.md).
- A field's value runs to the next field, blank line or heading. A note for a task is plain text
  under the fields, after a blank line; without one it is read as part of the field above it.
- A task may link to a `#section` of the plan's prose; `cinch next` prints that section with it.

Only plans live in `plans/`: the roadmap is `{{paths.docs}}/roadmap.md`, and work put off goes in
its `## Deferred` section.

Work through the tasks with `{{paths.docs}}/workflows/dev-execute-plan.md`, which also covers
completion.
