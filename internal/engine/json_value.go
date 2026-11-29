package engine

import (
	"fmt"
	"reflect"
)

// JSONValue rewrites map[any]any nodes (YAML decoding artifacts) into
// map[string]any so the value round-trips through encoding/json.
func JSONValue(value any) (any, error) {
	return jsonValueOnPath(value, make(map[jsonVisit]bool))
}

type jsonVisit struct {
	typ reflect.Type
	ptr uintptr
	len int
}

func jsonValueOnPath(value any, active map[jsonVisit]bool) (any, error) {
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Map || rv.Kind() == reflect.Slice {
		if rv.IsNil() {
			switch value.(type) {
			case map[string]any, []any, []string, []int:
				// Preserve typed collections for text formatters. JSON still encodes them as null.
				return value, nil
			}
			return nil, nil
		}
		visit := jsonVisit{rv.Type(), rv.Pointer(), rv.Len()}
		if active[visit] {
			return nil, fmt.Errorf("cyclic value of type %T", value)
		}
		active[visit] = true
		defer delete(active, visit)
	}
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			value, err := jsonValueOnPath(item, active)
			if err != nil {
				return nil, err
			}
			out[key] = value
		}
		return out, nil
	case map[any]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			name := fmt.Sprint(key)
			if _, exists := out[name]; exists {
				return nil, fmt.Errorf("duplicate map key after string normalization: %q", name)
			}
			value, err := jsonValueOnPath(item, active)
			if err != nil {
				return nil, err
			}
			out[name] = value
		}
		return out, nil
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			value, err := jsonValueOnPath(item, active)
			if err != nil {
				return nil, err
			}
			out[i] = value
		}
		return out, nil
	default:
		return value, nil
	}
}
