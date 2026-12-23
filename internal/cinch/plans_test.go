package cinch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const plansEnforceManifest = "paths:\n  docs: .docs\nplans:\n  lifecycle: enforce\n"

// plansTestRepo writes files, keyed by docs-relative path, under a fresh
// docs root next to a cinch.yml holding manifestBody.
func plansTestRepo(t *testing.T, manifestBody string, files map[string]string) (root, docsRoot string) {
	t.Helper()
	root = t.TempDir()
	docsRoot = filepath.Join(root, ".docs")
	writeTestFile(t, root, "cinch.yml", manifestBody)
	for name, content := range files {
		path := filepath.Join(docsRoot, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Dir(path), filepath.Base(path), content)
	}
	return root, docsRoot
}

func checkPlansTest(t *testing.T, manifestBody string, files map[string]string) (checkResult, string) {
	t.Helper()
	root, docsRoot := plansTestRepo(t, manifestBody, files)
	return checkPlans(workingTreeRoots(root), docsRoot, loadTestManifest(t, root)), docsRoot
}

// cinch:rule CINCH-017
func TestParseStatusLine(t *testing.T) {
	filler := strings.Repeat("filler\n", 14)
	cases := []struct {
		name      string
		content   string
		wantWord  string
		wantLine  int
		wantFound bool
	}{
		{"word only", "# T\n\n**Status:** planned\n", "planned", 3, true},
		{"word then text", "**Status:** complete — shipped\n", "complete", 1, true},
		{"nothing after the marker", "**Status:**\n", "", 1, true},
		{"marker with trailing space only", "**Status:** \n", "", 1, true},
		{"no trailing newline", "**Status:** cut", "cut", 1, true},
		{"line 15 is read", filler + "**Status:** planned\n", "planned", 15, true},
		{"line 16 is not read", filler + "x\n**Status:** planned\n", "", 0, false},
		{"first status line wins", "**Status:** planned\n**Status:** complete\n", "planned", 1, true},
		{"indented marker is not a status line", "  **Status:** planned\n", "", 0, false},
		{"no bold is not a status line", "Status: planned\n", "", 0, false},
		{"empty content", "", "", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			word, line, found := parseStatusLine(c.content)
			if word != c.wantWord || line != c.wantLine || found != c.wantFound {
				t.Fatalf("parseStatusLine = (%q, %d, %v), want (%q, %d, %v)", word, line, found, c.wantWord, c.wantLine, c.wantFound)
			}
		})
	}
}

// cinch:rule CINCH-017
func TestCheckPlansKeyUnsetEnforcesNothing(t *testing.T) {
	result, _ := checkPlansTest(t, "paths:\n  docs: .docs\n", map[string]string{
		"plans/a.md": "# A\n\nno status here\n",
	})
	if len(result.findings) != 0 {
		t.Fatalf("findings = %+v, want none without plans.lifecycle", result.findings)
	}
	if want := "plans.lifecycle not set"; !strings.Contains(result.noOp, want) {
		t.Fatalf("noOp = %q, want it to say %q", result.noOp, want)
	}
}

// cinch:rule CINCH-017
func TestCheckPlansLiveFolderRejectsComplete(t *testing.T) {
	result, docsRoot := checkPlansTest(t, plansEnforceManifest, map[string]string{
		"plans/a.md": "# A\n\n**Status:** complete\n",
	})
	if len(result.findings) != 1 {
		t.Fatalf("findings = %+v, want exactly one", result.findings)
	}
	f := result.findings[0]
	if f.check != "plans" || f.level != "error" || f.file != filepath.Join(docsRoot, "plans", "a.md") || f.line != 3 {
		t.Fatalf("finding = %+v, want a plans error on plans/a.md line 3", f)
	}
	for _, want := range []string{`"complete"`, "planned", "in-progress"} {
		if !strings.Contains(f.message, want) {
			t.Fatalf("message = %q, want it to contain %q", f.message, want)
		}
	}
}

// cinch:rule CINCH-017
func TestCheckPlansArchiveRejectsInProgress(t *testing.T) {
	result, docsRoot := checkPlansTest(t, plansEnforceManifest, map[string]string{
		"plans/archive/a.md": "# A\n\n**Status:** in-progress\n",
	})
	if len(result.findings) != 1 {
		t.Fatalf("findings = %+v, want exactly one", result.findings)
	}
	f := result.findings[0]
	if f.file != filepath.Join(docsRoot, "plans", "archive", "a.md") || f.line != 3 {
		t.Fatalf("finding = %+v, want plans/archive/a.md line 3", f)
	}
	for _, want := range []string{`"in-progress"`, "complete", "cut"} {
		if !strings.Contains(f.message, want) {
			t.Fatalf("message = %q, want it to contain %q", f.message, want)
		}
	}
}

// cinch:rule CINCH-017
func TestCheckPlansReadsOnlyTheFirstFifteenLines(t *testing.T) {
	late := strings.Repeat("filler\n", 15) + "**Status:** planned\n"
	taskStatus := "# A\n\nno plan status\n" + strings.Repeat("filler\n", 14) + "### T1\n**Status:** [x]\n"
	result, docsRoot := checkPlansTest(t, plansEnforceManifest, map[string]string{
		"plans/late.md":  late,
		"plans/tasks.md": taskStatus,
	})
	if len(result.findings) != 2 {
		t.Fatalf("findings = %+v, want one per file", result.findings)
	}
	for _, f := range result.findings {
		if f.line != 1 || !strings.Contains(f.message, "no **Status:** line in the first 15 lines") ||
			!strings.Contains(f.message, "planned") || !strings.Contains(f.message, "in-progress") {
			t.Fatalf("finding = %+v, want line 1 saying no status line in the first 15 and the allowed words", f)
		}
	}
	if result.findings[0].file != filepath.Join(docsRoot, "plans", "late.md") &&
		result.findings[1].file != filepath.Join(docsRoot, "plans", "late.md") {
		t.Fatalf("findings = %+v, want one for late.md", result.findings)
	}
}

// cinch:rule CINCH-017
func TestCheckPlansStatusWordMustMatchExactly(t *testing.T) {
	files := map[string]string{
		"plans/archive/no-bold.md":   "# A\n\nStatus: complete\n",
		"plans/archive/capital.md":   "# A\n\n**Status:** Complete\n",
		"plans/archive/synonym.md":   "# A\n\n**Status:** done\n",
		"plans/archive/comma.md":     "# A\n\n**Status:** complete, shipped\n",
		"plans/archive/dash.md":      "# A\n\n**Status:** complete — shipped in abc123\n",
		"plans/archive/paren.md":     "# A\n\n**Status:** complete (abc123)\n",
		"plans/archive/cut-bare.md":  "# A\n\n**Status:** cut\n",
		"plans/archive/cut-prose.md": "# A\n\n**Status:** cut — superseded by plan 9\n",
	}
	result, docsRoot := checkPlansTest(t, plansEnforceManifest, files)
	got := map[string]bool{}
	for _, f := range result.findings {
		got[filepath.Base(f.file)] = true
	}
	for _, name := range []string{"no-bold.md", "capital.md", "synonym.md", "comma.md"} {
		if !got[name] {
			t.Errorf("no finding for %s under %s, want one", name, docsRoot)
		}
	}
	for _, name := range []string{"dash.md", "paren.md", "cut-bare.md", "cut-prose.md"} {
		if got[name] {
			t.Errorf("finding for %s, want it to pass", name)
		}
	}
	if len(result.findings) != 4 {
		t.Fatalf("findings = %+v, want exactly four", result.findings)
	}
}

// cinch:rule CINCH-017
func TestCheckPlansFixFolderUsesLiveWords(t *testing.T) {
	result, docsRoot := checkPlansTest(t, plansEnforceManifest, map[string]string{
		"plans/fix/ok.md":  "# F\n\n**Status:** planned\n",
		"plans/fix/bad.md": "# F\n\n**Status:** complete\n",
	})
	if len(result.findings) != 1 || result.findings[0].file != filepath.Join(docsRoot, "plans", "fix", "bad.md") {
		t.Fatalf("findings = %+v, want exactly one, on plans/fix/bad.md", result.findings)
	}
}

// cinch:rule CINCH-017
func TestCheckPlansIgnoresOtherSubfolders(t *testing.T) {
	result, _ := checkPlansTest(t, plansEnforceManifest, map[string]string{
		"plans/notes/x.md":          "# Notes\n\nno status\n",
		"plans/archive/x/y.md":      "# Deep\n\nno status\n",
		"plans/fix/deeper/z.md":     "# Deep\n\nno status\n",
		"other/plans/a.md":          "# Elsewhere\n\nno status\n",
		"plans/archive/ok.md":       "# A\n\n**Status:** complete\n",
		"plans/notes-not-md.txt":    "no status\n",
		"plans/fix/not-markdown.go": "package x\n",
	})
	if len(result.findings) != 0 {
		t.Fatalf("findings = %+v, want none: only plans/, plans/fix/ and plans/archive/ are checked", result.findings)
	}
}

// cinch:rule CINCH-017
func TestCheckPlansUnknownKeyValue(t *testing.T) {
	root, docsRoot := plansTestRepo(t, "paths:\n  docs: .docs\nplans:\n  lifecycle: strict\n", map[string]string{
		"plans/a.md": "# A\n\nno status\n",
	})
	result := checkPlans(workingTreeRoots(root), docsRoot, loadTestManifest(t, root))
	if len(result.findings) != 1 {
		t.Fatalf("findings = %+v, want exactly one", result.findings)
	}
	f := result.findings[0]
	if f.check != "plans" || f.level != "error" || f.file != filepath.Join(root, manifestPath) || f.line != 1 {
		t.Fatalf("finding = %+v, want a plans error on cinch.yml line 1", f)
	}
	for _, want := range []string{"strict", "enforce"} {
		if !strings.Contains(f.message, want) {
			t.Fatalf("message = %q, want it to contain %q", f.message, want)
		}
	}
}

const plansTasksManifest = "paths:\n  docs: .docs\nplans:\n  lifecycle: tasks\n"

// planLines joins lines into a plan file's text.
func planLines(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// tasksRulesDoc is a rule doc defining TST-001, with no ignore.
const tasksRulesDoc = "# Rules\n\n1. **TST-001** the rule\n"

// tasksCleanPlan is a plan every check of CINCH-026 passes; the defect cases
// below change one thing in it.
var tasksCleanPlan = planLines(
	"# Plan A",
	"",
	"Prose.",
	"",
	"## Tasks",
	"",
	"### T1: One",
	"**Status:** [x]",
	"**Files:** a.go",
	"**Rules:** TST-001",
	"**Verify:** `make test`",
	"See [the prose](#plan-a).",
	"",
	"### T2: Two",
	"**Status:** [?]",
	"**Owner:** check it by eye",
)

// plansFindingsOf runs the plans check under tasks over files (docs-relative)
// and returns what it found.
func plansFindingsOf(t *testing.T, files map[string]string) ([]finding, string) {
	t.Helper()
	result, docsRoot := checkPlansTest(t, plansTasksManifest, files)
	return result.findings, docsRoot
}

// wantOnePlansFinding runs defect and asserts exactly one plans finding on
// the given line of plans/a.md whose message contains every part; then runs
// clean and asserts none.
func wantOnePlansFinding(t *testing.T, defect, clean string, extra map[string]string, line int, parts ...string) {
	t.Helper()
	files := func(plan string) map[string]string {
		out := map[string]string{"plans/a.md": plan}
		for name, content := range extra {
			out[name] = content
		}
		return out
	}
	findings, docsRoot := plansFindingsOf(t, files(defect))
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want exactly one", findings)
	}
	f := findings[0]
	if f.check != "plans" || f.level != "error" || f.file != filepath.Join(docsRoot, "plans", "a.md") || f.line != line {
		t.Fatalf("finding = %+v, want a plans error on plans/a.md line %d", f, line)
	}
	for _, want := range parts {
		if !strings.Contains(f.message, want) {
			t.Fatalf("message = %q, want it to contain %q", f.message, want)
		}
	}
	if findings, _ = plansFindingsOf(t, files(clean)); len(findings) != 0 {
		t.Fatalf("with the defect removed, findings = %+v, want none", findings)
	}
}

// replaceLine returns plan with its 1-based line n replaced by text.
func replaceLine(plan string, n int, text string) string {
	lines := strings.Split(plan, "\n")
	lines[n-1] = text
	return strings.Join(lines, "\n")
}

// insertLine returns plan with text as the new 1-based line n.
func insertLine(plan string, n int, text string) string {
	lines := strings.Split(plan, "\n")
	lines = append(lines[:n-1], append([]string{text}, lines[n-1:]...)...)
	return strings.Join(lines, "\n")
}

// catch-matrix: plans | caught | a plan status line above ## Tasks (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansStatusAboveTasks(t *testing.T) {
	defect := insertLine(tasksCleanPlan, 3, "**Status:** planned")
	wantOnePlansFinding(t, defect, tasksCleanPlan, map[string]string{"rules.md": tasksRulesDoc}, 3, "**Status:**", "## Tasks")
}

// catch-matrix: plans | caught | a ### heading under ## Tasks that is not ### T<n>: <title> (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansMalformedTaskHeading(t *testing.T) {
	extra := map[string]string{"rules.md": tasksRulesDoc}
	t.Run("not a task heading", func(t *testing.T) {
		defect := insertLine(tasksCleanPlan, 13, "### Notes")
		wantOnePlansFinding(t, defect, tasksCleanPlan, extra, 13, "### T<n>: <title>")
	})
	t.Run("empty title", func(t *testing.T) {
		defect := replaceLine(tasksCleanPlan, 14, "### T2:")
		wantOnePlansFinding(t, defect, tasksCleanPlan, extra, 14, "### T<n>: <title>")
	})
}

// catch-matrix: plans | caught | a task ID used twice (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansDuplicateTaskID(t *testing.T) {
	defect := replaceLine(tasksCleanPlan, 14, "### T1: Two")
	wantOnePlansFinding(t, defect, tasksCleanPlan, map[string]string{"rules.md": tasksRulesDoc}, 14, "T1", "twice")
}

// catch-matrix: plans | caught | a task with no Status field, or a Status that is not [ ], [?] or [x] (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansTaskStatus(t *testing.T) {
	extra := map[string]string{"rules.md": tasksRulesDoc}
	t.Run("missing", func(t *testing.T) {
		defect := strings.Replace(tasksCleanPlan, "**Status:** [x]\n", "", 1)
		wantOnePlansFinding(t, defect, tasksCleanPlan, extra, 7, "**Status:**", "[ ]", "[?]", "[x]")
	})
	for _, value := range []string{"[x] done", "[X]", "[ ]x", "done", "[]"} {
		t.Run("value "+value, func(t *testing.T) {
			defect := replaceLine(tasksCleanPlan, 8, "**Status:** "+value)
			wantOnePlansFinding(t, defect, tasksCleanPlan, extra, 8, "**Status:**", "[ ]", "[?]", "[x]")
		})
	}
}

// catch-matrix: plans | caught | a [?] task with no Owner line (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansOwnerMissing(t *testing.T) {
	defect := strings.Replace(tasksCleanPlan, "**Owner:** check it by eye\n", "", 1)
	wantOnePlansFinding(t, defect, tasksCleanPlan, map[string]string{"rules.md": tasksRulesDoc}, 15, "[?]", "**Owner:**")
}

// catch-matrix: plans | caught | a [ ] task with a Commit line (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansCommitOnOpenTask(t *testing.T) {
	extra := map[string]string{"rules.md": tasksRulesDoc}
	done := insertLine(tasksCleanPlan, 12, "**Commit:** feat: one")
	open := replaceLine(done, 8, "**Status:** [ ]")
	t.Run("done", func(t *testing.T) {
		wantOnePlansFinding(t, open, done, extra, 12, "T1", "[ ]", "**Commit:**")
	})
	t.Run("owner", func(t *testing.T) {
		owner := replaceLine(replaceLine(done, 8, "**Status:** [?]"), 9, "**Owner:** check it")
		wantOnePlansFinding(t, open, owner, extra, 12, "T1", "[ ]", "**Commit:**")
	})
}

// catch-matrix: plans | caught | a task field other than Status, Files, Rules, Verify, Owner, Commit (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansUnknownField(t *testing.T) {
	defect := insertLine(tasksCleanPlan, 9, "**Depends on:** T0")
	wantOnePlansFinding(t, defect, tasksCleanPlan, map[string]string{"rules.md": tasksRulesDoc}, 9, "Depends on", "Status, Files, Rules, Verify, Owner, Commit")
}

// catch-matrix: plans | caught | a Rules line naming a rule ID no rule doc defines (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansUnknownRuleID(t *testing.T) {
	defect := replaceLine(tasksCleanPlan, 10, "**Rules:** TST-001, TST-404")
	wantOnePlansFinding(t, defect, tasksCleanPlan, map[string]string{"rules.md": tasksRulesDoc}, 10, "TST-404", "not defined in any rule doc")
}

// catch-matrix: plans | caught | a link to a same-file anchor no heading produces (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansBrokenAnchor(t *testing.T) {
	defect := replaceLine(tasksCleanPlan, 12, "See [the prose](#plan-b).")
	wantOnePlansFinding(t, defect, tasksCleanPlan, map[string]string{"rules.md": tasksRulesDoc}, 12, "#plan-b")
}

// catch-matrix: plans | caught | a [x] task whose rule's ignore still says the test lands in it (CINCH-026)
// cinch:rule CINCH-026
func TestSeededDefectPlansDoneTaskStillIgnored(t *testing.T) {
	rules := "# Rules\n\n1. **TST-001** the rule\n   <!-- cinch:ignore: test lands in a T1 -->\n"
	clean := replaceLine(tasksCleanPlan, 8, "**Status:** [ ]")
	wantOnePlansFinding(t, tasksCleanPlan, clean, map[string]string{"rules.md": rules}, 8, "TST-001", "rules.md:4", "T1")
}

// cinch:rule CINCH-026
func TestCheckPlansTasksCleanPlanAndNoTasksSection(t *testing.T) {
	findings, _ := plansFindingsOf(t, map[string]string{
		"plans/a.md":     tasksCleanPlan,
		"plans/fix/b.md": tasksCleanPlan,
		// Today's format, a status line and all, has no ## Tasks section to read.
		"plans/c.md": "# C\n\n**Status:** planned\n\n### Notes\n**Depends on:** x\n",
		"rules.md":   tasksRulesDoc,
	})
	if len(findings) != 0 {
		t.Fatalf("findings = %+v, want none", findings)
	}
}

// cinch:rule CINCH-026
func TestCheckPlansTasksReadsPlansAndFixNotArchive(t *testing.T) {
	bad := planLines("# A", "", "## Tasks", "", "### T1: One", "**Depends on:** x")
	findings, docsRoot := plansFindingsOf(t, map[string]string{
		"plans/archive/old.md": bad,
		"plans/fix/b.md":       bad,
		"plans/notes/c.md":     bad,
	})
	if len(findings) != 2 {
		t.Fatalf("findings = %+v, want the fix plan's two (no Status, unknown field) and nothing from archive/ or notes/", findings)
	}
	for _, f := range findings {
		if f.file != filepath.Join(docsRoot, "plans", "fix", "b.md") {
			t.Fatalf("finding = %+v, want it on plans/fix/b.md", f)
		}
	}
}

// cinch:rule CINCH-026
// cinch:rule CINCH-005
func TestCheckPlansTasksFencesAndInlineCodeAreNotFindings(t *testing.T) {
	plan := planLines(
		"# A",
		"",
		"```",
		"**Status:** planned",
		"### Notes",
		"```",
		"",
		"## Tasks",
		"",
		"### T1: One",
		"**Status:** [ ]",
		"```",
		"**Depends on:** T0",
		"See [gone](#nowhere).",
		"### Nope",
		"```",
		"A link in code, `[gone](#nowhere)`, is not a link.",
	)
	findings, _ := plansFindingsOf(t, map[string]string{"plans/a.md": plan})
	if len(findings) != 0 {
		t.Fatalf("findings = %+v, want none", findings)
	}
}

// cinch:rule CINCH-026
func TestCheckPlansTasksIgnoreNamingAnotherPlansTask(t *testing.T) {
	rules := planLines(
		"# Rules",
		"",
		"1. **TST-001** the rule",
		"   <!-- cinch:ignore: test lands in b T2 -->",
		"2. **TST-002** another",
		"   <!-- cinch:ignore: test lands in a T20 -->",
	)
	plan := planLines(
		"# A", "", "## Tasks", "",
		"### T2: Two", "**Status:** [x]", "**Rules:** TST-001", "",
		"### T3: Three", "**Status:** [x]", "**Rules:** TST-002",
	)
	findings, _ := plansFindingsOf(t, map[string]string{"plans/a.md": plan, "rules.md": rules})
	if len(findings) != 0 {
		t.Fatalf("findings = %+v, want none: the ignores name plan b's T2 and plan a's T20", findings)
	}
}

// cinch:rule CINCH-026
func TestCheckPlansTasksRuleDocScanErrorIsAFinding(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a file mode does not stop root from reading")
	}
	root, docsRoot := plansTestRepo(t, plansTasksManifest, map[string]string{
		"plans/a.md": tasksCleanPlan,
		"rules.md":   tasksRulesDoc,
	})
	unreadable := filepath.Join(docsRoot, "rules.md")
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}
	result := checkPlans(workingTreeRoots(root), docsRoot, loadTestManifest(t, root))
	if len(result.findings) != 1 || result.findings[0].check != "plans" || !strings.Contains(result.findings[0].message, "failed to scan") {
		t.Fatalf("findings = %+v, want one scan-error finding", result.findings)
	}
}

// cinch:rule CINCH-026
func TestCheckPlansTasksReadsRuleDocsOnlyWhenAPlanNeedsThem(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a file mode does not stop root from reading")
	}
	plan := planLines("# A", "", "## Tasks", "", "### T1: One", "**Status:** [ ]", "**Rules:** —", "", "### T2: Two", "**Status:** [?]", "**Owner:** you")
	root, docsRoot := plansTestRepo(t, plansTasksManifest, map[string]string{"plans/a.md": plan, "rules.md": tasksRulesDoc})
	if err := os.Chmod(filepath.Join(docsRoot, "rules.md"), 0); err != nil {
		t.Fatal(err)
	}
	result := checkPlans(workingTreeRoots(root), docsRoot, loadTestManifest(t, root))
	if len(result.findings) != 0 {
		t.Fatalf("findings = %+v, want none: no task names a rule and none is [x], so the rule docs are not read", result.findings)
	}
}

// cinch:rule CINCH-017
func TestCheckPlansUnknownValueNamesBothAllowed(t *testing.T) {
	root, docsRoot := plansTestRepo(t, "paths:\n  docs: .docs\nplans:\n  lifecycle: strict\n", nil)
	result := checkPlans(workingTreeRoots(root), docsRoot, loadTestManifest(t, root))
	if len(result.findings) != 1 {
		t.Fatalf("findings = %+v, want exactly one", result.findings)
	}
	for _, want := range []string{`"strict"`, `"enforce"`, `"tasks"`} {
		if !strings.Contains(result.findings[0].message, want) {
			t.Fatalf("message = %q, want it to contain %s", result.findings[0].message, want)
		}
	}
}
