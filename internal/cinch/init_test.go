package cinch

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"cinch/internal/gitutil"
)

func TestCmdInitActivatesHooksWhenUnset(t *testing.T) {
	root := t.TempDir()
	git := gitTestHelper(t, root)
	git("init", "-q")
	git("config", "user.email", "cinch@test")
	git("config", "user.name", "cinch test")
	writeTestFile(t, root, "cinch.yml", "paths:\n  hooks: .githooks\n")

	if code := CmdInit(root); code != 0 {
		t.Fatalf("CmdInit = %d, want 0", code)
	}

	got := gitConfigGet(t, root, "core.hooksPath")
	if got != ".githooks" {
		t.Fatalf("core.hooksPath = %q, want %q", got, ".githooks")
	}
}

// cinch:rule CINCH-008
func TestCmdInitWritesFloorPin(t *testing.T) {
	for _, tc := range []struct {
		version string
		want    string
		pinned  bool
	}{
		{version: "1.2.3", want: ">=1.2.3", pinned: true},
		{version: "dev", pinned: false},
	} {
		t.Run(tc.version, func(t *testing.T) {
			withVersion(t, tc.version)
			root := t.TempDir()
			git := gitTestHelper(t, root)
			git("init", "-q")

			if code := CmdInit(root); code != 0 {
				t.Fatalf("CmdInit = %d, want 0", code)
			}

			got, ok := manifestSetting(loadTestManifest(t, root), requireCinchKey)
			if ok != tc.pinned || got != tc.want {
				t.Fatalf("require.cinch = %q, ok=%v, want %q, ok=%v", got, ok, tc.want, tc.pinned)
			}
		})
	}
}

func TestCmdInitIdempotentWhenAlreadyMatching(t *testing.T) {
	root := t.TempDir()
	git := gitTestHelper(t, root)
	git("init", "-q")
	git("config", "user.email", "cinch@test")
	git("config", "user.name", "cinch test")
	writeTestFile(t, root, "cinch.yml", "paths:\n  hooks: .githooks\n")
	git("config", "core.hooksPath", ".githooks")

	if code := CmdInit(root); code != 0 {
		t.Fatalf("CmdInit = %d, want 0 on a re-run matching paths.hooks", code)
	}

	got := gitConfigGet(t, root, "core.hooksPath")
	if got != ".githooks" {
		t.Fatalf("core.hooksPath = %q, want unchanged %q", got, ".githooks")
	}
}

// cinch:rule CINCH-003
func TestCmdInitRefusesToClobberExistingHooksPath(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest string
	}{
		{name: "existing manifest", manifest: "paths:\n  hooks: .githooks\n"},
		{name: "no manifest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			git := gitTestHelper(t, root)
			git("init", "-q")
			git("config", "user.email", "cinch@test")
			git("config", "user.name", "cinch test")
			if tc.manifest != "" {
				writeTestFile(t, root, "cinch.yml", tc.manifest)
			}
			git("config", "core.hooksPath", "other-hooks")

			if code := CmdInit(root); code == 0 {
				t.Fatalf("CmdInit = %d, want non-zero when core.hooksPath already points elsewhere", code)
			}

			got := gitConfigGet(t, root, "core.hooksPath")
			if got != "other-hooks" {
				t.Fatalf("core.hooksPath = %q, want left unchanged at %q", got, "other-hooks")
			}

			// The refusal comes before any write: no manifest of init's own, no
			// rendered workflows, no hook shims, no agents pointer.
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if name := entry.Name(); name != ".git" && !(name == "cinch.yml" && tc.manifest != "") {
					t.Fatalf("%s exists after a refused init, want no file written", name)
				}
			}
		})
	}
}

func TestCmdInitNormalizesAbsoluteEquivalentHooksPath(t *testing.T) {
	root := t.TempDir()
	git := initTestGitRepo(t, root)
	writeTestFile(t, root, "cinch.yml", "paths:\n  hooks: .githooks\n")
	git("config", "core.hooksPath", filepath.Join(root, ".githooks"))

	if code := CmdInit(root); code != 0 {
		t.Fatalf("CmdInit = %d, want 0 when core.hooksPath is the absolute spelling of paths.hooks", code)
	}

	got := gitConfigGet(t, root, "core.hooksPath")
	if got != ".githooks" {
		t.Fatalf("core.hooksPath = %q, want normalized to %q", got, ".githooks")
	}
}

// cinch:rule CINCH-032
func TestCmdInitRestoresExecutableBit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows has no executable bit")
	}
	cases := []struct {
		name  string
		stale bool
	}{
		{name: "current content"},
		{name: "stale content", stale: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
			root := t.TempDir()
			git := gitTestHelper(t, root)
			git("init", "-q")
			writeTestFile(t, root, "cinch.yml", "paths:\n  hooks: .githooks\n")
			if code := CmdInit(root); code != 0 {
				t.Fatalf("CmdInit = %d, want 0", code)
			}
			shim := filepath.Join(root, ".githooks", "pre-commit")
			rendered := readTestFile(t, root, ".githooks/pre-commit")
			if tc.stale {
				writeTestFile(t, filepath.Join(root, ".githooks"), "pre-commit", "#!/bin/sh\nexit 1\n")
			}
			if err := os.Chmod(shim, 0o640); err != nil {
				t.Fatal(err)
			}

			var code int
			var stdout, stderr string
			stdout = captureStdout(t, func() {
				stderr = captureStderr(t, func() { code = CmdInit(root) })
			})
			// A stand-in cinch first on PATH records that git started the shim.
			bin := t.TempDir()
			started := filepath.Join(bin, "started")
			if err := os.WriteFile(filepath.Join(bin, "cinch"), []byte("#!/bin/sh\necho \"$@\" > \""+started+"\"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			gitTestHelper(t, root, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))("hook", "run", "pre-commit")
			got, err := os.ReadFile(started)
			if err != nil || strings.TrimSpace(string(got)) != "hook pre-commit" {
				t.Fatalf("stand-in cinch got %q, err = %v, want %q", got, err, "hook pre-commit")
			}

			if code != 0 || !strings.Contains(stdout, "made .githooks/pre-commit executable") || strings.Contains(stdout, "made .githooks/commit-msg executable") {
				t.Fatalf("CmdInit = %d, stdout = %q, stderr = %q, want the pre-commit repair alone announced", code, stdout, stderr)
			}
			info, err := os.Stat(shim)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := info.Mode().Perm(), os.FileMode(0o751); got != want {
				t.Fatalf("mode = %o, want %o", got, want)
			}
			if got := readTestFile(t, root, ".githooks/pre-commit"); got != rendered {
				t.Fatalf("shim = %q, want %q", got, rendered)
			}
		})
	}
}

// cinch:rule CINCH-032
// cinch:rule CINCH-008
func TestCmdUpgradeRepairedBitIsNotAChangedRender(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows has no executable bit")
	}
	withVersion(t, "1.2.4")
	withReleaseCheckDisabled(t)
	root := t.TempDir()
	writeTestFile(t, root, "cinch.yml", "require:\n  cinch: '>=1.0.0'\n")
	if code := CmdRender(root); code != 0 {
		t.Fatalf("CmdRender = %d, want 0", code)
	}
	shim := filepath.Join(root, defaultHooksPath, "pre-commit")
	if err := os.Chmod(shim, 0o644); err != nil {
		t.Fatal(err)
	}

	if code := CmdUpgrade(root); code != 0 {
		t.Fatalf("CmdUpgrade = %d, want 0", code)
	}

	info, err := os.Stat(shim)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := info.Mode().Perm(), os.FileMode(0o755); got != want {
		t.Fatalf("mode = %o, want %o", got, want)
	}
	if got, ok := manifestSetting(loadTestManifest(t, root), requireCinchKey); !ok || got != ">=1.0.0" {
		t.Fatalf("require.cinch = %q, ok=%v, want unchanged >=1.0.0", got, ok)
	}

	if err := os.Chmod(shim, 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := writeRenderedFiles(root, buildHookShims(defaultHooksPath))
	if err != nil || changed {
		t.Fatalf("writeRenderedFiles = %v, %v, want unchanged", changed, err)
	}
}

func gitConfigGet(t *testing.T, root, key string) string {
	t.Helper()
	out, err := gitutil.Output(root, "config", "--get", key)
	if err != nil {
		t.Fatalf("git config --get %s: %v", key, err)
	}
	return strings.TrimSpace(string(out))
}

func initAgentsRepo(t *testing.T, manifestBody string) string {
	t.Helper()
	root := t.TempDir()
	git := gitTestHelper(t, root)
	git("init", "-q")
	git("config", "user.email", "cinch@test")
	git("config", "user.name", "cinch test")
	writeTestFile(t, root, "cinch.yml", manifestBody)
	return root
}

func readAgentsFile(t *testing.T, repoRoot string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustCmdInit(t *testing.T, repoRoot string) {
	t.Helper()
	if code := CmdInit(repoRoot); code != 0 {
		t.Fatalf("CmdInit = %d, want 0", code)
	}
}

func TestCmdInitWritesAgentsPointerWhenMissing(t *testing.T) {
	root := initAgentsRepo(t, "paths:\n  docs: docs/ops\n")

	mustCmdInit(t, root)

	got := string(readAgentsFile(t, root))
	if !strings.HasPrefix(got, "# Agent instructions\n\n## Project docs (cinch)\n") {
		t.Fatalf("AGENTS.md = %q, want heading then cinch block", got)
	}
	if !strings.Contains(got, "live in `docs/ops/`") {
		t.Fatalf("AGENTS.md = %q, want the custom docs path", got)
	}
}

func TestCmdInitAppendsAgentsPointer(t *testing.T) {
	cases := []struct {
		name     string
		original string
	}{
		{"trailing newline", "# Mine\n\nBe nice.\n"},
		{"no trailing newline", "# Mine\n\nBe nice."},
		{"trailing blank line", "# Mine\n\nBe nice.\n\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := initAgentsRepo(t, "paths:\n  docs: .docs\n")
			writeTestFile(t, root, "AGENTS.md", tc.original)

			mustCmdInit(t, root)

			got := string(readAgentsFile(t, root))
			if !strings.HasPrefix(got, tc.original) {
				t.Fatalf("AGENTS.md = %q, want original %q as prefix", got, tc.original)
			}
			if !strings.Contains(got, "\n\n## Project docs (cinch)\n") {
				t.Fatalf("AGENTS.md = %q, want block after one blank line", got)
			}
			if strings.Contains(got, "\n\n\n") {
				t.Fatalf("AGENTS.md = %q, want no doubled blank lines", got)
			}
		})
	}
}

func TestCmdInitLeavesAgentsFileMentioningCinch(t *testing.T) {
	root := initAgentsRepo(t, "paths:\n  docs: .docs\n")
	original := "# Mine\n\nRun Cinch check before committing.\n"
	writeTestFile(t, root, "AGENTS.md", original)

	mustCmdInit(t, root)

	if got := string(readAgentsFile(t, root)); got != original {
		t.Fatalf("AGENTS.md = %q, want unchanged %q", got, original)
	}
}

func TestCmdInitAgentsPointerIdempotent(t *testing.T) {
	root := initAgentsRepo(t, "paths:\n  docs: .docs\n")

	mustCmdInit(t, root)
	first := readAgentsFile(t, root)
	mustCmdInit(t, root)

	if second := readAgentsFile(t, root); !bytes.Equal(first, second) {
		t.Fatalf("AGENTS.md changed on second init:\n%s\n---\n%s", first, second)
	}
}

func TestCmdInitAgentsPointerOptOut(t *testing.T) {
	root := initAgentsRepo(t, "paths:\n  docs: .docs\nagents:\n  pointer: false\n")

	stderr := captureStderr(t, func() { mustCmdInit(t, root) })

	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("AGENTS.md stat err = %v, want not-exist", err)
	}
	if !strings.Contains(stderr, "agents.pointer is false") {
		t.Fatalf("stderr = %q, want a skip line", stderr)
	}
}

func TestAgentPointerBlockHasNoPhantomMarkers(t *testing.T) {
	block := agentsHeading + strings.Replace(agentPointerTemplate, "%s", ".docs", 1)

	markers, err := scanMarkers(strings.NewReader(block), "AGENTS.md", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(markers) != 0 {
		t.Fatalf("scanMarkers = %v, want none", markers)
	}
	if items := parseRuleItems("AGENTS.md", []byte(block)); len(items) != 0 {
		t.Fatalf("parseRuleItems = %v, want none", items)
	}
}

func TestCmdInitAgentsPointerKeepsRulesCheckSkipped(t *testing.T) {
	root := initAgentsRepo(t, "paths:\n  docs: .docs\n")
	if err := os.MkdirAll(filepath.Join(root, ".docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustCmdInit(t, root)

	var code int
	var stdout string
	stderr := captureStderr(t, func() {
		stdout = captureStdout(t, func() {
			code = runChecks(checkRoots{repoRoot: root, fsRoot: root}, "", false, "rules")
		})
	})

	if code != 0 {
		t.Fatalf("runChecks = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if strings.TrimSpace(stdout) != "" {
		t.Fatalf("stdout = %q, want no findings", stdout)
	}
	if !strings.Contains(stderr, "rules: ") || !strings.Contains(stderr, "skip: ") {
		t.Fatalf("stderr = %q, want a rules skip", stderr)
	}
}

func TestCmdInitClaudeMdHint(t *testing.T) {
	const hint = "CLAUDE.md doesn't reference AGENTS.md"
	cases := []struct {
		name     string
		claude   string
		wantHint bool
	}{
		{"lacks reference", "# Claude\n\nBe brief.\n", true},
		{"references AGENTS.md", "@AGENTS.md\n", false},
		{"mentions cinch", "Use cinch.\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := initAgentsRepo(t, "paths:\n  docs: .docs\n")
			writeTestFile(t, root, "CLAUDE.md", tc.claude)

			stderr := captureStderr(t, func() { mustCmdInit(t, root) })

			if got := strings.Contains(stderr, hint); got != tc.wantHint {
				t.Fatalf("hint printed = %v, want %v\nstderr: %s", got, tc.wantHint, stderr)
			}
			data, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
			if err != nil || string(data) != tc.claude {
				t.Fatalf("CLAUDE.md = %q (err %v), want unchanged %q", data, err, tc.claude)
			}
		})
	}
}

func TestCmdInitClosesWithSummaryAndNextStep(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, root string)
		hooks string
	}{
		{"git repository", func(t *testing.T, root string) { initTestGitRepo(t, root) }, "hooks active"},
		{"no repository", func(t *testing.T, root string) {}, "hooks not active"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.setup(t, root)

			var code int
			stdout := captureStdout(t, func() {
				captureStderr(t, func() { code = CmdInit(root) })
			})
			if code != 0 {
				t.Fatalf("CmdInit = %d, want 0", code)
			}

			want := fmt.Sprintf("cinch is set up: cinch.yml, %d hook shims, %s\nnext: add rules under .docs/, then run 'cinch check'\n",
				len(hookEvents), tc.hooks)
			if !strings.HasSuffix(stdout, want) {
				t.Fatalf("stdout = %q, want it to end with %q", stdout, want)
			}
		})
	}
}

// cinch:rule CINCH-029
func TestCmdInitWritesOnlyHookShims(t *testing.T) {
	t.Run("fresh init writes hook shims and no workflows directory", func(t *testing.T) {
		root := t.TempDir()
		initTestGitRepo(t, root)

		mustCmdInit(t, root)

		for _, event := range hookEvents {
			if _, err := os.Stat(filepath.Join(root, defaultHooksPath, event)); err != nil {
				t.Fatalf("hook shim %s missing after init: %v", event, err)
			}
		}
		if _, err := os.Stat(filepath.Join(root, defaultDocsPath, workflowsSubdir)); !os.IsNotExist(err) {
			t.Fatalf("workflows dir stat err = %v, want not-exist", err)
		}
		result := checkGenerated(workingTreeRoots(root), loadTestManifest(t, root), nil)
		if result.noOp != "" || len(result.findings) != 0 {
			t.Fatalf("checkGenerated after init = %+v, want clean ok", result)
		}
	})

	t.Run("existing workflow pages are left untouched", func(t *testing.T) {
		root := initAgentsRepo(t, "paths:\n  docs: .docs\n  hooks: .githooks\n")
		if code := CmdRender(root); code != 0 {
			t.Fatalf("CmdRender = %d, want 0", code)
		}
		before := workflowSnapshot(t, root)

		mustCmdInit(t, root)

		after := workflowSnapshot(t, root)
		if len(after) != len(before) {
			t.Fatalf("workflows count after init = %d, want unchanged %d", len(after), len(before))
		}
		for name, content := range before {
			if after[name] != content {
				t.Fatalf("workflow %s changed during init", name)
			}
		}
	})

	t.Run("cinch render still renders workflows and hook shims", func(t *testing.T) {
		root := initAgentsRepo(t, "paths:\n  docs: .docs\n  hooks: .githooks\n")
		if code := CmdRender(root); code != 0 {
			t.Fatalf("CmdRender = %d, want 0", code)
		}
		if _, err := os.Stat(filepath.Join(root, defaultDocsPath, workflowsSubdir, "docs-philosophy.md")); err != nil {
			t.Fatalf("expected workflow file after render: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, defaultHooksPath, "pre-commit")); err != nil {
			t.Fatalf("expected hook shim after render: %v", err)
		}
	})
}

func TestCmdInitRefusalPutsTheRemedyOnItsOwnLine(t *testing.T) {
	root := t.TempDir()
	git := initTestGitRepo(t, root)
	git("config", "core.hooksPath", "other-hooks")

	var code int
	stderr := ansiPattern.ReplaceAllString(captureStderr(t, func() { code = CmdInit(root) }), "")
	if code == 0 {
		t.Fatalf("CmdInit = %d, want non-zero", code)
	}
	lines := strings.Split(strings.TrimRight(stderr, "\n"), "\n")
	wantLines := []string{
		`cinch: init: error: core.hooksPath is already "other-hooks" — init won't overwrite another tool's hooks`,
		`  fix: set paths.hooks to "other-hooks" in cinch.yml, or unset core.hooksPath (expected ".githooks")`,
	}
	if !slices.Equal(lines, wantLines) {
		t.Fatalf("stderr = %q, want the error line and an indented fix line %q", stderr, wantLines)
	}
}

// Each default shows once, as askLine's [default].
func TestAskInitShowsEachDefaultOnce(t *testing.T) {
	stdout := captureStdout(t, func() { askInit() })
	for _, want := range []string{"paths.docs [.docs]: ", "paths.hooks [.githooks]: "} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("prompts = %q, want %q", stdout, want)
		}
	}
	if strings.Contains(stdout, "(default") {
		t.Fatalf("prompts = %q, want no '(default ...)' beside the [default]", stdout)
	}
}
