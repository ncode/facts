package engine

import (
	"fmt"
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

func pruneDisabledDescendants(name string, value any, disabled map[string]bool) any {
	var pruned any
	for disabledName := range disabled {
		if disabledName == name || !factHierarchyCovers(name, disabledName) {
			continue
		}
		if pruned == nil {
			pruned = deepCopyValue(value)
		}
		pruned = pruneDottedValue(pruned, strings.Split(strings.TrimPrefix(disabledName, name+"."), "."))
	}
	if pruned == nil {
		return value
	}
	return pruned
}

func pruneDottedValue(value any, parts []string) any {
	if len(parts) == 0 {
		return value
	}
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if !strings.EqualFold(key, parts[0]) {
				continue
			}
			if len(parts) == 1 {
				delete(v, key)
				continue
			}
			child = pruneDottedValue(child, parts[1:])
			if childMap, ok := child.(map[string]any); ok && len(childMap) == 0 {
				delete(v, key)
			} else {
				v[key] = child
			}
		}
	case map[any]any:
		for key, child := range v {
			if !strings.EqualFold(fmt.Sprint(key), parts[0]) {
				continue
			}
			if len(parts) == 1 {
				delete(v, key)
			} else {
				v[key] = pruneDottedValue(child, parts[1:])
			}
		}
	case []any:
		if index, ok := factIndex(parts[0], len(v)); ok {
			if len(parts) == 1 {
				v[index] = nil
			} else {
				v[index] = pruneDottedValue(v[index], parts[1:])
			}
		}
	case []int:
		return maskTypedArray(v, parts)
	case []string:
		return maskTypedArray(v, parts)
	}
	return value
}

func maskTypedArray[T int | string](values []T, parts []string) any {
	index, ok := factIndex(parts[0], len(values))
	if !ok || len(parts) != 1 {
		return values
	}
	masked := make([]any, len(values))
	for i, value := range values {
		if i != index {
			masked[i] = value
		}
	}
	return masked
}
