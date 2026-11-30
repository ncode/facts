package engine

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
)

// JSONValue rewrites map[any]any nodes (YAML decoding artifacts) into
// map[string]any so the value round-trips through encoding/json.
func JSONValue(value any) (any, error) {
	return jsonValueOnPath(reflect.ValueOf(value), make(map[jsonVisit]bool))
}

type jsonVisit struct {
	typ reflect.Type
	ptr uintptr
	len int
}

func jsonValueOnPath(rv reflect.Value, active map[jsonVisit]bool) (any, error) {
	if rv.Kind() == reflect.Interface {
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil, nil
	}
	value := rv.Interface()
	if rv.CanAddr() {
		addr := rv.Addr().Interface()
		switch addr.(type) {
		case json.Marshaler, encoding.TextMarshaler:
			return addr, nil
		}
	}
	switch value.(type) {
	case json.Marshaler, encoding.TextMarshaler:
		return value, nil
	}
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
			value, err := jsonValueOnPath(reflect.ValueOf(item), active)
			if err != nil {
				return nil, err
			}
			out[key] = value
		}
		return out, nil
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			value, err := jsonValueOnPath(reflect.ValueOf(item), active)
			if err != nil {
				return nil, err
			}
			out[i] = value
		}
		return out, nil
	}
	if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.Interface {
		out := make(map[string]any, rv.Len())
		for key, item := range rv.Seq2() {
			name := fmt.Sprint(key.Interface())
			if _, exists := out[name]; exists {
				return nil, fmt.Errorf("duplicate map key after string normalization: %q", name)
			}
			child, err := jsonValueOnPath(item, active)
			if err != nil {
				return nil, err
			}
			out[name] = child
		}
		return out, nil
	}
	// Preserve scalar collections, particularly the base64 representation of []byte.
	switch rv.Kind() {
	case reflect.Array, reflect.Slice, reflect.Map:
		switch rv.Type().Elem().Kind() {
		case reflect.Interface, reflect.Map, reflect.Array, reflect.Slice:
		default:
			return value, nil
		}
	default:
		return value, nil
	}
	if rv.Kind() == reflect.Map {
		// Keep integer and text-marshaler keys for encoding/json's key handling.
		keyType := rv.Type().Key()
		if keyType.Kind() == reflect.String {
			keyType = reflect.TypeFor[string]()
		}
		out := reflect.MakeMapWithSize(reflect.MapOf(keyType, reflect.TypeFor[any]()), rv.Len())
		for key, item := range rv.Seq2() {
			child, err := jsonValueOnPath(item, active)
			if err != nil {
				return nil, err
			}
			out.SetMapIndex(key.Convert(keyType), reflect.ValueOf(&child).Elem())
		}
		return out.Interface(), nil
	}
	out := make([]any, rv.Len())
	for i := range out {
		child, err := jsonValueOnPath(rv.Index(i), active)
		if err != nil {
			return nil, err
		}
		out[i] = child
	}
	return out, nil
}
