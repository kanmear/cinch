package cinch

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"cinch/internal/mdscan"
	"cinch/internal/output"
)

const (
	plansLifecycleKey = "plans.lifecycle"
	plansEnforceValue = "enforce"
	plansTasksValue   = "tasks"

	// statusLineWindow is how many lines from the top of a plan are searched
	// for its status line; a per-task `**Status:**` further down isn't the
	// plan's.
	statusLineWindow = 15
	statusLinePrefix = "**Status:**"
)

var (
	livePlanStatuses     = []string{"planned", "in-progress"}
	archivedPlanStatuses = []string{"complete", "cut"}
)

// parseStatusLine finds a plan's status in the first statusLineWindow lines of
// content: the first line starting at column 0 with `**Status:**`. word is the
// text after the marker up to the first whitespace (empty if nothing follows),
// line is 1-based, and found is false when no line in the window qualifies.
func parseStatusLine(content string) (word string, line int, found bool) {
	for i, text := range strings.SplitN(content, "\n", statusLineWindow+1) {
		if i == statusLineWindow {
			break
		}
		rest, ok := strings.CutPrefix(text, statusLinePrefix)
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) > 0 {
			word = fields[0]
		}
		return word, i + 1, true
	}
	return "", 0, false
}

// plansAllowedStatuses is the status words a plan directly in the docs-relative
// folder may carry; ok is false for a folder the check doesn't cover.
func plansAllowedStatuses(folder string) (allowed []string, ok bool) {
	switch folder {
	case "plans", "plans/fix":
		return livePlanStatuses, true
	case "plans/archive":
		return archivedPlanStatuses, true
	}
	return nil, false
}

func checkPlans(roots checkRoots, docsRoot string, m *manifest) checkResult {
	mode := manifestVar(m, plansLifecycleKey, "")
	switch mode {
	case "":
		return checkResult{noOp: plansLifecycleKey + " not set — nothing to enforce"}
	case plansEnforceValue:
		return checkPlansEnforce(roots, docsRoot)
	case plansTasksValue:
		return checkPlansTasks(roots, docsRoot)
	}
	return checkResult{findings: []finding{{
		check: "plans", level: "error", file: filepath.Join(roots.repoRoot, manifestPath), line: 1,
		message: plansLifecycleKey + ": unknown value \"" + mode + "\" (the allowed values are \"" + plansEnforceValue + "\" and \"" + plansTasksValue + "\")",
	}}}
}

// checkPlansEnforce is plans.lifecycle: enforce, the status word of a plan
// matching its folder (CINCH-017).
func checkPlansEnforce(roots checkRoots, docsRoot string) checkResult {
	var findings []finding
	checked := 0
	err := roots.walkDocs(docsRoot, func(file string) error {
		folder := path.Dir(filepath.ToSlash(mdscan.RelTo(docsRoot, file)))
		allowed, ok := plansAllowedStatuses(folder)
		if !ok {
			return nil
		}
		data, err := roots.readFile(file)
		if err != nil {
			return err
		}
		checked++
		word, line, found := parseStatusLine(string(data))
		list := strings.Join(allowed, ", ")
		switch {
		case !found:
			findings = append(findings, finding{
				check: "plans", level: "error", file: file, line: 1,
				message: "no **Status:** line in the first 15 lines (allowed in " + folder + "/: " + list + ")",
			})
		case !slices.Contains(allowed, word):
			findings = append(findings, finding{
				check: "plans", level: "error", file: file, line: line,
				message: "status \"" + word + "\" is not allowed in " + folder + "/ (allowed: " + list + ")",
			})
		}
		return nil
	})
	if err != nil {
		findings = append(findings, scanErrorFinding("plans", docsRoot, err)...)
	}
	return checkResult{findings: findings, detail: fmt.Sprintf("(%d %s checked)", checked, output.Plural(checked, "plan"))}
}

// planTaskFields are the field names a task may carry (CINCH-026).
var planTaskFields = []string{taskStatusField, "Files", planRulesField, "Verify", planOwnerField, taskCommitField}

var planTaskMarks = []string{"[ ]", "[?]", "[x]"}

// planRuleDocs reads the rule docs at most once per check run, and only when
// a plan asks. A scan error is kept for the caller to report.
type planRuleDocs struct {
	roots   checkRoots
	docs    string
	loaded  bool
	items   []ruleItem
	known   map[string]bool
	scanErr error
}

func (r *planRuleDocs) get() bool {
	if !r.loaded {
		r.loaded = true
		r.items, r.scanErr = scanRuleDocs(r.roots, r.docs)
		r.known = map[string]bool{}
		for _, item := range r.items {
			r.known[item.id] = true
		}
	}
	return r.scanErr == nil
}

// checkPlansTasks is plans.lifecycle: tasks: the findings of CINCH-026
// on every plan directly in plans/ or plans/fix/, nothing in plans/archive/.
func checkPlansTasks(roots checkRoots, docsRoot string) checkResult {
	var findings []finding
	checked := 0
	rules := &planRuleDocs{roots: roots, docs: docsRoot}
	err := roots.walkDocs(docsRoot, func(file string) error {
		folder := path.Dir(filepath.ToSlash(mdscan.RelTo(docsRoot, file)))
		if folder != "plans" && folder != "plans/fix" {
			return nil
		}
		data, err := roots.readFile(file)
		if err != nil {
			return err
		}
		checked++
		name := strings.TrimSuffix(filepath.Base(file), ".md")
		findings = append(findings, taskPlanFindings(roots, file, name, string(data), rules)...)
		return nil
	})
	if err != nil {
		findings = append(findings, scanErrorFinding("plans", docsRoot, err)...)
	}
	if rules.scanErr != nil {
		findings = append(findings, scanErrorFinding("plans", docsRoot, rules.scanErr)...)
	}
	return checkResult{findings: findings, detail: fmt.Sprintf("(%d %s checked)", checked, output.Plural(checked, "plan"))}
}

// taskPlanFindings is the findings of one plan file read as a task plan. A
// plan with no `## Tasks` section has none.
func taskPlanFindings(roots checkRoots, file, name, content string, rules *planRuleDocs) []finding {
	plan := parsePlanTasks(content)
	if plan.tasksLine == 0 {
		return nil
	}
	var findings []finding
	add := func(line int, message string) {
		findings = append(findings, finding{check: "plans", level: "error", file: file, line: line, message: message})
	}
	lines, live := splitPlanLines(content)
	allowedMarks := strings.Join(planTaskMarks, ", ")

	for i := 0; i < plan.tasksLine-1; i++ {
		if live[i] && strings.HasPrefix(lines[i], statusLinePrefix) {
			add(i+1, "a "+statusLinePrefix+" line above ## Tasks: a plan has no status of its own, the task marks give it")
		}
	}
	for _, line := range plan.strayHeadings {
		add(line, fmt.Sprintf("heading %q under ## Tasks is not a task (write ### T<n>: <title>)", strings.TrimSpace(lines[line-1])))
	}

	headings := planHeadings(lines, live)
	firstLine := map[string]int{}
	for _, task := range plan.tasks {
		if task.title == "" {
			add(task.line, fmt.Sprintf("task %s has no title (write ### T<n>: <title>)", task.id))
		}
		if first, ok := firstLine[task.id]; ok {
			add(task.line, fmt.Sprintf("task %s is used twice (first on line %d)", task.id, first))
		} else {
			firstLine[task.id] = task.line
		}

		status := task.field(taskStatusField)
		validMark := false
		switch {
		case status == nil:
			add(task.line, fmt.Sprintf("task %s has no **%s:** field (allowed values: %s)", task.id, taskStatusField, allowedMarks))
		case !slices.Contains(planTaskMarks, status.value):
			add(status.line, fmt.Sprintf("**Status:** %q is not allowed (allowed: %s)", status.value, allowedMarks))
		default:
			validMark = true
		}
		if validMark && task.mark == markOwner && task.field(planOwnerField) == nil {
			add(status.line, fmt.Sprintf("task %s is [?] and has no **%s:** field (say what the owner has to do)", task.id, planOwnerField))
		}

		if commit := task.field(taskCommitField); commit != nil && validMark && task.mark == markTodo {
			add(commit.line, fmt.Sprintf("task %s is [ ] and has a **%s:** field (only a verified task waits for a commit: mark it [x] or [?], or remove the line)", task.id, taskCommitField))
		}

		for _, field := range task.fields {
			if !slices.Contains(planTaskFields, field.name) {
				add(field.line, fmt.Sprintf("field **%s:** is not allowed in a task (allowed: %s)", field.name, strings.Join(planTaskFields, ", ")))
			}
		}

		if ids := taskRuleIDs(task); len(ids) > 0 && rules.get() {
			for _, id := range ids {
				if !rules.known[id] {
					add(task.field(planRulesField).line, fmt.Sprintf("rule %s is not defined in any rule doc", id))
				}
			}
		}

		for _, link := range taskAnchorLinks(task) {
			if !slices.ContainsFunc(headings, func(h planHeading) bool { return h.slug == normalizeAnchor(link.anchor) }) {
				add(link.line, fmt.Sprintf("link to #%s: no heading of this file has that anchor", link.anchor))
			}
		}

		if validMark && task.mark == markDone && rules.get() {
			named := regexp.MustCompile(`test lands in ` + regexp.QuoteMeta(name) + ` ` + task.id + `\b`)
			for _, item := range rules.items {
				if item.hasIgnore && named.MatchString(item.ignoreReason) {
					add(status.line, fmt.Sprintf("task %s is [x] but the ignore on %s (%s:%d) still says its test lands here: add the test and delete the ignore",
						task.id, item.id, filepath.ToSlash(mdscan.RelTo(roots.fsRoot, item.file)), item.ignoreLine))
				}
			}
		}
	}
	return findings
}
