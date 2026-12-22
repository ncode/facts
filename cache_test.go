package facts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/ncode/facts/internal/app"
	"github.com/ncode/facts/internal/engine"
)

// cacheDefaults points one Engine at a temp persistent-cache location so
// WithCache exercises a real round trip without process-global mutation.
func cacheDefaults(t *testing.T) (string, Option) {
	t.Helper()
	dir := t.TempDir()
	return dir, func(cfg *engine.EngineConfig) error {
		cfg.Defaults = &engine.DiscoveryDefaults{CachePath: dir}
		return nil
	}
}

func TestWithCache_logsInvalidTTLUnitThroughDiscovery(t *testing.T) {
	cacheDir, defaults := cacheDefaults(t)
	config := writeTestFile(t, t.TempDir(), "facts.conf", `facts: { ttls: [{"facterversion": "1 fortnight"}] }`)
	var diagnostics bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&diagnostics, nil))
	eng, err := New(defaults, WithConfigFile(config), WithCache(), WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "facterversion")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := snap.Value("facterversion"); err != nil || got != engine.Version {
		t.Errorf("facterversion = %#v, %v, want resolved version", got, err)
	}
	if got := diagnostics.String(); !strings.Contains(got, "level=ERROR") || !strings.Contains(got, "Could not parse time unit fortnights") {
		t.Errorf("diagnostics = %q, want an invalid-unit error", got)
	}
	if entries, err := os.ReadDir(cacheDir); err != nil || len(entries) != 0 {
		t.Errorf("cache contents = %v, %v, want empty", entries, err)
	}
}

func TestWithCache_namedHitSkipsResolverAndPreservesTypes(t *testing.T) {
	cacheDir, defaults := cacheDefaults(t)
	want := map[string]any{"values": []any{int64(9007199254740993), uint64(math.MaxUint64), float64(1), int32(2), []string{"one"}}}
	calls := 0
	refreshErr := errors.New("unavailable")
	eng, err := New(defaults, WithConfigFile(writeTTLConfig(t, "audit_cache")), WithCache(), WithCacheNamespace("fixture"),
		WithFact("audit_cache", func(context.Context) (any, error) {
			calls++
			if calls > 1 {
				return nil, refreshErr
			}
			return want, nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		snap, err := eng.Discover(t.Context(), "audit_cache")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := snap.Value("audit_cache"); !reflect.DeepEqual(got, want) || err != nil {
			t.Errorf("cached value = %#v, %v, want %#v", got, err, want)
		}
	}
	if calls != 1 {
		t.Errorf("warm discovery invoked the resolver, total calls %d", calls)
	}
	dir := filepath.Join(cacheDir, ".members")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache contains %d entries, %v", len(entries), err)
	}
	expired := time.Now().Add(-60 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, entries[0].Name()), expired, expired); err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "audit_cache")
	if !errors.Is(err, refreshErr) || calls != 2 {
		t.Errorf("expired discovery = %v, %d calls", err, calls)
	}
	if got, err := snap.Value("audit_cache"); !errors.Is(err, ErrFactNotFound) {
		t.Errorf("expired value = %#v, %v", got, err)
	}
}

// writeTTLConfig writes a config file giving group a 30-day TTL, which is what
// opts that group into the cache.
func writeTTLConfig(t *testing.T, group string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "facter.conf")
	content := "facts : {\n  ttls : [\n    { \"" + group + "\" : \"30 days\" }\n  ],\n}"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readOnlyNamedCacheValue(t *testing.T, cacheDir string) any {
	t.Helper()
	dir := filepath.Join(cacheDir, ".members")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("named cache entries = %v, %v, want one", entries, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	payload, ok := data["value"].(string)
	if !ok {
		t.Fatal("expected encoded value")
	}
	var value any
	if err := yaml.Unmarshal([]byte(payload), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func seedCacheFile(t *testing.T, path string, data map[string]any) {
	t.Helper()
	data["cache_format_version"] = 1
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func cachingResolver(value string) func(context.Context) (any, error) {
	return func(context.Context) (any, error) { return value, nil }
}

func TestWithCache_isolatesIndependentResolvers(t *testing.T) {
	_, defaults := cacheDefaults(t)
	conf := writeTTLConfig(t, "sample")
	for _, want := range []string{"first", "second"} {
		eng, err := New(defaults, WithCache(), WithConfigFile(conf), WithFact("sample", cachingResolver(want)))
		if err != nil {
			t.Fatal(err)
		}
		snap, err := eng.Discover(t.Context(), "sample")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := snap.Value("sample"); err != nil || got != want {
			t.Errorf("snapshot = %v, %v, want %q", got, err, want)
		}
	}
	for _, want := range []string{"concurrent-first", "concurrent-second"} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			eng, err := New(defaults, WithCache(), WithCacheNamespace(want), WithConfigFile(conf), WithFact("sample", cachingResolver(want)))
			if err != nil {
				t.Fatal(err)
			}
			snap, err := eng.Discover(t.Context(), "sample")
			if err != nil {
				t.Fatal(err)
			}
			if value, err := snap.Value("sample"); err != nil || value != want {
				t.Errorf("value = %v, %v, want %s", value, err, want)
			}
		})
	}
}

func TestWithCache_namespaceAndCLICachesAreSeparate(t *testing.T) {
	_, defaults := cacheDefaults(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source.txt")
	conf := writeTTLConfig(t, "fixture_role")
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(source, []byte("fixture_role="+value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("library")
	eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(conf), WithExternalDirs(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Discover(t.Context(), "fixture_role"); err != nil {
		t.Fatal(err)
	}
	write("cli")
	var stdout, stderr bytes.Buffer
	if err := app.Run(&stdout, &stderr, []string{"--config", conf, "--external-dir", dir, "fixture_role"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "cli" {
		t.Errorf("CLI value = %q, want cli", got)
	}
	snap, err := eng.Discover(t.Context(), "fixture_role")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := snap.Value("fixture_role"); err != nil || got != "library" {
		t.Errorf("library warm value = %v, %v, want library", got, err)
	}
	for _, source := range []struct{ name, value string }{
		{"FACTER_fixture_role", "compat"},
		{"FACTS_fixture_role", "native"},
	} {
		t.Setenv(source.name, source.value)
		stdout.Reset()
		if err := app.Run(&stdout, &stderr, []string{"--config", conf, "--external-dir", dir, "fixture_role"}); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(stdout.String()); got != source.value {
			t.Errorf("CLI value = %q, want %q", got, source.value)
		}
	}
}

func TestWithCache_discardsLegacyEC2MetadataGroup(t *testing.T) {
	for _, query := range [][]string{nil, {"ec2_metadata.iam.info"}} {
		t.Run(fmt.Sprint(query), func(t *testing.T) {
			dir, defaults := cacheDefaults(t)
			conf := filepath.Join(t.TempDir(), "facts.conf")
			err := os.WriteFile(conf, []byte(`fact-groups : { inventory : [ec2_metadata, fixture_sibling] }
facts : { ttls : [ {"inventory" : "30 days"} ] }`), 0o600)
			if err != nil {
				t.Fatal(err)
			}
			seedCacheFile(t, filepath.Join(dir, "inventory"), map[string]any{
				"ec2_metadata": map[string]any{
					"iam": map[string]any{"info": "stale", "security-credentials": "fixture"},
				},
				"fixture_sibling": "cached",
			})
			eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(conf),
				WithFact("fixture_sibling", cachingResolver("fresh")),
				WithFact("ec2_metadata", func(context.Context) (any, error) {
					return map[string]any{"iam": map[string]any{"info": "fresh"}}, nil
				}))
			if err != nil {
				t.Fatal(err)
			}
			snap, err := eng.Discover(t.Context(), query...)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := snap.Value("ec2_metadata.iam.info"); err != nil || got != "fresh" {
				t.Errorf("metadata info = %v, %v, want fresh", got, err)
			}
			if _, err := snap.Value("ec2_metadata.iam.security-credentials"); !errors.Is(err, ErrFactNotFound) {
				t.Errorf("excluded metadata lookup error = %v", err)
			}
		})
	}
}

// TestWithCache_persistsResolvedFactToDisk proves the write half of the cache
// contract: opting in with WithCache and a TTL'd group causes Discover to
// persist the freshly resolved fact to the cache directory.
func TestWithCache_persistsResolvedFactToDisk(t *testing.T) {
	dir, defaults := cacheDefaults(t)
	conf := writeTTLConfig(t, "demo")

	eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(conf), WithFact("demo", cachingResolver("fresh")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Discover(context.Background()); err != nil {
		t.Fatalf("Discover() err = %v", err)
	}

	if value := readOnlyNamedCacheValue(t, dir); value != "fresh" {
		t.Fatalf("cached demo = %#v, want fresh", value)
	}
}

// TestWithCache_servesFreshCachedValueOverResolver proves the read half: when a
// fresh cache entry exists, WithCache returns the cached value instead of the
// freshly resolved one. A different resolver value makes the substitution
// observable.
func TestWithCache_sharesOnlyCompatibleNamespacedEntries(t *testing.T) {
	_, defaults := cacheDefaults(t)
	conf := writeTTLConfig(t, "demo")
	dir := t.TempDir()
	run := func(namespace, source, want string, useCache, external bool) {
		t.Helper()
		options := []Option{defaults, WithCacheNamespace(namespace), WithConfigFile(conf), WithFact("demo", cachingResolver(source))}
		if useCache {
			options = append(options, WithCache())
		}
		if external {
			options = append(options, WithExternalDirs(dir))
		}
		eng, err := New(options...)
		if err != nil {
			t.Fatal(err)
		}
		snap, err := eng.Discover(t.Context(), "demo")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := snap.Value("demo"); err != nil || got != want {
			t.Errorf("namespace %q returned %v, %v, want %s", namespace, got, err, want)
		}
	}
	run("one", "first", "first", true, false)
	run("one", "second", "first", true, false)
	run("two", "second", "second", true, false)
	run("one", "fresh", "fresh", false, false)
	if err := os.WriteFile(filepath.Join(dir, "source.json"), []byte(`{"demo":"external"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	run("one", "fresh", "external", true, true)
}

func TestWithCache_selectsQueriedFactsThroughEngineCachePath(t *testing.T) {
	_, defaults := cacheDefaults(t)
	conf := writeTTLConfig(t, "demo")
	newEngine := func(value string) *Engine {
		t.Helper()
		eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(conf),
			WithFact("demo", func(context.Context) (any, error) {
				return map[string]any{"child": value}, nil
			}),
			WithFact("other", cachingResolver("fresh")),
		)
		if err != nil {
			t.Fatal(err)
		}
		return eng
	}
	if _, err := newEngine("from-cache").Discover(t.Context()); err != nil {
		t.Fatal(err)
	}
	snap, err := newEngine("fresh").Discover(t.Context(), "demo.child")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := snap.Value("demo.child"); err != nil || got != "from-cache" {
		t.Errorf("Value(demo.child) = %v, %v, want cached value", got, err)
	}
	if _, err := snap.Value("other"); !errors.Is(err, ErrFactNotFound) {
		t.Errorf("unqueried fact returned %v", err)
	}
}

func TestWithCache_roundTripsExactIntegers(t *testing.T) {
	_, defaults := cacheDefaults(t)
	type numbers struct {
		Signed   int64
		Unsigned uint64
		Fraction float64
	}
	want := numbers{math.MinInt64, math.MaxUint64, 1.25}
	const large = int64(9007199254740993)
	eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(writeTTLConfig(t, "sample")),
		WithFact("sample", func(context.Context) (any, error) {
			return map[string]any{"nested": want, "scalar": large}, nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	for run := range 2 {
		snap, err := eng.Discover(t.Context(), "sample")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := As[numbers](snap, "sample.nested"); err != nil || got != want {
			t.Errorf("run %d: nested = %+v, %v, want %+v", run, got, err, want)
		}
		if got, err := As[int64](snap, "sample.scalar"); err != nil || got != large {
			t.Errorf("run %d: scalar = %d, %v, want %d", run, got, err, large)
		}
	}
}

func TestWithCache_preservesNamedExternalValues(t *testing.T) {
	_, defaults := cacheDefaults(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "source.yaml")
	if err := os.WriteFile(path, []byte("sample:\n  1: [1.0, before]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithExternalDirs(dir),
		WithConfigFile(writeTTLConfig(t, "sample")))
	if err != nil {
		t.Fatal(err)
	}
	want := map[any]any{1: []any{float64(1), "before"}}
	for run := range 2 {
		snap, err := eng.Discover(t.Context(), "sample")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := snap.Value("sample"); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("run %d: value = %#v, %v, want %#v", run, got, err, want)
		}
		if run == 0 {
			if err := os.WriteFile(path, []byte("sample: changed\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWithCache_filenameTTLControlsSourceFreshness(t *testing.T) {
	cacheDir, defaults := cacheDefaults(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source.json")
	conf := filepath.Join(t.TempDir(), "facts.conf")
	newEngine := func(filenameTTL string) *Engine {
		t.Helper()
		config := fmt.Appendf(nil, `facts : { ttls : [{"source.json":%q}, {"sample":"1 day"}] }`, filenameTTL)
		if err := os.WriteFile(conf, config, 0o600); err != nil {
			t.Fatal(err)
		}
		eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithExternalDirs(dir), WithConfigFile(conf))
		if err != nil {
			t.Fatal(err)
		}
		return eng
	}
	eng := newEngine("1 hour")
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(source, fmt.Appendf(nil, `{"sample":%q}`, value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	discover := func(want string) {
		t.Helper()
		snap, err := eng.Discover(t.Context(), "sample")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := snap.Value("sample"); err != nil || got != want {
			t.Errorf("value = %v, %v, want %q", got, err, want)
		}
	}
	write("original")
	discover("original")
	write("updated")
	discover("original")
	entries, err := os.ReadDir(filepath.Join(cacheDir, ".external"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("filename cache contains %d entries, %v, want one entry", len(entries), err)
	}
	stale := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Join(cacheDir, ".external", entries[0].Name()), stale, stale); err != nil {
		t.Fatal(err)
	}
	discover("updated")
	eng = newEngine("0 seconds")
	discover("updated")
	write("immediate")
	discover("immediate")
}

func TestWithCache_returnsRegisteredValuesWithoutAJSONRepresentation(t *testing.T) {
	_, defaults := cacheDefaults(t)
	want := map[any]any{1: "one"}
	eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(writeTTLConfig(t, "sample")),
		WithFact("sample", func(context.Context) (any, error) { return want, nil }))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := snap.Value("sample"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("value = %#v, %v, want %#v", got, err, want)
	}
}

func TestWithoutCoreFactsWarmCache(t *testing.T) {
	dir, defaults := cacheDefaults(t)
	opts := []Option{defaults, WithConfigFile(writeTTLConfig(t, "facterversion")), WithCache()}
	core, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := core.Discover(t.Context(), "facterversion"); err != nil {
		t.Fatal(err)
	}
	if got := readOnlyNamedCacheValue(t, dir); got != engine.Version {
		t.Fatalf("cached version = %v", got)
	}
	eng, err := New(append(opts, WithoutCoreFacts())...)
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"facterversion"}, {"facterversion", "facterversion"}, {"unknown"}, {"os.*"}, {"app.*"}, {"*"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := snap.Value("facterversion"); !errors.Is(err, ErrFactNotFound) {
			t.Fatalf("queries=%v, lookup error %v", queries, err)
		}
	}
}
