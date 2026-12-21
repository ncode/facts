package engine

import (
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"
)

// ErrFactNotFound reports a query that no fact resolved. A fact that resolved
// to a nil value is found: Value returns (nil, nil) for it.
var ErrFactNotFound = errors.New("fact not found")

// Snapshot is the immutable result of one discovery run: the canonical tree
// plus pure query operations over it. Safe for concurrent use.
//
// Returned values are defensive copies of the public fact graph: maps, slices,
// arrays, pointers, and exported struct fields are cloned. Unexported struct
// fields in custom fact values are preserved by shallow value copy and are
// outside the deep-clone guarantee.
type Snapshot struct {
	facts           []ResolvedFact
	tree            map[string]any
	projection      *Projection
	dottedSelection []ResolvedFact
}

func newSnapshot(facts []ResolvedFact, log *slog.Logger) *Snapshot {
	return newSnapshotForMode(facts, log, externalFactLoaderLibrary)
}

func newSnapshotForMode(facts []ResolvedFact, log *slog.Logger, mode externalFactLoaderMode) *Snapshot {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	facts = cloneFacts(facts)
	tree, collisions := collectFacts(facts, false)
	for _, fact := range collisions {
		if mode == externalFactLoaderLibrary && fact.Type == "external" {
			log.Error("External fact cannot be added to collection due to a conflicting fact")
			continue
		}
		reportCollectionCollision(log, fact)
	}
	return &Snapshot{
		facts:      facts,
		tree:       tree,
		projection: newProjectionWithTree(facts, false, tree),
	}
}

// Value returns the canonical-tree node selected by the dot-notation query —
// the same value the CLI reports for the same query. A query no fact resolved
// returns an error satisfying errors.Is(err, ErrFactNotFound); a custom or
// external fact that legitimately resolved to nil returns (nil, nil).
//
// Lookup reuses the canonical tree built once for the Snapshot; it does not
// rebuild the tree per call.
func (sn *Snapshot) Value(query string) (any, error) {
	if value, found := sn.projection.LookupValue(query); found {
		return deepCopyValue(value), nil
	}
	return nil, fmt.Errorf("fact %q: %w", query, ErrFactNotFound)
}

// Tree returns a copy of the canonical tree. Mutating the returned value does
// not affect the Snapshot.
func (sn *Snapshot) Tree() map[string]any {
	tree, _ := deepCopyValue(sn.tree).(map[string]any)
	return tree
}

// All iterates the top-level canonical-tree entries in sorted name order.
// Yielded values are copies; mutating them does not affect the Snapshot.
func (sn *Snapshot) All() iter.Seq2[string, any] {
	names := make([]string, 0, len(sn.tree))
	for name := range sn.tree {
		names = append(names, name)
	}
	sort.Strings(names)
	return func(yield func(string, any) bool) {
		for _, name := range names {
			if !yield(name, deepCopyValue(sn.tree[name])) {
				return
			}
		}
	}
}

// OutputProjection returns a defensive presentation Projection over the
// Snapshot's selected facts. Its dotted-fact mode is independent from the
// canonical non-force-dot Projection retained for Snapshot queries.
func (sn *Snapshot) OutputProjection(includeTypedDotted bool) *Projection {
	facts := sn.facts
	if includeTypedDotted && sn.dottedSelection != nil {
		facts = sn.dottedSelection
	}
	projection := NewProjection(cloneFacts(facts), includeTypedDotted)
	projection.disabled = sn.projection.disabled
	return projection
}

func cloneFacts(facts []ResolvedFact) []ResolvedFact {
	out := slices.Clone(facts)
	for i := range out {
		out[i].Value = deepCopyValue(out[i].Value)
	}
	return out
}

func deepCopyValue(value any) any {
	return deepCopyValueSeen(value, map[deepCopyVisit]reflect.Value{})
}

type deepCopyVisit struct {
	typ    reflect.Type
	ptr    uintptr
	length int
}

func deepCopyValueSeen(value any, seen map[deepCopyVisit]reflect.Value) any {
	return deepCopyReflect(value, seen)
}

func deepCopyReflect(value any, seen map[deepCopyVisit]reflect.Value) any {
	rv := reflect.ValueOf(value)
	if !rv.IsValid() {
		return value
	}
	switch rv.Kind() {
	case reflect.Interface:
		if rv.IsNil() {
			return value
		}
		return deepCopyValueSeen(rv.Elem().Interface(), seen)
	case reflect.Slice:
		if rv.IsNil() {
			return value
		}
		if copied, ok := deepCopySeenValue(rv, seen); ok {
			return copied.Interface()
		}
		out := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
		rememberDeepCopy(rv, out, seen)
		for i := range rv.Len() {
			setReflectValue(out.Index(i), deepCopyValueSeen(rv.Index(i).Interface(), seen))
		}
		return out.Interface()
	case reflect.Array:
		out := reflect.New(rv.Type()).Elem()
		for i := range rv.Len() {
			setReflectValue(out.Index(i), deepCopyValueSeen(rv.Index(i).Interface(), seen))
		}
		return out.Interface()
	case reflect.Map:
		if rv.IsNil() {
			return value
		}
		if copied, ok := deepCopySeenValue(rv, seen); ok {
			return copied.Interface()
		}
		out := reflect.MakeMapWithSize(rv.Type(), rv.Len())
		rememberDeepCopy(rv, out, seen)
		for _, key := range rv.MapKeys() {
			copiedKey := deepCopyMapKey(key, rv.Type().Key(), seen)
			item := deepCopyValueSeen(rv.MapIndex(key).Interface(), seen)
			itemValue := reflect.ValueOf(item)
			if item == nil {
				itemValue = reflect.Zero(rv.Type().Elem())
			}
			if itemValue.IsValid() && itemValue.Type().AssignableTo(rv.Type().Elem()) {
				out.SetMapIndex(copiedKey, itemValue)
			} else if itemValue.IsValid() && itemValue.Type().ConvertibleTo(rv.Type().Elem()) {
				out.SetMapIndex(copiedKey, itemValue.Convert(rv.Type().Elem()))
			} else {
				out.SetMapIndex(copiedKey, rv.MapIndex(key))
			}
		}
		return out.Interface()
	case reflect.Struct:
		out := reflect.New(rv.Type()).Elem()
		// Preserve unexported fields by value. Deep-copying private reference
		// fields without unsafe is not possible; exported fields are copied below.
		// Pointer-rooted struct cycles are memoized by the pointer case; a top-level
		// value struct has no stable source pointer to register here.
		out.Set(rv)
		for i := range rv.NumField() {
			dst := out.Field(i)
			if !dst.CanSet() {
				continue
			}
			src := rv.Field(i)
			if src.CanInterface() {
				setReflectValue(dst, deepCopyValueSeen(src.Interface(), seen))
				continue
			}
			dst.Set(src)
		}
		return out.Interface()
	case reflect.Pointer:
		if rv.IsNil() {
			return value
		}
		if copied, ok := deepCopySeenValue(rv, seen); ok {
			return copied.Interface()
		}
		out := reflect.New(rv.Type().Elem())
		rememberDeepCopy(rv, out, seen)
		setReflectValue(out.Elem(), deepCopyValueSeen(rv.Elem().Interface(), seen))
		return out.Interface()
	default:
		return value
	}
}

func deepCopyMapKey(key reflect.Value, keyType reflect.Type, seen map[deepCopyVisit]reflect.Value) reflect.Value {
	item := deepCopyValueSeen(key.Interface(), seen)
	if item == nil {
		return reflect.Zero(keyType)
	}
	itemValue := reflect.ValueOf(item)
	if !itemValue.IsValid() || !itemValue.Type().Comparable() {
		return key
	}
	if itemValue.Type().AssignableTo(keyType) {
		return itemValue
	}
	if itemValue.Type().ConvertibleTo(keyType) {
		converted := itemValue.Convert(keyType)
		if converted.Type().Comparable() {
			return converted
		}
	}
	return key
}

func deepCopySeenValue(rv reflect.Value, seen map[deepCopyVisit]reflect.Value) (reflect.Value, bool) {
	visit, ok := deepCopyVisitFor(rv)
	if !ok {
		return reflect.Value{}, false
	}
	copied, ok := seen[visit]
	return copied, ok
}

func rememberDeepCopy(source, copied reflect.Value, seen map[deepCopyVisit]reflect.Value) {
	visit, ok := deepCopyVisitFor(source)
	if ok {
		seen[visit] = copied
	}
}

func deepCopyVisitFor(rv reflect.Value) (deepCopyVisit, bool) {
	var ptr uintptr
	switch rv.Kind() {
	case reflect.Map, reflect.Pointer:
		ptr = rv.Pointer()
	case reflect.Slice:
		if rv.Len() == 0 {
			return deepCopyVisit{}, false
		}
		ptr = uintptr(rv.UnsafePointer())
	default:
		return deepCopyVisit{}, false
	}
	if ptr == 0 {
		return deepCopyVisit{}, false
	}
	visit := deepCopyVisit{typ: rv.Type(), ptr: ptr}
	if rv.Kind() == reflect.Slice {
		visit.length = rv.Len()
	}
	return visit, true
}

func setReflectValue(dst reflect.Value, value any) {
	if value == nil {
		dst.SetZero()
		return
	}
	rv := reflect.ValueOf(value)
	if rv.Type().AssignableTo(dst.Type()) {
		dst.Set(rv)
		return
	}
	if rv.Type().ConvertibleTo(dst.Type()) {
		dst.Set(rv.Convert(dst.Type()))
	}
}

// NormalizeCustomValue canonicalizes time values and string-keyed maps and
// preserves references within the copied graph.
func NormalizeCustomValue(value any) any {
	copy := customValueCopy{
		normalized: make(map[deepCopyVisit]reflect.Value),
		native:     make(map[deepCopyVisit]reflect.Value),
	}
	return copy.normalize(value)
}

type customValueCopy struct {
	normalized map[deepCopyVisit]reflect.Value
	native     map[deepCopyVisit]reflect.Value
}

func (c *customValueCopy) normalize(value any) any {
	rv := reflect.ValueOf(value)
	if copied, ok := deepCopySeenValue(rv, c.normalized); ok {
		return copied.Interface()
	}
	switch v := value.(type) {
	case time.Time:
		return v.Format(time.RFC3339)
	case []any:
		if v == nil {
			return v
		}
		out := make([]any, len(v))
		out = c.rememberContainer(rv, reflect.ValueOf(out)).Interface().([]any)
		for i, item := range v {
			out[i] = c.normalize(item)
		}
		return out
	}
	if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
		if rv.IsNil() {
			return map[string]any(nil)
		}
		out := make(map[string]any, rv.Len())
		out = c.rememberContainer(rv, reflect.ValueOf(out)).Interface().(map[string]any)
		iter := rv.MapRange()
		for iter.Next() {
			out[iter.Key().String()] = c.normalize(iter.Value().Interface())
		}
		return out
	}
	return deepCopyValueSeen(value, c.native)
}

func (c *customValueCopy) rememberContainer(source, canonical reflect.Value) reflect.Value {
	// Concrete fields can share a normalized container when the types allow it.
	// Otherwise they need a copy that fits the source's native type.
	if canonical.Type().ConvertibleTo(source.Type()) {
		if copied, ok := deepCopySeenValue(source, c.native); ok {
			canonical = copied.Convert(canonical.Type())
		} else {
			rememberDeepCopy(source, canonical.Convert(source.Type()), c.native)
		}
	}
	rememberDeepCopy(source, canonical, c.normalized)
	return canonical
}

// CustomValueContainsNullByte reports whether a public string or map key in the
// value contains a null byte.
func CustomValueContainsNullByte(value any) bool {
	return customValueContainsNullByte(reflect.ValueOf(value), make(map[deepCopyVisit]bool))
}

func customValueContainsNullByte(rv reflect.Value, seen map[deepCopyVisit]bool) bool {
	if visit, ok := deepCopyVisitFor(rv); ok {
		if seen[visit] {
			return false
		}
		seen[visit] = true
	}
	switch rv.Kind() {
	case reflect.String:
		return strings.ContainsRune(rv.String(), '\x00')
	case reflect.Interface, reflect.Pointer:
		return !rv.IsNil() && customValueContainsNullByte(rv.Elem(), seen)
	case reflect.Slice, reflect.Array:
		for i := range rv.Len() {
			if customValueContainsNullByte(rv.Index(i), seen) {
				return true
			}
		}
	case reflect.Map:
		iter := rv.MapRange()
		for iter.Next() {
			if customValueContainsNullByte(iter.Key(), seen) || customValueContainsNullByte(iter.Value(), seen) {
				return true
			}
		}
	case reflect.Struct:
		for i := range rv.NumField() {
			field := rv.Field(i)
			if field.CanInterface() && customValueContainsNullByte(field, seen) {
				return true
			}
		}
	}
	return false
}
