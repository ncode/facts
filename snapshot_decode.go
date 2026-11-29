package facts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode"
)

// Keep ordinary slice and dynamic decodes on their single-pass path.
func containsFixedArray(target reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[target] {
		return false
	}
	seen[target] = true
	switch target.Kind() {
	case reflect.Array:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return containsFixedArray(target.Elem(), seen)
	case reflect.Struct:
		for i := range target.NumField() {
			if containsFixedArray(target.Field(i).Type, seen) {
				return true
			}
		}
	}
	return false
}

func validateDecodeShape(encoded []byte, target reflect.Type) error {
	var wire any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&wire); err != nil {
		return err
	}
	return checkDecodeShape(wire, target, "$", make(map[reflect.Type][]decodeField))
}

func checkDecodeShape(value any, target reflect.Type, path string, fields map[reflect.Type][]decodeField) error {
	unmarshaler := reflect.TypeFor[json.Unmarshaler]()
	if target.Implements(unmarshaler) || reflect.PointerTo(target).Implements(unmarshaler) {
		return nil
	}
	if value == nil {
		switch target.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice:
			return nil
		default:
			return fmt.Errorf("null at %s cannot be decoded into %s", path, target)
		}
	}
	if target.Kind() == reflect.Pointer {
		return checkDecodeShape(value, target.Elem(), path, fields)
	}
	switch value := value.(type) {
	case []any:
		switch target.Kind() {
		case reflect.Array:
			if len(value) != target.Len() {
				return fmt.Errorf("array at %s has length %d, want %d for %s", path, len(value), target.Len(), target)
			}
		case reflect.Slice:
		default:
			return nil
		}
		for i, item := range value {
			if err := checkDecodeShape(item, target.Elem(), fmt.Sprintf("%s[%d]", path, i), fields); err != nil {
				return err
			}
		}
	case map[string]any:
		var members []decodeField
		switch target.Kind() {
		case reflect.Map:
		case reflect.Struct:
			var ok bool
			members, ok = fields[target]
			if !ok {
				members = decodeFields(target)
				fields[target] = members
			}
		default:
			return nil
		}
		for key, item := range value {
			var fieldType reflect.Type
			if target.Kind() == reflect.Map {
				fieldType = target.Elem()
			} else {
				for _, field := range members {
					if field.name == key {
						fieldType = field.typ
						break
					}
					if fieldType == nil && strings.EqualFold(field.name, key) {
						fieldType = field.typ
					}
				}
			}
			if fieldType != nil {
				if err := checkDecodeShape(item, fieldType, fmt.Sprintf("%s[%q]", path, key), fields); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type decodeField struct {
	name   string
	typ    reflect.Type
	depth  int
	tagged bool
}

// Embedded members follow encoding/json's shallowest-field and tag precedence.
func decodeFields(target reflect.Type) []decodeField {
	var candidates []decodeField
	var gather func(reflect.Type, []reflect.Type)
	gather = func(typ reflect.Type, parents []reflect.Type) {
		if slices.Contains(parents, typ) {
			return
		}
		for i := range typ.NumField() {
			field := typ.Field(i)
			underlying := field.Type
			if underlying.Kind() == reflect.Pointer {
				underlying = underlying.Elem()
			}
			embedded := field.Anonymous && underlying.Kind() == reflect.Struct
			if !field.IsExported() && !embedded || field.Tag.Get("json") == "-" {
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if strings.IndexFunc(name, func(r rune) bool {
				return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r)
			}) >= 0 {
				name = ""
			}
			if name == "" && embedded {
				gather(underlying, append(parents, typ))
				continue
			}
			tagged := name != ""
			if !tagged {
				name = field.Name
			}
			candidates = append(candidates, decodeField{name, field.Type, len(parents), tagged})
		}
	}
	gather(target, nil)
	best := make(map[string]int)
	ambiguous := make(map[string]bool)
	for i, field := range candidates {
		j, ok := best[field.name]
		if !ok || field.depth < candidates[j].depth ||
			field.depth == candidates[j].depth && field.tagged && !candidates[j].tagged {
			best[field.name] = i
			ambiguous[field.name] = false
		} else if field.depth == candidates[j].depth && field.tagged == candidates[j].tagged {
			ambiguous[field.name] = true
		}
	}
	out := make([]decodeField, 0, len(best))
	for i, field := range candidates {
		if best[field.name] == i && !ambiguous[field.name] {
			out = append(out, field)
		}
	}
	return out
}
