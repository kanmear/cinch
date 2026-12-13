package cinch

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	manifestPath = "cinch.yml"
	extendsKey   = "extends"
)

type manifest struct {
	vars         map[string]string
	lists        map[string][]string
	order        []string
	extendedPath string
}

func loadManifest(repoRoot string) (*manifest, error) {
	path := filepath.Join(repoRoot, manifestPath)
	m, err := parseManifestFile(path)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("%s: not found (run 'cinch init')", path)
	}
	if err != nil {
		return nil, err
	}
	return finalizeManifest(repoRoot, path, m)
}

func loadManifestOptional(repoRoot string) (*manifest, error) {
	path := filepath.Join(repoRoot, manifestPath)
	m, err := parseManifestFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return finalizeManifest(repoRoot, path, m)
}

func finalizeManifest(repoRoot, manifestFile string, m *manifest) (*manifest, error) {
	extendedPath, ok, err := manifestExtendsPath(m, manifestFile)
	if err != nil {
		return nil, err
	}
	if ok {
		baseFile := filepath.Join(repoRoot, extendedPath)
		base, err := parseManifestFile(baseFile)
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%s: %s: %s: not found", manifestFile, extendsKey, baseFile)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", manifestFile, extendsKey, err)
		}
		if hasExtendsKey(base) {
			return nil, fmt.Errorf("%s: %s is not allowed in an extended manifest (one level only)", baseFile, extendsKey)
		}
		if err := base.validate(baseFile); err != nil {
			return nil, err
		}
		m = mergeManifest(base, m)
		m.extendedPath = extendedPath
	}
	return m, m.validate(manifestFile)
}

func hasExtendsKey(m *manifest) bool {
	if m == nil {
		return false
	}
	if _, ok := m.vars[extendsKey]; ok {
		return true
	}
	if m.hasList(extendsKey) {
		return true
	}
	prefix := extendsKey + "."
	for _, key := range m.order {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func manifestExtendsPath(m *manifest, manifestFile string) (string, bool, error) {
	if m == nil {
		return "", false, nil
	}
	if m.hasList(extendsKey) {
		return "", false, fmt.Errorf("%s: %s must be a single relative file path", manifestFile, extendsKey)
	}
	prefix := extendsKey + "."
	for _, key := range m.order {
		if strings.HasPrefix(key, prefix) {
			return "", false, fmt.Errorf("%s: %s must be a single relative file path", manifestFile, extendsKey)
		}
	}
	value, present := m.vars[extendsKey]
	if !present {
		return "", false, nil
	}
	// filepath.IsLocal allows "https://..." on POSIX because ":" is a valid path
	// character there, so reject URLs explicitly alongside non-local paths.
	if value == "" || strings.Contains(value, "://") || !filepath.IsLocal(value) {
		return "", false, fmt.Errorf("%s: %s: %q must be a relative path inside the repository", manifestFile, extendsKey, value)
	}
	return filepath.Clean(value), true, nil
}

func mergeManifest(base, overlay *manifest) *manifest {
	merged := &manifest{
		vars:  make(map[string]string, len(base.vars)+len(overlay.vars)),
		lists: make(map[string][]string, len(base.lists)+len(overlay.lists)),
		order: make([]string, 0, len(base.order)+len(overlay.order)),
	}
	seen := make(map[string]bool, len(base.order)+len(overlay.order))

	for _, key := range base.order {
		if v, ok := base.vars[key]; ok {
			merged.vars[key] = v
		}
		if items, ok := base.lists[key]; ok {
			copied := make([]string, len(items))
			copy(copied, items)
			merged.lists[key] = copied
		}
		merged.order = append(merged.order, key)
		seen[key] = true
	}

	for _, key := range overlay.order {
		if key == extendsKey {
			continue
		}
		// An empty scalar (a bare `commit:`) is absent: the base keeps that key
		// and everything under it. An explicit empty list (`[]`) still replaces.
		if v, ok := overlay.vars[key]; ok && v == "" {
			continue
		}
		// A scalar or list in overlay replaces any base mapping under that key.
		prefix := key + "."
		for existing := range merged.vars {
			if strings.HasPrefix(existing, prefix) {
				delete(merged.vars, existing)
			}
		}
		for existing := range merged.lists {
			if strings.HasPrefix(existing, prefix) {
				delete(merged.lists, existing)
			}
		}
		// A nested overlay key replaces any base scalar or list at an ancestor key.
		for index := strings.IndexByte(key, '.'); index >= 0; {
			ancestor := key[:index]
			delete(merged.vars, ancestor)
			delete(merged.lists, ancestor)
			next := strings.IndexByte(key[index+1:], '.')
			if next < 0 {
				break
			}
			index += 1 + next
		}

		if v, ok := overlay.vars[key]; ok {
			delete(merged.lists, key)
			merged.vars[key] = v
		} else if items, ok := overlay.lists[key]; ok {
			delete(merged.vars, key)
			copied := make([]string, len(items))
			copy(copied, items)
			merged.lists[key] = copied
		}
		if !seen[key] {
			merged.order = append(merged.order, key)
			seen[key] = true
		}
	}

	kept := merged.order[:0]
	for _, key := range merged.order {
		_, inVars := merged.vars[key]
		_, inLists := merged.lists[key]
		if inVars || inLists {
			kept = append(kept, key)
		}
	}
	merged.order = kept

	return merged
}

func ManifestExists(repoRoot string) bool {
	_, err := os.Stat(filepath.Join(repoRoot, manifestPath))
	return err == nil
}

// manifestVar returns the value of key in m, or defaultValue if unset or empty.
func manifestVar(m *manifest, key, defaultValue string) string {
	if m != nil {
		if v, ok := m.vars[key]; ok && v != "" {
			return v
		}
	}
	return defaultValue
}

// manifestSetting returns the non-empty value of key from m. ok is false
// when m is nil or the key is unset.
func manifestSetting(m *manifest, key string) (value string, ok bool) {
	if m == nil {
		return "", false
	}
	v, present := m.vars[key]
	if !present || v == "" {
		return "", false
	}
	return v, true
}

var repoLocalPathKeys = []string{pathsDocsKey, pathsHooksKey}

func (m *manifest) validate(manifestFile string) error {
	if m == nil {
		return nil
	}
	for _, key := range repoLocalPathKeys {
		value, ok := m.vars[key]
		if !ok || value == "" {
			continue
		}
		if !filepath.IsLocal(value) {
			return fmt.Errorf("%s: %s: %q must be inside the repository", manifestFile, key, value)
		}
	}
	// rules.enforce is a switch: anything but true or false (or empty) would
	// otherwise leave enforcement on without a word.
	if value := m.vars[rulesEnforceKey]; value != "" && !strings.EqualFold(value, "true") && !strings.EqualFold(value, "false") {
		return fmt.Errorf("%s: %s: %q must be true or false", manifestFile, rulesEnforceKey, value)
	}
	// rules.roots is a read-only scan target, not a write destination like
	// paths.docs/paths.hooks above — a sibling-relative ".." entry is the
	// whole point (a docs repo scanning code that lives in a sibling repo),
	// so it's exempt from repoLocalPathKeys' IsLocal gate. It still must not
	// be absolute: an absolute path bakes one contributor's filesystem
	// layout into a file every clone shares.
	for _, value := range m.lists[rulesRootsKey] {
		if filepath.IsAbs(value) {
			return fmt.Errorf("%s: %s: %q must not be absolute", manifestFile, rulesRootsKey, value)
		}
	}
	// paths.exclude entries are matched against repo-relative paths, so one
	// that is absolute or climbs out with ".." could never match anything.
	for _, value := range m.lists[pathsExcludeKey] {
		if filepath.IsAbs(value) {
			return fmt.Errorf("%s: %s: %q must not be absolute", manifestFile, pathsExcludeKey, value)
		}
		if !filepath.IsLocal(strings.TrimSuffix(value, "/")) {
			return fmt.Errorf("%s: %s: %q must be inside the repository", manifestFile, pathsExcludeKey, value)
		}
		if _, err := path.Match(value, ""); err != nil {
			return fmt.Errorf("%s: %s: %q is not a valid pattern: %v", manifestFile, pathsExcludeKey, value, err)
		}
	}
	return nil
}

func parseManifestFile(path string) (*manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseManifestBytes(data, path)
}

func parseManifestBytes(data []byte, label string) (*manifest, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}

	vars := map[string]string{}
	lists := map[string][]string{}
	var order []string
	if len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s: top-level document must be a mapping", label)
		}
		if err := flattenMapping(label, root, "", vars, lists, &order); err != nil {
			return nil, err
		}
	}

	return &manifest{vars: vars, lists: lists, order: order}, nil
}

func flattenMapping(path string, node *yaml.Node, prefix string, vars map[string]string, lists map[string][]string, order *[]string) error {
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode, valNode := node.Content[i], node.Content[i+1]
		key := prefix + keyNode.Value
		switch valNode.Kind {
		case yaml.MappingNode:
			if err := flattenMapping(path, valNode, key+".", vars, lists, order); err != nil {
				return err
			}
		case yaml.SequenceNode:
			items, err := flattenSequence(path, key, valNode)
			if err != nil {
				return err
			}
			if _, seen := lists[key]; !seen {
				*order = append(*order, key)
			}
			lists[key] = items
		case yaml.ScalarNode:
			setVar(vars, order, key, valNode.Value)
		default:
			return fmt.Errorf("%s:%d: %s: unsupported YAML node", path, valNode.Line, key)
		}
	}
	return nil
}

func flattenSequence(path, key string, node *yaml.Node) ([]string, error) {
	items := make([]string, 0, len(node.Content))
	for _, item := range node.Content {
		if item.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("%s:%d: %s: only scalar list items are supported", path, item.Line, key)
		}
		items = append(items, item.Value)
	}
	return items, nil
}

func setVar(vars map[string]string, order *[]string, key, value string) {
	if _, seen := vars[key]; !seen {
		*order = append(*order, key)
	}
	vars[key] = value
}

func (m *manifest) list(key string) []string {
	if m == nil {
		return nil
	}
	items, ok := m.lists[key]
	if !ok {
		return nil
	}
	out := make([]string, len(items))
	copy(out, items)
	return out
}

// hasList reports whether key was written as a list at all, including an
// explicit empty one (`key: []`), which list() can't distinguish from an
// absent key.
func (m *manifest) hasList(key string) bool {
	if m == nil {
		return false
	}
	_, ok := m.lists[key]
	return ok
}

func (m *manifest) names(prefix string) []string {
	if m == nil {
		return nil
	}
	want := prefix + "."
	seen := map[string]bool{}
	var out []string
	for _, key := range m.order {
		if !strings.HasPrefix(key, want) {
			continue
		}
		rest := key[len(want):]
		name, _, _ := strings.Cut(rest, ".")
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}
