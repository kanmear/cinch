package cinch

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"cinch/internal/gitutil"
	"cinch/internal/mdscan"
	"cinch/internal/output"
)

// owesBase is what a change is compared against (CINCH-023).
type owesBase struct {
	name      string // the protected branch, HEAD, or the --base ref as given
	commit    string // full hash; "" for the empty tree, when HEAD is unborn
	mergeBase bool   // commit is the merge-base of HEAD and the branch name names
}

// resolveOwesBase picks the base of a change (CINCH-023). The change is the
// branch against the trunk, so a rule edited in one commit and its test in the
// next count as one change. During a squash onto the trunk HEAD is the trunk,
// which makes the base HEAD and the change the whole branch.
func resolveOwesBase(repoRoot string, m *manifest, override string) (owesBase, error) {
	if override != "" {
		commit, err := resolveCommit(repoRoot, override)
		if err != nil {
			return owesBase{}, fmt.Errorf("--base %s: not a commit", override)
		}
		return owesBase{name: override, commit: commit}, nil
	}
	head, err := resolveCommit(repoRoot, "HEAD")
	if err != nil {
		return owesBase{name: "HEAD"}, nil
	}
	headBase := owesBase{name: "HEAD", commit: head}
	protected := m.list("commit.protect")
	if len(protected) == 0 {
		return headBase, nil
	}
	trunk := protected[0]
	if _, err := resolveCommit(repoRoot, "refs/heads/"+trunk); err != nil {
		return headBase, nil
	}
	if branch, err := gitutil.Output(repoRoot, "symbolic-ref", "--short", "-q", "HEAD"); err == nil && strings.TrimSpace(string(branch)) == trunk {
		return headBase, nil
	}
	out, err := gitutil.Output(repoRoot, "merge-base", "HEAD", "refs/heads/"+trunk)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return owesBase{name: trunk, commit: strings.TrimSpace(string(out)), mergeBase: true}, nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
		// No shared history.
		return headBase, nil
	default:
		return owesBase{}, fmt.Errorf("git merge-base HEAD %s failed: %w", trunk, err)
	}
}

func resolveCommit(repoRoot, revision string) (string, error) {
	out, err := gitutil.Output(repoRoot, "rev-parse", "--verify", "-q", revision+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// owesChangedFiles lists the files whose staged content differs from the
// base, sorted. Renames are not detected, so a moved file lists both its old
// and its new path: a marker that left the old one is part of the change.
func owesChangedFiles(repoRoot string, base owesBase) ([]string, error) {
	args := []string{"diff", "--cached", "--name-only", "--no-renames"}
	if base.commit != "" {
		// With no commit on an unborn HEAD, git diff --cached compares with
		// the empty tree.
		args = append(args, base.commit)
	}
	args = append(args, "--")
	files, err := gitutil.OutputPaths(repoRoot, args...)
	if err != nil {
		return nil, fmt.Errorf("git diff --cached failed: %w", err)
	}
	sort.Strings(files)
	return files, nil
}

// owesRule is a rule an owed line or a note names. For an owed rule, files
// are those holding its marker, none of which differ; for a note, the ones
// that differ.
type owesRule struct {
	id           string
	isNew        bool
	files        []string
	ignoreReason string
}

// owesLostMarker is a rule that kept its item while a file that differs
// holds fewer of its markers than at the base.
type owesLostMarker struct {
	id     string
	files  []string
	remain int // its markers in the staged content
}

// owesNotes are what a change touched without owing anything, in the order
// they print.
type owesNotes struct {
	withTest   []owesRule       // text changed, or new, together with a file holding its marker
	newIgnored []owesRule       // new, with an ignore and no marker
	lostMarker []owesLostMarker // kept its item, lost a marker
	ownsDocs   []string         // rule docs whose owns: covers a file that differs, when no marker file does
	untouched  []string         // rules whose markers sit in files that differ and whose text did not change
}

// owesReport is what one change obliges (CINCH-024). Paths are repo-relative.
type owesReport struct {
	base  owesBase
	files []string
	owed  []owesRule
	notes owesNotes
}

var ruleNumberRe = regexp.MustCompile(`^\s*\d+\.\s+`)

// owesText is a rule item's text as owes compares it: whitespace collapsed
// (parseRuleItems already does that), without the list number, which moves
// when an item is inserted above, and without a cinch:ignore comment, which
// is about the rule's test and not its meaning.
func owesText(text string) string {
	text = ignoreRe.ReplaceAllString(text, " ")
	text = ruleNumberRe.ReplaceAllString(text, "")
	return strings.Join(strings.Fields(text), " ")
}

// buildOwes works out what a change obliges. roots.fsRoot holds the staged
// content (an index snapshot from the hook), docsRoot sits under it, and
// files are the paths that differ between base and that content
// (owesChangedFiles). The base side is read with git from roots.repoRoot.
func buildOwes(roots checkRoots, docsRoot string, base owesBase, files, exclude []string) (owesReport, error) {
	report := owesReport{base: base, files: files}
	changed := map[string]bool{}
	for _, f := range files {
		changed[f] = true
	}
	rel := func(path string) string { return filepath.ToSlash(mdscan.RelTo(roots.fsRoot, path)) }
	docsRel := rel(docsRoot)

	// The staged rules, first item per ID: a duplicate is the rules check's to report.
	items, err := scanRuleDocs(roots, docsRoot)
	if err != nil {
		return owesReport{}, err
	}
	now := map[string]ruleItem{}
	var ids []string
	for _, item := range items {
		item.file = rel(item.file)
		if _, ok := now[item.id]; !ok {
			now[item.id] = item
			ids = append(ids, item.id)
		}
	}
	sort.Strings(ids)

	// The rules at the base: the rule docs that differ are read there; every
	// other doc is the same in both.
	then := map[string]string{}
	if base.commit != "" {
		for _, f := range files {
			if !strings.HasSuffix(f, ".md") || !ownsMatches(f, []string{docsRel}) {
				continue
			}
			content, ok := gitutil.Show(roots.repoRoot, base.commit+":"+f)
			if !ok {
				continue // new in the change
			}
			for _, item := range parseRuleItems(f, content) {
				if _, seen := then[item.id]; !seen {
					then[item.id] = owesText(item.text)
				}
			}
		}
	}
	for _, id := range ids {
		if item := now[id]; !changed[item.file] {
			if _, seen := then[id]; !seen {
				then[id] = owesText(item.text)
			}
		}
	}

	rawMarkers, _, err := scanRuleMarkers(roots, docsRoot, markerScanOptions{exclude: exclude})
	if err != nil {
		return owesReport{}, err
	}
	markers := map[string][]markerLoc{} // the staged markers, by rule
	for id, locs := range rawMarkers {
		for _, loc := range locs {
			markers[id] = append(markers[id], markerLoc{file: rel(loc.file), line: loc.line})
		}
	}
	baseMarkers, err := owesBaseMarkers(roots.repoRoot, base, files, docsRel, exclude)
	if err != nil {
		return owesReport{}, err
	}

	// Whether any file holding a marker, here or at the base, differs.
	anyMarkerFileChanged := len(baseMarkers) > 0
	for _, locs := range markers {
		for _, loc := range locs {
			if changed[loc.file] {
				anyMarkerFileChanged = true
			}
		}
	}
	for _, id := range ids {
		item := now[id]
		old, existed := then[id]
		staged := map[string]bool{} // files holding its marker
		differ := map[string]bool{} // files that differ and hold its marker, here or at the base
		stagedDiffer := false
		for _, loc := range markers[id] {
			staged[loc.file] = true
			if changed[loc.file] {
				differ[loc.file] = true
				stagedDiffer = true
			}
		}
		for f := range baseMarkers[id] {
			differ[f] = true
		}

		if existed && old == owesText(item.text) {
			if stagedDiffer {
				report.notes.untouched = append(report.notes.untouched, id)
			}
			continue
		}
		rule := owesRule{id: id, isNew: !existed}
		switch {
		case len(differ) > 0:
			rule.files = sortedKeys(differ)
			report.notes.withTest = append(report.notes.withTest, rule)
		case len(staged) > 0:
			rule.files = sortedKeys(staged)
			report.owed = append(report.owed, rule)
		case rule.isNew && item.hasIgnore:
			rule.ignoreReason = item.ignoreReason
			report.notes.newIgnored = append(report.notes.newIgnored, rule)
		}
	}

	lostIDs := make([]string, 0, len(baseMarkers))
	for id := range baseMarkers {
		lostIDs = append(lostIDs, id)
	}
	sort.Strings(lostIDs)
	for _, id := range lostIDs {
		if _, kept := now[id]; !kept {
			continue
		}
		stagedCount := map[string]int{}
		for _, loc := range markers[id] {
			stagedCount[loc.file]++
		}
		var lost []string
		for f, count := range baseMarkers[id] {
			if stagedCount[f] < count {
				lost = append(lost, f)
			}
		}
		if len(lost) > 0 {
			sort.Strings(lost)
			report.notes.lostMarker = append(report.notes.lostMarker, owesLostMarker{id: id, files: lost, remain: len(markers[id])})
		}
	}

	if !anyMarkerFileChanged {
		docs, err := scanDocFrontmatter(roots, docsRoot)
		if err != nil {
			return owesReport{}, err
		}
		ruleDocs := map[string]bool{}
		for _, id := range ids {
			ruleDocs[now[id].file] = true
		}
		for _, doc := range docs {
			doc.File = rel(doc.File)
			if !ruleDocs[doc.File] {
				continue
			}
			for _, f := range files {
				if ownsMatches(f, doc.Owns) {
					report.notes.ownsDocs = append(report.notes.ownsDocs, doc.File)
					break
				}
			}
		}
		sort.Strings(report.notes.ownsDocs)
	}
	return report, nil
}

// owesBaseMarkers counts, per rule and file, the markers that the files
// that differ held at the base, among the files the marker scan reads (not
// under the docs root, not excluded). One git grep finds the files at the
// base that can hold a marker at all.
func owesBaseMarkers(repoRoot string, base owesBase, files []string, docsRel string, exclude []string) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	if base.commit == "" {
		return out, nil
	}
	candidates := map[string]bool{}
	for _, f := range files {
		if !ownsMatches(f, []string{docsRel}) && !excludedPath(f, exclude) {
			candidates[f] = true
		}
	}
	if len(candidates) == 0 {
		return out, nil
	}
	listing, err := gitutil.Output(repoRoot, "grep", "-z", "-l", "-I", "-F", "--full-name", "-e", string(markerNeedle), base.commit)
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return out, nil // nothing at the base holds a marker
	}
	if err != nil {
		return nil, fmt.Errorf("git grep %s failed: %w", base.commit, err)
	}
	for _, entry := range bytes.Split(listing, []byte{0}) {
		f := strings.TrimPrefix(string(entry), base.commit+":")
		if !candidates[f] {
			continue
		}
		content, ok := gitutil.Show(repoRoot, base.commit+":"+f)
		if !ok {
			return nil, fmt.Errorf("git show %s:%s failed", base.commit, f)
		}
		found, err := scanMarkers(bytes.NewReader(content), f, strings.HasSuffix(f, ".md"))
		if err != nil {
			return nil, err
		}
		for id, locs := range found {
			if out[id] == nil {
				out[id] = map[string]int{}
			}
			out[id][f] += len(locs)
		}
	}
	return out, nil
}

// owesHeader names the base and how many files differ.
func owesHeader(r owesReport) string {
	against := "the empty tree"
	if r.base.commit != "" {
		short := r.base.commit
		if len(short) > 7 {
			short = short[:7]
		}
		if r.base.mergeBase {
			against = fmt.Sprintf("%s (merge-base %s)", r.base.name, short)
		} else {
			against = fmt.Sprintf("%s (%s)", r.base.name, short)
		}
	}
	differ := fmt.Sprintf("%d files differ", len(r.files))
	if len(r.files) == 1 {
		differ = "1 file differs"
	}
	return fmt.Sprintf("cinch owes: against %s, %s", against, differ)
}

// owesLines are the block's lines after the header: owed lines, then notes
// in the order owesNotes lists them. capped shortens the list of rules
// whose text did not change, as the impact advisory's marker lines were.
func owesLines(r owesReport, capped bool) []string {
	var lines []string
	add := func(kind, format string, args ...any) {
		lines = append(lines, fmt.Sprintf("  %s  %s", kind, fmt.Sprintf(format, args...)))
	}
	for _, rule := range r.owed {
		files := strings.Join(rule.files, ", ")
		switch {
		case !rule.isNew:
			add("owed", "%s changed its text; no file holding its marker differs (%s)", rule.id, files)
		case len(rule.files) == 1:
			add("owed", "%s is new; its marker is in a file that does not differ (%s)", rule.id, files)
		default:
			add("owed", "%s is new; its markers are in files that do not differ (%s)", rule.id, files)
		}
	}
	n := r.notes
	for _, rule := range n.withTest {
		if rule.isNew {
			add("note", "%s is new, with its test (%s)", rule.id, strings.Join(rule.files, ", "))
		} else {
			add("note", "%s changed with its test (%s)", rule.id, strings.Join(rule.files, ", "))
		}
	}
	for _, rule := range n.newIgnored {
		add("note", "%s is new and has no test (ignored: %s)", rule.id, rule.ignoreReason)
	}
	for _, lost := range n.lostMarker {
		remain := fmt.Sprintf("%d remain", lost.remain)
		switch lost.remain {
		case 0:
			remain = "none remain"
		case 1:
			remain = "1 remains"
		}
		add("note", "%s lost a marker (%s); %s", lost.id, strings.Join(lost.files, ", "), remain)
	}
	for _, doc := range n.ownsDocs {
		add("note", "files under %s's owns: differ and no file holding a marker does", doc)
	}
	if len(n.untouched) > 0 {
		rules := fmt.Sprintf("%d rules", len(n.untouched))
		if len(n.untouched) == 1 {
			rules = "1 rule"
		}
		list, _ := capList(n.untouched, capped)
		add("note", "files that differ hold %s whose text did not change: %s", rules, list)
	}
	return lines
}

// printOwes prints the block to stderr (CINCH-025: advisory, it never
// decides an exit code). A change that owes nothing and has no notes prints
// nothing. capped is the hook's, which prints on every commit.
func printOwes(r owesReport, capped bool) {
	lines := owesLines(r, capped)
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, owesHeader(r))
	for _, line := range lines {
		fmt.Fprintln(os.Stderr, line)
	}
}

// hookOwes prints the owes block for the pre-commit hook, on the snapshot the
// checks already read, capped. It is advisory (CINCH-025): every error is
// swallowed and nothing it does reaches the hook's exit code. Printing a
// failure-styled message from a path that still exits 0 would be misleading,
// and the block is a bonus nobody asked for on this path; `cinch owes` is
// where a scan error surfaces.
func hookOwes(repoRoot string, roots checkRoots, m *manifest) {
	if roots.fsRoot != repoRoot {
		if staged, err := loadManifestOptional(roots.fsRoot); err == nil {
			m = staged
		}
	}
	if !rulesEnforced(m) {
		return
	}
	base, err := resolveOwesBase(repoRoot, m, "")
	if err != nil {
		return
	}
	files, err := owesChangedFiles(repoRoot, base)
	if err != nil {
		return
	}
	docsRoot, err := ResolveDocsRoot(roots.fsRoot)
	if err != nil {
		return
	}
	report, err := buildOwes(roots, docsRoot, base, files, m.list(pathsExcludeKey))
	if err != nil {
		return
	}
	printOwes(report, true)
}

// CmdOwes is `cinch owes [--base REF]`: what the staged change obliges,
// read from an index snapshot so unstaged edits are not part of it. It
// exits 0 whatever it prints, and nonzero only when the scan fails
// (CINCH-025).
func CmdOwes(repoRoot, baseRef string) int {
	m, err := loadManifestOptional(repoRoot)
	if err != nil {
		return output.Fail("owes", err)
	}
	if !rulesEnforced(m) {
		return 0
	}
	base, err := resolveOwesBase(repoRoot, m, baseRef)
	if err != nil {
		return output.Fail("owes", err)
	}
	files, err := owesChangedFiles(repoRoot, base)
	if err != nil {
		return output.Fail("owes", err)
	}
	roots, cleanup, err := stagedSnapshot(repoRoot)
	defer cleanup()
	if err != nil {
		return output.Fail("owes", err)
	}
	docsRoot, err := ResolveDocsRoot(roots.fsRoot)
	if err != nil {
		return output.Fail("owes", err)
	}
	report, err := buildOwes(roots, docsRoot, base, files, m.list(pathsExcludeKey))
	if err != nil {
		return output.Fail("owes", err)
	}
	printOwes(report, false)
	return 0
}
