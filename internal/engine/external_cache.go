package engine

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

const externalCacheVersion = 2

type externalCacheWrite struct {
	path  string
	facts []ResolvedFact
}

type externalSourceCache struct {
	Version int                  `yaml:"version"`
	Facts   []externalCachedFact `yaml:"facts"`
}

type externalCachedFact struct {
	Name  string    `yaml:"name"`
	Value yaml.Node `yaml:"value"`
}

func (fc *FactCache) externalSourcePath(source string, disabled map[string]bool) (string, time.Duration) {
	if fc == nil || fc.dir == "" {
		return "", 0
	}
	ttl := fc.ttls[filepath.Base(source)]
	if ttl <= 0 {
		return "", 0
	}
	absolute, err := filepath.Abs(source)
	if err != nil {
		return "", 0
	}
	key := sha256.Sum256(fmt.Appendf(nil, "%q %q", absolute, cacheDisablePolicy(disabled)))
	return filepath.Join(fc.dir, ".external", fmt.Sprintf("%x", key)), ttl
}

func cacheDisablePolicy(disabled map[string]bool) []string {
	policy := make([]string, 0, len(disabled))
	for name, blocked := range disabled {
		policy = append(policy, fmt.Sprintf("%q=%t", name, blocked))
	}
	sort.Strings(policy)
	return policy
}

func readExternalSource(path string, ttl time.Duration) ([]ResolvedFact, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || !info.ModTime().Add(ttl).After(time.Now()) {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var entry externalSourceCache
	if err := decoder.Decode(&entry); err != nil || entry.Version != externalCacheVersion || entry.Facts == nil {
		return nil, false
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return nil, false
	}
	facts := make([]ResolvedFact, 0, len(entry.Facts))
	for _, fact := range entry.Facts {
		if fact.Name == "" || validateExternalString(fact.Name) != nil {
			return nil, false
		}
		value, err := decodeExternalCacheValue(&fact.Value)
		if err != nil || CustomValueContainsNullByte(value) {
			return nil, false
		}
		facts = append(facts, ResolvedFact{Name: fact.Name, Value: value, Type: "external"})
	}
	return facts, true
}

func (fc *FactCache) writeExternalSource(write externalCacheWrite) error {
	entry := externalSourceCache{Version: externalCacheVersion, Facts: make([]externalCachedFact, 0, len(write.facts))}
	for _, fact := range write.facts {
		node, err := encodeExternalCacheValue(fact.Value)
		if err != nil {
			return err
		}
		entry.Facts = append(entry.Facts, externalCachedFact{Name: fact.Name, Value: *node})
	}
	data, err := yaml.Marshal(entry)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(write.path), 0o700); err != nil {
		if warnCacheWriteFailure(err, fc.logger()) {
			return nil
		}
		return err
	}
	err = writeCacheFile(write.path, data, 0o600)
	if warnCacheWriteFailure(err, fc.logger()) {
		return nil
	}
	return err
}

func encodeExternalCacheValue(value any) (*yaml.Node, error) {
	node := new(yaml.Node)
	switch v := value.(type) {
	case int:
		*node = yaml.Node{Kind: yaml.ScalarNode, Tag: "!int", Value: strconv.Itoa(v)}
	case int64:
		*node = yaml.Node{Kind: yaml.ScalarNode, Tag: "!int64", Value: strconv.FormatInt(v, 10)}
	case uint64:
		*node = yaml.Node{Kind: yaml.ScalarNode, Tag: "!uint64", Value: strconv.FormatUint(v, 10)}
	case float64:
		*node = yaml.Node{Kind: yaml.ScalarNode, Tag: "!float64", Value: strconv.FormatFloat(v, 'g', -1, 64)}
	case int8, int16, int32, uint, uint8, uint16, uint32, float32:
		*node = yaml.Node{Kind: yaml.ScalarNode, Tag: "!" + reflect.TypeOf(v).Name(), Value: fmt.Sprint(v)}
	case []string:
		if err := node.Encode(v); err != nil {
			return nil, err
		}
		node.Tag = "!strings"
	case []int:
		if err := node.Encode(v); err != nil {
			return nil, err
		}
		node.Tag = "!ints"
	case []any:
		node.Kind, node.Tag = yaml.SequenceNode, "!!seq"
		for _, item := range v {
			child, err := encodeExternalCacheValue(item)
			if err != nil {
				return nil, err
			}
			node.Content = append(node.Content, child)
		}
	case map[string]any, map[any]any:
		node.Kind, node.Tag = yaml.MappingNode, "!!map"
		items := reflect.ValueOf(v).MapRange()
		for items.Next() {
			key, err := encodeExternalCacheValue(items.Key().Interface())
			if err != nil {
				return nil, err
			}
			child, err := encodeExternalCacheValue(items.Value().Interface())
			if err != nil {
				return nil, err
			}
			node.Content = append(node.Content, key, child)
		}
	default:
		if err := node.Encode(value); err != nil {
			return nil, err
		}
	}
	return node, nil
}

func decodeExternalCacheValue(node *yaml.Node) (any, error) {
	switch node.Kind {
	case yaml.ScalarNode:
		switch node.Tag {
		case "!int":
			return strconv.Atoi(node.Value)
		case "!int64":
			return strconv.ParseInt(node.Value, 10, 64)
		case "!uint64":
			return strconv.ParseUint(node.Value, 10, 64)
		case "!float64":
			return strconv.ParseFloat(node.Value, 64)
		case "!float32":
			value, err := strconv.ParseFloat(node.Value, 32)
			return float32(value), err
		case "!int8":
			value, err := strconv.ParseInt(node.Value, 10, 8)
			return int8(value), err
		case "!int16":
			value, err := strconv.ParseInt(node.Value, 10, 16)
			return int16(value), err
		case "!int32":
			value, err := strconv.ParseInt(node.Value, 10, 32)
			return int32(value), err
		case "!uint":
			value, err := strconv.ParseUint(node.Value, 10, strconv.IntSize)
			return uint(value), err
		case "!uint8":
			value, err := strconv.ParseUint(node.Value, 10, 8)
			return uint8(value), err
		case "!uint16":
			value, err := strconv.ParseUint(node.Value, 10, 16)
			return uint16(value), err
		case "!uint32":
			value, err := strconv.ParseUint(node.Value, 10, 32)
			return uint32(value), err
		default:
			var value any
			err := node.Decode(&value)
			return value, err
		}
	case yaml.SequenceNode:
		switch node.Tag {
		case "!strings":
			var values []string
			err := node.Decode(&values)
			return values, err
		case "!ints":
			var values []int
			err := node.Decode(&values)
			return values, err
		}
		list := make([]any, len(node.Content))
		for i, child := range node.Content {
			value, err := decodeExternalCacheValue(child)
			if err != nil {
				return nil, err
			}
			list[i] = value
		}
		return list, nil
	case yaml.MappingNode:
		return decodeExternalCacheMap(node.Content)
	}
	return nil, errors.New("invalid cached external value")
}

func decodeExternalCacheMap(nodes []*yaml.Node) (any, error) {
	if len(nodes)%2 != 0 {
		return nil, errors.New("invalid cached external map")
	}
	values := make(map[any]any, len(nodes)/2)
	allStrings := true
	for i := 0; i < len(nodes); i += 2 {
		key, err := decodeExternalCacheValue(nodes[i])
		if err != nil || key != nil && !reflect.TypeOf(key).Comparable() {
			return nil, errors.New("invalid cached external map key")
		}
		if _, exists := values[key]; exists {
			return nil, errors.New("duplicate cached external map key")
		}
		if _, ok := key.(string); !ok {
			allStrings = false
		}
		child, err := decodeExternalCacheValue(nodes[i+1])
		if err != nil {
			return nil, err
		}
		values[key] = child
	}
	if !allStrings {
		return values, nil
	}
	strings := make(map[string]any, len(values))
	for key, value := range values {
		strings[key.(string)] = value
	}
	return strings, nil
}
