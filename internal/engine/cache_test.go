package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNamedCacheGroupMembersExpireIndependently(t *testing.T) {
	dir := t.TempDir()
	cache := NewFactCache(dir, []FactTTL{{Fact: "pair", TTL: "1 hour"}},
		[]FactGroup{{Name: "pair", Facts: []string{"first", "second"}}}, nil)
	apply := func(name, value string) string {
		t.Helper()
		facts := []ResolvedFact{{Name: name, Value: value, Type: "core"}}
		if err := cache.applyNamedCache(t.Context(), facts, "", false, nil); err != nil {
			t.Error(err)
		}
		return facts[0].Value.(string)
	}
	var workers sync.WaitGroup
	workers.Go(func() { apply("first", "saved first") })
	workers.Go(func() { apply("second", "saved second") })
	workers.Wait()
	for _, name := range []string{"first", "second", "first"} {
		if got := apply(name, "changed"); got != "saved "+name {
			t.Errorf("%s = %q, want surviving fresh record", name, got)
		}
	}
	siblingTime := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
	expired := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	members := filepath.Join(dir, ".members")
	entries, err := os.ReadDir(members)
	if err != nil || len(entries) != 2 {
		t.Fatalf("named members = %v, %v", entries, err)
	}
	var sibling string
	for _, entry := range entries {
		path := filepath.Join(members, entry.Name())
		when := expired
		if readNamedValueForTest(t, path) == "saved second" {
			sibling, when = path, siblingTime
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if got := apply("first", "refreshed"); got != "refreshed" {
		t.Errorf("expired member = %q", got)
	}
	if got := apply("second", "changed"); got != "saved second" {
		t.Errorf("fresh sibling = %q", got)
	}
	if info, err := os.Stat(sibling); err != nil || !info.ModTime().Equal(siblingTime) {
		t.Errorf("fresh sibling timestamp changed after independent refresh: %v, %v", info, err)
	}
}

func TestNamedCacheGroupPrecedence(t *testing.T) {
	cache := NewFactCache(t.TempDir(), []FactTTL{
		{Fact: "z-last", TTL: "1 hour"}, {Fact: "a-first", TTL: "1 minute"},
		{Fact: "specific", TTL: "1 day"}, {Fact: "node.direct", TTL: "2 hours"},
	}, []FactGroup{
		{Name: "z-last", Facts: []string{"node"}},
		{Name: "a-first", Facts: []string{"node"}},
		{Name: "specific", Facts: []string{"node.direct", "node.deeper.child"}},
	}, nil)
	for range 80 {
		for name, want := range map[string]string{
			"node.ordinary": "a-first", "node.direct": "node.direct", "node.deeper.child": "specific",
		} {
			if got, _, _ := cache.cacheGroupForFact(name); got != want {
				t.Fatalf("%s selects %q, want %q", name, got, want)
			}
		}
	}
}

func TestNewFactCacheDefaultsLoggerAndIgnoresInvalidTTLs(t *testing.T) {
	cache := NewFactCache(t.TempDir(), []FactTTL{
		{Fact: "os", TTL: "not a ttl"},
		{Fact: "networking", TTL: "1 hour"},
	}, nil, nil)

	if cache.logger() == nil {
		t.Fatal("logger() = nil, want discard logger")
	}
	if _, ok := cache.ttls["os"]; ok {
		t.Fatalf("ttls = %#v, want invalid os TTL ignored", cache.ttls)
	}
	if got, ok := cache.ttls["networking"]; !ok || got != time.Hour {
		t.Fatalf("ttls[networking] = %v, %v, want 1h true", got, ok)
	}
}

func TestFactCacheNilLoggerFallsBackToDiscardLogger(t *testing.T) {
	var cache *FactCache

	if cache.logger() == nil {
		t.Fatal("nil FactCache logger() = nil, want discard logger")
	}
}

func TestPlatformDefaultCachePathForSupportedPlatforms(t *testing.T) {
	tests := []struct {
		name        string
		goos        string
		programData string
		appData     string
		want        string
	}{
		{
			name: "linux",
			goos: "linux",
			want: "/opt/puppetlabs/facts/cache/cached_facts",
		},
		{
			name: "darwin",
			goos: "darwin",
			want: "/opt/puppetlabs/facts/cache/cached_facts",
		},
		{
			name: "freebsd",
			goos: "freebsd",
			want: "/opt/puppetlabs/facts/cache/cached_facts",
		},
		{
			name:        "windows ProgramData",
			goos:        "windows",
			programData: `C:\ProgramData`,
			want:        `C:\ProgramData/PuppetLabs/facts/cache/cached_facts`,
		},
		{
			name:    "windows APPDATA fallback",
			goos:    "windows",
			appData: `C:\Users\Alice\AppData\Roaming`,
			want:    `C:\Users\Alice\AppData\Roaming/PuppetLabs/facts/cache/cached_facts`,
		},
		{
			name: "windows without data dir",
			goos: "windows",
			want: "/opt/puppetlabs/facts/cache/cached_facts",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := platformDefaultCachePathFor(tt.goos, tt.programData, tt.appData)
			if got != tt.want {
				t.Fatalf("platformDefaultCachePathFor(%q) = %q, want %q", tt.goos, got, tt.want)
			}
		})
	}
}

func TestPlatformDefaultCachePathReadsCurrentWindowsEnvironment(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ProgramData and APPDATA are only used by the Windows cache path")
	}

	t.Setenv("ProgramData", `C:\ProgramData`)
	t.Setenv("APPDATA", `C:\Users\Alice\AppData\Roaming`)

	got := platformDefaultCachePath()
	want := `C:\ProgramData/PuppetLabs/facts/cache/cached_facts`
	if got != want {
		t.Fatalf("platformDefaultCachePath() = %q, want %q", got, want)
	}
}

func TestPlatformDefaultCachePathUsesDefaultPathOutsideWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows default path assertion")
	}
	t.Setenv("ProgramData", `C:\ProgramData`)
	t.Setenv("APPDATA", `C:\Users\Alice\AppData\Roaming`)

	got := platformDefaultCachePath()
	want := "/opt/puppetlabs/facts/cache/cached_facts"
	if got != want {
		t.Fatalf("platformDefaultCachePath() = %q, want %q", got, want)
	}
}

func TestDiscover_disabledFactIsNotServedFromFreshCache(t *testing.T) {
	cacheDir := t.TempDir()
	ttls := []FactTTL{{Fact: "networking", TTL: "1 hour"}}
	cache := NewFactCache(cacheDir, ttls, nil, discardLog())
	if err := cache.applyNamedCache(t.Context(), []ResolvedFact{{Name: "networking.hostname", Value: "cached-host"}}, "", false, nil); err != nil {
		t.Fatal(err)
	}
	oldDefaultCachePath := DefaultCachePath
	DefaultCachePath = func() string { return cacheDir }
	t.Cleanup(func() { DefaultCachePath = oldDefaultCachePath })

	eng, err := NewEngine(EngineConfig{
		UseCache:      true,
		ConfigLoaded:  true,
		Config:        Config{TTLs: ttls},
		ExtraDisabled: []string{"networking.hostname"},
	})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(context.Background(), "networking.hostname")
	if err != nil {
		t.Fatal(err)
	}

	if got, err := snap.Value("networking.hostname"); got != nil || !errors.Is(err, ErrFactNotFound) {
		t.Fatalf("Value(networking.hostname) = %#v, %v; want ErrFactNotFound, not cached value", got, err)
	}
}

func TestDiscover_prunedSubfactIsNotCached(t *testing.T) {
	cacheDir := t.TempDir()
	oldDefaultCachePath := DefaultCachePath
	DefaultCachePath = func() string { return cacheDir }
	t.Cleanup(func() { DefaultCachePath = oldDefaultCachePath })

	eng, err := NewEngine(EngineConfig{
		UseCache:       true,
		CacheNamespace: "fixture",
		ConfigLoaded:   true,
		Config: Config{
			Disabled: []string{"fixture_os.release"},
			TTLs:     []FactTTL{{Fact: "fixture_os", TTL: "1 hour"}},
		},
		Facts: []ProgrammaticFact{{Name: "fixture_os", Resolve: func(context.Context) (any, error) {
			return map[string]any{"release": "blocked", "name": "fixture"}, nil
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Discover(context.Background(), "fixture_os"); err != nil {
		t.Fatal(err)
	}

	members := filepath.Join(cacheDir, ".members")
	entries, err := os.ReadDir(members)
	if err != nil || len(entries) != 1 {
		t.Fatalf("named cache entries = %v, %v, want one", entries, err)
	}
	value := readNamedValueForTest(t, filepath.Join(members, entries[0].Name()))
	osFact, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("cached os = %#v, want object", value)
	}
	if _, ok := osFact["release"]; ok {
		t.Fatalf("cached os = %#v, want os.release pruned before cache write", osFact)
	}
}

func TestFactCache_cacheFactsReturnsNonPermissionMkdirError(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache-file")
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := NewFactCache(dir, []FactTTL{{Fact: "operating system", TTL: "1 hour"}}, nil, discardLog())

	err := cache.applyNamedCache(t.Context(), []ResolvedFact{{Name: "os", Value: "Ubuntu", Type: "core"}}, "", false, nil)
	if err == nil {
		t.Fatal("CacheFacts() err = nil, want mkdir error for file cache path")
	}
}

func TestWriteCacheFileWritesFinalFileAndRemovesTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "facts.cache")

	if err := writeCacheFile(path, []byte("cached"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "cached" {
		t.Fatalf("cache file content = %q, want cached", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); runtime.GOOS != "windows" && got != 0o600 {
		t.Fatalf("cache file mode = %v, want 0600", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "facts.cache" {
		t.Fatalf("cache dir entries = %#v, want only final cache file", entries)
	}
}

func TestWriteCacheFileReturnsErrorWhenParentIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "facts.cache")

	if err := writeCacheFile(path, []byte("cached"), 0o600); err == nil {
		t.Fatal("writeCacheFile() err = nil, want missing parent directory error")
	}
}

func TestWriteCacheFileCleansTempFileWhenRenameFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "facts.cache")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := writeCacheFile(path, []byte("cached"), 0o600); err == nil {
		t.Fatal("writeCacheFile() err = nil, want rename error for directory target")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "facts.cache" {
		t.Fatalf("cache dir entries = %#v, want only original directory target", entries)
	}
}

func TestFactCache_ignoresUnsafeCacheGroupNames(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "..", "outside-cache")
	cache := NewFactCache(
		dir,
		[]FactTTL{{Fact: "../outside-cache", TTL: "1 hour"}},
		nil,
		discardLog(),
	)

	if err := cache.applyNamedCache(t.Context(), []ResolvedFact{{Name: "../outside-cache", Value: "fixture", Type: "external"}}, "", true, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("outside cache path stat err = %v, want not exist", err)
	}
}

func TestSafeCacheGroupNameRejectsWindowsSpecialNames(t *testing.T) {
	unsafe := []string{"CON", "nul.txt", "COM1", "LPT9.log", "name.", "name "}
	for _, name := range unsafe {
		t.Run(name, func(t *testing.T) {
			if safeCacheGroupName(name) {
				t.Fatalf("safeCacheGroupName(%q) = true, want false", name)
			}
		})
	}
}

func TestWarnCacheWriteFailureIgnoresNonPermissionErrors(t *testing.T) {
	warnings := []string{}
	logger := captureLogger(nil, &warnings, nil)

	if warnCacheWriteFailure(os.ErrNotExist, logger) {
		t.Fatal("warnCacheWriteFailure(os.ErrNotExist) = true, want false")
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
}

func TestFactCache_cacheFactsWarnsWhenCacheFileCannotBeWrittenLikeRubyCacheManager(t *testing.T) {
	dir := t.TempDir()
	originalWriteFile := cacheWriteFile
	cacheWriteFile = func(string, []byte, os.FileMode) error { return os.ErrPermission }
	t.Cleanup(func() {
		cacheWriteFile = originalWriteFile
	})
	warnings := []string{}
	logger := captureLogger(nil, &warnings, nil)
	cache := NewFactCache(dir, []FactTTL{{Fact: "operating system", TTL: "1 hour"}}, nil, logger)

	if err := cache.applyNamedCache(t.Context(), []ResolvedFact{{Name: "os", Value: "Ubuntu", Type: "core"}}, "", false, nil); err != nil {
		t.Fatalf("CacheFacts() err = %v, want nil", err)
	}

	if len(warnings) != 1 {
		t.Fatalf("warnings = %#v, want one warning", warnings)
	}
	if !strings.Contains(warnings[0], "Could not write cache: ") {
		t.Fatalf("warning = %q, want cache write warning", warnings[0])
	}
}

func TestParseTTLDuration_matchesRubyUnits(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
	}{
		{input: "10000", want: 10 * time.Second},
		{input: "2000000 us", want: 2 * time.Second},
		{input: "1500 milliseconds", want: time.Second},
		{input: "2 seconds", want: 2 * time.Second},
		{input: "3 minutes", want: 3 * time.Minute},
		{input: "30 h", want: 30 * time.Hour},
		{input: "1 hour", want: time.Hour},
		{input: "1 day", want: 24 * time.Hour},
		{input: "10 ns", want: 0},
		{input: "1000000000 NANOSECOND", want: time.Second},
		{input: "1000000 MICROSECOND", want: time.Second},
		{input: "1000 MILLISECOND", want: time.Second},
		{input: "2 SECOND", want: 2 * time.Second},
		{input: "2 MINUTE", want: 2 * time.Minute},
		{input: "2 HOUR", want: 2 * time.Hour},
		{input: "2 DAY", want: 48 * time.Hour},
		{input: "1000000000 nanos", want: time.Second},
		{input: "1000000 micros", want: time.Second},
		{input: "1000 milis", want: time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, ok := parseTTLDuration(tt.input, nil)
			if !ok {
				t.Fatalf("parseTTLDuration(%q) ok = false, want true", tt.input)
			}
			if got != tt.want {
				t.Fatalf("parseTTLDuration(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestNewFactCache_usesCanonicalUnitsAndRejectsOverflow(t *testing.T) {
	cache := NewFactCache(t.TempDir(), []FactTTL{
		{Fact: "uppercase", TTL: "2 HOURS"},
		{Fact: "lowercase", TTL: "2 hours"},
		{Fact: "wide_amount", TTL: "10000000000000 ns"},
		{Fact: "overflow", TTL: "999999999999999999 hours"},
		{Fact: "invalid", TTL: "1 fortnight"},
	}, nil, discardLog())
	for name, want := range map[string]time.Duration{
		"uppercase": 2 * time.Hour, "lowercase": 2 * time.Hour, "wide_amount": 10000 * time.Second,
	} {
		if got := cache.ttls[name]; got != want {
			t.Errorf("TTL %s = %v, want %v", name, got, want)
		}
	}
	if len(cache.ttls) != 3 {
		t.Errorf("cache TTLs = %v, want three valid entries", cache.ttls)
	}
}

func TestParseTTLDuration_rejectsNegativeAndOverflowingValues(t *testing.T) {
	tooManyHours := strconv.FormatInt(int64((time.Duration(1<<63-1)/time.Hour)+1), 10) + " h"
	for _, input := range []string{"", "1 2 3", "abc seconds", "-1 seconds", "1 fortnight", tooManyHours} {
		t.Run(input, func(t *testing.T) {
			if got, ok := parseTTLDuration(input, nil); ok {
				t.Fatalf("parseTTLDuration(%q) = %v, true; want false", input, got)
			}
		})
	}
}

func writeJSONFile(t *testing.T, path string, data map[string]any) {
	t.Helper()
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func readNamedValueForTest(t *testing.T, path string) any {
	t.Helper()
	origin, _ := readJSONFile(t, path)["origin"].(string)
	value, ok := readNamedCache(path, origin, time.Hour)
	if !ok {
		t.Fatal("expected readable named cache entry")
	}
	return value
}

func TestNamedCache_refreshesEarlierUntypedEntries(t *testing.T) {
	fc := NewFactCache(t.TempDir(), []FactTTL{{Fact: "audit_fixture", TTL: "1 hour"}}, nil, discardLog())
	fact := ResolvedFact{Name: "audit_fixture", Value: float64(1), Type: "custom"}
	member := fc.namedMember(fact, "fixture", false, nil)
	if err := os.MkdirAll(filepath.Dir(member.path), 0o700); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, member.path, map[string]any{"version": 3, "origin": member.origin, "value": 42})
	facts := []ResolvedFact{fact}
	if err := fc.applyNamedCache(t.Context(), facts, "fixture", false, nil); err != nil {
		t.Fatal(err)
	}
	if got := readNamedValueForTest(t, member.path); got != float64(1) {
		t.Errorf("refreshed cache = %T %v", got, got)
	}
}
