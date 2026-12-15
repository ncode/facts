package engine

import (
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Projection owns query selection and output formatting over one set of
// resolved facts. It uses the visible tree for exact and nested lookup and
// handles wildcard matching, dotted merge modes, and strict missing queries.
//
// A Projection memoizes the canonical tree it builds for fallback digs, so
// repeated lookups over one Projection do not rebuild the tree per call.
// Discovery Projections select queries with the discovery plan's dotted mode;
// a Snapshot retains a canonical non-force-dot Projection; OutputProjection
// creates a defensive CLI presentation Projection; and the version fast path
// builds its own synthetic one-fact Projection.
type Projection struct {
	facts              []ResolvedFact
	includeTypedDotted bool
	disabled           map[string]bool
	timings            factTimings

	tree    map[string]any
	treeSet bool
}

// NewProjection returns a Projection over facts. includeTypedDotted selects the
// dotted external/registered fact merge mode used for the canonical tree and
// the nested-query fallback dig.
func NewProjection(facts []ResolvedFact, includeTypedDotted bool) *Projection {
	return &Projection{facts: facts, includeTypedDotted: includeTypedDotted}
}

// newProjectionWithTree returns a Projection that reuses an already-built
// canonical tree instead of building one on first use. The supplied tree MUST
// match CollectionWithDottedFacts(facts, includeTypedDotted); callers that hold
// a precomputed tree (Snapshot) use this to avoid rebuilding it per lookup.
func newProjectionWithTree(facts []ResolvedFact, includeTypedDotted bool, tree map[string]any) *Projection {
	return &Projection{facts: facts, includeTypedDotted: includeTypedDotted, tree: tree, treeSet: true}
}

// Collection returns the canonical fact tree, built once and memoized. The
// returned map is the live memoized tree, shared with FullTree and (for a
// Snapshot-bound projection) with the Snapshot's own tree; callers MUST treat
// it as read-only. Mutating it corrupts the projection and any tree it was
// constructed from.
func (p *Projection) Collection() map[string]any {
	if !p.treeSet {
		p.tree, _ = collectTimedFacts(p.facts, p.includeTypedDotted, p.timings)
		pruneLiteralRoots(p.tree, p.disabled)
		p.treeSet = true
	}
	return p.tree
}

// selectFacts resolves each query against the visible tree. With no queries it
// returns the backing facts unchanged.
func (p *Projection) selectFacts(queries []string) []ResolvedFact {
	if len(queries) == 0 {
		return p.facts
	}
	collection := p.Collection()
	selected := make([]ResolvedFact, 0, len(queries))
	for _, query := range queries {
		fact := findFactIn(p.facts, collection, query)
		if p.queryDisabled(query, fact) {
			fact = missingFact(strings.ToLower(query))
		}
		// Standalone null and wildcard results carry their source timing directly.
		if p.timings != nil && fact.Type == "" {
			fact.elapsed = p.timings.forQuery(fact)
		}
		selected = append(selected, fact)
	}
	return selected
}

// LookupValue resolves a single query to its canonical-tree value. found
// reports whether any fact resolved the query: a fact that legitimately
// resolved to a nil value is found (value nil, found true), while a query no
// fact resolved is missing (value nil, found false). This is the Snapshot
// missing-vs-nil contract.
func (p *Projection) LookupValue(query string) (value any, found bool) {
	fact := p.selectFacts([]string{query})[0]
	if v, found := valueForQuery(fact); found {
		return v, true
	}
	if (fact.Type == "custom" || fact.Type == "external") && fact.Value == nil && fact.UserQuery == fact.Name {
		return nil, true
	}
	return nil, false
}

// MissingQueries returns the user queries among selected facts that no fact
// resolved to a non-nil value, in order, for CLI strict-mode reporting. A
// selected fact with an empty UserQuery (full output) is never missing.
func (p *Projection) MissingQueries() []string {
	missing := make([]string, 0)
	for _, fact := range p.facts {
		if fact.UserQuery != "" && ValueForQuery(fact) == nil {
			missing = append(missing, fact.UserQuery)
		}
	}
	return missing
}

// PresentationNames returns one display name per backing fact in order. Query
// output uses the original user query; full output falls back to the fact name.
func (p *Projection) PresentationNames() []string {
	names := make([]string, 0, len(p.facts))
	for _, fact := range p.facts {
		name := fact.UserQuery
		if name == "" {
			name = fact.Name
		}
		names = append(names, name)
	}
	return names
}

// ResolutionSeconds follows PresentationNames order, including repeated queries.
func (p *Projection) ResolutionSeconds(i int) float64 { return p.facts[i].elapsed.Seconds() }

// The collector records only accepted sources and drops replaced subtrees.
type factTimings map[string]time.Duration

func (times factTimings) forQuery(fact ResolvedFact) time.Duration {
	path := fact.UserQuery
	if fact.flat {
		path = escapeFactKey(fact.Name)
	}
	// Use the nearest owner plus any independently resolved children.
	_, owner, _ := factHierarchyMatch(path, func(key string) (time.Duration, bool) { d, ok := times[key]; return d, ok })
	for name, d := range times {
		if factHierarchyCovers(path, name) {
			owner = max(owner, d)
		}
	}
	return owner
}

// OutputShape names the projection shape a formatter renders.
type OutputShape int

const (
	// ShapeFullTree is the no-query, full canonical tree output.
	ShapeFullTree OutputShape = iota
	// ShapeSingleQuery is one selected query rendered as a bare value.
	ShapeSingleQuery
	// ShapeMultiQuery is multiple selected queries rendered as a query map.
	ShapeMultiQuery
	// ShapeEmpty is no output (no facts and no queries).
	ShapeEmpty
)

// Shape reports which output shape the backing facts project to, following the
// formatter contract: no user queries with facts present is the full tree, a
// single user query is a bare value, multiple user queries are a query map, and
// no facts at all is empty.
func (p *Projection) Shape() OutputShape {
	queries := uniqueQueries(p.facts)
	switch {
	case len(queries) == 0:
		return ShapeEmpty
	case len(queries) == 1 && queries[0] == "":
		return ShapeFullTree
	case len(queries) == 1:
		return ShapeSingleQuery
	default:
		return ShapeMultiQuery
	}
}

// FullTree returns the canonical tree for ShapeFullTree rendering.
func (p *Projection) FullTree() map[string]any {
	tree := p.Collection()
	for _, value := range tree {
		if value == nil {
			presentation := maps.Clone(tree)
			maps.DeleteFunc(presentation, func(_ string, value any) bool { return value == nil })
			return presentation
		}
	}
	return tree
}

// SingleQueryValue returns the lone selected query's value for ShapeSingleQuery
// rendering.
func (p *Projection) SingleQueryValue() any {
	return ValueForQuery(p.facts[0])
}

// MultiQueryValues returns the user-query-to-value map for ShapeMultiQuery
// rendering.
func (p *Projection) MultiQueryValues() map[string]any {
	return factsForQueries(p.facts)
}

// A nil top-level fact uses the CLI's historical query placeholder.
type queryPlaceholder struct{}

func textQueryValue(fact ResolvedFact) any {
	value, found := valueForQuery(fact)
	if !found || fact.Value == nil {
		return queryPlaceholder{}
	}
	return value
}

func (p *Projection) textQueryValues() map[string]any {
	values := make(map[string]any, len(p.facts))
	for _, fact := range p.facts {
		values[fact.UserQuery] = textQueryValue(fact)
	}
	return values
}

func uniqueQueries(facts []ResolvedFact) []string {
	seen := make(map[string]bool, len(facts))
	queries := make([]string, 0, len(facts))
	for _, fact := range facts {
		if seen[fact.UserQuery] {
			continue
		}
		seen[fact.UserQuery] = true
		queries = append(queries, fact.UserQuery)
	}
	return queries
}

func factsForQueries(facts []ResolvedFact) map[string]any {
	values := make(map[string]any, len(facts))
	for _, fact := range facts {
		values[fact.UserQuery] = ValueForQuery(fact)
	}
	return values
}

func (p *Projection) queryDisabled(query string, fact ResolvedFact) bool {
	if len(p.disabled) == 0 {
		return false
	}
	if fact.flat && p.disabled[escapeFactKey(strings.ToLower(fact.Name))] {
		return true
	}
	query = strings.ToLower(query)
	indexes := querySequenceIndexes(fact)
	var queryParts []string
	if len(indexes) != 0 {
		queryParts = splitFactPath(query)
	}
	for name, blocked := range p.disabled {
		// Internally supplied false entries historically prune only descendants.
		if !blocked && !strings.Contains(name, ".") {
			continue
		}
		if factHierarchyCovers(name, query) {
			return true
		}
		if len(indexes) == 0 {
			continue
		}
		parts := splitFactPath(name)
		for pos, index := range indexes {
			if pos < len(parts) && pos < len(queryParts) {
				if n, err := strconv.Atoi(parts[pos]); err == nil && n == index {
					parts[pos] = queryParts[pos]
				}
			}
		}
		if factHierarchyCovers(joinFactPath(parts), query) {
			return true
		}
	}
	return false
}

// Use the resolved spelling and tree to distinguish sequence indexes from map keys.
func querySequenceIndexes(fact ResolvedFact) map[int]int {
	path, nested := strings.CutPrefix(fact.UserQuery, queryRoot(fact)+".")
	if !nested {
		return nil
	}
	var indexes map[int]int
	value := fact.Value
	pos := len(splitFactPath(queryRoot(fact)))
	for _, part := range splitFactPath(path) {
		if sequence, index, ok := indexedFactSequence(value, part); ok {
			if indexes == nil {
				indexes = make(map[int]int)
			}
			indexes[pos] = index
			value = sequence.Index(index).Interface()
		} else {
			value, _ = factChild(value, part)
		}
		pos++
	}
	return indexes
}

func missingFact(query string) ResolvedFact {
	return ResolvedFact{Name: query, UserQuery: query, Type: "nil"}
}

// findFactIn selects from the visible tree and uses the original definitions
// only for query forms that have no ordinary resolved path.
func findFactIn(facts []ResolvedFact, collection map[string]any, query string) ResolvedFact {
	if value, ok := collection[query]; ok {
		return literalQueryFact(query, value)
	}
	folded := strings.ToLower(query)
	nestedFact, found := findNestedQueryFact(collection, query)
	// A case-sensitive child outranks an alias obtained by folding the
	// whole query. Exact literal keys were already handled above.
	if value, ok := collection[folded]; ok && (!found || nestedFact.UserQuery == folded) {
		return literalQueryFact(folded, value)
	}
	if found {
		return nestedFact
	}
	literal, _, nested := cutFactPath(folded)
	for i := len(facts) - 1; i >= 0; i-- {
		fact := facts[i]
		if (fact.Name == folded || !nested && fact.Name == literal) && fact.Value == nil && (fact.Type == "custom" || fact.Type == "external") {
			return ResolvedFact{Name: fact.Name, UserQuery: folded, Type: fact.Type, elapsed: fact.elapsed, flat: strings.Contains(fact.Name, ".")}
		}
		if !strings.Contains(folded, ".") && strings.Contains(fact.Name, ".*") && factMatchesQuery(fact.Name, folded) {
			if value, ok := collection[fact.Name]; ok {
				return ResolvedFact{Name: fact.Name, UserQuery: folded, Value: value, Type: fact.Type, elapsed: fact.elapsed, flat: true}
			}
		}
	}
	return missingFact(folded)
}

func literalQueryFact(name string, value any) ResolvedFact {
	return ResolvedFact{Name: name, UserQuery: name, Value: value, flat: strings.Contains(name, "."), present: value == nil}
}

func findNestedQueryFact(collection map[string]any, query string) (ResolvedFact, bool) {
	root, tail, nested := cutFactPath(query)
	if strings.Contains(root, ".") {
		root = strings.ToLower(root)
		value, ok := collection[root]
		if !ok {
			return ResolvedFact{}, false
		}
		fact := literalQueryFact(root, value)
		fact.UserQuery = escapeFactKey(root)
		if nested {
			path, found := queryChildPath(value, tail)
			if !found {
				return ResolvedFact{}, false
			}
			fact.UserQuery += "." + path
		}
		return fact, true
	}
	if !nested {
		return ResolvedFact{}, false
	}
	root = strings.ToLower(root)
	if value, ok := collection[root]; ok {
		if path, found := queryChildPath(value, tail); found {
			return ResolvedFact{Name: root, UserQuery: root + "." + path, Value: value}, true
		}
	}
	// A literal flat key can itself contain a structured value.
	_, fact, found := factHierarchyMatch(query, func(name string) (ResolvedFact, bool) {
		key := strings.ToLower(name)
		child, ok := collection[key]
		if ok && name != query && strings.Contains(name, ".") {
			if path, found := queryChildPath(child, strings.TrimPrefix(query, name+".")); found {
				return ResolvedFact{Name: key, UserQuery: key + "." + path, Value: child, flat: true}, true
			}
		}
		return ResolvedFact{}, false
	})
	return fact, found
}

func queryChildPath(value any, tail string) (string, bool) {
	parts := splitFactPath(tail)
	for i, part := range parts {
		child, ok := factChild(value, part)
		if !ok {
			parts[i] = strings.ToLower(part)
			if parts[i] == part {
				return "", false
			}
			child, ok = factChild(value, parts[i])
			if !ok {
				return "", false
			}
		}
		value = child
	}
	return joinFactPath(parts), true
}

func factMatchesQuery(factName, query string) bool {
	if strings.Contains(factName, ".*") && !strings.Contains(query, ".") {
		pattern := strings.ReplaceAll(regexp.QuoteMeta(factName), `\.\*`, `.*`)
		matched, err := regexp.MatchString("^"+pattern+"$", query)
		return err == nil && matched
	}
	return query == factName || strings.HasPrefix(query, factName+".")
}
