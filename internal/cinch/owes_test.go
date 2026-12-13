package cinch

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const owesProtectManifest = "commit:\n  protect: [main]\n"

// owesTestRepo is a repository on main with one commit, a.txt, tagged seed.
func owesTestRepo(t *testing.T, repoRoot string) func(args ...string) {
	t.Helper()
	git := initTestGitRepo(t, repoRoot)
	git("symbolic-ref", "HEAD", "refs/heads/main")
	writeTestFile(t, repoRoot, "a.txt", "a\n")
	git("add", "a.txt")
	git("commit", "-q", "-m", "feat: seed")
	git("tag", "seed")
	return git
}

func owesTestRevision(t *testing.T, repoRoot, revision string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", revision+"^{commit}").Output()
	if err != nil {
		t.Fatalf("git rev-parse %s: %v", revision, err)
	}
	return strings.TrimSpace(string(out))
}

func owesTestManifest(t *testing.T, content string) *manifest {
	t.Helper()
	m, err := parseManifestBytes([]byte(content), "cinch.yml")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestOwesBase(t *testing.T) {
	t.Run("a topic branch compares with its merge-base", func(t *testing.T) {
		repoRoot := t.TempDir()
		git := owesTestRepo(t, repoRoot)
		git("switch", "-q", "-c", "feature/x")
		writeTestFile(t, repoRoot, "b.txt", "b\n")
		git("add", "b.txt")
		git("commit", "-q", "-m", "feat: b")
		writeTestFile(t, repoRoot, "c.txt", "c\n")
		git("add", "c.txt")
		git("commit", "-q", "-m", "feat: c")
		// main moves on after the branch left it; that commit is not part of the change.
		git("switch", "-q", "main")
		writeTestFile(t, repoRoot, "main-only.txt", "m\n")
		git("add", "main-only.txt")
		git("commit", "-q", "-m", "feat: main only")
		git("switch", "-q", "feature/x")
		writeTestFile(t, repoRoot, "d.txt", "d\n")
		git("add", "d.txt")
		writeTestFile(t, repoRoot, "unstaged.txt", "u\n")

		base, err := resolveOwesBase(repoRoot, owesTestManifest(t, owesProtectManifest), "")
		if err != nil {
			t.Fatal(err)
		}
		want := owesBase{name: "main", commit: owesTestRevision(t, repoRoot, "seed"), mergeBase: true}
		// cinch:rule CINCH-023
		if base != want {
			t.Fatalf("base = %+v, want %+v", base, want)
		}
		got, err := owesChangedFiles(repoRoot, base)
		if err != nil {
			t.Fatal(err)
		}
		if wantFiles := []string{"b.txt", "c.txt", "d.txt"}; !reflect.DeepEqual(got, wantFiles) {
			t.Fatalf("changed files = %v, want %v", got, wantFiles)
		}
	})

	cases := []struct {
		name     string
		manifest string
		setup    func(t *testing.T, repoRoot string, git func(args ...string))
	}{
		{
			name:     "no commit.protect",
			manifest: "",
			setup: func(t *testing.T, repoRoot string, git func(args ...string)) {
				git("switch", "-q", "-c", "feature/x")
				writeTestFile(t, repoRoot, "b.txt", "b\n")
				git("add", "b.txt")
				git("commit", "-q", "-m", "feat: b")
			},
		},
		{
			name:     "a protected branch that does not exist",
			manifest: "commit:\n  protect: [trunk]\n",
			setup: func(t *testing.T, repoRoot string, git func(args ...string)) {
				git("switch", "-q", "-c", "feature/x")
				writeTestFile(t, repoRoot, "b.txt", "b\n")
				git("add", "b.txt")
				git("commit", "-q", "-m", "feat: b")
			},
		},
		{
			name:     "on the protected branch",
			manifest: owesProtectManifest,
			setup: func(t *testing.T, repoRoot string, git func(args ...string)) {
				writeTestFile(t, repoRoot, "b.txt", "b\n")
				git("add", "b.txt")
				git("commit", "-q", "-m", "feat: b")
			},
		},
		{
			name:     "no shared history with the protected branch",
			manifest: owesProtectManifest,
			setup: func(t *testing.T, repoRoot string, git func(args ...string)) {
				git("switch", "-q", "--orphan", "feature/x")
				writeTestFile(t, repoRoot, "b.txt", "b\n")
				git("add", "b.txt")
				git("commit", "-q", "-m", "feat: b")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+": the base is HEAD", func(t *testing.T) {
			repoRoot := t.TempDir()
			git := owesTestRepo(t, repoRoot)
			tc.setup(t, repoRoot, git)
			base, err := resolveOwesBase(repoRoot, owesTestManifest(t, tc.manifest), "")
			if err != nil {
				t.Fatal(err)
			}
			want := owesBase{name: "HEAD", commit: owesTestRevision(t, repoRoot, "HEAD")}
			// cinch:rule CINCH-023
			if base != want {
				t.Fatalf("base = %+v, want %+v", base, want)
			}
		})
		t.Run(tc.name+": --base overrides it", func(t *testing.T) {
			repoRoot := t.TempDir()
			git := owesTestRepo(t, repoRoot)
			tc.setup(t, repoRoot, git)
			base, err := resolveOwesBase(repoRoot, owesTestManifest(t, tc.manifest), "seed")
			if err != nil {
				t.Fatal(err)
			}
			want := owesBase{name: "seed", commit: owesTestRevision(t, repoRoot, "seed")}
			// cinch:rule CINCH-023
			if base != want {
				t.Fatalf("base = %+v, want %+v", base, want)
			}
		})
	}

	t.Run("--base that names no commit is an error", func(t *testing.T) {
		repoRoot := t.TempDir()
		owesTestRepo(t, repoRoot)
		_, err := resolveOwesBase(repoRoot, nil, "no-such-ref")
		if err == nil || !strings.Contains(err.Error(), "no-such-ref") {
			t.Fatalf("err = %v, want one naming no-such-ref", err)
		}
	})

	t.Run("an unborn HEAD compares with the empty tree", func(t *testing.T) {
		repoRoot := t.TempDir()
		git := initTestGitRepo(t, repoRoot)
		git("symbolic-ref", "HEAD", "refs/heads/main")
		writeTestFile(t, repoRoot, "a.txt", "a\n")
		writeTestFile(t, repoRoot, "b.txt", "b\n")
		git("add", "a.txt", "b.txt")

		base, err := resolveOwesBase(repoRoot, owesTestManifest(t, owesProtectManifest), "")
		if err != nil {
			t.Fatal(err)
		}
		if want := (owesBase{name: "HEAD"}); base != want {
			t.Fatalf("base = %+v, want %+v", base, want)
		}
		got, err := owesChangedFiles(repoRoot, base)
		if err != nil {
			t.Fatal(err)
		}
		// cinch:rule CINCH-023
		if want := []string{"a.txt", "b.txt"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("changed files = %v, want %v", got, want)
		}
	})

	t.Run("a rename lists both paths", func(t *testing.T) {
		repoRoot := t.TempDir()
		git := owesTestRepo(t, repoRoot)
		git("mv", "a.txt", "renamed.txt")
		base, err := resolveOwesBase(repoRoot, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		got, err := owesChangedFiles(repoRoot, base)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt", "renamed.txt"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("changed files = %v, want %v", got, want)
		}
	})
}

// owesMarker builds a marker line at run time, so this file's fixtures are
// not markers in cinch's own scan (the file also holds real ones).
func owesMarker(id string) string {
	return "// cinch:" + "rule " + id + "\n"
}

const owesRulesDoc = `---
owns:
  - src
---

# Rules

1. **APP-001** Alpha writes
   the ledger.
2. **APP-002** Beta reads it.
3. **APP-003** Gamma checks it.
`

// owesRuleRepo is a repository whose main holds three bound rules, then a
// topic branch with nothing on it yet. APP-003 has markers in two files.
func owesRuleRepo(t *testing.T) (string, func(args ...string)) {
	t.Helper()
	repoRoot := t.TempDir()
	git := initTestGitRepo(t, repoRoot)
	git("symbolic-ref", "HEAD", "refs/heads/main")
	for _, dir := range []string{".docs", "tests", "src"} {
		if err := os.MkdirAll(filepath.Join(repoRoot, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, repoRoot, "cinch.yml", owesProtectManifest)
	writeTestFile(t, repoRoot, ".docs/rules.md", owesRulesDoc)
	writeTestFile(t, repoRoot, "tests/a_test.go", "package tests\n"+owesMarker("APP-001"))
	writeTestFile(t, repoRoot, "tests/b_test.go", "package tests\n"+owesMarker("APP-002"))
	writeTestFile(t, repoRoot, "tests/c_test.go", "package tests\n"+owesMarker("APP-003"))
	writeTestFile(t, repoRoot, "tests/d_test.go", "package tests\n"+owesMarker("APP-003"))
	writeTestFile(t, repoRoot, "src/app.go", "package src\n")
	git("add", "-A")
	git("commit", "-q", "-m", "feat: seed")
	git("switch", "-q", "-c", "feature/x")
	return repoRoot, git
}

// owesStageFile writes name and stages everything.
func owesStageFile(t *testing.T, repoRoot string, git func(args ...string), name, content string) {
	t.Helper()
	writeTestFile(t, repoRoot, name, content)
	git("add", "-A")
}

func owesRun(t *testing.T, repoRoot string) owesReport {
	t.Helper()
	return owesRunBase(t, repoRoot, "")
}

// owesRunBase builds the report for the staged content of repoRoot, read
// from the working tree, against the base override names (or the default).
func owesRunBase(t *testing.T, repoRoot, override string) owesReport {
	t.Helper()
	m, err := loadManifestOptional(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	base, err := resolveOwesBase(repoRoot, m, override)
	if err != nil {
		t.Fatal(err)
	}
	files, err := owesChangedFiles(repoRoot, base)
	if err != nil {
		t.Fatal(err)
	}
	report, err := buildOwes(workingTreeRoots(repoRoot), filepath.Join(repoRoot, ".docs"), base, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func owesRuleIDs(rules []owesRule) []string {
	ids := []string{}
	for _, r := range rules {
		ids = append(ids, r.id)
	}
	return ids
}

func TestOwesRules(t *testing.T) {
	alphaReworded := strings.Replace(owesRulesDoc, "Alpha writes\n   the ledger.", "Alpha writes the ledger twice.", 1)

	t.Run("a rule whose text changed and whose marker file did not is owed", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", alphaReworded)
		report := owesRun(t, repoRoot)
		want := []owesRule{{id: "APP-001", files: []string{"tests/a_test.go"}}}
		// cinch:rule CINCH-024
		if !reflect.DeepEqual(report.owed, want) {
			t.Fatalf("owed = %+v, want %+v", report.owed, want)
		}
		if len(report.notes.withTest) != 0 {
			t.Fatalf("withTest = %+v, want none", report.notes.withTest)
		}
	})

	t.Run("the same change with its marker file changed is a note", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		// The text edit and the test edit land in separate commits: the change is the branch.
		owesStageFile(t, repoRoot, git, ".docs/rules.md", alphaReworded)
		git("commit", "-q", "-m", "docs: reword APP-001")
		owesStageFile(t, repoRoot, git, "tests/a_test.go", "package tests\n\n"+owesMarker("APP-001")+"func TestTwice() {}\n")
		report := owesRun(t, repoRoot)
		// cinch:rule CINCH-024
		if len(report.owed) != 0 {
			t.Fatalf("owed = %+v, want none", report.owed)
		}
		want := []owesRule{{id: "APP-001", files: []string{"tests/a_test.go"}}}
		if !reflect.DeepEqual(report.notes.withTest, want) {
			t.Fatalf("withTest = %+v, want %+v", report.notes.withTest, want)
		}
		if len(report.notes.untouched) != 0 {
			t.Fatalf("untouched = %v, want none: APP-001's text changed", report.notes.untouched)
		}
	})

	t.Run("a file that held its marker at the base counts as its test", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", strings.Replace(owesRulesDoc, "Gamma checks it.", "Gamma checks it once.", 1))
		owesStageFile(t, repoRoot, git, "tests/d_test.go", "package tests\n")
		report := owesRun(t, repoRoot)
		want := []owesRule{{id: "APP-003", files: []string{"tests/d_test.go"}}}
		// cinch:rule CINCH-024
		if len(report.owed) != 0 || !reflect.DeepEqual(report.notes.withTest, want) {
			t.Fatalf("owed = %+v, withTest = %+v, want none and %+v", report.owed, report.notes.withTest, want)
		}
	})

	t.Run("a rule with no marker is not owed", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md",
			strings.Replace(owesRulesDoc, "Beta reads it.", "Beta reads it.\n   <!-- cinch:ignore: test lands later -->", 1))
		owesStageFile(t, repoRoot, git, "tests/b_test.go", "package tests\n")
		git("commit", "-q", "-m", "test: unbind APP-002")
		owesStageFile(t, repoRoot, git, ".docs/rules.md",
			strings.Replace(owesRulesDoc, "Beta reads it.", "Beta reads it twice.\n   <!-- cinch:ignore: test lands later -->", 1))
		report := owesRunBase(t, repoRoot, "HEAD")
		// cinch:rule CINCH-024
		if len(report.owed) != 0 || len(report.notes.withTest) != 0 {
			t.Fatalf("owed = %+v, withTest = %+v, want none", report.owed, report.notes.withTest)
		}
	})

	t.Run("a re-wrapped item is neither owed nor noted", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md",
			strings.Replace(owesRulesDoc, "Alpha writes\n   the ledger.", "Alpha\n   writes   the ledger.", 1))
		report := owesRun(t, repoRoot)
		// cinch:rule CINCH-024
		if len(report.owed) != 0 || len(report.notes.withTest) != 0 {
			t.Fatalf("owed = %+v, withTest = %+v, want none", report.owed, report.notes.withTest)
		}
	})

	t.Run("an ignore line and the item's number are not its text", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		doc := strings.Replace(owesRulesDoc, "1. **APP-001**", "0. **APP-000** Zero.\n1. **APP-001**", 1)
		doc = strings.Replace(doc, "2. **APP-002** Beta reads it.", "7. **APP-002** Beta reads it.\n   <!-- cinch:ignore: later -->", 1)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", doc)
		report := owesRun(t, repoRoot)
		if ids := owesRuleIDs(report.owed); len(ids) != 0 {
			t.Fatalf("owed = %v, want none", ids)
		}
	})

	t.Run("a new rule is owed when its marker sits in a file that does not differ", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, "tests/a_test.go", "package tests\n"+owesMarker("APP-001")+owesMarker("APP-004"))
		git("commit", "-q", "-m", "test: delta")
		owesStageFile(t, repoRoot, git, ".docs/rules.md", owesRulesDoc+"4. **APP-004** Delta.\n")

		// Against main the marker file is part of the change.
		report := owesRunBase(t, repoRoot, "")
		want := []owesRule{{id: "APP-004", isNew: true, files: []string{"tests/a_test.go"}}}
		// cinch:rule CINCH-024
		if len(report.owed) != 0 || !reflect.DeepEqual(report.notes.withTest, want) {
			t.Fatalf("against main: owed = %+v, withTest = %+v, want none and %+v", report.owed, report.notes.withTest, want)
		}
		// Against HEAD it is not.
		report = owesRunBase(t, repoRoot, "HEAD")
		// cinch:rule CINCH-024
		if !reflect.DeepEqual(report.owed, want) || len(report.notes.withTest) != 0 {
			t.Fatalf("against HEAD: owed = %+v, withTest = %+v, want %+v and none", report.owed, report.notes.withTest, want)
		}
	})

	t.Run("a new rule with an ignore and no marker is a note", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", owesRulesDoc+"4. **APP-004** Delta.\n   <!-- cinch:ignore: test lands in T9 -->\n")
		report := owesRun(t, repoRoot)
		want := []owesRule{{id: "APP-004", isNew: true, ignoreReason: "test lands in T9"}}
		// cinch:rule CINCH-024
		if len(report.owed) != 0 || !reflect.DeepEqual(report.notes.newIgnored, want) {
			t.Fatalf("owed = %+v, newIgnored = %+v, want none and %+v", report.owed, report.notes.newIgnored, want)
		}
	})

	t.Run("a rule moved to another doc with the same text did not change", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", strings.Replace(owesRulesDoc, "2. **APP-002** Beta reads it.\n", "", 1))
		owesStageFile(t, repoRoot, git, ".docs/more.md", "# More\n\n1. **APP-002** Beta reads\n   it.\n")
		report := owesRun(t, repoRoot)
		// cinch:rule CINCH-024
		if len(report.owed) != 0 || len(report.notes.withTest) != 0 || len(report.notes.newIgnored) != 0 {
			t.Fatalf("report = %+v, want nothing owed or noted about APP-002", report)
		}
	})

	t.Run("a rule that kept its item and lost a marker is a note", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, "tests/d_test.go", "package tests\n")
		report := owesRun(t, repoRoot)
		want := []owesLostMarker{{id: "APP-003", files: []string{"tests/d_test.go"}, remain: 1}}
		if !reflect.DeepEqual(report.notes.lostMarker, want) {
			t.Fatalf("lostMarker = %+v, want %+v", report.notes.lostMarker, want)
		}
	})

	t.Run("owned files differ and no marker file does", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, "src/app.go", "package src\n\nfunc App() {}\n")
		report := owesRun(t, repoRoot)
		if want := []string{".docs/rules.md"}; !reflect.DeepEqual(report.notes.ownsDocs, want) {
			t.Fatalf("ownsDocs = %v, want %v", report.notes.ownsDocs, want)
		}
		owesStageFile(t, repoRoot, git, "tests/b_test.go", "package tests\n\n"+owesMarker("APP-002"))
		report = owesRun(t, repoRoot)
		if len(report.notes.ownsDocs) != 0 {
			t.Fatalf("ownsDocs = %v, want none once a marker file differs", report.notes.ownsDocs)
		}
		if want := []string{"APP-002"}; !reflect.DeepEqual(report.notes.untouched, want) {
			t.Fatalf("untouched = %v, want %v", report.notes.untouched, want)
		}
	})

	t.Run("the staged content is read from an index snapshot", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", alphaReworded)
		// The working tree puts the doc back; the commit holds the reworded one.
		writeTestFile(t, repoRoot, ".docs/rules.md", owesRulesDoc)
		roots, cleanup, err := stagedSnapshot(repoRoot)
		defer cleanup()
		if err != nil {
			t.Fatal(err)
		}
		base, err := resolveOwesBase(repoRoot, owesTestManifest(t, owesProtectManifest), "")
		if err != nil {
			t.Fatal(err)
		}
		files, err := owesChangedFiles(repoRoot, base)
		if err != nil {
			t.Fatal(err)
		}
		report, err := buildOwes(roots, filepath.Join(roots.fsRoot, ".docs"), base, files, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := []owesRule{{id: "APP-001", files: []string{"tests/a_test.go"}}}
		if !reflect.DeepEqual(report.owed, want) {
			t.Fatalf("owed = %+v, want %+v", report.owed, want)
		}
	})
}

func goldenOwesReport() owesReport {
	files := make([]string, 9)
	for i := range files {
		files[i] = "f" + string(rune('0'+i))
	}
	return owesReport{
		base:  owesBase{name: "main", commit: "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b", mergeBase: true},
		files: files,
		owed: []owesRule{
			{id: "AUTH-019", isNew: true, files: []string{"backend/tests/auth/token_test.go"}},
			{id: "OPS-002", files: []string{"backend/tests/backup/backup_test.go"}},
		},
		notes: owesNotes{
			withTest:   []owesRule{{id: "REM-009", files: []string{"backend/tests/handlers/reminders_test.go"}}},
			newIgnored: []owesRule{{id: "HARN-025", isNew: true, ignoreReason: "test lands in local-config T2"}},
			lostMarker: []owesLostMarker{{id: "TUI-008", files: []string{"tests/tui/git_test.go"}, remain: 3}},
			ownsDocs:   []string{".docs/domain/push.md"},
			untouched:  []string{"PWA-002", "PWA-003", "PWA-004", "PWA-005", "PWA-006", "PWA-007"},
		},
	}
}

func TestOwesPrintGolden(t *testing.T) {
	head := "cinch owes: against main (merge-base 1a2b3c4), 9 files differ\n" +
		"  owed  AUTH-019 is new; its marker is in a file that does not differ (backend/tests/auth/token_test.go)\n" +
		"  owed  OPS-002 changed its text; no file holding its marker differs (backend/tests/backup/backup_test.go)\n" +
		"  note  REM-009 changed with its test (backend/tests/handlers/reminders_test.go)\n" +
		"  note  HARN-025 is new and has no test (ignored: test lands in local-config T2)\n" +
		"  note  TUI-008 lost a marker (tests/tui/git_test.go); 3 remain\n" +
		"  note  files under .docs/domain/push.md's owns: differ and no file holding a marker does\n"

	t.Run("capped", func(t *testing.T) {
		got := captureStderr(t, func() { printOwes(goldenOwesReport(), true) })
		want := head + "  note  files that differ hold 6 rules whose text did not change: PWA-002, PWA-003, PWA-004 +3 more\n"
		if got != want {
			t.Fatalf("printOwes output:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("uncapped", func(t *testing.T) {
		got := captureStderr(t, func() { printOwes(goldenOwesReport(), false) })
		want := head + "  note  files that differ hold 6 rules whose text did not change: PWA-002, PWA-003, PWA-004, PWA-005, PWA-006, PWA-007\n"
		if got != want {
			t.Fatalf("printOwes output:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("singular and other bases", func(t *testing.T) {
		report := owesReport{
			base:  owesBase{name: "HEAD~3", commit: "abcdef0123456789abcdef0123456789abcdef01"},
			files: []string{"x"},
			owed:  []owesRule{{id: "APP-004", isNew: true, files: []string{"a_test.go", "b_test.go"}}},
			notes: owesNotes{
				withTest:   []owesRule{{id: "APP-005", isNew: true, files: []string{"c_test.go"}}},
				lostMarker: []owesLostMarker{{id: "APP-006", files: []string{"d_test.go"}, remain: 1}, {id: "APP-007", files: []string{"e_test.go"}}},
				untouched:  []string{"APP-001"},
			},
		}
		got := captureStderr(t, func() { printOwes(report, true) })
		want := "cinch owes: against HEAD~3 (abcdef0), 1 file differs\n" +
			"  owed  APP-004 is new; its markers are in files that do not differ (a_test.go, b_test.go)\n" +
			"  note  APP-005 is new, with its test (c_test.go)\n" +
			"  note  APP-006 lost a marker (d_test.go); 1 remains\n" +
			"  note  APP-007 lost a marker (e_test.go); none remain\n" +
			"  note  files that differ hold 1 rule whose text did not change: APP-001\n"
		if got != want {
			t.Fatalf("printOwes output:\n%s\nwant:\n%s", got, want)
		}
		report = owesReport{base: owesBase{name: "HEAD"}, files: []string{"x", "y"}, notes: owesNotes{untouched: []string{"APP-001"}}}
		got = captureStderr(t, func() { printOwes(report, true) })
		if want := "cinch owes: against the empty tree, 2 files differ\n"; !strings.HasPrefix(got, want) {
			t.Fatalf("printOwes output:\n%s\nwant it to start:\n%s", got, want)
		}
	})
	t.Run("a change that owes nothing and has no notes prints nothing", func(t *testing.T) {
		report := owesReport{base: owesBase{name: "main", commit: "1a2b3c4d", mergeBase: true}, files: []string{"src/app.go"}}
		if got := captureStderr(t, func() { printOwes(report, false) }); got != "" {
			t.Fatalf("printOwes output = %q, want nothing", got)
		}
	})
}

func TestCmdOwes(t *testing.T) {
	t.Run("an owed rule prints and exits 0", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", strings.Replace(owesRulesDoc, "Beta reads it.", "Beta reads it twice.", 1))
		// An unstaged edit is not part of the change: owes reads the staged content.
		writeTestFile(t, repoRoot, ".docs/rules.md", strings.Replace(owesRulesDoc, "Gamma checks it.", "Gamma checks it twice.", 1))
		var code int
		out := captureStderr(t, func() { code = CmdOwes(repoRoot, "") })
		// cinch:rule CINCH-025
		if code != 0 {
			t.Fatalf("CmdOwes = %d, want 0; output:\n%s", code, out)
		}
		if !strings.Contains(out, "owed  APP-002 changed its text; no file holding its marker differs (tests/b_test.go)") {
			t.Fatalf("output lacks APP-002's owed line:\n%s", out)
		}
		if strings.Contains(out, "APP-003") {
			t.Fatalf("output names APP-003, whose edit is not staged:\n%s", out)
		}
	})

	t.Run("a scan error exits nonzero", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		owesStageFile(t, repoRoot, git, ".docs/broken.md", "---\nowns: \"not-a-list\"\n---\n# Broken\n")
		var code int
		out := captureStderr(t, func() { code = CmdOwes(repoRoot, "") })
		// cinch:rule CINCH-025
		if code == 0 {
			t.Fatalf("CmdOwes = 0, want nonzero on malformed front matter; output:\n%s", out)
		}
	})

	t.Run("a --base that names no commit exits nonzero", func(t *testing.T) {
		repoRoot, _ := owesRuleRepo(t)
		var code int
		out := captureStderr(t, func() { code = CmdOwes(repoRoot, "no-such-ref") })
		if code == 0 || !strings.Contains(out, "--base no-such-ref: not a commit") {
			t.Fatalf("CmdOwes = %d, output %q, want nonzero and the --base error", code, out)
		}
	})
}

// The hook prints the owes block on every commit and it is advisory
// (CINCH-025): an owed rule is printed, and the exit code is the one the
// checks alone give.
func TestCmdHookPreCommitOwes(t *testing.T) {
	t.Run("an owed rule is printed and does not move the exit code", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		var without int
		captureStderr(t, func() { without = cmdHookPreCommit(repoRoot) })

		owesStageFile(t, repoRoot, git, ".docs/rules.md", strings.Replace(owesRulesDoc, "Beta reads it.", "Beta reads it twice.", 1))
		var with int
		out := captureStderr(t, func() { with = cmdHookPreCommit(repoRoot) })
		if !strings.Contains(out, "owed  APP-002 changed its text; no file holding its marker differs (tests/b_test.go)") {
			t.Fatalf("hook output lacks APP-002's owed line, so this test proves nothing:\n%s", out)
		}
		// cinch:rule CINCH-025
		if with != without || with != 0 {
			t.Fatalf("cmdHookPreCommit = %d with an owed rule staged, %d without, want 0 both:\n%s", with, without, out)
		}
	})

	t.Run("a failing check fails the hook the same way with or without an owed rule", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		// A rule with no marker fails the rules check on its own.
		owesStageFile(t, repoRoot, git, ".docs/rules.md", owesRulesDoc+"4. **APP-004** Delta ships.\n")
		var broken int
		captureStdout(t, func() { captureStderr(t, func() { broken = cmdHookPreCommit(repoRoot) }) })
		if broken != 1 {
			t.Fatalf("cmdHookPreCommit = %d with an unmarked rule staged, want 1", broken)
		}

		owesStageFile(t, repoRoot, git, ".docs/rules.md", strings.Replace(owesRulesDoc+"4. **APP-004** Delta ships.\n", "Beta reads it.", "Beta reads it twice.", 1))
		var owed int
		var out string
		captureStdout(t, func() { out = captureStderr(t, func() { owed = cmdHookPreCommit(repoRoot) }) })
		if !strings.Contains(out, "owed  APP-002") {
			t.Fatalf("hook output lacks APP-002's owed line:\n%s", out)
		}
		// cinch:rule CINCH-025
		if owed != broken {
			t.Fatalf("cmdHookPreCommit = %d with an owed rule, %d without, want the same", owed, broken)
		}
	})

	t.Run("an unstaged text change is not part of the block", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		// APP-002's edit is staged; APP-003's lives only in the working
		// tree. The block reads the index, so it names the first only. (A
		// rule doc with no staged change is not read at all, so the staged
		// edit is what makes this tell the index from the working tree.)
		owesStageFile(t, repoRoot, git, ".docs/rules.md", strings.Replace(owesRulesDoc, "Beta reads it.", "Beta reads it twice.", 1))
		writeTestFile(t, repoRoot, ".docs/rules.md", strings.Replace(
			strings.Replace(owesRulesDoc, "Beta reads it.", "Beta reads it twice.", 1), "Gamma checks it.", "Gamma checks it twice.", 1))
		var code int
		out := captureStderr(t, func() { code = cmdHookPreCommit(repoRoot) })
		if code != 0 {
			t.Fatalf("cmdHookPreCommit = %d, want 0:\n%s", code, out)
		}
		if !strings.Contains(out, "owed  APP-002") {
			t.Fatalf("hook output lacks APP-002's owed line, so this test proves nothing:\n%s", out)
		}
		// cinch:rule CINCH-025
		if strings.Contains(out, "APP-003") {
			t.Fatalf("hook output names APP-003, whose edit is not staged:\n%s", out)
		}
	})

	t.Run("a scan error inside owes prints nothing and moves nothing", func(t *testing.T) {
		repoRoot, git := owesRuleRepo(t)
		// Malformed front matter is invisible to the checks, and owes cannot scan it.
		owesStageFile(t, repoRoot, git, ".docs/broken.md", "---\nowns: \"not-a-list\"\n---\n# Broken\n")
		var cmd int
		captureStderr(t, func() { cmd = CmdOwes(repoRoot, "") })
		if cmd == 0 {
			t.Fatal("CmdOwes = 0, want an error to make this test meaningful")
		}

		var code int
		out := captureStderr(t, func() { code = cmdHookPreCommit(repoRoot) })
		// cinch:rule CINCH-025
		if code != 0 {
			t.Fatalf("cmdHookPreCommit = %d, want 0 — an owes scan error must be swallowed, not surfaced:\n%s", code, out)
		}
		if strings.Contains(out, "owes") {
			t.Fatalf("hook output mentions owes after a scan error, want nothing from it:\n%s", out)
		}
	})
}

// cinch:rule CINCH-030
func TestOwesRulesEnforceFalse(t *testing.T) {
	setup := func(t *testing.T, manifestBody string) (string, func(args ...string)) {
		t.Helper()
		repoRoot := t.TempDir()
		git := initTestGitRepo(t, repoRoot)
		if err := os.MkdirAll(filepath.Join(repoRoot, ".docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(repoRoot, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, repoRoot, "cinch.yml", manifestBody)
		writeTestFile(t, filepath.Join(repoRoot, ".docs"), "rules.md", "# Rules\n\n1. **APP-001** Original text.\n")
		writeTestFile(t, filepath.Join(repoRoot, "src"), "a_test.go", "package src\n"+owesMarker("APP-001"))
		git("add", "-A")
		git("commit", "-q", "-m", "seed")

		writeTestFile(t, filepath.Join(repoRoot, ".docs"), "rules.md", "# Rules\n\n1. **APP-001** Changed text.\n")
		git("add", ".docs/rules.md")
		return repoRoot, git
	}

	t.Run("cinch owes prints nothing and exits 0", func(t *testing.T) {
		repoRoot, _ := setup(t, "rules:\n  enforce: false\n")
		var code int
		stderr := captureStderr(t, func() { code = CmdOwes(repoRoot, "") })
		if code != 0 {
			t.Fatalf("CmdOwes = %d, want 0\nstderr: %s", code, stderr)
		}
		if stderr != "" {
			t.Fatalf("stderr = %q, want nothing printed when rules.enforce is false", stderr)
		}
	})

	t.Run("pre-commit hook prints no owes block", func(t *testing.T) {
		repoRoot, _ := setup(t, "rules:\n  enforce: false\n")
		var code int
		stderr := captureStderr(t, func() { code = cmdHookPreCommit(repoRoot) })
		if code != 0 {
			t.Fatalf("cmdHookPreCommit = %d, want 0\nstderr: %s", code, stderr)
		}
		if strings.Contains(stderr, "owes") {
			t.Fatalf("stderr = %q, want no owes block when rules.enforce is false", stderr)
		}
	})

	t.Run("staged rules.enforce: false governs pre-commit hookOwes", func(t *testing.T) {
		repoRoot, git := setup(t, "rules:\n  enforce: true\n")
		writeTestFile(t, repoRoot, "cinch.yml", "rules:\n  enforce: false\n")
		git("add", "cinch.yml")
		// Working tree still has enforce: true (unstaged edit).
		writeTestFile(t, repoRoot, "cinch.yml", "rules:\n  enforce: true\n")

		var code int
		stderr := captureStderr(t, func() { code = cmdHookPreCommit(repoRoot) })
		if code != 0 {
			t.Fatalf("cmdHookPreCommit = %d, want 0\nstderr: %s", code, stderr)
		}
		if strings.Contains(stderr, "owes") {
			t.Fatalf("stderr = %q, want no owes block when staged cinch.yml sets rules.enforce: false", stderr)
		}
	})
}
