package engine

import (
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ResolvedFact is a fact value after resolution and before presentation.
type ResolvedFact struct {
	Name           string
	Value          any
	UserQuery      string
	Type           string
	elapsed        time.Duration
	source         string
	skipNamedCache bool
	flat           bool
	present        bool
	rejected       bool
	cacheHit       bool
}

func hasResolvedValue(fact ResolvedFact) bool {
	return fact.Value != nil || fact.present || !fact.rejected && (fact.Type == "custom" || fact.Type == "external")
}

func factWinnerIndexes(facts []ResolvedFact) map[string]int {
	winners := make(map[string]int, len(facts))
	for i, fact := range facts {
		if hasResolvedValue(fact) {
			winners[fact.Name] = i
		}
	}
	return winners
}

func integerFact(value int64) any {
	if int64(int(value)) == value {
		return int(value)
	}
	return value
}

// Collection builds the structured fact tree used when no explicit query is provided.
func Collection(facts []ResolvedFact) map[string]any {
	return CollectionWithDottedFacts(facts, false)
}

// CollectionWithDottedFacts builds the structured fact tree and optionally merges
// dotted custom and external facts into existing structured facts. It is
// diagnostic-silent: collisions are reported once at discovery (newSnapshot),
// not here, because the formatter and query paths re-run collection on every
// render and must not re-emit.
func CollectionWithDottedFacts(facts []ResolvedFact, includeTypedDotted bool) map[string]any {
	root, _ := collectFacts(facts, includeTypedDotted)
	return root
}

// collectFacts builds the structured fact tree and returns the facts that
// collided with an existing node (a scalar where a dotted child needs a map, or
// vice versa). Callers that hold a logger report the collisions; pure rendering
// callers discard them.
func collectFacts(facts []ResolvedFact, includeTypedDotted bool) (map[string]any, []ResolvedFact) {
	return collectTimedFacts(facts, includeTypedDotted, nil)
}

func collectTimedFacts(facts []ResolvedFact, includeTypedDotted bool, timings factTimings) (map[string]any, []ResolvedFact) {
	root := make(factBranch, len(facts))
	pathRanks := make(map[string]factPathRank)
	var collisions []ResolvedFact
	var rankedNames []string
	winners := factWinnerIndexes(facts)
	displaced := make(map[string]bool)
	for i, fact := range facts {
		if fact.Value != nil && winners[fact.Name] != i {
			displaced[fact.Name] = true
		}
	}
	for i, fact := range facts {
		if !hasResolvedValue(fact) || winners[fact.Name] != i {
			continue
		}
		parts := strings.Split(fact.Name, ".")
		rank := sourceRank(fact)
		if fact.Value == nil && !fact.present && !displaced[fact.Name] {
			previous, found := digValue(root, parts)
			if !found || previous == nil || rank < pathRanks[parts[0]].highest {
				// Standalone nil facts are queryable and omitted from whole-tree output.
				continue
			}
		}
		_, rootExists := root[parts[0]]
		if !includeTypedDotted && (fact.flat || len(parts) > 1 && fact.Type != "" && !rootExists) {
			if timings != nil {
				timings[escapeFactKey(fact.Name)] = fact.elapsed
			}
			root[fact.Name] = fact.Value
			continue
		}
		previousRank, assembled := pathRanks[fact.Name]
		replaceRoot := len(parts) == 1 && rank > previousRank.highest
		replaceNested := len(parts) > 1 && rank > previousRank.highest
		if len(parts) > 1 && (replaceNested || rank < pathRanks[parts[0]].highest) {
			// An explicit ancestor supplies any child that has not been
			// independently inserted. A sibling's rank does not own it.
			_, ownerRank, _ := factHierarchyMatch(fact.Name, func(path string) (int, bool) {
				rank := pathRanks[path]
				return rank.origin, rank.explicit
			})
			if rank < ownerRank {
				if _, exists := digValue(root, parts); exists {
					continue
				}
			}
			replaceNested = replaceNested && rank > ownerRank
		}
		if replaceRoot {
			// A source can redefine the root assembled from lower-tier children.
			root[fact.Name] = fact.Value
		} else {
			if !root.insert(parts, fact.Value, replaceNested) {
				collisions = append(collisions, fact)
				continue
			}
		}
		if assembled {
			// Winners bound every explicit rank and every implicit ancestor.
			// Build the prefix index only if a parent actually displaces children.
			if rankedNames == nil {
				rankedNames = slices.Sorted(maps.Keys(winners))
			}
			prefix := fact.Name + "."
			start, _ := slices.BinarySearch(rankedNames, prefix)
			for _, name := range rankedNames[start:] {
				if !strings.HasPrefix(name, prefix) {
					break
				}
				for len(name) >= len(prefix) {
					delete(pathRanks, name)
					delete(timings, name)
					name = name[:strings.LastIndexByte(name, '.')]
				}
			}
		}
		if timings != nil {
			timings[fact.Name] = fact.elapsed
		}
		pathRanks[fact.Name] = factPathRank{highest: rank, origin: rank, explicit: true}
		for path := fact.Name; ; {
			i := strings.LastIndexByte(path, '.')
			if i < 0 {
				break
			}
			path = path[:i]
			ancestor := pathRanks[path]
			ancestor.highest = max(ancestor.highest, rank)
			pathRanks[path] = ancestor
		}
	}
	return root.finish(), collisions
}

type factPathRank struct {
	highest  int
	origin   int
	explicit bool
}

func sourceRank(fact ResolvedFact) int {
	switch fact.Type {
	case "custom":
		return 1
	case "external":
		return 2
	default:
		return 0
	}
}

func cutFactPath(path string) (string, string, bool) {
	for i := 0; i < len(path); i++ {
		if path[i] == '.' && (i == 0 || path[i-1] != '\\') {
			return strings.ReplaceAll(path[:i], `\.`, "."), path[i+1:], true
		}
	}
	return strings.ReplaceAll(path, `\.`, "."), "", false
}

// Decode escaped dots only in selectors, never in emitted fact names.
func splitFactPath(path string) []string {
	if !strings.Contains(path, `\.`) {
		return strings.Split(path, ".")
	}
	var parts []string
	for {
		head, tail, more := cutFactPath(path)
		parts = append(parts, head)
		if !more {
			return parts
		}
		path = tail
	}
}

func escapeFactKey(key string) string { return strings.ReplaceAll(key, ".", `\.`) }

func queryRoot(fact ResolvedFact) string {
	if fact.flat && strings.Contains(fact.UserQuery, `\.`) && !factHierarchyCovers(fact.Name, fact.UserQuery) {
		return escapeFactKey(fact.Name)
	}
	return fact.Name
}

func joinFactPath(parts []string) string {
	for i, part := range parts {
		parts[i] = escapeFactKey(part)
	}
	return strings.Join(parts, ".")
}

// ValueForQuery returns the value selected by fact.UserQuery from fact.Value.
func ValueForQuery(fact ResolvedFact) any {
	value, _ := valueForQuery(fact)
	return value
}

func valueForQuery(fact ResolvedFact) (any, bool) {
	query := fact.UserQuery
	root := queryRoot(fact)
	if query == "" || query == root {
		return fact.Value, hasResolvedValue(fact)
	}
	if !strings.HasPrefix(query, root+".") {
		return digValue(fact.Value, splitFactPath(query))
	}
	return digValue(fact.Value, splitFactPath(strings.TrimPrefix(query, root+".")))
}

// factBranch marks a map owned by the current collection build.
type factBranch map[string]any

func (branch factBranch) insert(parts []string, value any, replaceMap bool) bool {
	if len(parts) == 0 {
		return false
	}
	key := parts[0]
	if len(parts) == 1 {
		if value != nil && !replaceMap {
			switch branch[key].(type) {
			case map[string]any, factBranch:
				return false
			}
		}
		branch[key] = value
		return true
	}

	var next factBranch
	if current, exists := branch[key]; exists {
		switch child := current.(type) {
		case factBranch:
			next = child
		case map[string]any:
			next = factBranch(maps.Clone(child))
		default:
			return false
		}
	}
	if next == nil {
		next = make(factBranch)
	}
	if !next.insert(parts[1:], value, replaceMap) {
		return false
	}
	branch[key] = next
	return true
}

func (branch factBranch) finish() map[string]any {
	for key, item := range branch {
		if child, ok := item.(factBranch); ok {
			branch[key] = child.finish()
		}
	}
	return map[string]any(branch)
}

func reportCollectionCollision(log *slog.Logger, fact ResolvedFact) {
	log.Error(fmt.Sprintf("%s fact `%s` cannot be added to collection. The format of this fact is incompatible with other facts that belong to `%s` group", factTypeLabel(fact.Type), fact.Name, strings.Split(fact.Name, ".")[0]))
}

func factTypeLabel(factType string) string {
	if factType == "" {
		return "Fact"
	}
	return strings.ToUpper(factType[:1]) + factType[1:]
}

func dig(value any, parts []string) any {
	value, _ = digValue(value, parts)
	return value
}

func digValue(value any, parts []string) (any, bool) {
	for _, part := range parts {
		var ok bool
		value, ok = factChild(value, part)
		if !ok {
			return nil, false
		}
	}
	return value, true
}

func factChild(value any, part string) (any, bool) {
	switch v := value.(type) {
	case factBranch:
		next, ok := v[part]
		return next, ok
	case map[string]any:
		next, ok := v[part]
		return next, ok
	}
	if row, ok := interfaceKeyedFactMap(value); ok {
		key := reflect.ValueOf(part)
		if key.Type().AssignableTo(row.Type().Key()) {
			if child := row.MapIndex(key); child.IsValid() {
				return child.Interface(), true
			}
		}
		var match reflect.Value
		for key, child := range row.Seq2() {
			if fmt.Sprint(key.Interface()) == part {
				if match.IsValid() {
					return nil, false
				}
				match = child
			}
		}
		if match.IsValid() {
			return match.Interface(), true
		}
		return nil, false
	}
	if row, ok := stringKeyedFactMap(value); ok {
		child := row.MapIndex(reflect.ValueOf(part).Convert(row.Type().Key()))
		if child.IsValid() {
			return child.Interface(), true
		}
		return nil, false
	}
	if sequence, index, ok := indexedFactSequence(value, part); ok {
		return sequence.Index(index).Interface(), true
	}
	return nil, false
}

func interfaceKeyedFactMap(value any) (reflect.Value, bool) {
	row := reflect.ValueOf(value)
	return row, row.Kind() == reflect.Map && row.Type().Key().Kind() == reflect.Interface
}

func stringKeyedFactMap(value any) (reflect.Value, bool) {
	row := reflect.ValueOf(value)
	return row, row.Kind() == reflect.Map && row.Type().Key().Kind() == reflect.String
}

func factIndex(part string, length int) (int, bool) {
	i, err := strconv.Atoi(part)
	return i, err == nil && i >= 0 && i < length
}

func indexedFactSequence(value any, part string) (reflect.Value, int, bool) {
	sequence := reflect.ValueOf(value)
	switch sequence.Kind() {
	case reflect.Array, reflect.Slice:
		index, ok := factIndex(part, sequence.Len())
		return sequence, index, ok
	}
	return reflect.Value{}, 0, false
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
