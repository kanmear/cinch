package cinch

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"cinch/internal/mdscan"
	"cinch/internal/output"
)

const (
	plansGateKey   = "plans.gate"
	planOwnerField = "Owner"
	planRulesField = "Rules"

	nextThenLine = "then    build this task only · run the gate · set the mark · leave a Commit line · stop"
	nextFixDir   = "fix"
)

var (
	nextSlugLinkRe = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	nextRuleLeadRe = regexp.MustCompile(`^\*\*[^*]+\*\*\s*`)
)

// livePlan is a plan file directly in plans/ or plans/fix/, read as tasks.
// name is the file name without .md, prefixed fix/ for a fix plan.
type livePlan struct {
	name    string
	slug    string
	fix     bool
	content string
	tasks   planTasks
}

// planHeading is a heading outside a fence: level, GitHub slug and the index
// of its line.
type planHeading struct {
	level int
	slug  string
	line  int
}

// readLivePlans reads the working tree's plans: file name order within
// plans/, then plans/fix/, never plans/archive/ (CINCH-010). A folder that
// doesn't exist holds none.
func readLivePlans(docsRoot string) ([]livePlan, error) {
	var plans []livePlan
	for _, folder := range []string{"", nextFixDir} {
		directory := filepath.Join(docsRoot, "plans", folder)
		entries, err := os.ReadDir(directory)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(directory, entry.Name()))
			if err != nil {
				return nil, err
			}
			slug := strings.TrimSuffix(entry.Name(), ".md")
			plan := livePlan{name: slug, slug: slug, fix: folder != "", content: string(data), tasks: parsePlanTasks(string(data))}
			if plan.fix {
				plan.name = nextFixDir + "/" + slug
			}
			plans = append(plans, plan)
		}
	}
	return plans, nil
}

// pickPlan finds the plan name names: its name, or a bare slug that only a
// fix plan has. It returns -1 when none matches.
func pickPlan(plans []livePlan, name string) int {
	for i, plan := range plans {
		if plan.name == name {
			return i
		}
	}
	for i, plan := range plans {
		if plan.fix && plan.slug == name {
			return i
		}
	}
	return -1
}

// CmdNext is `cinch next [NAME]`: what is waiting in the live plans, and the
// task to build in full when one plan is in progress or NAME picks one. It
// reads the working tree, writes only stdout and exits nonzero only when a
// scan fails (CINCH-028).
func CmdNext(repoRoot, name string) int {
	m, err := loadManifestOptional(repoRoot)
	if err != nil {
		return output.Fail("next", err)
	}
	docsRoot := filepath.Join(repoRoot, docsPathValue(m))
	plans, err := readLivePlans(docsRoot)
	if err != nil {
		return output.Fail("next", err)
	}
	if len(plans) == 0 {
		if name != "" {
			return output.UsageError(fmt.Sprintf("next: no plan named %q (no live plans)", name))
		}
		fmt.Printf("no live plans in %s/\n", filepath.ToSlash(filepath.Join(mdscan.RelTo(repoRoot, docsRoot), "plans")))
		return 0
	}

	// Without a name the plan to show is the one in progress, when it is the only one.
	picked := -1
	if name != "" {
		if picked = pickPlan(plans, name); picked < 0 {
			names := make([]string, len(plans))
			for i, plan := range plans {
				names[i] = plan.name
			}
			return output.UsageError(fmt.Sprintf("next: no plan named %q (live plans: %s)", name, strings.Join(names, ", ")))
		}
	} else {
		inProgress := 0
		for i, plan := range plans {
			if plan.tasks.state == planStateInProgress {
				inProgress++
				picked = i
			}
		}
		if inProgress != 1 {
			picked = -1
		}
	}

	text := nextList(plans)
	if picked >= 0 && plans[picked].tasks.build >= 0 {
		block, err := nextBlock(repoRoot, docsRoot, m, plans[picked])
		if err != nil {
			return output.Fail("next", err)
		}
		text += "\n" + block
	}
	fmt.Print(text)
	return 0
}

// nextList is the header line of each plan with what waits under it.
func nextList(plans []livePlan) string {
	nameWidth, stateWidth := 0, 0
	for _, plan := range plans {
		nameWidth = max(nameWidth, len(plan.name))
		stateWidth = max(stateWidth, len(plan.tasks.state))
	}
	var b strings.Builder
	for _, plan := range plans {
		state := plan.tasks.state
		header := fmt.Sprintf("%-*s   %-*s", nameWidth, plan.name, stateWidth, state)
		if state != planStateDraft {
			done := 0
			for _, task := range plan.tasks.tasks {
				if task.mark == markDone {
					done++
				}
			}
			header += fmt.Sprintf("   %d of %d done", done, len(plan.tasks.tasks))
		}
		if state == planStateDone {
			header += "   close it"
		}
		b.WriteString(strings.TrimRight(header, " ") + "\n")

		if state != planStateInProgress && state != planStateDone {
			continue
		}
		for _, i := range plan.tasks.commit {
			b.WriteString(nextWaiting("commit", plan.tasks.tasks[i], planFieldText(plan.tasks.tasks[i], taskCommitField)))
		}
		if state != planStateInProgress {
			continue
		}
		for _, i := range plan.tasks.owner {
			task := plan.tasks.tasks[i]
			text := planFieldText(task, planOwnerField)
			if text == "" {
				text = task.title
			}
			b.WriteString(nextWaiting("yours", task, text))
		}
		if build := plan.tasks.build; build >= 0 {
			b.WriteString(nextWaiting("build", plan.tasks.tasks[build], plan.tasks.tasks[build].title))
		}
	}
	return b.String()
}

func nextWaiting(label string, task planTask, text string) string {
	return fmt.Sprintf("%-8s%s  %s\n", label, task.id, text)
}

// planFieldText is a field's value on one line, whitespace collapsed.
func planFieldText(task planTask, name string) string {
	field := task.field(name)
	if field == nil {
		return ""
	}
	return strings.Join(strings.Fields(field.value), " ")
}

// nextBlock is the task to build as written without its Status line, the
// plan sections it links, the rules it names, the gate and the closing line.
func nextBlock(repoRoot, docsRoot string, m *manifest, plan livePlan) (string, error) {
	task := plan.tasks.tasks[plan.tasks.build]
	parts := []string{strings.TrimRight(strings.Join(task.withoutField(taskStatusField), "\n"), "\n")}

	lines, live := splitPlanLines(plan.content)
	headings := planHeadings(lines, live)
	seen := map[string]bool{}
	for _, anchor := range taskAnchors(task) {
		section := planSection(lines, headings, anchor)
		if len(section) == 0 || seen[strings.ToLower(anchor)] {
			continue
		}
		seen[strings.ToLower(anchor)] = true
		parts = append(parts, strings.Join(section, "\n"))
	}

	rules, err := nextRules(repoRoot, docsRoot, m, task)
	if err != nil {
		return "", err
	}
	if rules != "" {
		parts = append(parts, rules)
	}
	if gate := m.list(plansGateKey); len(gate) > 0 {
		parts = append(parts, "gate    "+strings.Join(gate, " · ")+"\n"+nextThenLine)
	} else {
		parts = append(parts, nextThenLine)
	}
	return strings.Join(parts, "\n\n") + "\n", nil
}

// taskRuleIDs reads a task's Rules line: comma-separated, a dash or nothing
// meaning none.
func taskRuleIDs(task planTask) []string {
	field := task.field(planRulesField)
	if field == nil {
		return nil
	}
	var ids []string
	seen := map[string]bool{}
	for _, id := range strings.FieldsFunc(field.value, func(r rune) bool { return r == ',' || r == '\n' }) {
		id = strings.TrimSpace(id)
		if id == "" || id == "—" || id == "-" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// nextRules prints each named rule's item text and where it is written. It
// reads rules the way `cinch rules --json` does, so a rule doc that fails
// that scan fails here.
func nextRules(repoRoot, docsRoot string, m *manifest, task planTask) (string, error) {
	ids := taskRuleIDs(task)
	if len(ids) == 0 {
		return "", nil
	}
	var rules []ruleItemJSON
	if rulesEnforced(m) {
		inventory, err := buildRulesInventory(repoRoot, docsRoot, markerScanOptionsFor(m))
		if err != nil {
			return "", err
		}
		rules = inventory.Rules
	} else {
		items, err := scanRuleDocs(workingTreeRoots(repoRoot), docsRoot)
		if err != nil {
			return "", err
		}
		rules = make([]ruleItemJSON, len(items))
		for i, item := range items {
			rules[i] = ruleItemJSON{ID: item.id, File: item.file, Line: item.line, Text: item.text}
		}
	}
	byID := map[string]ruleItemJSON{}
	for _, rule := range rules {
		if _, ok := byID[rule.ID]; !ok {
			byID[rule.ID] = rule
		}
	}
	width := 0
	for _, id := range ids {
		width = max(width, len(id))
	}
	width += 2
	var b strings.Builder
	for _, id := range ids {
		rule, ok := byID[id]
		if !ok {
			fmt.Fprintf(&b, "%-*snot found in any rule doc\n", width, id)
			continue
		}
		text := nextRuleLeadRe.ReplaceAllString(owesText(rule.Text), "")
		if rule.HasIgnore && len(rule.Markers) == 0 {
			text = "(no test yet) " + text
		}
		file := filepath.ToSlash(mdscan.RelTo(repoRoot, rule.File))
		fmt.Fprintf(&b, "%-*s%s\n%s%s:%d\n", width, id, text, strings.Repeat(" ", width), file, rule.Line)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// taskAnchor is a same-file `#anchor` link: the anchor without the `#` and the
// 1-based file line the link is on.
type taskAnchor struct {
	anchor string
	line   int
}

// taskAnchorLinks lists the same-file `#anchor` links of a task, in order, with
// links inside fences and inline code left out (CINCH-005).
func taskAnchorLinks(task planTask) []taskAnchor {
	var anchors []taskAnchor
	_ = mdscan.ForEachFencedLine(strings.NewReader(strings.Join(task.lines, "\n")), func(lineNumber int, line string) {
		for _, match := range mdLinkRe.FindAllStringSubmatch(stripInlineCode(line), -1) {
			if target := linkTargetFrom(match[1]); strings.HasPrefix(target, "#") && len(target) > 1 {
				anchors = append(anchors, taskAnchor{anchor: target[1:], line: task.line + lineNumber - 1})
			}
		}
	})
	return anchors
}

// taskAnchors is the anchors of taskAnchorLinks without their lines.
func taskAnchors(task planTask) []string {
	var anchors []string
	for _, link := range taskAnchorLinks(task) {
		anchors = append(anchors, link.anchor)
	}
	return anchors
}

// planHeadings lists the headings outside fences with their GitHub slugs; a
// repeated slug gets -1, -2, ... in document order.
func planHeadings(lines []string, live []bool) []planHeading {
	var headings []planHeading
	counts := map[string]int{}
	for i, line := range lines {
		match := planHeadingRe.FindStringSubmatch(line)
		if !live[i] || match == nil {
			continue
		}
		slug := githubSlug(match[2])
		counts[slug]++
		if n := counts[slug]; n > 1 {
			slug = fmt.Sprintf("%s-%d", slug, n-1)
		}
		headings = append(headings, planHeading{level: len(match[1]), slug: slug, line: i})
	}
	return headings
}

// githubSlug is a heading's anchor as GitHub makes it: lower case, letters,
// digits, hyphens and underscores kept, spaces to hyphens, the rest dropped.
func githubSlug(heading string) string {
	heading = nextSlugLinkRe.ReplaceAllString(heading, "$1")
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// normalizeAnchor is an anchor as it is compared with heading slugs: percent
// escapes decoded, lower case.
func normalizeAnchor(anchor string) string {
	if decoded, err := url.PathUnescape(anchor); err == nil {
		anchor = decoded
	}
	return strings.ToLower(anchor)
}

// planSection is the section the anchor names: its heading to the line before
// the next heading of the same or a higher level, trailing blank lines
// dropped. An anchor no heading has gives none.
func planSection(lines []string, headings []planHeading, anchor string) []string {
	anchor = normalizeAnchor(anchor)
	for i, heading := range headings {
		if heading.slug != anchor {
			continue
		}
		end := len(lines)
		for _, next := range headings[i+1:] {
			if next.level <= heading.level {
				end = next.line
				break
			}
		}
		section := lines[heading.line:end]
		for len(section) > 0 && strings.TrimSpace(section[len(section)-1]) == "" {
			section = section[:len(section)-1]
		}
		return section
	}
	return nil
}
