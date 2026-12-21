package engine

import (
	"fmt"
	"iter"
	"maps"
	"strings"
)

// FactGroup is a named set of facts used by Facter's block/cache group CLI.
type FactGroup struct {
	Name  string
	Facts []string
}

// BuiltinFactGroups returns the static fact group catalog for the Go port.
// Each group keeps only its structured root fact; the legacy flat aliases
// (memoryfree, hostname, operatingsystem, processorcount, …) were removed by
// ADR-0007 and never resolve, so listing them was a no-op. Disabling a group
// name still drops the whole subtree through the structured root.
func BuiltinFactGroups() []FactGroup {
	return cloneFactGroups(builtinFactGroupsFromDescriptors())
}

// MergeFactGroups returns defaults with configured groups replacing same-name defaults.
func MergeFactGroups(defaults, configured []FactGroup) []FactGroup {
	if len(configured) == 0 {
		return defaults
	}
	merged := append([]FactGroup(nil), defaults...)
	indexes := make(map[string]int, len(merged))
	for i, group := range merged {
		indexes[strings.ToLower(group.Name)] = i
	}
	for _, group := range configured {
		key := strings.ToLower(group.Name)
		if index, ok := indexes[key]; ok {
			merged[index] = group
			continue
		}
		indexes[key] = len(merged)
		merged = append(merged, group)
	}
	return merged
}

// FactGroupName returns the name of the group containing fact.
func FactGroupName(groups []FactGroup, fact string) (string, bool) {
	for _, group := range groups {
		for _, groupFact := range group.Facts {
			if groupFact == fact || strings.HasPrefix(fact, groupFact+".") {
				return group.Name, true
			}
		}
	}
	return "", false
}

// FormatFactGroups renders groups in the same YAML-like shape as Ruby Facter.
func FormatFactGroups(groups []FactGroup) string {
	var b strings.Builder
	for _, group := range groups {
		b.WriteString(group.Name)
		b.WriteByte('\n')
		for _, fact := range group.Facts {
			b.WriteString("- ")
			b.WriteString(fact)
			b.WriteByte('\n')
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// DisabledFactsWithGroups expands the disabled set into concrete fact
// names using the built-in group catalog plus any configured groups.
func DisabledFactsWithGroups(entries []string, configured []FactGroup) map[string]bool {
	disabled := make(map[string]bool)
	groups := MergeFactGroups(BuiltinFactGroups(), configured)
	for _, entry := range entries {
		entry = strings.ToLower(entry)
		matchedGroup := false
		for _, group := range groups {
			if !strings.EqualFold(group.Name, entry) {
				continue
			}
			matchedGroup = true
			for _, fact := range group.Facts {
				disabled[strings.ToLower(fact)] = true
			}
		}
		if !matchedGroup {
			disabled[entry] = true
		}
	}
	return disabled
}

// DisabledUnion is the disabled-fact set both the version fast path and
// discovery planning derive from: the config disable/blocklist list, the
// --disable extraDisabled entries, and the FACTS_DISABLE control from environ,
// each expanded through the config's fact groups. Deriving both callers from
// this one function is what guarantees the fast path takes effect exactly when a
// full discovery would omit the queried fact. Pass a nil environ to exclude the
// environment source (the library default when SystemDefaults is off).
func DisabledUnion(config Config, extraDisabled []string, environ []string) map[string]bool {
	entries := append([]string(nil), config.Disabled...)
	entries = append(entries, extraDisabled...)
	entries = append(entries, environmentDisabledFacts(environ)...)
	return DisabledFactsWithGroups(entries, config.FactGroups)
}

func factHierarchyCovers(ancestor, name string) bool {
	return ancestor == name || strings.HasPrefix(name, ancestor+".")
}

func factHierarchyMatch[T any](name string, lookup func(string) (T, bool)) (string, T, bool) {
	for {
		if value, ok := lookup(name); ok {
			return name, value, true
		}
		cut := strings.LastIndex(name, ".")
		if cut < 0 {
			var zero T
			return "", zero, false
		}
		name = name[:cut]
	}
}

// FilterDisabledFacts removes disabled facts and prunes their disabled children.
func FilterDisabledFacts(facts []ResolvedFact, disabled map[string]bool) []ResolvedFact {
	if len(disabled) == 0 {
		return facts
	}
	filtered := make([]ResolvedFact, 0, len(facts))
	for _, fact := range facts {
		name := strings.ToLower(fact.Name)
		if factDisabled(name, disabled) {
			continue
		}
		fact.Value = pruneDisabledDescendants(name, fact.Value, disabled)
		filtered = append(filtered, fact)
	}
	return filtered
}

func factDisabled(name string, disabled map[string]bool) bool {
	_, _, blocked := factHierarchyMatch(name, func(name string) (bool, bool) {
		return true, disabled[name]
	})
	return blocked
}

// Only the assembled tree distinguishes flat dotted roots from merged facts.
func pruneLiteralRoots(tree map[string]any, disabled map[string]bool) {
	for path, blocked := range disabled {
		if !blocked || !strings.Contains(path, `\.`) {
			continue
		}
		root, tail, nested := cutFactPath(path)
		if !strings.Contains(root, ".") {
			continue
		}
		for key, value := range tree {
			if !strings.EqualFold(root, key) {
				continue
			}
			if !nested {
				delete(tree, key)
				continue
			}
			if child, changed := pruneDottedValue(value, splitFactPath(tail)); changed {
				tree[key] = child
			}
		}
	}
}

func pruneDisabledDescendants(name string, value any, disabled map[string]bool) any {
	for disabledName := range disabled {
		if disabledName == name || !factHierarchyCovers(name, disabledName) {
			continue
		}
		value, _ = pruneDottedValue(value, splitFactPath(strings.TrimPrefix(disabledName, name+".")))
	}
	return value
}

func pruneDottedValue(value any, parts []string) (any, bool) {
	if len(parts) == 0 {
		return value, false
	}
	switch v := value.(type) {
	case map[string]any:
		return pruneFactMap(v, maps.All(v), parts, true)
	case map[any]any:
		return pruneFactMap(v, maps.All(v), parts, false)
	}
	if row, ok := interfaceKeyedFactMap(value); ok {
		entries := func(yield func(any, any) bool) {
			for key, child := range row.Seq2() {
				if !yield(key.Interface(), child.Interface()) {
					return
				}
			}
		}
		return pruneFactMap(value, entries, parts, false)
	}
	if row, ok := stringKeyedFactMap(value); ok {
		// A masked descendant may have a different type than the original element.
		entries := func(yield func(string, any) bool) {
			for key, child := range row.Seq2() {
				if !yield(key.String(), child.Interface()) {
					return
				}
			}
		}
		return pruneFactMap(value, entries, parts, true)
	}
	sequence, index, ok := indexedFactSequence(value, parts[0])
	if !ok {
		return value, false
	}
	var replacement any
	if len(parts) > 1 {
		replacement, ok = pruneDottedValue(sequence.Index(index).Interface(), parts[1:])
		if !ok {
			return value, false
		}
	}
	masked := make([]any, sequence.Len())
	for i := range masked {
		masked[i] = sequence.Index(i).Interface()
	}
	masked[index] = replacement
	return masked, true
}

func pruneFactMap[K comparable](value any, entries iter.Seq2[K, any], parts []string, omitEmptyMaps bool) (any, bool) {
	var copied map[K]any
	for key, child := range entries {
		if !strings.EqualFold(fmt.Sprint(key), parts[0]) {
			continue
		}
		remove := len(parts) == 1
		if !remove {
			pruned, changed := pruneDottedValue(child, parts[1:])
			if !changed {
				continue
			}
			child = pruned
			if nested, ok := child.(map[string]any); ok && omitEmptyMaps {
				remove = len(nested) == 0
			}
		}
		if copied == nil {
			copied = maps.Collect(entries)
		}
		if remove {
			delete(copied, key)
		} else {
			copied[key] = child
		}
	}
	if copied == nil {
		return value, false
	}
	return copied, true
}
