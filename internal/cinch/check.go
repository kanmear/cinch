package cinch

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"

	"cinch/internal/mdscan"
	"cinch/internal/output"
)

type finding struct {
	check   string
	level   string
	file    string
	line    int
	message string
}

type checkResult struct {
	findings []finding
	noOp     string
	detail   string
}

// checkRoots separates where git runs from where checked content is read.
// git never runs inside an index snapshot; stagedSnapshot says why.
type checkRoots struct {
	repoRoot   string           // real repository: git commands, rules.roots siblings, core.hooksPath
	fsRoot     string           // where file content is read: == repoRoot, or an index snapshot
	indexFiles []string         // staged mode only: `git ls-files --cached`, repo-relative
	index      *indexSet        // staged mode only: indexFiles plus their directories; nil reads everything
	scans      *markerScanCache // optional: lets checks in one run share marker scans
}

func scanErrorFinding(check, scope string, err error) []finding {
	return []finding{{
		check: check, level: "error", file: scope, line: 1,
		message: "failed to scan: " + err.Error(),
	}}
}

func CmdCheck(messageFile string, changed, staged bool, only []string) int {
	// A pre-commit script runs against the working tree, but the commit holds
	// only what is staged (CINCH-012). An explicit --changed keeps its scope.
	if !staged && !changed && os.Getenv(hookEnvironmentVariable) == "pre-commit" {
		output.Note("check", "inside the pre-commit hook: checking the staged content (as --staged)")
		staged = true
	}
	if !staged {
		return runChecks(workingTreeRoots("."), messageFile, changed, only...)
	}
	roots, cleanup, err := stagedSnapshot(".")
	defer cleanup()
	if err != nil {
		return output.Fail("check", err)
	}
	return runChecks(roots, messageFile, false, only...)
}

func workingTreeRoots(repoRoot string) checkRoots {
	return checkRoots{repoRoot: repoRoot, fsRoot: repoRoot}
}

// inCommit reports whether a staged check may read path, one joined onto
// fsRoot (a filesystem walk's output, or filepath.Join(fsRoot, ...)). In
// staged mode the working tree can hold files the commit doesn't — untracked,
// ignored — so a check that walks or stats the disk asks here first. A path
// outside fsRoot is not the index's to judge: linkTargetExists resolves it.
func (roots checkRoots) inCommit(path string) bool {
	if roots.index == nil {
		return true
	}
	rel, err := filepath.Rel(roots.fsRoot, path)
	if err != nil {
		return true
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return true
	}
	return roots.index.files[rel] || roots.index.directories[rel]
}

// walkDocs walks the markdown under docsRoot that the commit contains. A
// docsRoot the commit lacks entirely fails the way a snapshot, which has no
// such directory, would.
func (roots checkRoots) walkDocs(docsRoot string, fn func(path string) error) error {
	if !roots.inCommit(docsRoot) {
		return &fs.PathError{Op: "lstat", Path: docsRoot, Err: syscall.ENOENT}
	}
	return mdscan.WalkMarkdownFilesIf(docsRoot, roots.inCommit, fn)
}

// collectDocs is mdscan.Collect over walkDocs.
func collectDocs[T any](roots checkRoots, docsRoot string, fn func(path string) ([]T, error)) ([]T, error) {
	var out []T
	err := roots.walkDocs(docsRoot, func(path string) error {
		more, err := fn(path)
		out = append(out, more...)
		return err
	})
	return out, err
}

// readFile reads path unless the commit lacks it, which reads as absent.
func (roots checkRoots) readFile(path string) ([]byte, error) {
	if !roots.inCommit(path) {
		return nil, fs.ErrNotExist
	}
	return os.ReadFile(path)
}

// relabel maps a finding read from an index snapshot back to the path it
// has in the repository, so output never names the temporary directory and
// reads exactly as it would for the same content in the working tree.
func (roots checkRoots) relabel(f finding) finding {
	if roots.fsRoot == roots.repoRoot {
		return f
	}
	prefix, replacement := roots.snapshotPrefix()
	switch {
	case f.file == roots.fsRoot:
		f.file = roots.repoRoot
	case strings.HasPrefix(f.file, prefix):
		f.file = replacement + strings.TrimPrefix(f.file, prefix)
	}
	f.message = roots.relabelText(f.message)
	return f
}

// relabelText is relabel for free text: an error that read a file in the
// snapshot would otherwise print the temporary directory it was read from.
func (roots checkRoots) relabelText(text string) string {
	if roots.fsRoot == roots.repoRoot {
		return text
	}
	prefix, replacement := roots.snapshotPrefix()
	return strings.ReplaceAll(text, prefix, replacement)
}

// snapshotPrefix is the path prefix of a file in the snapshot and what it
// reads as in the repository.
func (roots checkRoots) snapshotPrefix() (prefix, replacement string) {
	prefix = roots.fsRoot + string(filepath.Separator)
	if roots.repoRoot != "." {
		replacement = roots.repoRoot + string(filepath.Separator)
	}
	return prefix, replacement
}

const (
	hooksPreCommitChecksKey = "hooks.pre-commit-checks"
	hooksCommitMsgChecksKey = "hooks.commit-msg-checks"
)

var (
	defaultPreCommitChecks = []string{"links", "rules", "index", "plans", "generated", "core", "hooks"}
	defaultCommitMsgChecks = []string{"commit"}

	// checkLaunchOrder is both the order checks start in and the order their
	// status lines print in, so the two can't drift apart. Checks finish in
	// whatever order the scheduler picks; printing in this order is what
	// keeps the output stable run to run.
	checkLaunchOrder = []string{"links", "rules", "index", "plans", "generated", "commit", "core", "hooks"}
)

// preCommitChecks and commitMsgChecks each load their own manifest copy
// (mirroring runChecks/ResolveDocsRoot's existing style of reloading rather
// than threading a manifest through every call site) purely to look up an
// optional override of their baseline check list — hooks.pre-commit-checks /
// hooks.commit-msg-checks. A malformed cinch.yml is deliberately not an
// error here: it's surfaced properly by runChecks's own load via the
// "generated" check, and this lookup silently falls back to the hardcoded
// default on any error, same as an absent key.
//
// An explicit empty list (`pre-commit-checks: []`) is not the same as an
// absent key: absent means "use the default checks", `[]` means "run no
// built-in checks", so the hook returns 0 without running any. runChecks
// can't express that itself, since it treats an empty set as "run
// everything".
//
// preCommitChecks reads the override from roots.fsRoot, so in staged mode the
// cinch.yml being committed decides which checks gate that commit.
func preCommitChecks(roots checkRoots) int {
	m, _ := loadManifestOptional(roots.fsRoot)
	only := m.list(hooksPreCommitChecksKey)
	if !m.hasList(hooksPreCommitChecksKey) {
		only = defaultPreCommitChecks
	} else if len(only) == 0 {
		return 0
	}
	return runChecks(roots, "", false, only...)
}

func commitMsgChecks(root, messageFile string) int {
	m, _ := loadManifestOptional(root)
	only := m.list(hooksCommitMsgChecksKey)
	if !m.hasList(hooksCommitMsgChecksKey) {
		only = defaultCommitMsgChecks
	} else if len(only) == 0 {
		return 0
	}
	return runChecks(workingTreeRoots(root), messageFile, false, only...)
}

// changedFileSet resolves the set of unstaged working-tree file paths, keyed
// in the same root-joined coordinate space that every checker's
// finding.file already uses — including when root is an absolute test temp
// dir, since git itself always reports paths relative to the repo root
// regardless of how root was spelled when invoking it.
func changedFileSet(repoRoot string) (map[string]bool, error) {
	paths, err := unstagedPaths(repoRoot)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		set[filepath.Join(repoRoot, p)] = true
	}
	return set, nil
}

func filterFindingsToChanged(findings []finding, changed map[string]bool) []finding {
	var out []finding
	for _, f := range findings {
		if changed[f.file] {
			out = append(out, f)
		}
	}
	return out
}

// changedUnder reports whether any changed path sits under dir.
func changedUnder(changed map[string]bool, dir string) bool {
	if dir == "" {
		return false
	}
	prefix := dir + "/"
	for f := range changed {
		if strings.HasPrefix(f, prefix) {
			return true
		}
	}
	return false
}

// changedMarkdownUnder reports whether any changed .md file sits under dir,
// outside of the given excludeSubdirs (each relative to dir).
func changedMarkdownUnder(changed map[string]bool, dir string, excludeSubdirs ...string) bool {
	prefix := dir + "/"
	for f := range changed {
		if !strings.HasSuffix(f, ".md") || !strings.HasPrefix(f, prefix) {
			continue
		}
		excluded := false
		for _, sub := range excludeSubdirs {
			if strings.HasPrefix(f, filepath.Join(dir, sub)+"/") {
				excluded = true
				break
			}
		}
		if !excluded {
			return true
		}
	}
	return false
}

func manifestChanged(root string, m *manifest, changed map[string]bool) bool {
	if changed[filepath.Join(root, manifestPath)] {
		return true
	}
	return m != nil && m.extendedPath != "" && changed[filepath.Join(root, m.extendedPath)]
}

// generatedRelevant reports whether anything that can affect checkGenerated's
// verdict changed: the manifest itself (its edits can invalidate every
// destination file at once, e.g. a paths.hooks rename) or a file under one of
// the rendered destination directories.
func generatedRelevant(root, docsRoot string, m *manifest, changed map[string]bool) bool {
	if manifestChanged(root, m, changed) {
		return true
	}
	if changedUnder(changed, filepath.Join(docsRoot, workflowsSubdir)) {
		return true
	}
	return changedUnder(changed, filepath.Join(root, hooksPathValue(m)))
}

// plansRelevant reports whether a change can affect checkPlans: markdown under
// the plans folder, or the manifest, whose plans.lifecycle key may just have
// been turned on. The manifest finding is on cinch.yml itself, so scoped keeps
// it too.
func plansRelevant(root, docsRoot string, m *manifest, changed map[string]bool) bool {
	return manifestChanged(root, m, changed) ||
		changedMarkdownUnder(changed, filepath.Join(docsRoot, "plans"))
}

// runChecks reads every checked file under roots.fsRoot. changed is only
// meaningful for working-tree roots: unstaged paths say nothing about a
// snapshot of the index.
func runChecks(roots checkRoots, messageFile string, changed bool, only ...string) int {
	docsRoot, err := ResolveDocsRoot(roots.fsRoot)
	if err != nil {
		return output.Failf("check", "%s", roots.relabelText(err.Error()))
	}

	m, mErr := loadManifestOptional(roots.fsRoot)

	onlySet := make(map[string]bool, len(only))
	for _, n := range only {
		onlySet[n] = true
	}
	run := func(name string) bool { return len(only) == 0 || onlySet[name] }

	var changedSet map[string]bool
	if changed {
		changedSet, err = changedFileSet(roots.repoRoot)
		if err != nil {
			return output.Failf("check", "git diff failed: %s", err.Error())
		}
	}
	// relevant reports whether a check should run at all: always true unless
	// --changed is active, in which case it defers to the check's own
	// changed-scope predicate.
	relevant := func(inScope bool) bool { return !changed || inScope }
	// scoped filters a checker's findings down to changed files — only valid
	// for checks whose findings are always attributable to a single file that
	// itself would need to change to matter (links/index/rules); generated's
	// findings can be caused by an edit to a file other than the one being
	// reported on, so it is gated by generatedRelevant instead and never
	// filtered per-finding.
	scoped := func(fn func() checkResult) func() checkResult {
		return func() checkResult {
			r := fn()
			if changed {
				r.findings = filterFindingsToChanged(r.findings, changedSet)
			}
			return r
		}
	}

	type plannedCheck struct {
		enabled bool
		fn      func() checkResult
		// gated marks a check that --changed can switch off, which then
		// prints a skip line instead of vanishing from the run.
		gated bool
	}
	type namedResult struct {
		name   string
		result checkResult
	}

	planned := map[string]plannedCheck{
		"links": {relevant(changedMarkdownUnder(changedSet, docsRoot)),
			scoped(func() checkResult { return linksCheckResult(checkLinks(roots, docsRoot)) }), true},
		"rules": {relevant(len(changedSet) > 0),
			scoped(func() checkResult {
				if !rulesEnforced(m) {
					return checkResult{noOp: rulesEnforceKey + " is false — rule-marker enforcement disabled"}
				}
				return rulesCheckResult(checkRules(roots, docsRoot, markerScanOptionsFor(m)))
			}), true},
		"index": {relevant(changedMarkdownUnder(changedSet, docsRoot, "plans")),
			scoped(func() checkResult { return indexCheckResult(checkIndex(roots, docsRoot)) }), true},
		"plans": {relevant(plansRelevant(roots.fsRoot, docsRoot, m, changedSet)),
			scoped(func() checkResult { return checkPlans(roots, docsRoot, m) }), true},
		"generated": {relevant(generatedRelevant(roots.fsRoot, docsRoot, m, changedSet)),
			func() checkResult { return checkGenerated(roots, m, mErr) }, true},
		// Without a MSGFILE commit stays silent unless it was asked for by
		// name: nobody hand-invokes `cinch check somefile.txt` in ordinary use
		// (the commit-msg hook goes through commitMsgChecks instead), so "no
		// commit message file given" is noise on every plain `cinch check`. An
		// explicit --only commit that printed nothing would read as a pass.
		"commit": {messageFile != "" || onlySet["commit"], func() checkResult { return checkCommit(roots.repoRoot, messageFile, m) }, false},
		"core":   {true, func() checkResult { return checkPin(Version, m) }, false},
		"hooks":  {true, func() checkResult { return checkHooks(roots.repoRoot, m, mErr) }, false},
	}

	results := make(chan namedResult, len(checkLaunchOrder))
	launched := 0
	finished := make(map[string]checkResult, len(checkLaunchOrder))
	for _, name := range checkLaunchOrder {
		check := planned[name]
		if !run(name) {
			continue
		}
		if !check.enabled {
			if check.gated {
				finished[name] = checkResult{noOp: "nothing relevant changed"}
			}
			continue
		}
		launched++
		go func() {
			results <- namedResult{name: name, result: check.fn()}
		}()
	}

	for i := 0; i < launched; i++ {
		r := <-results
		finished[r.name] = r.result
	}

	var findings []finding
	for _, name := range checkLaunchOrder {
		result, ok := finished[name]
		if !ok {
			continue
		}
		for _, f := range result.findings {
			findings = append(findings, roots.relabel(f))
		}
		output.CheckStatus(name, len(result.findings), result.noOp, result.detail)
	}

	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.check != b.check {
			return slices.Index(checkLaunchOrder, a.check) < slices.Index(checkLaunchOrder, b.check)
		}
		if a.file != b.file {
			return a.file < b.file
		}
		return a.line < b.line
	})

	for _, f := range findings {
		fmt.Printf("%s %s %s:%d: %s\n", f.check, output.Level(f.level), f.file, f.line, f.message)
	}

	if len(findings) > 0 {
		return 1
	}
	return 0
}
