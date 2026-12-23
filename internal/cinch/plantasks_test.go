package cinch

import (
	"reflect"
	"strings"
	"testing"
)

type fixtureTask struct {
	mark   string
	commit bool
}

var (
	taskTodo  = fixtureTask{mark: "[ ]"}
	taskOwner = fixtureTask{mark: "[?]"}
	taskDone  = fixtureTask{mark: "[x]"}
)

func (task fixtureTask) withCommit() fixtureTask {
	task.commit = true
	return task
}

// fixturePlan is a plan in the task format; its tasks are T1, T2, ... in order.
func fixturePlan(tasks ...fixtureTask) string {
	var b strings.Builder
	b.WriteString("# A plan\n\nThe why, in prose.\n\n## Tasks\n")
	for i, task := range tasks {
		id := "T" + string(rune('1'+i))
		b.WriteString("\n### " + id + ": Task " + id + "\n**Status:** " + task.mark + "\n**Verify:** `make test`\n")
		if task.commit {
			b.WriteString("**Commit:** feat: " + id + "\n")
		}
	}
	return b.String()
}

// ids names the tasks at the given indexes; a negative index is none.
func (plan planTasks) ids(indexes ...int) []string {
	var out []string
	for _, i := range indexes {
		if i >= 0 {
			out = append(out, plan.tasks[i].id)
		}
	}
	return out
}

func TestPlanTasksState(t *testing.T) {
	cases := []struct {
		name   string
		plan   string
		state  string
		build  []string
		owner  []string
		commit []string
	}{
		{name: "no tasks section", plan: "# A plan\n\nProse only.\n", state: "draft"},
		{name: "an empty tasks section", plan: "# A plan\n\n## Tasks\n\nNothing yet.\n", state: "draft"},
		{
			name: "every mark todo", plan: fixturePlan(taskTodo, taskTodo, taskTodo),
			state: "planned", build: []string{"T1"},
		},
		{
			name: "every mark done", plan: fixturePlan(taskDone, taskDone),
			state: "done",
		},
		{
			name: "the first todo is built, not the last", plan: fixturePlan(taskDone, taskTodo, taskTodo),
			state: "in progress", build: []string{"T2"},
		},
		{
			name: "an owner task above the first todo is listed", plan: fixturePlan(taskOwner, taskTodo, taskDone),
			state: "in progress", build: []string{"T2"}, owner: []string{"T1"},
		},
		{
			name: "an owner task below the first todo is listed", plan: fixturePlan(taskDone, taskTodo, taskOwner),
			state: "in progress", build: []string{"T2"}, owner: []string{"T3"},
		},
		{
			name: "owner tasks on both sides of the first todo", plan: fixturePlan(taskOwner, taskDone, taskOwner, taskTodo, taskOwner),
			state: "in progress", build: []string{"T4"}, owner: []string{"T1", "T3", "T5"},
		},
		{
			name: "no todo left lists every owner task", plan: fixturePlan(taskDone, taskOwner, taskOwner),
			state: "in progress", owner: []string{"T2", "T3"},
		},
		{
			name: "only owner tasks", plan: fixturePlan(taskOwner, taskOwner),
			state: "in progress", owner: []string{"T1", "T2"},
		},
		{
			name: "a commit line on an owner task and on a done task", plan: fixturePlan(taskDone.withCommit(), taskOwner.withCommit(), taskTodo, taskDone),
			state: "in progress", build: []string{"T3"}, owner: []string{"T2"}, commit: []string{"T1", "T2"},
		},
		{
			name: "a commit line on a todo task", plan: fixturePlan(taskTodo.withCommit(), taskTodo),
			state: "planned", build: []string{"T1"}, commit: []string{"T1"},
		},
		{
			name: "an unrecognized mark is a task but no mark", plan: fixturePlan(taskDone, fixtureTask{mark: "[-]"}, fixtureTask{mark: "planned"}),
			state: "in progress",
		},
		{
			name: "an unrecognized mark does not make a plan done", plan: fixturePlan(taskDone, fixtureTask{mark: "[X]"}),
			state: "in progress",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parsePlanTasks(tc.plan)
			// cinch:rule CINCH-027
			if got.state != tc.state {
				t.Errorf("state = %q, want %q", got.state, tc.state)
			}
			// cinch:rule CINCH-027
			if build := got.ids(got.build); !reflect.DeepEqual(build, tc.build) {
				t.Errorf("task to build = %v, want %v", build, tc.build)
			}
			// cinch:rule CINCH-027
			if owner := got.ids(got.owner...); !reflect.DeepEqual(owner, tc.owner) {
				t.Errorf("waiting on the owner = %v, want %v", owner, tc.owner)
			}
			// cinch:rule CINCH-027
			if commit := got.ids(got.commit...); !reflect.DeepEqual(commit, tc.commit) {
				t.Errorf("waiting to be committed = %v, want %v", commit, tc.commit)
			}
		})
	}
}

func TestPlanTasksFence(t *testing.T) {
	t.Run("a fenced example before the tasks section is no section", func(t *testing.T) {
		plan := "# A plan\n\n```markdown\n## Tasks\n\n### T1: Example\n**Status:** [ ]\n```\n"
		got := parsePlanTasks(plan)
		// cinch:rule CINCH-027
		if got.state != "draft" || len(got.tasks) != 0 {
			t.Errorf("state = %q with %d tasks, want draft with none", got.state, len(got.tasks))
		}
	})
	t.Run("task-shaped lines inside a fence in a task are not tasks or fields", func(t *testing.T) {
		plan := fixturePlan(taskDone) +
			"```markdown\n### T9: Example\n**Status:** [ ]\n**Commit:** feat: example\n## Handoff\n```\n"
		got := parsePlanTasks(plan)
		// cinch:rule CINCH-027
		if got.state != "done" || len(got.tasks) != 1 || got.build != -1 || len(got.commit) != 0 {
			t.Errorf("state = %q, tasks = %d, build = %d, commit = %v; want done, 1, -1, none",
				got.state, len(got.tasks), got.build, got.commit)
		}
		// the fence stays part of the block as written
		if last := got.tasks[0].lines[len(got.tasks[0].lines)-1]; last != "```" {
			t.Errorf("last line of the block = %q, want the closing fence", last)
		}
	})
}

func TestPlanTasksTodaysFormat(t *testing.T) {
	today := `# 12. A plan

**Status:** in-progress

## Why

Prose.

## Tasks

### T1: First
**Status:** [x] (done 2026-11-01)
**Depends on:** —
**Verify:** make test

### T2: Second
**Status:** [ ]
**Depends on:** T1
**Verify:** make test

### T3: Third
**Status:** [ ]
**Depends on:** T2

## Handoff

**Resume at:** T2
**Notes:**
- Nothing yet.
`
	restated := `# 12. A plan

## Why

Prose.

## Tasks

### T1: First
**Status:** [x]
**Verify:** make test

### T2: Second
**Status:** [ ]
**Verify:** make test

### T3: Third
**Status:** [ ]
`
	a, b := parsePlanTasks(today), parsePlanTasks(restated)
	// cinch:rule CINCH-027
	if a.state != "in progress" || a.state != b.state {
		t.Errorf("state = %q and %q, want in progress for both", a.state, b.state)
	}
	// cinch:rule CINCH-027
	if got, want := a.ids(a.build), b.ids(b.build); !reflect.DeepEqual(got, []string{"T2"}) || !reflect.DeepEqual(got, want) {
		t.Errorf("task to build = %v and %v, want T2 for both", got, want)
	}
	// cinch:rule CINCH-027
	if len(a.tasks) != 3 || len(b.tasks) != 3 {
		t.Errorf("tasks = %d and %d, want 3 for both (the status line and the handoff are no tasks)", len(a.tasks), len(b.tasks))
	}
}

func TestPlanTasksBlocks(t *testing.T) {
	plan := strings.Join([]string{
		"# A plan",                   // 1
		"",                           // 2
		"## Tasks",                   // 3
		"",                           // 4
		"### T1: First thing",        // 5
		"**Status:** [x] (done)",     // 6
		"**Files:** a.go, b.go,",     // 7
		"c.go",                       // 8
		"**Rules:** CINCH-027",       // 9
		"",                           // 10
		"Plain note under the task.", // 11
		"**A late field:** x",        // 12
		"#### A deeper heading",      // 13
		"",                           // 14
		"### T2: Second thing",       // 15
		"**Status:** [?]",            // 16
		"**Owner:** on the phone",    // 17
		"",                           // 18
		"### Notes",                  // 19
		"**Status:** [ ]",            // 20
		"",                           // 21
		"## Handoff",                 // 22
		"### T3: After the section",  // 23
		"**Status:** [ ]",            // 24
		"",
	}, "\n")
	got := parsePlanTasks(plan)
	if len(got.tasks) != 2 {
		t.Fatalf("tasks = %d, want 2 (a ### Notes heading ends T2's block and is no task; T3 is outside ## Tasks)", len(got.tasks))
	}
	first, second := got.tasks[0], got.tasks[1]
	if first.id != "T1" || first.title != "First thing" || first.line != 5 || first.mark != markDone {
		t.Errorf("T1 = %q %q line %d mark %q", first.id, first.title, first.line, first.mark)
	}
	if second.id != "T2" || second.line != 15 || second.mark != markOwner {
		t.Errorf("T2 = %q line %d mark %q", second.id, second.line, second.mark)
	}
	type field struct {
		name, value string
		line        int
	}
	var fields []field
	for _, f := range first.fields {
		fields = append(fields, field{f.name, f.value, f.line})
	}
	wantFields := []field{
		{"Status", "[x] (done)", 6},
		{"Files", "a.go, b.go,\nc.go", 7},
		{"Rules", "CINCH-027", 9},
		{"A late field", "x", 12},
	}
	if !reflect.DeepEqual(fields, wantFields) {
		t.Errorf("T1 fields = %v, want %v", fields, wantFields)
	}
	if want := strings.Split(plan, "\n")[4:13]; !reflect.DeepEqual(first.lines, want) {
		t.Errorf("T1 lines = %q, want %q", first.lines, want)
	}
	if want := []string{"### T1: First thing", "**Files:** a.go, b.go,", "c.go", "**Rules:** CINCH-027", "", "Plain note under the task.", "**A late field:** x", "#### A deeper heading"}; !reflect.DeepEqual(first.withoutField("Status"), want) {
		t.Errorf("T1 without Status = %q, want %q", first.withoutField("Status"), want)
	}
	if status := second.field("Status"); status == nil || status.line != 16 {
		t.Errorf("T2 Status field = %+v, want line 16", status)
	}
	if second.field("Commit") != nil {
		t.Errorf("T2 has a Commit field, want none")
	}
}

func TestPlanTasksMissingMark(t *testing.T) {
	plan := "## Tasks\n\n### T1: No status\n**Verify:** x\n\n### T2: Bad\n**Status:** soon\n"
	got := parsePlanTasks(plan)
	if len(got.tasks) != 2 || got.tasks[0].mark != markNone || got.tasks[1].mark != markNone {
		t.Fatalf("tasks = %+v, want two with no mark", got.tasks)
	}
	if got.tasks[0].field("Status") != nil {
		t.Errorf("T1 has a Status field, want none")
	}
	if status := got.tasks[1].field("Status"); status == nil || status.value != "soon" {
		t.Errorf("T2 Status = %+v, want value soon", status)
	}
}
