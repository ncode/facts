package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const namedCacheVersion = 4

type namedCacheEntry struct {
	Version int    `json:"version"`
	Origin  string `json:"origin"`
	Value   string `json:"value"`
}

type namedCacheMember struct {
	path, origin string
	ttl          time.Duration
}

func (fc *FactCache) namedMember(fact ResolvedFact, namespace string, cli bool, policy []string) namedCacheMember {
	if fc == nil || fc.dir == "" {
		return namedCacheMember{}
	}
	group, ttl, ok := fc.cacheGroupForFact(fact.Name)
	if !ok || ttl <= 0 {
		return namedCacheMember{}
	}
	if !safeCacheGroupName(group) {
		fc.logger().Warn(fmt.Sprintf("Ignoring unsafe cache group name %q", group))
		return namedCacheMember{}
	}
	origin, ok := namedCacheOrigin(fact, namespace, cli)
	if !ok {
		return namedCacheMember{}
	}
	key := sha256.Sum256(fmt.Appendf(nil, "%q %q %q %q", group, fact.Name, origin, policy))
	return namedCacheMember{filepath.Join(fc.dir, ".members", fmt.Sprintf("%x", key)), origin, ttl}
}

func (m namedCacheMember) read() (any, bool) {
	if m.path == "" {
		return nil, false
	}
	return readNamedCache(m.path, m.origin, m.ttl)
}

// applyNamedCache substitutes eligible cache hits in place so source ordering
// stays identical across warm and cold discovery.
func (fc *FactCache) applyNamedCache(ctx context.Context, facts []ResolvedFact, namespace string, cli bool, disabled map[string]bool) error {
	if fc == nil || fc.dir == "" || len(fc.ttls) == 0 {
		return nil
	}
	winners := factWinnerIndexes(facts)
	policy := cacheDisablePolicy(disabled)
	var failures []error
	for i, fact := range facts {
		if ctx.Err() != nil {
			break
		}
		if fact.Value == nil || fact.cacheHit || winners[fact.Name] != i {
			continue
		}
		member := fc.namedMember(fact, namespace, cli, policy)
		if member.path == "" {
			continue
		}
		if value, ok := member.read(); ok && value != nil {
			facts[i].Value = value
			continue
		}
		if err := fc.writeNamedCache(member, fact.Value); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func namedCacheOrigin(fact ResolvedFact, namespace string, cli bool) (string, bool) {
	if fact.filenameTTL {
		return "", false
	}
	var scope string
	switch fact.Type {
	case "", "core":
		scope = "core"
		if fact.Name == "facterversion" {
			scope += ":" + Version
		}
	case "custom", "external":
		switch {
		case cli:
			scope = "cli"
		case namespace != "":
			scope = "library:" + namespace
		default:
			return "", false
		}
	default:
		return "", false
	}
	key := sha256.Sum256(fmt.Appendf(nil, "%q %q %q", scope, fact.Type, fact.source))
	return fmt.Sprintf("%x", key), true
}

func readNamedCache(path, origin string, ttl time.Duration) (any, bool) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !info.ModTime().Add(ttl).After(time.Now()) {
		return nil, false
	}
	decoder := json.NewDecoder(file)
	var entry namedCacheEntry
	if err := decoder.Decode(&entry); err != nil || entry.Version != namedCacheVersion || entry.Origin != origin || entry.Value == "" {
		return nil, false
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return nil, false
	}
	var document yaml.Node
	if yaml.Unmarshal([]byte(entry.Value), &document) != nil || len(document.Content) != 1 {
		return nil, false
	}
	value, err := decodeExternalCacheValue(document.Content[0])
	return value, err == nil && !CustomValueContainsNullByte(value)
}

func (fc *FactCache) writeNamedCache(member namedCacheMember, value any) error {
	if supported, err := namedValueSupported(value, make(map[deepCopyVisit]bool)); !supported || err != nil {
		return err
	}
	node, err := encodeExternalCacheValue(value)
	if err != nil {
		return err
	}
	decoded, err := decodeExternalCacheValue(node)
	if err != nil || !reflect.DeepEqual(value, decoded) {
		return nil
	}
	raw, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	data, err := json.Marshal(namedCacheEntry{Version: namedCacheVersion, Origin: member.origin, Value: string(raw)})
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(member.path), 0o755); err == nil {
		err = cacheWriteFile(member.path, data, 0o600)
	}
	if warnCacheWriteFailure(err, fc.logger()) {
		return nil
	}
	return err
}

func namedValueSupported(value any, active map[deepCopyVisit]bool) (bool, error) {
	rv := reflect.ValueOf(value)
	if visit, ok := deepCopyVisitFor(rv); ok {
		if active[visit] {
			return false, &json.UnsupportedValueError{Value: rv, Str: "cyclic named cache value"}
		}
		active[visit] = true
		defer delete(active, visit)
	}
	supported := true
	switch value.(type) {
	case nil, string, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, []string, []int, time.Time:
		return true, nil
	case []any:
		for i := range rv.Len() {
			ok, err := namedValueSupported(rv.Index(i).Interface(), active)
			if err != nil {
				return false, err
			}
			supported = supported && ok
		}
	case map[string]any, map[any]any:
		items := rv.MapRange()
		for items.Next() {
			for _, part := range []reflect.Value{items.Key(), items.Value()} {
				ok, err := namedValueSupported(part.Interface(), active)
				if err != nil {
					return false, err
				}
				supported = supported && ok
			}
		}
	default:
		return false, nil
	}
	return supported, nil
}

var cacheWriteFile = writeCacheFile

// DefaultCachePath returns the platform default directory for cached fact groups.
var DefaultCachePath = platformDefaultCachePath

// FactCache stores resolved values using operator-configured cache TTLs.
type FactCache struct {
	dir    string
	groups map[string]FactGroup
	ttls   map[string]time.Duration
	log    *slog.Logger
}

// NewFactCache returns a cache using configured TTLs and custom fact groups.
// Diagnostics (cache read/write failures, unsupported custom groups) are emitted
// to log; pass a discard logger to ignore them.
func NewFactCache(dir string, ttls []FactTTL, groups []FactGroup, log *slog.Logger) *FactCache {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	cache := &FactCache{
		dir:    dir,
		groups: make(map[string]FactGroup),
		ttls:   make(map[string]time.Duration),
		log:    log,
	}
	for _, group := range BuiltinFactGroups() {
		cache.groups[group.Name] = group
	}
	for _, group := range groups {
		cache.groups[group.Name] = group
	}
	for _, ttl := range ttls {
		duration, ok := parseTTLDuration(ttl.TTL, log)
		if ok {
			cache.ttls[ttl.Fact] = duration
		}
	}
	return cache
}

// logger returns the cache logger, defaulting to a discard logger so a
// zero-value FactCache never panics.
func (fc *FactCache) logger() *slog.Logger {
	if fc == nil || fc.log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return fc.log
}

func warnCacheWriteFailure(err error, log *slog.Logger) bool {
	if !errors.Is(err, os.ErrPermission) {
		return false
	}
	log.Warn(fmt.Sprintf("Could not write cache: %v", err))
	return true
}

func writeCacheFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (fc *FactCache) cacheGroupForFact(name string) (string, time.Duration, bool) {
	bestGroup := ""
	bestTTL := time.Duration(0)
	bestLen := -1
	bestDirect := false
	for group, ttl := range fc.ttls {
		consider := func(prefix string, direct bool) {
			if !factMatchesPrefix(name, prefix) || len(prefix) < bestLen {
				return
			}
			if len(prefix) == bestLen {
				if bestDirect && !direct || direct == bestDirect && group >= bestGroup {
					return
				}
			}
			bestGroup, bestTTL, bestLen, bestDirect = group, ttl, len(prefix), direct
		}
		if configured, ok := fc.groups[group]; ok {
			if group == name {
				consider(group, true)
			}
			for _, prefix := range configured.Facts {
				consider(prefix, false)
			}
		} else {
			consider(group, true)
		}
	}
	return bestGroup, bestTTL, bestLen >= 0
}

func factMatchesPrefix(name, prefix string) bool {
	return name == prefix || strings.HasPrefix(name, prefix+".")
}

func safeCacheGroupName(name string) bool {
	return name != "" &&
		name != "." &&
		name != ".." &&
		strings.TrimRight(name, ". ") == name &&
		filepath.Clean(name) == name &&
		!filepath.IsAbs(name) &&
		!strings.ContainsAny(name, `/\:`) &&
		!windowsReservedCacheName(name)
}

func windowsReservedCacheName(name string) bool {
	base := strings.ToUpper(name)
	if before, _, ok := strings.Cut(base, "."); ok {
		base = before
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && base[3] >= '1' && base[3] <= '9' {
		return strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")
	}
	return false
}

const rubyTTLUnits = "ns, nanos, nanoseconds, us, micros, microseconds, ms, milis, milliseconds, s, seconds, m, minutes, h, hours, d, days"

func parseTTLDuration(value string, log *slog.Logger) (time.Duration, bool) {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > 2 {
		return 0, false
	}
	amount, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || amount < 0 {
		return 0, false
	}
	unit := ""
	if len(fields) == 2 {
		unit = strings.ToLower(fields[1])
	}
	if len(unit) > 2 && !strings.HasSuffix(unit, "s") {
		unit += "s"
	}
	multiplier, ok := ttlUnitMultiplier(unit)
	if !ok {
		if log != nil {
			log.Error(fmt.Sprintf("Could not parse time unit %s (try %s)", unit, rubyTTLUnits))
		}
		return 0, false
	}
	if multiplier > 0 && time.Duration(amount) > time.Duration(1<<63-1)/multiplier {
		return 0, false
	}
	duration := time.Duration(amount) * multiplier
	if multiplier < time.Second {
		duration = duration.Truncate(time.Second)
	}
	return duration, true
}

func ttlUnitMultiplier(unit string) (time.Duration, bool) {
	switch unit {
	case "ns", "nanos", "nanoseconds":
		return time.Nanosecond, true
	case "us", "micros", "microseconds":
		return time.Microsecond, true
	case "", "ms", "milis", "milliseconds":
		return time.Millisecond, true
	case "s", "seconds":
		return time.Second, true
	case "m", "minutes":
		return time.Minute, true
	case "h", "hours":
		return time.Hour, true
	case "d", "days":
		return 24 * time.Hour, true
	default:
		return 0, false
	}
}

func platformDefaultCachePath() string {
	return platformDefaultCachePathFor(runtime.GOOS, os.Getenv("ProgramData"), os.Getenv("APPDATA"))
}

// platformDefaultCachePathFor mirrors Ruby Facter's default cache layout with
// the facter-named segment renamed to facts (ADR-0008). There is no compat
// read of the old facter-named location — caches regenerate.
func platformDefaultCachePathFor(goos, programData, appData string) string {
	if goos == "windows" {
		if dir := programData; dir != "" {
			return dir + "/PuppetLabs/facts/cache/cached_facts"
		}
		if dir := appData; dir != "" {
			return dir + "/PuppetLabs/facts/cache/cached_facts"
		}
	}
	return "/opt/puppetlabs/facts/cache/cached_facts"
}
