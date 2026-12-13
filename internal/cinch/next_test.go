package cinch

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const nextRulesDoc = `# Rules

1. **APP-001** The ledger is written once per
   recording.
2. **APP-002** Statuses move forward only.
   <!-- cinch:ignore: test lands in a later task -->
`

const nextGateManifest = "plans:\n  gate: [make check, make test]\n"

const nextThenLineWant = "then    build this task only · run the gate · set the mark · leave a Commit line · stop"

const nextVoicePlan = `# Voice input

The why.

## The worker
One pass at start.

## Other notes
Not linked.

## Tasks

### T1: The recorder
**Status:** [x]
**Commit:** feat [front]: the recorder

### T2: The mic
**Status:** [?]
**Owner:** on the phone: the permission prompt

### T3: The transcriber
**Status:** [ ]
**Files:** backend/voice/
**Rules:** APP-001, APP-002
**Verify:** ` + "`make test`" + `
See [the worker](#the-worker) and ` + "`[no](#other-notes)`" + `.

### T4: The last one
**Status:** [ ]
`

// nextPlanOf is a plan with one task per mark, T1, T2, ... in order.
func nextPlanOf(marks ...string) string {
	var b strings.Builder
	b.WriteString("# A plan\n\nProse.\n\n## Tasks\n")
	for i, mark := range marks {
		id := "T" + string(rune('1'+i))
		b.WriteString("\n### " + id + ": Task " + id + "\n**Status:** " + mark + "\n")
	}
	return b.String()
}

// nextRepo is a scratch repository holding files, all staged and none
// committed; the rules doc and its markers are added unless files has them.
func nextRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	git := initTestGitRepo(t, root)
	all := map[string]string{
		".docs/rules.md":  nextRulesDoc,
		"tests/a_test.go": "package tests\n" + owesMarker("APP-001"),
	}
	for name, content := range files {
		all[name] = content
	}
	for name, content := range all {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, root, name, content)
	}
	git("add", "-A")
	return root
}

// runNext drives the command and returns its exit code, stdout and stderr.
func runNext(t *testing.T, root, name string) (code int, stdout, stderr string) {
	t.Helper()
	stderr = captureStderr(t, func() {
		stdout = captureStdout(t, func() { code = CmdNext(root, name) })
	})
	return code, stdout, stderr
}

func nextLines(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

func TestCmdNext(t *testing.T) {
	t.Run("one plan in progress prints its list, the task block, its rules and the gate", func(t *testing.T) {
		root := nextRepo(t, map[string]string{
			"cinch.yml":                  nextGateManifest,
			".docs/plans/voice-input.md": nextVoicePlan,
		})
		code, stdout, stderr := runNext(t, root, "")
		want := nextLines(
			"voice-input   in progress   1 of 4 done",
			"commit  T1  feat [front]: the recorder",
			"yours   T2  on the phone: the permission prompt",
			"build   T3  The transcriber",
			"",
			"### T3: The transcriber",
			"**Files:** backend/voice/",
			"**Rules:** APP-001, APP-002",
			"**Verify:** `make test`",
			"See [the worker](#the-worker) and `[no](#other-notes)`.",
			"",
			"## The worker",
			"One pass at start.",
			"",
			"APP-001  The ledger is written once per recording.",
			"         .docs/rules.md:3",
			"APP-002  (no test yet) Statuses move forward only.",
			"         .docs/rules.md:5",
			"",
			"gate    make check · make test",
			nextThenLineWant,
		)
		// cinch:rule CINCH-028
		if code != 0 || stdout != want || stderr != "" {
			t.Fatalf("CmdNext = %d\nstdout:\n%s\nwant:\n%s\nstderr: %q", code, stdout, want, stderr)
		}
	})

	t.Run("without plans.gate there is no gate line", func(t *testing.T) {
		root := nextRepo(t, map[string]string{".docs/plans/voice-input.md": nextVoicePlan})
		code, stdout, _ := runNext(t, root, "")
		// cinch:rule CINCH-028
		if code != 0 || strings.Contains(stdout, "\ngate ") || !strings.HasSuffix(stdout, "\n\n"+nextThenLineWant+"\n") {
			t.Fatalf("CmdNext = %d, want no gate line and the then line last; stdout:\n%s", code, stdout)
		}
	})

	t.Run("two plans in progress print the list with no block, and a name adds the block", func(t *testing.T) {
		files := map[string]string{
			".docs/plans/b-plan.md":  nextPlanOf("[x]", "[ ]"),
			".docs/plans/a-plan.md":  nextPlanOf("[?]", "[ ]", "[ ]"),
			".docs/plans/fix/zap.md": nextPlanOf("[x]", "[ ]"),
			".docs/plans/c-draft.md": "# Draft\n\nProse only.\n",
		}
		root := nextRepo(t, files)
		code, stdout, stderr := runNext(t, root, "")
		want := nextLines(
			"a-plan    in progress   0 of 3 done",
			"yours   T1  Task T1",
			"build   T2  Task T2",
			"b-plan    in progress   1 of 2 done",
			"build   T2  Task T2",
			"c-draft   draft",
			"fix/zap   in progress   1 of 2 done",
			"build   T2  Task T2",
		)
		// cinch:rule CINCH-028
		if code != 0 || stdout != want || stderr != "" {
			t.Fatalf("CmdNext = %d\nstdout:\n%s\nwant:\n%s\nstderr: %q", code, stdout, want, stderr)
		}

		if _, again, _ := runNext(t, root, ""); again != stdout {
			t.Fatalf("a second run printed a different list:\n%s\nwant:\n%s", again, stdout)
		}

		code, named, _ := runNext(t, root, "b-plan")
		wantNamed := want + "\n### T2: Task T2\n\n" + nextThenLineWant + "\n"
		// cinch:rule CINCH-028
		if code != 0 || named != wantNamed {
			t.Fatalf("CmdNext b-plan = %d\nstdout:\n%s\nwant:\n%s", code, named, wantNamed)
		}

		code, fixNamed, _ := runNext(t, root, "fix/zap")
		// cinch:rule CINCH-028
		if code != 0 || !strings.HasPrefix(fixNamed, want) || !strings.Contains(fixNamed, "\n### T2: Task T2\n") {
			t.Fatalf("CmdNext fix/zap = %d, want the list then the fix plan's T2 block; stdout:\n%s", code, fixNamed)
		}
		code, bare, _ := runNext(t, root, "zap")
		// cinch:rule CINCH-028
		if code != 0 || bare != fixNamed {
			t.Fatalf("CmdNext zap = %d, want the same as fix/zap; stdout:\n%s", code, bare)
		}
	})

	t.Run("a named planned plan prints its first task", func(t *testing.T) {
		root := nextRepo(t, map[string]string{
			".docs/plans/doctor.md": nextPlanOf("[ ]", "[ ]", "[ ]"),
			".docs/plans/other.md":  nextPlanOf("[x]", "[ ]"),
		})
		code, stdout, _ := runNext(t, root, "doctor")
		// cinch:rule CINCH-028
		if code != 0 || !strings.HasPrefix(stdout, "doctor   planned       0 of 3 done\nother    in progress   1 of 2 done\nbuild   T2  Task T2\n\n### T1: Task T1\n") ||
			strings.Contains(stdout, "### T2") || !strings.HasSuffix(stdout, nextThenLineWant+"\n") {
			t.Fatalf("CmdNext doctor = %d, want doctor's T1 block after the list; stdout:\n%s", code, stdout)
		}
		_, unnamed, _ := runNext(t, root, "")
		// cinch:rule CINCH-028
		if strings.Contains(unnamed, "### T1") || !strings.Contains(unnamed, "### T2: Task T2") {
			t.Fatalf("CmdNext with no name: want the one plan in progress's block, not the planned plan's; stdout:\n%s", unnamed)
		}
	})

	t.Run("the first task is the one to build when a later one is done", func(t *testing.T) {
		root := nextRepo(t, map[string]string{".docs/plans/p.md": nextPlanOf("[ ]", "[x]")})
		code, stdout, _ := runNext(t, root, "")
		// cinch:rule CINCH-028
		if code != 0 || !strings.HasPrefix(stdout, "p   in progress   1 of 2 done\nbuild   T1  Task T1\n\n### T1: Task T1\n") {
			t.Fatalf("CmdNext = %d, want T1 to build; stdout:\n%s", code, stdout)
		}
	})

	t.Run("a plan with every task done says close it, and its Commit line still prints", func(t *testing.T) {
		root := nextRepo(t, map[string]string{
			".docs/plans/finished.md": nextPlanOf("[x]", "[x]"),
			".docs/plans/finished2.md": strings.Replace(nextPlanOf("[x]", "[x]"),
				"### T2: Task T2\n**Status:** [x]\n", "### T2: Task T2\n**Status:** [x]\n**Commit:** docs: wrap up\n", 1),
		})
		code, stdout, _ := runNext(t, root, "")
		want := nextLines(
			"finished    done   2 of 2 done   close it",
			"finished2   done   2 of 2 done   close it",
			"commit  T2  docs: wrap up",
		)
		// cinch:rule CINCH-028
		if code != 0 || stdout != want {
			t.Fatalf("CmdNext = %d\nstdout:\n%s\nwant:\n%s", code, stdout, want)
		}
		code, named, _ := runNext(t, root, "finished2")
		// cinch:rule CINCH-028
		if code != 0 || named != want {
			t.Fatalf("CmdNext finished2 = %d, want the list and no block\nstdout:\n%s", code, named)
		}
	})

	t.Run("a repo with no live plan prints one line, and archived plans are not live", func(t *testing.T) {
		root := nextRepo(t, map[string]string{".docs/plans/archive/old.md": nextPlanOf("[ ]")})
		code, stdout, stderr := runNext(t, root, "")
		// cinch:rule CINCH-028
		if code != 0 || stdout != "no live plans in .docs/plans/\n" || stderr != "" {
			t.Fatalf("CmdNext = %d, stdout %q, stderr %q, want the one line", code, stdout, stderr)
		}
		bare := t.TempDir()
		code, stdout, _ = runNext(t, bare, "")
		// cinch:rule CINCH-028
		if code != 0 || stdout != "no live plans in .docs/plans/\n" {
			t.Fatalf("CmdNext in a repo with no docs = %d, stdout %q, want the one line", code, stdout)
		}
	})

	t.Run("a name that matches no live plan is a usage error naming the live plans", func(t *testing.T) {
		root := nextRepo(t, map[string]string{
			".docs/plans/alpha.md":    nextPlanOf("[ ]"),
			".docs/plans/fix/beta.md": nextPlanOf("[ ]"),
		})
		code, stdout, stderr := runNext(t, root, "gamma")
		if code != 2 || stdout != "" || !strings.Contains(stderr, `"gamma"`) || !strings.Contains(stderr, "alpha") || !strings.Contains(stderr, "fix/beta") {
			t.Fatalf("CmdNext gamma = %d, stdout %q, stderr %q, want exit 2 and the live plans named", code, stdout, stderr)
		}
	})

	t.Run("a rule ID no rule doc defines prints not found and the exit code stays 0", func(t *testing.T) {
		plan := strings.Replace(nextPlanOf("[x]", "[ ]"), "**Status:** [ ]\n", "**Status:** [ ]\n**Rules:** APP-001, NOPE-404, —\n", 1)
		root := nextRepo(t, map[string]string{".docs/plans/p.md": plan})
		code, stdout, stderr := runNext(t, root, "")
		// cinch:rule CINCH-028
		if code != 0 || stderr != "" ||
			!strings.Contains(stdout, "APP-001   The ledger is written once per recording.\n          .docs/rules.md:3\n") ||
			!strings.Contains(stdout, "NOPE-404  not found in any rule doc\n") {
			t.Fatalf("CmdNext = %d, stderr %q, want APP-001's text and NOPE-404 not found; stdout:\n%s", code, stderr, stdout)
		}
		if strings.Contains(stdout, "—  ") {
			t.Fatalf("a dash on the Rules line is a rule ID; stdout:\n%s", stdout)
		}
	})

	t.Run("a task with no Rules prints no rule entries", func(t *testing.T) {
		for _, rules := range []string{"", "**Rules:** —\n"} {
			plan := strings.Replace(nextPlanOf("[x]", "[ ]"), "**Status:** [ ]\n", "**Status:** [ ]\n"+rules, 1)
			root := nextRepo(t, map[string]string{".docs/plans/p.md": plan})
			code, stdout, _ := runNext(t, root, "")
			// cinch:rule CINCH-028
			if code != 0 || strings.Contains(stdout, "APP-") || !strings.Contains(stdout, "\n\n"+nextThenLineWant+"\n") {
				t.Fatalf("CmdNext with Rules %q = %d; stdout:\n%s", rules, code, stdout)
			}
		}
	})

	t.Run("an unstaged mark change shows, and no file changes", func(t *testing.T) {
		root := nextRepo(t, map[string]string{".docs/plans/p.md": nextPlanOf("[ ]", "[ ]")})
		git := gitTestHelper(t, root)
		git("-c", "user.email=a@b", "-c", "user.name=n", "commit", "-q", "-m", "feat: seed")
		_, before, _ := runNext(t, root, "")
		if !strings.Contains(before, "0 of 2 done") {
			t.Fatalf("the committed state is not 0 of 2 done:\n%s", before)
		}
		writeTestFile(t, root, ".docs/plans/p.md", strings.Replace(nextPlanOf("[ ]", "[ ]"), "[ ]", "[x]", 1))
		old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
		pre := nextSnapshotTree(t, root, old)
		code, stdout, _ := runNext(t, root, "")
		// cinch:rule CINCH-028
		if code != 0 || !strings.Contains(stdout, "1 of 2 done") || !strings.Contains(stdout, "### T2: Task T2") {
			t.Fatalf("CmdNext = %d, want the unstaged mark change shown; stdout:\n%s", code, stdout)
		}
		// cinch:rule CINCH-028
		if post := nextSnapshotTree(t, root, time.Time{}); !reflect.DeepEqual(pre, post) {
			t.Fatalf("a file's content or modification time changed during the run:\nbefore: %v\nafter: %v", pre, post)
		}
	})

	t.Run("the output is the same under every plans.lifecycle value", func(t *testing.T) {
		var outputs []string
		for _, lifecycle := range []string{"", "enforce", "tasks"} {
			manifest := nextGateManifest
			if lifecycle != "" {
				manifest += "  lifecycle: " + lifecycle + "\n"
			}
			root := nextRepo(t, map[string]string{"cinch.yml": manifest, ".docs/plans/voice-input.md": nextVoicePlan})
			code, stdout, stderr := runNext(t, root, "")
			if code != 0 || stderr != "" {
				t.Fatalf("lifecycle %q: CmdNext = %d, stderr %q", lifecycle, code, stderr)
			}
			outputs = append(outputs, stdout)
		}
		// cinch:rule CINCH-028
		if outputs[0] != outputs[1] || outputs[1] != outputs[2] || !strings.Contains(outputs[0], "### T3: The transcriber") {
			t.Fatalf("the output differs with plans.lifecycle:\nunset:\n%s\nenforce:\n%s\ntasks:\n%s", outputs[0], outputs[1], outputs[2])
		}
	})

	t.Run("malformed front matter in a rule doc exits nonzero", func(t *testing.T) {
		root := nextRepo(t, map[string]string{
			".docs/plans/voice-input.md": nextVoicePlan,
			".docs/broken.md":            "---\nowns: \"not-a-list\"\n---\n# Broken\n",
		})
		code, stdout, stderr := runNext(t, root, "")
		// cinch:rule CINCH-028
		if code == 0 || stderr == "" {
			t.Fatalf("CmdNext = %d, stderr %q, want nonzero on malformed front matter; stdout:\n%s", code, stderr, stdout)
		}
	})
}

// nextSnapshotTree maps every file outside .git to its modification time and
// content. A non-zero stamp first sets every file's time to it.
func nextSnapshotTree(t *testing.T, root string, stamp time.Time) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !stamp.IsZero() {
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				return err
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out[path] = info.ModTime().String() + "\x00" + string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNextSections(t *testing.T) {
	plan := nextLines(
		"# Title", "", "## The worker", "Text.", "### Inner", "More.", "",
		"## Notes", "First.", "", "## Notes", "Second.", "", "## What & Why?", "Body.", "",
		"```", "## Fenced", "```",
	)
	cases := []struct {
		name   string
		anchor string
		want   string
	}{
		{name: "a section runs to the next heading of its level", anchor: "the-worker", want: "## The worker\nText.\n### Inner\nMore."},
		{name: "a deeper heading is a section of its own", anchor: "inner", want: "### Inner\nMore."},
		{name: "a repeated heading", anchor: "notes", want: "## Notes\nFirst."},
		{name: "a repeated heading gets a numbered slug", anchor: "notes-1", want: "## Notes\nSecond."},
		{name: "punctuation is dropped and spaces become hyphens", anchor: "what--why", want: "## What & Why?\nBody.\n\n```\n## Fenced\n```"},
		{name: "a heading inside a fence is not a heading", anchor: "fenced", want: ""},
		{name: "an unknown anchor", anchor: "nope", want: ""},
		{name: "the anchor's case does not matter", anchor: "The-Worker", want: "## The worker\nText.\n### Inner\nMore."},
	}
	lines, live := splitPlanLines(plan)
	headings := planHeadings(lines, live)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(planSection(lines, headings, tc.anchor), "\n")
			if got != tc.want {
				t.Fatalf("planSection(%q) = %q, want %q", tc.anchor, got, tc.want)
			}
		})
	}
}

// cinch:rule CINCH-030
func TestNextRulesEnforceFalse(t *testing.T) {
	t.Run("does not scan markers or tag rules (no test yet)", func(t *testing.T) {
		root := nextRepo(t, map[string]string{
			"cinch.yml":                  "rules:\n  enforce: false\n",
			".docs/plans/voice-input.md": nextVoicePlan,
		})

		previous := scanFileMarkersFunc
		t.Cleanup(func() { scanFileMarkersFunc = previous })
		scanFileMarkersFunc = func(path string) (map[string][]markerLoc, error) {
			t.Errorf("scanFileMarkersFunc called on %s when rules.enforce is false", path)
			return nil, nil
		}

		code, stdout, stderr := runNext(t, root, "")
		if code != 0 || stderr != "" {
			t.Fatalf("CmdNext = %d, stderr %q, want 0 and empty stderr", code, stderr)
		}
		if !strings.Contains(stdout, "APP-002  Statuses move forward only.") {
			t.Fatalf("stdout = %q, want APP-002 rule text without (no test yet)", stdout)
		}
		if strings.Contains(stdout, "(no test yet)") {
			t.Fatalf("stdout = %q, want no (no test yet) tag when rules.enforce is false", stdout)
		}
	})

	t.Run("plan without Rules field works with no rule docs", func(t *testing.T) {
		root := t.TempDir()
		initTestGitRepo(t, root)
		if err := os.MkdirAll(filepath.Join(root, ".docs", "plans"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, root, "cinch.yml", "rules:\n  enforce: false\n")
		writeTestFile(t, filepath.Join(root, ".docs", "plans"), "simple.md", nextPlanOf("[x]", "[ ]"))

		code, stdout, stderr := runNext(t, root, "")
		if code != 0 || stderr != "" {
			t.Fatalf("CmdNext = %d, stderr %q, want 0 and empty stderr", code, stderr)
		}
		if !strings.Contains(stdout, "### T2: Task T2") {
			t.Fatalf("stdout = %q, want T2 block", stdout)
		}
	})
}
