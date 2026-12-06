package cinch

import (
	"regexp"
	"strings"

	"cinch/internal/mdscan"
)

type taskMark byte

const (
	// markNone is a missing or unrecognized mark: the task counts as a task but
	// is neither to build, waiting on the owner, nor done.
	markNone  taskMark = 0
	markTodo  taskMark = ' '
	markOwner taskMark = '?'
	markDone  taskMark = 'x'
)

const (
	planStateDraft      = "draft"
	planStatePlanned    = "planned"
	planStateInProgress = "in progress"
	planStateDone       = "done"

	planTasksHeading = "Tasks"
	taskStatusField  = "Status"
	taskCommitField  = "Commit"
)

var (
	planHeadingRe   = regexp.MustCompile(`^(#{1,6})[ \t]+(.*?)[ \t]*$`)
	planTaskTitleRe = regexp.MustCompile(`^(T\d+):[ \t]*(.*)$`)
	planFieldRe     = regexp.MustCompile(`^\*\*([^*:]+):\*\*[ \t]*(.*)$`)
	planMarkRe      = regexp.MustCompile(`^\[([ ?x])\]`)
)

// planField is one `**Name:** value` line of a task and the lines that
// continue it. line is the 1-based file line; start and end index the task's
// lines, end exclusive.
type planField struct {
	name  string
	value string
	line  int
	start int
	end   int
}

// planTask is a `### T<n>: title` block under `## Tasks`. lines is the block as
// written, from the heading to the line before the next heading of level
// three or higher, trailing blank lines dropped; line is the heading's 1-based
// file line.
type planTask struct {
	id     string
	title  string
	line   int
	mark   taskMark
	fields []planField
	lines  []string
}

// planTasks is a plan read as tasks: the state and the three selections of
// CINCH-027, as indexes into tasks. build is -1 when no task is to be built.
type planTasks struct {
	state  string
	tasks  []planTask
	build  int
	owner  []int
	commit []int

	// tasksLine is the 1-based line of the first `## Tasks` heading outside a
	// fence, 0 when there is none. strayHeadings are the lines of `###`
	// headings under it that are not `### T<n>: ...` and so are not tasks.
	tasksLine     int
	strayHeadings []int
}

// field returns the first field called name, or nil.
func (task planTask) field(name string) *planField {
	for i := range task.fields {
		if task.fields[i].name == name {
			return &task.fields[i]
		}
	}
	return nil
}

// withoutField returns the block's lines minus the lines of the first field
// called name, so a task prints as written without its Status line.
func (task planTask) withoutField(name string) []string {
	field := task.field(name)
	if field == nil {
		return task.lines
	}
	out := make([]string, 0, len(task.lines))
	out = append(out, task.lines[:field.start]...)
	return append(out, task.lines[field.end:]...)
}

// splitPlanLines is a plan's lines and, for each, whether it is outside a
// fenced code block.
func splitPlanLines(content string) ([]string, []bool) {
	var lines []string
	_ = mdscan.ForEachLine(strings.NewReader(content), func(_ int, line string) {
		lines = append(lines, line)
	})
	live := make([]bool, len(lines))
	_ = mdscan.ForEachFencedLineBytes([]byte(content), func(lineNumber int, _ string) {
		live[lineNumber-1] = true
	})
	return lines, live
}

// parsePlanTasks reads a plan's `## Tasks` section. Lines inside a fenced code
// block are never headings, tasks or fields, but stay in the block as written.
func parsePlanTasks(content string) planTasks {
	lines, live := splitPlanLines(content)

	var tasks []planTask
	var tasksLine int
	var stray []int
	inTasks := false
	open := false
	finish := func() {
		if open {
			tasks[len(tasks)-1].finish(live)
		}
		open = false
	}
	for i, line := range lines {
		if heading := planHeadingRe.FindStringSubmatch(line); live[i] && heading != nil {
			level := len(heading[1])
			if level <= 3 {
				finish()
			}
			switch {
			case level <= 2:
				inTasks = level == 2 && heading[2] == planTasksHeading
				if inTasks && tasksLine == 0 {
					tasksLine = i + 1
				}
			case level == 3 && inTasks:
				if title := planTaskTitleRe.FindStringSubmatch(heading[2]); title != nil {
					tasks = append(tasks, planTask{id: title[1], title: title[2], line: i + 1})
					open = true
				} else {
					stray = append(stray, i+1)
				}
			}
		}
		if open {
			tasks[len(tasks)-1].lines = append(tasks[len(tasks)-1].lines, line)
		}
	}
	finish()
	plan := selectPlanTasks(tasks)
	plan.tasksLine = tasksLine
	plan.strayHeadings = stray
	return plan
}

// finish trims the block, reads its fields and takes the mark from Status.
func (task *planTask) finish(live []bool) {
	for n := len(task.lines); n > 0 && strings.TrimSpace(task.lines[n-1]) == ""; n-- {
		task.lines = task.lines[:n-1]
	}
	current := -1
	for j, line := range task.lines {
		fileLine := task.line + j
		isLive := live[fileLine-1]
		if match := planFieldRe.FindStringSubmatch(line); isLive && match != nil {
			task.fields = append(task.fields, planField{
				name: match[1], value: strings.TrimSpace(match[2]), line: fileLine, start: j, end: j + 1,
			})
			current = len(task.fields) - 1
			continue
		}
		if current >= 0 && isLive && strings.TrimSpace(line) != "" && planHeadingRe.FindString(line) == "" {
			field := &task.fields[current]
			field.value += "\n" + strings.TrimSpace(line)
			field.end = j + 1
			continue
		}
		current = -1
	}
	if status := task.field(taskStatusField); status != nil {
		if match := planMarkRe.FindStringSubmatch(status.value); match != nil {
			task.mark = taskMark(match[1][0])
		}
	}
}

// selectPlanTasks computes CINCH-027 from the marks alone, in file order.
func selectPlanTasks(tasks []planTask) planTasks {
	plan := planTasks{tasks: tasks, build: -1}
	todo, done := 0, 0
	for i, task := range tasks {
		switch task.mark {
		case markTodo:
			todo++
			if plan.build < 0 {
				plan.build = i
			}
		case markDone:
			done++
		}
		if task.field(taskCommitField) != nil {
			plan.commit = append(plan.commit, i)
		}
	}
	for i, task := range tasks {
		if task.mark == markOwner && (plan.build < 0 || i < plan.build) {
			plan.owner = append(plan.owner, i)
		}
	}
	switch {
	case len(tasks) == 0:
		plan.state = planStateDraft
	case todo == len(tasks):
		plan.state = planStatePlanned
	case done == len(tasks):
		plan.state = planStateDone
	default:
		plan.state = planStateInProgress
	}
	return plan
}
