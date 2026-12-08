package facts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"iter"
	"reflect"

	"github.com/ncode/facts/internal/engine"
)

// Snapshot is the immutable result of one discovery run: the canonical fact
// tree plus pure query and decode operations over it. Facts within a Snapshot
// are mutually consistent; freshness is obtained by discovering again, never
// by mutating. Safe for concurrent use.
//
// Returned values are defensive copies of the public fact graph: maps, slices,
// arrays, pointers, and exported struct fields are cloned. Unexported struct
// fields in custom fact values are preserved by shallow value copy and are
// outside the deep-clone guarantee.
type Snapshot struct {
	inner *engine.Snapshot
}

// Value returns the canonical-tree node selected by the dot-notation query —
// the same value the facts CLI reports for the same query. A name no fact
// resolved returns an error satisfying errors.Is(err, ErrFactNotFound); a
// custom or external fact that legitimately resolved to nil returns
// (nil, nil).
func (s *Snapshot) Value(query string) (any, error) {
	return s.inner.Value(query)
}

// Tree returns a copy of the canonical tree — the same names, nesting, and
// value normalization the facts CLI reports. Mutating the returned tree does
// not affect the Snapshot.
func (s *Snapshot) Tree() map[string]any {
	return s.inner.Tree()
}

// All iterates the top-level canonical-tree entries in sorted name order.
// Yielded values are copies; mutating them does not affect the Snapshot.
func (s *Snapshot) All() iter.Seq2[string, any] {
	return s.inner.All()
}

// As decodes the canonical-tree subtree selected by query into T, reading
// only from the resolved Snapshot — it never resolves facts itself. It works
// uniformly for core, custom, and external facts, whatever source won
// precedence. A shape mismatch, including explicit null for a non-nullable
// destination or a sequence with the wrong fixed-array length, returns an error
// and the zero T. Numbers decoded into dynamic
// interface values are json.Number. A missing fact returns an error satisfying
// errors.Is(err, ErrFactNotFound).
func As[T any](s *Snapshot, query string) (T, error) {
	var zero T
	value, err := s.Value(query)
	if err != nil {
		return zero, err
	}
	jsonReady := value
	if !plainJSON(value, 0) {
		jsonReady, err = engine.JSONValue(value)
		if err != nil {
			return zero, fmt.Errorf("fact %q: encode canonical value: %w", query, err)
		}
	}
	encoded, err := json.Marshal(jsonReady)
	if err != nil {
		return zero, fmt.Errorf("fact %q: encode canonical value: %w", query, err)
	}
	target := reflect.TypeFor[T]()
	if bytes.Contains(encoded, []byte("null")) || bytes.IndexByte(encoded, '[') >= 0 && containsFixedArray(target, make(map[reflect.Type]bool)) {
		if err := validateDecodeShape(encoded, target); err != nil {
			return zero, fmt.Errorf("fact %q: decode into %T: %w", query, zero, err)
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var out T
	if err := decoder.Decode(&out); err != nil {
		return zero, fmt.Errorf("fact %q: decode into %T: %w", query, zero, err)
	}
	return out, nil
}

// plainJSON recognizes values that encoding/json can consume directly. Deep or
// cyclic input falls back to the normalizer and its cycle checks.
func plainJSON(value any, depth int) bool {
	if depth > 32 {
		return false
	}
	switch v := value.(type) {
	case nil, bool, string, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, json.Number:
		return true
	case map[string]any:
		for _, child := range v {
			if !plainJSON(child, depth+1) {
				return false
			}
		}
	case []any:
		for _, child := range v {
			if !plainJSON(child, depth+1) {
				return false
			}
		}
	case []map[string]any:
		for _, row := range v {
			if !plainJSON(row, depth+1) {
				return false
			}
		}
	default:
		return false
	}
	return true
}
