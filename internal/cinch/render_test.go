package cinch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withVersion sets the package-level Version for the duration of the test
// and restores it afterward.
func withVersion(t *testing.T, version string) {
	t.Helper()
	old := Version
	Version = version
	t.Cleanup(func() { Version = old })
}

func readTestFile(t *testing.T, directory, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// cinch:rule CINCH-004
func TestSyncRequireCinchNotConfigured(t *testing.T) {
	withVersion(t, "1.2.3")
	directory := t.TempDir()
	content := "paths:\n  docs: .docs\n"
	writeTestFile(t, directory, "cinch.yml", content)

	if err := syncRequireCinch(directory, true); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	if got := readTestFile(t, directory, "cinch.yml"); got != content {
		t.Fatalf("cinch.yml = %q, want unchanged %q", got, content)
	}
}

func TestSyncRequireCinchDevBuildSkips(t *testing.T) {
	withVersion(t, "dev")
	directory := t.TempDir()
	content := "require:\n  cinch: 1.2.3\n"
	writeTestFile(t, directory, "cinch.yml", content)

	if err := syncRequireCinch(directory, false); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	if got := readTestFile(t, directory, "cinch.yml"); got != content {
		t.Fatalf("cinch.yml = %q, want unchanged %q", got, content)
	}
}

func TestSyncRequireCinchAlreadyMatches(t *testing.T) {
	withVersion(t, "1.2.3")
	directory := t.TempDir()
	content := "require:\n  cinch: 1.2.3\n"
	writeTestFile(t, directory, "cinch.yml", content)

	if err := syncRequireCinch(directory, false); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	if got := readTestFile(t, directory, "cinch.yml"); got != content {
		t.Fatalf("cinch.yml = %q, want unchanged %q", got, content)
	}
}

// cinch:rule CINCH-004
func TestSyncRequireCinchRewritesExactMismatch(t *testing.T) {
	withVersion(t, "1.2.4")
	directory := t.TempDir()
	original := "paths:\n  docs: .docs\n  hooks: .githooks\n\n# pin the tool version\nrequire:\n  cinch: 1.2.3\n"
	writeTestFile(t, directory, "cinch.yml", original)

	if err := syncRequireCinch(directory, false); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	want := "paths:\n  docs: .docs\n  hooks: .githooks\n\n# pin the tool version\nrequire:\n  cinch: 1.2.4\n"
	if got := readTestFile(t, directory, "cinch.yml"); got != want {
		t.Fatalf("cinch.yml = %q, want %q (only the pin value should change)", got, want)
	}
}

func TestSyncRequireCinchPreservesQuoteStyle(t *testing.T) {
	withVersion(t, "1.2.4")
	directory := t.TempDir()
	writeTestFile(t, directory, "cinch.yml", "require:\n  cinch: '1.2.3'  # keep me quoted\n")

	if err := syncRequireCinch(directory, false); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	want := "require:\n  cinch: '1.2.4'  # keep me quoted\n"
	if got := readTestFile(t, directory, "cinch.yml"); got != want {
		t.Fatalf("cinch.yml = %q, want %q", got, want)
	}
}

// cinch:rule CINCH-004
func TestSyncRequireCinchLeavesRangeUntouched(t *testing.T) {
	withVersion(t, "1.9.9")
	directory := t.TempDir()
	content := "require:\n  cinch: '>=2.0.0'\n"
	writeTestFile(t, directory, "cinch.yml", content)

	if err := syncRequireCinch(directory, false); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	m := loadTestManifest(t, directory)
	if got, ok := manifestSetting(m, requireCinchKey); !ok || got != ">=2.0.0" {
		t.Fatalf("require.cinch = %q, ok=%v, want unchanged >=2.0.0", got, ok)
	}
}

// cinch:rule CINCH-004
func TestSyncRequireCinchLeavesAnyUntouched(t *testing.T) {
	withVersion(t, "1.2.4")
	directory := t.TempDir()
	content := "require:\n  cinch: any\n"
	writeTestFile(t, directory, "cinch.yml", content)

	if err := syncRequireCinch(directory, true); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	if got := readTestFile(t, directory, "cinch.yml"); got != content {
		t.Fatalf("cinch.yml = %q, want unchanged %q", got, content)
	}
}

// cinch:rule CINCH-008
func TestSyncRequireCinchRaisesFloorOnlyWhenAsked(t *testing.T) {
	withVersion(t, "1.2.4")
	original := "paths:\n  docs: .docs\n\n# floor\nrequire:\n  cinch: '>=1.2.3'  # keep\n"

	directory := t.TempDir()
	writeTestFile(t, directory, "cinch.yml", original)
	if err := syncRequireCinch(directory, false); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}
	if got := readTestFile(t, directory, "cinch.yml"); got != original {
		t.Fatalf("cinch.yml = %q, want unchanged %q without raiseFloor", got, original)
	}

	if err := syncRequireCinch(directory, true); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}
	want := "paths:\n  docs: .docs\n\n# floor\nrequire:\n  cinch: '>=1.2.4'  # keep\n"
	if got := readTestFile(t, directory, "cinch.yml"); got != want {
		t.Fatalf("cinch.yml = %q, want %q (only the floor should change)", got, want)
	}
}

// cinch:rule CINCH-008
func TestSyncRequireCinchNeverLowersFloor(t *testing.T) {
	withVersion(t, "1.9.9")
	directory := t.TempDir()
	content := "require:\n  cinch: '>=2.0.0'\n"
	writeTestFile(t, directory, "cinch.yml", content)

	if err := syncRequireCinch(directory, true); err != nil {
		t.Fatalf("syncRequireCinch: %v", err)
	}

	if got := readTestFile(t, directory, "cinch.yml"); got != content {
		t.Fatalf("cinch.yml = %q, want unchanged %q", got, content)
	}
}

func TestCmdRenderSyncsRequireCinch(t *testing.T) {
	withVersion(t, "1.2.4")
	root := t.TempDir()
	writeTestFile(t, root, "cinch.yml", "require:\n  cinch: 1.2.3\n")

	if code := CmdRender(root); code != 0 {
		t.Fatalf("CmdRender = %d, want 0", code)
	}

	m := loadTestManifest(t, root)
	if got, ok := manifestSetting(m, requireCinchKey); !ok || got != "1.2.4" {
		t.Fatalf("require.cinch = %q, ok=%v, want 1.2.4", got, ok)
	}
	if _, err := os.Stat(filepath.Join(root, defaultHooksPath, "pre-commit")); err != nil {
		t.Fatalf("expected hook shim to be rendered: %v", err)
	}
}

// cinch:rule CINCH-002
func TestCmdRenderRemovesOrphans(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "cinch.yml", "")
	directory := filepath.Join(root, defaultDocsPath, workflowsSubdir)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	staleBody := "# Retired workflow\n"
	writeTestFile(t, directory, "retired.md", header("docs/templates/retired.md", staleBody, styleMarkdown)+staleBody)
	writeTestFile(t, directory, "hand-written.md", "# Ours\n")

	if code := CmdRender(root); code != 0 {
		t.Fatalf("CmdRender = %d, want 0", code)
	}

	if _, err := os.Stat(filepath.Join(directory, "retired.md")); !os.IsNotExist(err) {
		t.Fatalf("retired.md stat err = %v, want it removed", err)
	}
	if got := readTestFile(t, directory, "hand-written.md"); got != "# Ours\n" {
		t.Fatalf("hand-written.md = %q, want it untouched", got)
	}
}

// TestCmdRenderNamesOnlyChangedFiles pins that render tells a no-op from a
// write: a first run names every file it wrote, a repeat names none and
// counts them, and a single edited file is named alone.
func TestCmdRenderNamesOnlyChangedFiles(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "cinch.yml", "")

	var code int
	first := captureStdout(t, func() { code = CmdRender(root) })
	if code != 0 {
		t.Fatalf("CmdRender = %d, want 0", code)
	}
	written := strings.Count(first, "rendered ")
	if written == 0 || strings.Contains(first, "up to date") {
		t.Fatalf("first render output = %q, want a rendered line per file and no up-to-date line", first)
	}

	second := captureStdout(t, func() { code = CmdRender(root) })
	if want := fmt.Sprintf("%d files up to date\n", written); code != 0 || second != want {
		t.Fatalf("repeat render = %d, output %q, want only %q", code, second, want)
	}

	hook := filepath.Join(root, defaultHooksPath)
	writeTestFile(t, hook, "pre-commit", "stale\n")
	third := captureStdout(t, func() { code = CmdRender(root) })
	want := fmt.Sprintf("rendered %s/pre-commit\n%d files up to date\n", defaultHooksPath, written-1)
	if code != 0 || third != want {
		t.Fatalf("partial render = %d, output %q, want %q", code, third, want)
	}
}

const tasksManifest = "plans:\n  lifecycle: tasks\n"

// tasksVariantNames are the workflows that render by plans.lifecycle.
var tasksVariantNames = []string{"dev-plan-feature.md", "dev-execute-plan.md", "dev-fix-bug.md"}

// renderRepo writes cinch.yml and renders it into root.
func renderRepo(t *testing.T, root, manifestContent string) {
	t.Helper()
	writeTestFile(t, root, "cinch.yml", manifestContent)
	if code := captureCode(t, func() int { return CmdRender(root) }); code != 0 {
		t.Fatalf("CmdRender(%q) = %d, want 0", manifestContent, code)
	}
}

func captureCode(t *testing.T, fn func() int) (code int) {
	t.Helper()
	captureStdout(t, func() { code = fn() })
	return code
}

// workflowSnapshot reads every file under the workflows directory by name.
func workflowSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	directory := filepath.Join(root, defaultDocsPath, workflowsSubdir)
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := map[string]string{}
	for _, e := range entries {
		snapshot[e.Name()] = readTestFile(t, directory, e.Name())
	}
	return snapshot
}

func sourceHeader(source string) string {
	return "from " + source + " — do not edit"
}

// cinch:rule CINCH-001
func TestCmdRenderTasksModeWritesVariants(t *testing.T) {
	base := t.TempDir()
	renderRepo(t, base, "")
	tasks := t.TempDir()
	renderRepo(t, tasks, tasksManifest)

	baseFiles, taskFiles := workflowSnapshot(t, base), workflowSnapshot(t, tasks)
	if len(baseFiles) != len(taskFiles) {
		t.Fatalf("tasks render wrote %d workflow files, default wrote %d: the file names must not change", len(taskFiles), len(baseFiles))
	}
	variant := map[string]bool{}
	for _, name := range tasksVariantNames {
		variant[name] = true
		content, ok := taskFiles[name]
		if !ok {
			t.Fatalf("tasks render did not write %s", name)
		}
		if want := sourceHeader(templatesDirectory + "/" + tasksTemplatesSubdir + "/" + name); !strings.Contains(content, want) {
			t.Errorf("%s header does not name the variant, want %q in:\n%s", name, want, firstLines(content, 3))
		}
		if content == baseFiles[name] {
			t.Errorf("%s is identical in tasks mode, want the variant", name)
		}
	}
	for name, content := range baseFiles {
		if variant[name] {
			continue
		}
		if taskFiles[name] != content {
			t.Errorf("%s differs in tasks mode, want the other workflows unchanged", name)
		}
	}
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(s, "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

// cinch:rule CINCH-002
func TestCmdRenderSwitchingModeWritesTheOtherVariant(t *testing.T) {
	for _, back := range []struct{ name, manifest string }{
		{"enforce", "plans:\n  lifecycle: enforce\n"},
		{"unset", ""},
		{"unknown", "plans:\n  lifecycle: bogus\n"},
	} {
		t.Run(back.name, func(t *testing.T) {
			root := t.TempDir()
			reference := t.TempDir()
			renderRepo(t, reference, back.manifest)
			want := workflowSnapshot(t, reference)

			renderRepo(t, root, tasksManifest)
			if got := workflowSnapshot(t, root); got[tasksVariantNames[0]] == want[tasksVariantNames[0]] {
				t.Fatalf("tasks render of %s equals the %s render, nothing to switch", tasksVariantNames[0], back.name)
			}
			directory := filepath.Join(root, defaultDocsPath, workflowsSubdir)
			writeTestFile(t, directory, "hand-written.md", "# Ours\n")

			renderRepo(t, root, back.manifest)
			got := workflowSnapshot(t, root)
			if got["hand-written.md"] != "# Ours\n" {
				t.Errorf("hand-written.md = %q, want it untouched", got["hand-written.md"])
			}
			delete(got, "hand-written.md")
			if len(got) != len(want) {
				t.Errorf("switching back left %d workflow files, a fresh %s render has %d (an orphan, or something removed)", len(got), back.name, len(want))
			}
			for name, content := range want {
				if got[name] != content {
					t.Errorf("%s after switching back to %s differs from a fresh render", name, back.name)
				}
			}

			renderRepo(t, root, tasksManifest)
			again := workflowSnapshot(t, root)
			delete(again, "hand-written.md")
			if len(again) != len(want) {
				t.Errorf("switching to tasks again left %d workflow files, want %d", len(again), len(want))
			}
			if !strings.Contains(again[tasksVariantNames[0]], sourceHeader(templatesDirectory+"/"+tasksTemplatesSubdir+"/"+tasksVariantNames[0])) {
				t.Errorf("%s did not return to the variant", tasksVariantNames[0])
			}
		})
	}
}

// findingsFor runs the generated check over the working tree of root.
func generatedFindingsFor(t *testing.T, root string) []finding {
	t.Helper()
	return checkGenerated(workingTreeRoots(root), loadTestManifest(t, root), nil).findings
}

func hasFindingFor(findings []finding, file string) bool {
	for _, f := range findings {
		if f.file == file {
			return true
		}
	}
	return false
}

// cinch:rule CINCH-001
func TestCheckGeneratedTasksVariantHandEdit(t *testing.T) {
	root := t.TempDir()
	renderRepo(t, root, tasksManifest)
	name := defaultDocsPath + "/" + workflowsSubdir + "/" + tasksVariantNames[0]
	original := readTestFile(t, root, name)
	if !strings.Contains(original, sourceHeader(templatesDirectory+"/"+tasksTemplatesSubdir+"/"+tasksVariantNames[0])) {
		t.Fatalf("%s is not the variant:\n%s", name, firstLines(original, 3))
	}
	if findings := generatedFindingsFor(t, root); len(findings) != 0 {
		t.Fatalf("fresh tasks render has findings: %+v", findings)
	}

	writeTestFile(t, root, name, original+"\nhand-edited line\n")
	if findings := generatedFindingsFor(t, root); !hasFindingFor(findings, name) {
		t.Fatalf("findings = %+v, want a generated finding for the hand-edited variant %s", findings, name)
	}
}

// A switch of mode without a render leaves the three files stale for the
// other mode: the check names them, and a render clears it.
// cinch:rule CINCH-001
func TestCheckGeneratedModeSwitchWithoutRender(t *testing.T) {
	root := t.TempDir()
	renderRepo(t, root, tasksManifest)
	writeTestFile(t, root, "cinch.yml", "plans:\n  lifecycle: enforce\n")

	findings := generatedFindingsFor(t, root)
	for _, name := range tasksVariantNames {
		file := defaultDocsPath + "/" + workflowsSubdir + "/" + name
		if !hasFindingFor(findings, file) {
			t.Errorf("findings = %+v, want a generated finding for %s after the key changed without a render", findings, file)
		}
	}
	if len(findings) != len(tasksVariantNames) {
		t.Errorf("findings = %+v, want exactly the %d variant files", findings, len(tasksVariantNames))
	}

	renderRepo(t, root, "plans:\n  lifecycle: enforce\n")
	if findings := generatedFindingsFor(t, root); len(findings) != 0 {
		t.Fatalf("after render, findings = %+v, want none", findings)
	}
}
