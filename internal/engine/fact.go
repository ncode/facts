package engine

import (
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// ResolvedFact is a fact value after resolution and before presentation.
type ResolvedFact struct {
	Name        string
	Value       any
	UserQuery   string
	Type        string
	source      string
	filenameTTL bool
	flat        bool
	present     bool
	rejected    bool
	cacheHit    bool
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
	root := make(map[string]any, len(facts))
	pathRanks := make(map[string]factPathRank)
	var collisions []ResolvedFact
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
		if fact.flat && !includeTypedDotted {
			root[fact.Name] = fact.Value
			continue
		}
		previousRank, assembled := pathRanks[fact.Name]
		replaceRoot := len(parts) == 1 && rank > previousRank.highest
		_, stringMap := fact.Value.(map[string]any)
		_, mixedMap := fact.Value.(map[any]any)
		replaceNested := (stringMap || mixedMap) && rank > previousRank.highest
		if replaceNested {
			// An explicit ancestor supplies any child that has not been
			// independently inserted. A sibling's rank does not own it.
			_, ownerRank, _ := factHierarchyMatch(fact.Name, func(path string) (int, bool) {
				rank := pathRanks[path]
				return rank.origin, rank.explicit
			})
			replaceNested = rank > ownerRank
		}
		if replaceRoot {
			// A source can redefine the root assembled from lower-tier children.
			root[fact.Name] = fact.Value
		} else {
			if _, exists := root[parts[0]]; len(parts) > 1 && fact.Type != "" && !includeTypedDotted && !exists {
				root[fact.Name] = fact.Value
				continue
			}
			if !insert(root, parts, fact.Value, replaceNested) {
				collisions = append(collisions, fact)
				continue
			}
		}
		if assembled {
			for name := range pathRanks {
				if strings.HasPrefix(name, fact.Name+".") {
					delete(pathRanks, name)
				}
			}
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
	return root, collisions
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

// ValueForQuery returns the value selected by fact.UserQuery from fact.Value.
func ValueForQuery(fact ResolvedFact) any {
	value, _ := valueForQuery(fact)
	return value
}

func valueForQuery(fact ResolvedFact) (any, bool) {
	query := fact.UserQuery
	if query == "" || query == fact.Name {
		return fact.Value, hasResolvedValue(fact)
	}
	if !strings.HasPrefix(query, fact.Name+".") {
		return digValue(fact.Value, strings.Split(query, "."))
	}
	return digValue(fact.Value, strings.Split(strings.TrimPrefix(query, fact.Name+"."), "."))
}

func insert(root map[string]any, parts []string, value any, replaceMap bool) bool {
	if len(parts) == 0 {
		return false
	}
	if len(parts) == 1 {
		if _, ok := root[parts[0]].(map[string]any); ok && value != nil && !replaceMap {
			return false
		}
		root[parts[0]] = value
		return true
	}

	var next map[string]any
	if current, exists := root[parts[0]]; exists {
		child, ok := current.(map[string]any)
		if !ok {
			return false
		}
		next = maps.Clone(child)
	}
	if next == nil {
		next = make(map[string]any)
	}
	if !insert(next, parts[1:], value, replaceMap) {
		return false
	}
	root[parts[0]] = next
	return true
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
	case map[string]any:
		next, ok := v[part]
		return next, ok
	case map[any]any:
		if next, ok := v[part]; ok {
			return next, true
		}
		var match any
		found := false
		for key, child := range v {
			if fmt.Sprint(key) == part {
				if found {
					return nil, false
				}
				match, found = child, true
			}
		}
		return match, found
	}
	if sequence, index, ok := indexedFactSequence(value, part); ok {
		return sequence.Index(index).Interface(), true
	}
	return nil, false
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
