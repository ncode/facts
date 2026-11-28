package engine

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"gopkg.in/yaml.v3"
)

const externalCacheVersion = 1

type externalCacheWrite struct {
	path  string
	facts []ResolvedFact
}

type externalSourceCache struct {
	Version int                  `yaml:"version"`
	Facts   []externalCachedFact `yaml:"facts"`
}

type externalCachedFact struct {
	Name  string `yaml:"name"`
	Value any    `yaml:"value"`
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
	policy := make([]string, 0, len(disabled))
	for name, blocked := range disabled {
		policy = append(policy, fmt.Sprintf("%q=%t", name, blocked))
	}
	sort.Strings(policy)
	key := sha256.Sum256(fmt.Appendf(nil, "%q %q", absolute, policy))
	return filepath.Join(fc.dir, ".external", fmt.Sprintf("%x", key)), ttl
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
		facts = append(facts, ResolvedFact{Name: fact.Name, Value: fact.Value, Type: "external"})
	}
	return facts, true
}

func (fc *FactCache) writeExternalSource(write externalCacheWrite) error {
	entry := externalSourceCache{Version: externalCacheVersion, Facts: make([]externalCachedFact, 0, len(write.facts))}
	for _, fact := range write.facts {
		entry.Facts = append(entry.Facts, externalCachedFact{Name: fact.Name, Value: fact.Value})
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
	err = cacheWriteFile(write.path, data, 0o600)
	if warnCacheWriteFailure(err, fc.logger()) {
		return nil
	}
	return err
}
