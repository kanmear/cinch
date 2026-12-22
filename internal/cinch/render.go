package cinch

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"cinch/internal/output"
	"cinch/internal/semver"

	"gopkg.in/yaml.v3"
)

//go:embed docs/docs-philosophy.md
var philosophySrc string

//go:embed docs/templates
var templatesFS embed.FS

const templatesDirectory = "docs/templates"

// tasksTemplatesSubdir holds the variants of the workflows that print a plan
// shape, rendered in place of the same-named top-level template when
// plans.lifecycle is tasks.
const tasksTemplatesSubdir = "tasks"

var varRe = regexp.MustCompile(`\{\{([a-zA-Z0-9_.-]+)\}\}`)

var hookEvents = []string{"pre-commit", "commit-msg", "post-commit"}

type renderFile struct {
	source      string
	destination string
	body        string
	mode        os.FileMode
	style       fileStyle
	optional    bool
}

func substitute(body string, vars map[string]string) (string, []string) {
	missing := map[string]bool{}
	out := varRe.ReplaceAllStringFunc(body, func(m string) string {
		key := m[2 : len(m)-2]
		if v, ok := vars[key]; ok {
			return v
		}
		missing[key] = true
		return m
	})
	return out, sortedKeys(missing)
}

// sortedKeys returns m's keys in sorted order.
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func substitutionVars(m *manifest) map[string]string {
	vars := map[string]string{}
	if m == nil {
		return vars
	}
	for k, v := range m.vars {
		vars[k] = v
	}
	for k, v := range m.lists {
		vars[k] = strings.Join(v, ", ")
	}
	return vars
}

func renderAll(m *manifest) ([]renderFile, error) {
	entries, err := fs.ReadDir(templatesFS, templatesDirectory)
	if err != nil {
		return nil, fmt.Errorf("internal: reading embedded templates: %w", err)
	}

	docsRoot := docsPathValue(m)
	workflowsDirectory := docsRoot + "/" + workflowsSubdir
	hooksDirectory := hooksPathValue(m)

	vars := substitutionVars(m)
	vars[pathsDocsKey] = docsRoot

	tasksMode := manifestVar(m, plansLifecycleKey, "") == plansTasksValue

	var files []renderFile
	var errorLines []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		source := templatesDirectory + "/" + name
		if tasksMode {
			variant := templatesDirectory + "/" + tasksTemplatesSubdir + "/" + name
			if _, err := fs.Stat(templatesFS, variant); err == nil {
				source = variant
			}
		}
		raw, err := fs.ReadFile(templatesFS, source)
		if err != nil {
			return nil, fmt.Errorf("internal: reading embedded %s: %w", source, err)
		}
		body, missing := substitute(string(raw), vars)
		if len(missing) > 0 {
			errorLines = append(errorLines, fmt.Sprintf("%s: undefined manifest variables: %s", source, strings.Join(missing, ", ")))
			continue
		}
		files = append(files, renderFile{source: source, destination: workflowsDirectory + "/" + name, body: body, optional: true})
	}
	if len(errorLines) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(errorLines, "\n"))
	}

	files = append(files, renderFile{source: "docs/docs-philosophy.md", destination: workflowsDirectory + "/docs-philosophy.md", body: philosophySrc, optional: true})

	sort.Slice(files, func(i, j int) bool { return files[i].destination < files[j].destination })

	files = append(files, buildHookShims(hooksDirectory)...)

	return files, nil
}

func buildHookShims(hooksDirectory string) []renderFile {
	var files []renderFile
	for _, event := range hookEvents {
		files = append(files, renderFile{
			source:      "generated",
			destination: hooksDirectory + "/" + event,
			body:        "exec cinch hook " + event + " \"$@\"\n",
			mode:        0o755,
			style:       styleShell,
		})
	}
	return files
}

func CmdRender(repoRoot string) int {
	m, err := loadManifest(repoRoot)
	if err != nil {
		return output.Fail("render", err)
	}

	files, err := renderAll(m)
	if err != nil {
		return output.Fail("render", err)
	}

	if _, err := writeRenderedFiles(repoRoot, files); err != nil {
		return output.Fail("render", err)
	}

	if _, err := removeOrphanedFiles(repoRoot, files); err != nil {
		return output.Fail("render", err)
	}

	if err := syncRequireCinch(repoRoot, false); err != nil {
		return output.Fail("render", err)
	}

	return 0
}

// gitCannotExecute looks at the owner's bit alone, so a shim created under a
// umask that withholds group and other bits isn't reported or rewritten.
// Windows has no executable bit.
func gitCannotExecute(mode os.FileMode) bool {
	return runtime.GOOS != "windows" && mode&0o100 == 0
}

// restoreExecutableBit is needed because os.WriteFile applies its mode only to
// a file it creates.
func restoreExecutableBit(repoRoot, destination string) error {
	path := filepath.Join(repoRoot, destination)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !gitCannotExecute(info.Mode()) {
		return nil
	}
	if err := os.Chmod(path, info.Mode()|0o111); err != nil {
		return err
	}
	output.Step("made %s executable", destination)
	return nil
}

// writeRenderedFiles reports changed when any file's bytes differ from what
// was on disk, including files that didn't exist yet. It names only the files
// it changed and counts the rest, so a re-render that changes nothing says so.
// A restored executable bit is not a change: cinch upgrade raises the floor
// only for changed content (CINCH-008).
func writeRenderedFiles(repoRoot string, files []renderFile) (changed bool, err error) {
	upToDate := 0
	for _, f := range files {
		destination := filepath.Join(repoRoot, f.destination)
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return changed, err
		}
		content := header(f.source, f.body, f.style) + f.body
		mode := f.mode
		if mode == 0 {
			mode = 0o644
		}
		fileChanged := true
		if existing, err := os.ReadFile(destination); err == nil && string(existing) == content {
			fileChanged = false
		}
		if err := os.WriteFile(destination, []byte(content), mode); err != nil {
			return changed, err
		}
		if f.mode&0o111 != 0 {
			if err := restoreExecutableBit(repoRoot, f.destination); err != nil {
				return changed, err
			}
		}
		if !fileChanged {
			upToDate++
			continue
		}
		changed = true
		output.Step("rendered %s", f.destination)
	}
	if upToDate > 0 {
		output.Detail("%d %s up to date", upToDate, output.Plural(upToDate, "file"))
	}
	return changed, nil
}

// removeOrphanedFiles deletes only what orphanedGeneratedFiles reports, so a
// file without cinch's generated header is never touched.
func removeOrphanedFiles(repoRoot string, files []renderFile) (removed bool, err error) {
	for _, rel := range orphanedGeneratedFiles(workingTreeRoots(repoRoot), files) {
		if err := os.Remove(filepath.Join(repoRoot, rel)); err != nil {
			return removed, err
		}
		removed = true
		output.Step("removed orphaned %s", rel)
	}
	return removed, nil
}

// syncRequireCinch keeps checkPin's "reinstall and re-run cinch render"
// remediation true: it updates an exact require.cinch pin to match the
// installed version. A ">=" floor moves only when raiseFloor is set, and only
// upward. Unset pins, any, and dev builds are left alone.
func syncRequireCinch(repoRoot string, raiseFloor bool) error {
	if Version == "dev" {
		return nil
	}

	path := filepath.Join(repoRoot, manifestPath)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	node := findRequireCinchNode(&doc)
	if node == nil {
		return nil
	}
	value := strings.TrimSpace(node.Value)
	if value == requireCinchAny {
		return nil
	}
	if floor, isFloor := strings.CutPrefix(value, ">="); isFloor {
		floor = strings.TrimSpace(floor)
		if !raiseFloor || semver.Equal(Version, floor) || !semver.AtLeast(Version, floor) {
			return nil
		}
		if err := rewriteRequireCinch(path, data, node, ">="+Version); err != nil {
			return err
		}
		output.Step("raised require.cinch floor: >=%s -> >=%s", floor, Version)
		return nil
	}
	if node.Value == Version {
		return nil
	}

	old := node.Value
	if err := rewriteRequireCinch(path, data, node, Version); err != nil {
		return err
	}
	output.Step("synced require.cinch: %s -> %s", old, Version)
	return nil
}

func rewriteRequireCinch(path string, data []byte, node *yaml.Node, value string) error {
	patched, err := patchScalarLine(string(data), node, value)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, []byte(patched), 0o644)
}

func patchScalarLine(content string, node *yaml.Node, newValue string) (string, error) {
	lines := strings.SplitAfter(content, "\n")
	idx := node.Line - 1
	if idx < 0 || idx >= len(lines) {
		return "", fmt.Errorf("line %d: out of range", node.Line)
	}
	line := lines[idx]
	col := node.Column - 1
	if col < 0 || col > len(line) {
		return "", fmt.Errorf("line %d: column %d out of range", node.Line, node.Column)
	}
	prefix, rest := line[:col], line[col:]

	var end int
	switch {
	case node.Style&yaml.SingleQuotedStyle != 0:
		end = scanQuotedScalar(rest, '\'')
	case node.Style&yaml.DoubleQuotedStyle != 0:
		end = scanQuotedScalar(rest, '"')
	default:
		end = scanPlainScalar(rest)
	}
	if end < 0 {
		return "", fmt.Errorf("line %d: could not locate scalar value", node.Line)
	}

	lines[idx] = prefix + formatScalar(newValue, node.Style) + rest[end:]
	return strings.Join(lines, ""), nil
}

// s[0] must be the opening quote. A doubled quote (two apostrophes) is
// YAML's escape for a literal quote inside a single-quoted scalar, not the
// closing delimiter.
func scanQuotedScalar(s string, quote byte) int {
	for i := 1; i < len(s); i++ {
		if s[i] != quote {
			continue
		}
		if quote == '\'' && i+1 < len(s) && s[i+1] == '\'' {
			i++
			continue
		}
		return i + 1
	}
	return -1
}

func scanPlainScalar(s string) int {
	i := 0
	for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '#' && s[i] != '\r' && s[i] != '\n' {
		i++
	}
	return i
}

func formatScalar(value string, style yaml.Style) string {
	switch {
	case style&yaml.SingleQuotedStyle != 0:
		return "'" + strings.ReplaceAll(value, "'", "''") + "'"
	case style&yaml.DoubleQuotedStyle != 0:
		return `"` + value + `"`
	default:
		return value
	}
}

func findRequireCinchNode(doc *yaml.Node) *yaml.Node {
	if len(doc.Content) == 0 {
		return nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "require" {
			continue
		}
		requireNode := root.Content[i+1]
		if requireNode.Kind != yaml.MappingNode {
			return nil
		}
		for j := 0; j+1 < len(requireNode.Content); j += 2 {
			if requireNode.Content[j].Value == "cinch" {
				return requireNode.Content[j+1]
			}
		}
		return nil
	}
	return nil
}
