package cinch

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func parseTestManifest(t *testing.T, body string) *manifest {
	t.Helper()
	m, err := parseManifestBytes([]byte(body), "test")
	if err != nil {
		t.Fatalf("parseManifestBytes: %v", err)
	}
	return m
}

func TestManifestListKeepsCommasInItems(t *testing.T) {
	m := parseTestManifest(t, "hooks:\n  pre-commit:\n    lint:\n      when:\n        - \"src/foo,bar.py\"\n        - src/baz.py\n")
	got := m.list("hooks.pre-commit.lint.when")
	want := []string{"src/foo,bar.py", "src/baz.py"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("list = %v, want %v", got, want)
	}
}

func TestManifestListPreservesOrder(t *testing.T) {
	m := parseTestManifest(t, "hooks:\n  pre-commit:\n    lint:\n      when: [a, b, c]\n")
	got := m.list("hooks.pre-commit.lint.when")
	want := []string{"a", "b", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("list = %v, want %v", got, want)
	}
}

func TestManifestListEmptyMissingAndScalar(t *testing.T) {
	m := parseTestManifest(t, "commit:\n  pattern: 'x, y'\nhooks:\n  pre-commit:\n    lint:\n      when: []\n")
	if got := m.list("hooks.pre-commit.lint.when"); len(got) != 0 {
		t.Fatalf("empty when list = %v, want length 0", got)
	}
	if got := m.list("hooks.pre-commit.missing.when"); got != nil {
		t.Fatalf("missing when list = %v, want nil", got)
	}
	if got := m.list("commit.pattern"); got != nil {
		t.Fatalf("scalar key via list = %v, want nil", got)
	}
	if got, ok := m.vars["commit.pattern"]; !ok || got != "x, y" {
		t.Fatalf("scalar comma value = %q, want %q intact", got, "x, y")
	}
}

func TestManifestListRejectsNonScalarItems(t *testing.T) {
	_, err := parseManifestBytes([]byte("hooks:\n  pre-commit:\n    lint:\n      when: [{a: 1}]\n"), "test")
	if err == nil {
		t.Fatal("expected error for non-scalar list item")
	}
}

func TestManifestValidateRejectsAbsolutePathsDocs(t *testing.T) {
	m := parseTestManifest(t, "paths:\n  docs: /etc/docs\n")
	if err := m.validate("cinch.yml"); err == nil {
		t.Fatal("validate = nil, want error for absolute paths.docs")
	}
}

func TestManifestValidateRejectsDotDotPathsHooks(t *testing.T) {
	m := parseTestManifest(t, "paths:\n  hooks: ../shared-hooks\n")
	if err := m.validate("cinch.yml"); err == nil {
		t.Fatal("validate = nil, want error for paths.hooks escaping the repository")
	}
}

// rules.roots is exempt from paths.docs/paths.hooks' IsLocal gate — a
// sibling-relative entry (a docs repo scanning code in another repo) is the
// feature, not a mistake.
func TestManifestValidateAllowsDotDotInRulesRoots(t *testing.T) {
	m := parseTestManifest(t, "rules:\n  roots: [../backend, ../frontend]\n")
	if err := m.validate("cinch.yml"); err != nil {
		t.Fatalf("validate = %v, want nil (rules.roots may point outside the repository)", err)
	}
}

func TestManifestValidateRejectsAbsoluteRulesRoots(t *testing.T) {
	m := parseTestManifest(t, "rules:\n  roots: [/home/x/backend]\n")
	if err := m.validate("cinch.yml"); err == nil {
		t.Fatal("validate = nil, want error for an absolute rules.roots entry")
	}
}

func TestManifestNamesIncludesListOnlyEntry(t *testing.T) {
	m := parseTestManifest(t, "hooks:\n  pre-commit:\n    lint:\n      when: [src/a]\n")
	got := m.names("hooks.pre-commit")
	want := []string{"lint"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
}

func TestListVarSubstitutesCommaJoined(t *testing.T) {
	m := parseTestManifest(t, "hooks:\n  pre-commit:\n    lint:\n      when: [src/a, src/b]\n")
	vars := substitutionVars(m)
	body, missing := substitute("when={{hooks.pre-commit.lint.when}}", vars)
	if len(missing) != 0 {
		t.Fatalf("unexpected missing vars: %v", missing)
	}
	if body != "when=src/a, src/b" {
		t.Fatalf("substituted body = %q, want %q", body, "when=src/a, src/b")
	}
}

// cinch:rule CINCH-031
func TestManifestExtendsMerge(t *testing.T) {
	t.Run("maps merge key by key and scalars or lists replace", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, root, "cinch.shared.yml", strings.Join([]string{
			"paths:",
			"  docs: .docs",
			"  hooks: .githooks",
			"commit:",
			"  pattern: '^(feat|fix): .+'",
			"  squash:",
			"    main: '^merge: .+'",
			"  merge: reject",
			"plans:",
			"  lifecycle: tasks",
			"  gate: [make check, make test]",
			"hooks:",
			"  pre-commit:",
			"    shared-check:",
			"      run: make check",
			"      when: [internal/]",
			"",
		}, "\n"))
		writeTestFile(t, root, "cinch.yml", strings.Join([]string{
			"extends: cinch.shared.yml",
			"commit:",
			"  merge: exempt",
			"  squash:",
			"    dev: '^merge: dev/.+'",
			"  protect: [main]",
			"plans:",
			"  gate: [make check]",
			"hooks:",
			"  pre-commit:",
			"    local-lint:",
			"      run: make lint",
			"",
		}, "\n"))

		for _, tc := range []struct {
			name string
			load func(string) (*manifest, error)
		}{
			{"loadManifest", loadManifest},
			{"loadManifestOptional", loadManifestOptional},
		} {
			t.Run(tc.name, func(t *testing.T) {
				m, err := tc.load(root)
				if err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}
				wantVars := map[string]string{
					"paths.docs":                        ".docs",
					"paths.hooks":                       ".githooks",
					"commit.pattern":                    "^(feat|fix): .+",
					"commit.squash.main":                "^merge: .+",
					"commit.squash.dev":                 "^merge: dev/.+",
					"commit.merge":                      "exempt",
					"plans.lifecycle":                   "tasks",
					"hooks.pre-commit.shared-check.run": "make check",
					"hooks.pre-commit.local-lint.run":   "make lint",
				}
				for key, want := range wantVars {
					if got := m.vars[key]; got != want {
						t.Errorf("vars[%q] = %q, want %q", key, got, want)
					}
				}
				if _, leaked := m.vars["extends"]; leaked {
					t.Errorf("extends leaked into merged vars: %q", m.vars["extends"])
				}
				if got, want := m.list("plans.gate"), []string{"make check"}; !reflect.DeepEqual(got, want) {
					t.Errorf("plans.gate = %v, want %v (overlay list must replace base list)", got, want)
				}
				if got, want := m.list("commit.protect"), []string{"main"}; !reflect.DeepEqual(got, want) {
					t.Errorf("commit.protect = %v, want %v", got, want)
				}
				if got, want := m.list("hooks.pre-commit.shared-check.when"), []string{"internal/"}; !reflect.DeepEqual(got, want) {
					t.Errorf("shared-check.when = %v, want %v", got, want)
				}
				if got, want := m.names("hooks.pre-commit"), []string{"shared-check", "local-lint"}; !reflect.DeepEqual(got, want) {
					t.Errorf("hooks.pre-commit names = %v, want %v", got, want)
				}
			})
		}
	})

	t.Run("empty overlay list replaces non-empty base list", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, root, "cinch.shared.yml", "hooks:\n  pre-commit-checks: [links, rules]\n")
		writeTestFile(t, root, "cinch.yml", "extends: ./cinch.shared.yml\nhooks:\n  pre-commit-checks: []\n")

		m, err := loadManifest(root)
		if err != nil {
			t.Fatalf("loadManifest: %v", err)
		}
		if !m.hasList(hooksPreCommitChecksKey) {
			t.Fatal("hasList(hooks.pre-commit-checks) = false, want true")
		}
		if got := m.list(hooksPreCommitChecksKey); len(got) != 0 {
			t.Fatalf("list(hooks.pre-commit-checks) = %v, want empty", got)
		}
	})

	t.Run("empty overlay scalar is absent and keeps the base", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, root, "cinch.shared.yml", "commit:\n  pattern: '^feat: .+'\n  merge: reject\nplans:\n  lifecycle: tasks\n")
		writeTestFile(t, root, "cinch.yml", "extends: cinch.shared.yml\ncommit:\nplans:\n  lifecycle: ''\n")

		m, err := loadManifest(root)
		if err != nil {
			t.Fatalf("loadManifest: %v", err)
		}
		for key, want := range map[string]string{"commit.pattern": "^feat: .+", "commit.merge": "reject", "plans.lifecycle": "tasks"} {
			if got := m.vars[key]; got != want {
				t.Errorf("vars[%q] = %q, want %q", key, got, want)
			}
		}
	})

	t.Run("shared file in subdirectory", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, root, "config/cinch.shared.yml", "plans:\n  lifecycle: tasks\n")
		writeTestFile(t, root, "cinch.yml", "extends: config/cinch.shared.yml\n")

		m, err := loadManifest(root)
		if err != nil {
			t.Fatalf("loadManifest: %v", err)
		}
		if got := m.vars["plans.lifecycle"]; got != "tasks" {
			t.Fatalf("plans.lifecycle = %q, want %q", got, "tasks")
		}
	})

	t.Run("scalar and mapping type replacement", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, root, "cinch.shared.yml", "commit:\n  squash:\n    main: '^merge: .+'\n  merge: reject\n")
		writeTestFile(t, root, "cinch.yml", "extends: cinch.shared.yml\ncommit:\n  squash: '^merge: .+'\n  merge:\n    custom: yes\n")

		m, err := loadManifest(root)
		if err != nil {
			t.Fatalf("loadManifest: %v", err)
		}
		if _, ok := m.vars["commit.squash.main"]; ok {
			t.Fatal("commit.squash.main should be cleared when overlay replaces commit.squash with a scalar")
		}
		if _, ok := m.vars["commit.merge"]; ok {
			t.Fatal("commit.merge scalar should be cleared when overlay replaces commit.merge with a mapping")
		}
		if got := m.vars["commit.merge.custom"]; got != "yes" {
			t.Fatalf("commit.merge.custom = %q, want %q", got, "yes")
		}
	})
}

// cinch:rule CINCH-030
func TestRulesEnforceRejectsOtherValues(t *testing.T) {
	for _, value := range []string{"no", "off", "0", "maybe"} {
		t.Run(value, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, root, "cinch.yml", "rules:\n  enforce: "+value+"\n")
			_, err := loadManifest(root)
			if err == nil || !strings.Contains(err.Error(), "rules.enforce") {
				t.Fatalf("loadManifest error = %v, want one naming rules.enforce", err)
			}
		})
	}
	for _, value := range []string{"true", "false", "False", "''"} {
		t.Run(value, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, root, "cinch.yml", "rules:\n  enforce: "+value+"\n")
			if _, err := loadManifest(root); err != nil {
				t.Fatalf("loadManifest: %v", err)
			}
		})
	}
}

// cinch:rule CINCH-031
func TestManifestExtendsRejectsInvalid(t *testing.T) {
	cases := []struct {
		name     string
		shared   string
		hasShare bool
		manifest string
		wantErr  string
	}{
		{
			name:     "missing shared file",
			manifest: "extends: cinch.shared.yml\n",
			wantErr:  "cinch.shared.yml",
		},
		{
			name:     "unparsable shared file",
			shared:   "plans: [unclosed\n",
			hasShare: true,
			manifest: "extends: cinch.shared.yml\n",
			wantErr:  "cinch.shared.yml",
		},
		{
			name:     "nested extends in shared file",
			shared:   "extends: base.yml\nplans:\n  lifecycle: tasks\n",
			hasShare: true,
			manifest: "extends: cinch.shared.yml\n",
			wantErr:  "extends",
		},
		{
			name:     "nested extends list in shared file",
			shared:   "extends: [base.yml]\n",
			hasShare: true,
			manifest: "extends: cinch.shared.yml\n",
			wantErr:  "extends",
		},
		{
			name:     "self extends",
			manifest: "extends: cinch.yml\n",
			wantErr:  "extends",
		},
		{
			name:     "dotdot escaping repo",
			manifest: "extends: ../cinch.shared.yml\n",
			wantErr:  "extends",
		},
		{
			name:     "absolute path",
			manifest: "extends: /etc/cinch.shared.yml\n",
			wantErr:  "extends",
		},
		{
			name:     "url",
			manifest: "extends: https://example.com/cinch.shared.yml\n",
			wantErr:  "extends",
		},
		{
			name:     "empty extends",
			manifest: "extends: \"\"\n",
			wantErr:  "extends",
		},
		{
			name:     "list extends",
			manifest: "extends: [a.yml, b.yml]\n",
			wantErr:  "extends",
		},
		{
			name:     "mapping extends",
			manifest: "extends:\n  file: a.yml\n",
			wantErr:  "extends",
		},
		{
			name:     "invalid paths.docs in shared file",
			shared:   "paths:\n  docs: ../outside\n",
			hasShare: true,
			manifest: "extends: cinch.shared.yml\n",
			wantErr:  "paths.docs",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.hasShare {
				writeTestFile(t, root, "cinch.shared.yml", tc.shared)
			}
			writeTestFile(t, root, "cinch.yml", tc.manifest)

			for _, load := range []struct {
				label string
				fn    func(string) (*manifest, error)
			}{
				{"loadManifest", loadManifest},
				{"loadManifestOptional", loadManifestOptional},
			} {
				_, err := load.fn(root)
				if err == nil {
					t.Fatalf("%s = nil error, want error containing %q", load.label, tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("%s error = %q, want it to contain %q", load.label, err.Error(), tc.wantErr)
				}
			}
		})
	}
}
