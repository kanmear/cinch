package cinch

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"
)

const workflowPackLineBudget = 650

var workflowReferenceRe = regexp.MustCompile(`workflows/([A-Za-z0-9_-]+\.md)`)

// workflowModes are the cinch.yml contents the workflow tests run over: the
// default render and the plans.lifecycle: tasks render.
var workflowModes = []struct{ name, manifest string }{
	{"default", ""},
	{"tasks", "plans:\n  lifecycle: tasks\n"},
}

// forEachWorkflow runs fn as a subtest per mode and rendered workflow.
func forEachWorkflow(t *testing.T, fn func(t *testing.T, f renderFile)) {
	t.Helper()
	for _, mode := range workflowModes {
		t.Run(mode.name, func(t *testing.T) {
			for _, f := range renderedWorkflows(t, mode.manifest) {
				t.Run(path.Base(f.destination), func(t *testing.T) { fn(t, f) })
			}
		})
	}
}

// renderedWorkflows renders the pack with the given cinch.yml content and
// returns only the workflow files, leaving out the hook shims.
func renderedWorkflows(t *testing.T, manifestContent string) []renderFile {
	t.Helper()
	m, err := parseManifestBytes([]byte(manifestContent), manifestPath)
	if err != nil {
		t.Fatalf("parseManifestBytes: %v", err)
	}
	files, err := renderAll(m)
	if err != nil {
		t.Fatalf("renderAll: %v", err)
	}
	var workflows []renderFile
	for _, f := range files {
		if path.Base(path.Dir(f.destination)) == workflowsSubdir {
			workflows = append(workflows, f)
		}
	}
	if len(workflows) == 0 {
		t.Fatal("renderAll produced no workflows")
	}
	return workflows
}

// The pack used to point agents at a manifest.yml cinch never creates.
func TestWorkflowsNameNoUncreatedConfig(t *testing.T) {
	forbidden := []string{"manifest.yml", "manifest.", "taxonomy", "development.commands", "dev-task-primitive"}
	forEachWorkflow(t, func(t *testing.T, f renderFile) {
		for _, s := range forbidden {
			if strings.Contains(f.body, s) {
				t.Errorf("contains %q", s)
			}
		}
	})
}

func TestWorkflowReferencesResolve(t *testing.T) {
	for _, mode := range workflowModes {
		t.Run(mode.name, func(t *testing.T) {
			workflows := renderedWorkflows(t, mode.manifest)
			produced := map[string]bool{}
			for _, f := range workflows {
				produced[path.Base(f.destination)] = true
			}
			for _, f := range workflows {
				t.Run(path.Base(f.destination), func(t *testing.T) {
					for _, m := range workflowReferenceRe.FindAllStringSubmatch(f.body, -1) {
						if !produced[m[1]] {
							t.Errorf("references workflows/%s, which the render doesn't produce", m[1])
						}
					}
				})
			}
		})
	}
}

// One repo gets one render, so the budget measures the rendered bodies of
// each mode and not every file in the embed.
func TestWorkflowPackLineBudget(t *testing.T) {
	for _, mode := range workflowModes {
		t.Run(mode.name, func(t *testing.T) {
			total := 0
			for _, f := range renderedWorkflows(t, mode.manifest) {
				total += strings.Count(f.body, "\n")
			}
			t.Logf("%s render = %d lines of %d", mode.name, total, workflowPackLineBudget)
			if total > workflowPackLineBudget {
				t.Fatalf("rendered workflows = %d lines, budget is %d", total, workflowPackLineBudget)
			}
		})
	}
}

func TestWorkflowsHaveTitleAndTrigger(t *testing.T) {
	forEachWorkflow(t, func(t *testing.T, f renderFile) {
		title, trigger := titleAndTrigger(f.body)
		if title == "" || trigger == "" {
			t.Fatalf("title = %q, trigger = %q, want both non-empty", title, trigger)
		}
	})
}

// Rendered workflows live under the docs root, where every numbered rule item
// is a real rule, and a sibling repo's workflows are scanned for markers when
// it is listed in rules.roots. An example outside a fence would plant one in
// every consumer.
func TestWorkflowsPlantNoRulesOrMarkers(t *testing.T) {
	forEachWorkflow(t, func(t *testing.T, f renderFile) {
		if items := parseRuleItems(f.destination, []byte(f.body)); len(items) != 0 {
			t.Errorf("parses as rules: %+v", items)
		}
		markers, err := scanMarkers(strings.NewReader(f.body), f.destination, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(markers) != 0 {
			t.Errorf("contains markers: %+v", markers)
		}
	})
}

// tasksModeDenylist is what the tasks workflows must not teach: the
// handoff, the status ledger and the archive belong to enforce mode.
var tasksModeDenylist = []string{
	"## Handoff", "Resume at", "Depends on", "manual-checks", "plans/archive", "cinch plan archive",
	"Status:** planned", "Status:** in-progress", "Status:** complete", "Status:** cut",
}

func TestWorkflowsTasksModeNameNothingOfEnforce(t *testing.T) {
	for _, f := range renderedWorkflows(t, "plans:\n  lifecycle: tasks\n") {
		t.Run(path.Base(f.destination), func(t *testing.T) {
			for _, s := range tasksModeDenylist {
				if strings.Contains(f.body, s) {
					t.Errorf("tasks render of %s contains %q", f.destination, s)
				}
			}
		})
	}
}

// A variant without a base would never render: renderAll walks the top level.
func TestTasksTemplatesHaveBase(t *testing.T) {
	variants, err := fs.ReadDir(templatesFS, templatesDirectory+"/"+tasksTemplatesSubdir)
	if err != nil {
		t.Fatal(err)
	}
	if len(variants) == 0 {
		t.Fatal("no tasks variants")
	}
	for _, v := range variants {
		if v.IsDir() {
			t.Errorf("%s is a directory", v.Name())
			continue
		}
		if _, err := fs.Stat(templatesFS, templatesDirectory+"/"+v.Name()); err != nil {
			t.Errorf("tasks/%s has no top-level template of the same name", v.Name())
		}
	}
}
