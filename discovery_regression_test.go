package facts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

func TestDiscover_gatesDisabledRegisteredResolvers(t *testing.T) {
	for _, test := range []struct {
		name, disable string
		wantCalls     int
	}{
		{"direct", "audit.node", 0},
		{"ancestor", "audit", 0},
		{"group", "audit_group", 0},
		{"descendant", "audit.node.hidden", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, defaults := cacheDefaults(t)
			config := filepath.Join(t.TempDir(), "facts.conf")
			contents := fmt.Appendf(nil, `facts : { disable : [%q, "packages"], ttls : [{"audit.node":"1 hour"}] }
fact-groups : { audit_group : ["audit.node"] }`, test.disable)
			if err := os.WriteFile(config, contents, 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			eng, err := New(defaults, WithConfigFile(config), WithCache(), WithCacheNamespace("fixture"),
				WithFact("audit.node", func(context.Context) (any, error) {
					calls++
					return map[string]any{"public": "visible", "hidden": "omitted"}, nil
				}))
			if err != nil {
				t.Fatal(err)
			}
			for _, queries := range [][]string{nil, {"audit.node"}} {
				snap, err := eng.Discover(t.Context(), queries...)
				if err != nil {
					t.Fatal(err)
				}
				node, err := snap.Value("audit.node")
				if test.wantCalls == 0 {
					if !errors.Is(err, ErrFactNotFound) {
						t.Errorf("disabled value = %#v, %v, want missing", node, err)
					}
				} else if !reflect.DeepEqual(node, map[string]any{"public": "visible"}) || err != nil {
					t.Errorf("partially disabled value = %#v, %v", node, err)
				}
			}
			if test.wantCalls == 0 && calls != 0 || test.wantCalls != 0 && calls == 0 {
				t.Errorf("callback invoked %d times, want resolution allowed = %t", calls, test.wantCalls != 0)
			}
		})
	}
}

func TestDiscover_resolvedNilWinsPrecedence(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "override.json"), []byte(`{"audit_override":null,"audit_parent.child":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(WithExternalDirs(dir),
		WithFact("facterversion", func(context.Context) (any, error) { return nil, nil }),
		WithFact("audit_override", func(context.Context) (any, error) {
			return map[string]any{"child": "lower"}, nil
		}),
		WithFact("audit_parent", func(context.Context) (any, error) {
			return map[string]any{"child": map[string]any{"sub": "lower"}, "peer": "retained"}, nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"facterversion", "audit_override", "audit_override.child", "audit_parent.child"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"facterversion", "audit_override"} {
			if value, err := snap.Value(name); value != nil || err != nil {
				t.Errorf("%s = %#v, %v, want resolved nil", name, value, err)
			}
			if value, err := As[*string](snap, name); value != nil || err != nil {
				t.Errorf("As(%s) = %v, %v, want nil", name, value, err)
			}
			if value, ok := snap.Tree()[name]; !ok || value != nil {
				t.Errorf("Tree()[%s] = %#v, %t, want present nil", name, value, ok)
			}
		}
		if value, err := snap.Value("audit_override.child"); !errors.Is(err, ErrFactNotFound) {
			t.Errorf("replaced child = %#v, %v, want missing", value, err)
		}
		if value, err := snap.Value("audit_parent.child"); value != nil || err != nil {
			t.Errorf("dotted nil override = %#v, %v, want resolved nil", value, err)
		}
		if value, err := snap.Value("audit_parent.child.sub"); !errors.Is(err, ErrFactNotFound) {
			t.Errorf("dotted overridden descendant = %#v, %v, want missing", value, err)
		}
		if value, err := snap.Value("audit_parent.peer"); value != "retained" || err != nil {
			t.Errorf("dotted override sibling = %#v, %v, want retained", value, err)
		}
	}
}

func TestDiscover_filenameCachePreservesNumericTypes(t *testing.T) {
	for _, test := range []struct {
		filename string
		wire     string
	}{
		{"numeric.json", `{"numeric":{"values":[1.0,9007199254740993,18446744073709551615]}}`},
		{"numeric.yaml", "numeric:\n  values: [1.0, 9007199254740993, 18446744073709551615]\n"},
		{"numeric.sh", "#!/bin/sh\nprintf 'numeric:\\n  values: [1.0, 9007199254740993, 18446744073709551615]\\n'\n"},
	} {
		t.Run(test.filename, func(t *testing.T) {
			if test.filename == "numeric.sh" && (runtime.GOOS == "windows" || runtime.GOOS == "plan9") {
				t.Skip("requires a POSIX shell")
			}
			_, defaults := cacheDefaults(t)
			dir := t.TempDir()
			path := filepath.Join(dir, test.filename)
			if err := os.WriteFile(path, []byte(test.wire), 0o700); err != nil {
				t.Fatal(err)
			}
			eng, err := New(defaults, WithExternalDirs(dir), WithCache(), WithConfigFile(writeTTLConfig(t, test.filename)))
			if err != nil {
				t.Fatal(err)
			}
			var cold any
			for run := range 2 {
				snap, err := eng.Discover(t.Context(), "numeric.values")
				if err != nil {
					t.Fatal(err)
				}
				got, err := snap.Value("numeric.values")
				if err != nil {
					t.Fatal(err)
				}
				values := got.([]any)
				if values[0] != float64(1) || fmt.Sprint(values[1]) != "9007199254740993" || values[2] != uint64(math.MaxUint64) {
					t.Errorf("run %d values = %#v, want exact numeric values", run, values)
				}
				if run == 0 {
					cold = values
					if err := os.WriteFile(path, []byte("changed source\n"), 0o700); err != nil {
						t.Fatal(err)
					}
				} else if !reflect.DeepEqual(got, cold) {
					t.Errorf("warm = %#v, cold = %#v", got, cold)
				}
			}
		})
	}
}

func TestDiscover_indexedDisablePreservesPositions(t *testing.T) {
	d := t.TempDir()
	source := filepath.Join(d, "services.json")
	config := filepath.Join(t.TempDir(), "facts.conf")
	if err := os.WriteFile(source, []byte(`{"audit_services":[{"label":"hidden","keep":true},{"label":"masked"},null,{"label":"visible"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(`facts : { disable : ["audit_services.0.label","audit_services.1"]
ttls : [{"services.json" : "1 hour"}] }`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, defaults := cacheDefaults(t)
	eng, err := New(defaults, WithExternalDirs(d), WithConfigFile(config), WithCache())
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"audit_services"}, {"audit_services.+01", "audit_services.3.label"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"audit_services.0.label", "audit_services.1", "audit_services.+01"} {
			if value, err := snap.Value(name); !errors.Is(err, ErrFactNotFound) {
				t.Errorf("%s = %#v, %v, want missing", name, value, err)
			}
		}
		if value, err := snap.Value("audit_services.3.label"); err != nil || value != "visible" {
			t.Errorf("retained sibling = %#v, %v", value, err)
		}
		if value, err := snap.Value("audit_services.2"); err != nil || value != nil {
			t.Errorf("ordinary null = %#v, %v", value, err)
		}
		list := snap.Tree()["audit_services"].([]any)
		if len(list) != 4 || list[1] != nil {
			t.Errorf("list = %#v, want masked index with unchanged length", list)
		}
		if first := list[0].(map[string]any); len(first) != 1 || first["keep"] != true {
			t.Errorf("first element = %#v, want just the retained field", first)
		}
	}
}

func TestDiscover_disablePrunesOnlyTheNamedPath(t *testing.T) {
	config := filepath.Join(t.TempDir(), "facts.conf")
	if err := os.WriteFile(config, []byte(`facts : { disable : [
		"audit.left.name", "audit.empty.absent", "audit.flags.0", "audit.array.1",
		"audit.mixed.+01"
	] }`), 0o600); err != nil {
		t.Fatal(err)
	}
	shared := map[string]any{"name": "retained"}
	value := map[string]any{
		"left": shared, "right": shared, "empty": map[string]any{},
		"flags": []bool{true, false}, "array": [2]int{4, 7},
		"untouched": [2]bool{false, true}, "Mixed": []bool{false, true},
	}
	eng, err := New(WithConfigFile(config), WithFact("audit", func(context.Context) (any, error) {
		return value, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"audit.right.name", "audit.flags", "audit.array", "audit.untouched.1"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		for query, want := range map[string]any{
			"audit.right.name": "retained", "audit.empty": map[string]any{},
			"audit.flags": []any{nil, false}, "audit.array": []any{4, nil},
			"audit.untouched.1": true, "audit.Mixed": []any{false, nil},
		} {
			if got, err := snap.Value(query); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%q = %#v, %v, want %#v", query, got, err, want)
			}
		}
		for _, query := range []string{"audit.left.name", "audit.flags.+00", "audit.array.01", "audit.Mixed.1"} {
			if got, err := snap.Value(query); !errors.Is(err, ErrFactNotFound) {
				t.Errorf("%q = %#v, %v, want missing", query, got, err)
			}
		}
	}
	if shared["name"] != "retained" || !value["flags"].([]bool)[0] || value["array"].([2]int)[1] != 7 {
		t.Fatalf("discovery modified the resolver source: %#v", value)
	}
}

func TestDiscover_visibleFlatValueWinsLookup(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "parent.json"), []byte(`{"inventory":{"branch":{"leaf":"nested","other":"only nested"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	const name = "inventory.branch.leaf"
	eng, err := New(WithExternalDirs(d), WithFact(name, func(context.Context) (any, error) { return "flat", nil }))
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {name, "inventory.branch.other"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		if snap.Tree()[name] != "flat" || maps.Collect(snap.All())[name] != "flat" {
			t.Error("flat key absent from the visible tree")
		}
		if got, err := As[string](snap, name); err != nil || got != "flat" {
			t.Errorf("As = %q, %v, want flat", got, err)
		}
	}
}

func TestDiscover_mixedYAMLKeyAliasesAreUnambiguous(t *testing.T) {
	dir := t.TempDir()
	data := "path:\n  ambiguous:\n    1: integer\n    !!float 1.0: decimal\n    2: unique\n  exact:\n    01: integer\n    !!float 1.0: decimal\n    \"1\": literal\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(WithExternalDirs(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{{"path"}, {"path.ambiguous.1", "path.ambiguous.2", "path.exact.1"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := snap.Value("path.ambiguous.1"); !errors.Is(err, ErrFactNotFound) {
			t.Errorf("ambiguous key = %#v, %v, want missing", got, err)
		}
		for key, want := range map[string]string{"path.ambiguous.2": "unique", "path.exact.1": "literal"} {
			if got, err := snap.Value(key); err != nil || got != want {
				t.Errorf("%s = %#v, %v, want %q", key, got, err, want)
			}
		}
	}
}

func TestDiscover_masksArrayInVisibleFlatFact(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "services.json")
	if err := os.WriteFile(source, []byte(`{"flat.services":["blocked",null]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "parent.json"), []byte(`{"flat":{"branch":"visible"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(t.TempDir(), "facts.conf")
	if err := os.WriteFile(conf, []byte(`facts : { disable : ["flat.services.0"] }`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(WithConfigFile(conf), WithExternalDirs(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"flat.services"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		if value, err := snap.Value("flat.services.00"); !errors.Is(err, ErrFactNotFound) {
			t.Errorf("masked index = %#v, %v, want missing", value, err)
		}
		if value, err := snap.Value("flat.services.01"); err != nil || value != nil {
			t.Errorf("ordinary null = %#v, %v, want found nil", value, err)
		}
	}
}

func TestDiscover_registeredCycles(t *testing.T) {
	const child = "FACTS_TEST_REGISTERED_CYCLES"
	if os.Getenv(child) != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDiscover_registeredCycles$")
		cmd.Env = append(os.Environ(), child+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			// An unfixed test process can emit a large stack trace.
			t.Fatalf("cycle check failed: %v\n%.3000s", err, out)
		}
		return
	}
	debug.SetMaxStack(1 << 20)
	root := map[string]any{"label": "original"}
	root["self"] = root
	list := []any{nil}
	list[0] = list
	type node struct{ Next *node }
	pointer := new(node)
	pointer.Next = pointer
	shared := map[string]any{"value": "shared"}
	typedMap := map[string]string{"value": "typed"}
	mixed := map[string]any{}
	mixed["pointer"] = &mixed
	invalid := map[string]any{"bad": "\x00"}
	invalid["self"] = invalid
	value := map[string]any{
		"map": root, "slice": list, "pointer": pointer,
		"acyclic": []any{shared, shared},
		"typed":   []any{typedMap, &typedMap},
		"mixed":   mixed,
	}
	_, defaults := cacheDefaults(t)
	eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(writeTTLConfig(t, "sample")),
		WithFact("sample", func(context.Context) (any, error) { return value, nil }),
		WithFact("invalid", func(context.Context) (any, error) { return invalid, nil }))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "sample", "invalid")
	var unsupported *json.UnsupportedValueError
	if !errors.As(err, &unsupported) {
		t.Errorf("Discover error = %v, want cache encoding error", err)
	}
	root["label"] = "changed at source"
	lookedUp, err := snap.Value("sample")
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []any{snap.Tree()["sample"], maps.Collect(snap.All())["sample"], lookedUp} {
		got := result.(map[string]any)
		copied := got["map"].(map[string]any)
		if copied["label"] != "original" {
			t.Fatal("copy exposed a mutation")
		}
		copied["self"].(map[string]any)["label"] = "changed copy"
		if copied["label"] != "changed copy" {
			t.Fatal("copy lost its map cycle")
		}
		copiedList := got["slice"].([]any)
		copiedList[0].([]any)[0] = "changed copy"
		if copiedList[0] != "changed copy" {
			t.Fatal("copy lost its slice cycle")
		}
		copiedPointer := got["pointer"].(*node)
		if copiedPointer == pointer || copiedPointer.Next != copiedPointer {
			t.Fatal("copy lost its pointer cycle")
		}
		copiedTyped := got["typed"].([]any)
		if m := *copiedTyped[1].(*map[string]string); m["value"] != "typed" {
			t.Fatal("copy lost a typed map behind a pointer")
		}
		copiedMixed := got["mixed"].(map[string]any)
		(*copiedMixed["pointer"].(*map[string]any))["label"] = "copied"
		if copiedMixed["label"] != "copied" {
			t.Fatal("copy lost its map-to-pointer cycle")
		}
	}
	if got, err := snap.Value("invalid"); err != nil || got != nil {
		t.Errorf("null-byte validation returned %v, %v", got, err)
	}
	if got, err := As[map[string]any](snap, "sample.map"); got != nil || err == nil {
		t.Errorf("cyclic As returned a value or omitted the error")
	}
	if got, err := As[[]map[string]string](snap, "sample.acyclic"); err != nil || len(got) != 2 || got[1]["value"] != "shared" {
		t.Errorf("acyclic As = %v, %v", got, err)
	}
}

func TestDiscover_appliesDisableAndSelectionToCancelledSnapshot(t *testing.T) {
	cache, defaults := cacheDefaults(t)
	conf := filepath.Join(t.TempDir(), "facts.conf")
	err := os.WriteFile(conf, []byte(`facts : {
		disable : ["sample.private", "sample.array.0"]
		ttls : [{"sample" : "30 days"}]
	}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sourceErr := errors.New("fixture resolver failed")
	eng, err := New(defaults, WithCache(), WithCacheNamespace("fixture"), WithConfigFile(conf),
		WithFact("sample", func(context.Context) (any, error) {
			return map[string]any{"public": "ok", "private": "blocked", "array": []any{"masked", "visible"}}, nil
		}),
		WithFact("sample.private.label", cachingResolver("blocked")),
		WithFact("unrelated", cachingResolver("outside query")),
		WithFact("failed", func(context.Context) (any, error) { return nil, sourceErr }),
		WithFact("stop", func(context.Context) (any, error) { cancel(); return nil, nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(ctx, "sample", "sample.private.label")
	if !errors.Is(err, context.Canceled) || !errors.Is(err, sourceErr) {
		t.Fatalf("Discover returned %v, want cancellation and source error", err)
	}
	want := map[string]any{"sample": map[string]any{"public": "ok", "array": []any{nil, "visible"}}}
	if got := snap.Tree(); !reflect.DeepEqual(got, want) {
		t.Errorf("partial tree = %#v, want %#v", got, want)
	}
	if _, err := snap.Value("sample.private.label"); !errors.Is(err, ErrFactNotFound) {
		t.Errorf("lookup of disabled descendant returned %v", err)
	}
	if _, err := snap.Value("sample.array.00"); !errors.Is(err, ErrFactNotFound) {
		t.Errorf("lookup of disabled array element returned %v", err)
	}
	files, err := os.ReadDir(cache)
	if err != nil || len(files) != 0 {
		t.Errorf("cache directory = %v, %v, want empty", files, err)
	}
}

func TestDiscover_appliesQueryAfterExternalCancellation(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("requires a POSIX shell")
	}
	cache, defaults := cacheDefaults(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "z.txt"), []byte("sample=ready\nunrelated=unused\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.sh"), []byte(`#!/bin/sh
: > "$FACTS_TEST_READY_FILE"
exec sleep 10
`), 0o700); err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(t.TempDir(), "ready")
	t.Setenv("FACTS_TEST_READY_FILE", ready)
	eng, err := New(defaults, WithCache(), WithExternalDirs(dir), WithConfigFile(writeTTLConfig(t, "z.txt")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go func() {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if _, err := os.Stat(ready); err == nil {
					cancel()
					return
				}
			}
		}
	}()
	snap, err := eng.Discover(ctx, "sample")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Discover returned %v, want cancellation from executable startup", err)
	}
	if got := snap.Tree(); !maps.Equal(got, map[string]any{"sample": "ready"}) {
		t.Errorf("partial tree = %#v", got)
	}
	if files, err := os.ReadDir(cache); err != nil || len(files) != 0 {
		t.Errorf("cancelled discovery cache = %v, %v, want empty", files, err)
	}
}

func TestDiscover_cachesCompleteExternalSourceByFilename(t *testing.T) {
	for _, fixture := range []struct{ name, before, after string }{
		{"source.json", `{"sample_first":"before","sample_second":"before"}`, `{"sample_first":"after","sample_second":"after"}`},
		{"source.sh", "#!/bin/sh\nprintf 'sample_first=before\\nsample_second=before\\n'\n", "#!/bin/sh\nprintf 'sample_first=after\\nsample_second=after\\n'\n"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			if fixture.name == "source.sh" && (runtime.GOOS == "windows" || runtime.GOOS == "plan9") {
				t.Skip("requires a POSIX shell")
			}
			cache, defaults := cacheDefaults(t)
			dir := t.TempDir()
			path := filepath.Join(dir, fixture.name)
			conf := writeTTLConfig(t, fixture.name)
			eng, err := New(defaults, WithCache(), WithExternalDirs(dir), WithConfigFile(conf))
			if err != nil {
				t.Fatal(err)
			}
			write := func(data string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			assertValue := func(name, want string) {
				t.Helper()
				snap, err := eng.Discover(t.Context(), name)
				if err != nil {
					t.Fatal(err)
				}
				if got, err := snap.Value(name); err != nil || got != want {
					t.Errorf("Value(%s) = %v, %v, want %q", name, got, err, want)
				}
			}
			write(fixture.before)
			assertValue("sample_first", "before")
			write(fixture.after)
			assertValue("sample_second", "before")
			past := time.Now().Add(-31 * 24 * time.Hour)
			err = filepath.WalkDir(cache, func(name string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				return os.Chtimes(name, past, past)
			})
			if err != nil {
				t.Fatal(err)
			}
			assertValue("sample_second", "after")
		})
	}
}

func TestDiscover_filenameCacheKeepsSourcesSeparateDuringProjection(t *testing.T) {
	_, defaults := cacheDefaults(t)
	dir := t.TempDir()
	parent := filepath.Join(dir, "z.json")
	child := filepath.Join(dir, "a.json")
	for path, data := range map[string]string{
		parent: `{"sample":{"own":"retained"}}`,
		child:  `{"sample.child":"from other file"}`,
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	eng, err := New(defaults, WithCache(), WithExternalDirs(dir), WithConfigFile(writeTTLConfig(t, "z.json")))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if value, err := snap.Value("sample.child"); err != nil || value != "from other file" {
		t.Fatalf("cold sibling = %v, %v", value, err)
	}
	if err := os.Remove(child); err != nil {
		t.Fatal(err)
	}
	snap, err = eng.Discover(t.Context(), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if value, err := snap.Value("sample.child"); !errors.Is(err, ErrFactNotFound) {
		t.Errorf("removed source leaked through another file's cache: %v, %v", value, err)
	}
}

func TestDiscover_structuredWinnerAcrossSnapshotViews(t *testing.T) {
	_, defaults := cacheDefaults(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source.json"), []byte(`{"sample":{"origin":"external"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(defaults, WithExternalDirs(dir), WithCache(), WithCacheNamespace("fixture"), WithConfigFile(writeTTLConfig(t, "sample")),
		WithFact("sample", func(context.Context) (any, error) {
			return map[string]any{"origin": "registered", "losing_key": true}, nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range [][]string{nil, {"sample.origin", "sample.losing_key"}} {
		snap, err := eng.Discover(t.Context(), query...)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"origin": "external"}
		for name, got := range map[string]any{"Tree": snap.Tree()["sample"], "All": maps.Collect(snap.All())["sample"]} {
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s sample = %#v, want %#v", name, got, want)
			}
		}
		if got, err := snap.Value("sample.origin"); err != nil || got != "external" {
			t.Errorf("Value(sample.origin) = %v, %v", got, err)
		}
		if _, err := snap.Value("sample.losing_key"); !errors.Is(err, ErrFactNotFound) {
			t.Errorf("losing key lookup returned %v", err)
		}
		if got, err := As[map[string]string](snap, "sample"); err != nil || !maps.Equal(got, map[string]string{"origin": "external"}) {
			t.Errorf("As(sample) = %v, %v", got, err)
		}
	}
}

func TestDiscover_nestedExternalMapWinsOverRegisteredChild(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "source.json", `{"os.release":{"major":"external","only_external":true},"os.sample":{"origin":"external"},"os.example.branch":{"origin":"external"}}`)
	eng, err := New(
		WithExternalDirs(dir),
		WithFact("os.release", func(context.Context) (any, error) {
			return map[string]any{"major": "registered"}, nil
		}),
		WithFact("os.release.registered_leaf", func(context.Context) (any, error) {
			return "registered", nil
		}),
		WithFact("os.sample.registered_leaf", func(context.Context) (any, error) {
			return "registered", nil
		}),
		WithFact("os.example", func(context.Context) (any, error) {
			return map[string]any{"branch": map[string]any{"origin": "registered"}}, nil
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"major": "external", "only_external": true}
	for _, queries := range [][]string{nil, {"os.release", "os.sample", "os.example.branch"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := snap.Value("os.release"); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Discover(%v) os.release = %#v, %v, want %#v", queries, got, err, want)
		}
		wantSample := map[string]any{"origin": "external"}
		if got, err := snap.Value("os.sample"); err != nil || !reflect.DeepEqual(got, wantSample) {
			t.Errorf("Discover(%v) os.sample = %#v, %v, want %#v", queries, got, err, wantSample)
		}
		if got, err := snap.Value("os.example.branch"); err != nil || !reflect.DeepEqual(got, wantSample) {
			t.Errorf("Discover(%v) os.example.branch = %#v, %v, want %#v", queries, got, err, wantSample)
		}
	}
}

func TestDiscover_distinguishesFlatFactFromMixedCaseChild(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "source.json", `{"inventory":{"BuildID":"mixed"}}`)
	eng, err := New(WithExternalDirs(dir), WithFact("inventory.buildid", func(context.Context) (any, error) {
		return "flat", nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"Inventory.BuildID", "inventory.buildid"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{"Inventory.BuildID": "mixed", "inventory.buildid": "flat"} {
			if got, err := snap.Value(name); err != nil || got != want {
				t.Errorf("Discover(%v) Value(%s) = %v, %v, want %s", queries, name, got, err, want)
			}
		}
	}
}

func TestDiscover_queriesPreserveExactChildCase(t *testing.T) {
	eng, err := New(WithFact("os.sample", func(context.Context) (any, error) {
		return map[string]any{"BuildID": "mixed", "buildid": "lowercase"}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, queries := range [][]string{nil, {"OS.Sample.BuildID", "os.sample.buildid"}} {
		snap, err := eng.Discover(t.Context(), queries...)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := As[string](snap, "OS.Sample.BuildID"); err != nil || got != "mixed" {
			t.Errorf("Discover(%v) BuildID = %q, %v, want mixed", queries, got, err)
		}
		if got, err := snap.Value("os.sample.buildid"); err != nil || got != "lowercase" {
			t.Errorf("Discover(%v) buildid = %v, %v, want lowercase", queries, got, err)
		}
	}
}

func TestDiscover_preservesTypedNilCollections(t *testing.T) {
	eng, err := New(
		WithFact("path", func(context.Context) (any, error) {
			return map[string]any{"nil_map": map[string]string(nil), "empty_list": []any{}}, nil
		}),
		WithFact("os", func(context.Context) (any, error) { return []any(nil), nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "path", "os")
	if err != nil {
		t.Fatal(err)
	}
	value, err := snap.Value("os")
	if list, ok := value.([]any); err != nil || !ok || list != nil {
		t.Errorf("Value(os) = %#v, %v, want typed nil list", value, err)
	}
	if got, err := As[[]any](snap, "os"); err != nil || got != nil {
		t.Errorf("As(os) = %#v, %v, want nil list", got, err)
	}
	if got, err := As[map[string]any](snap, "path.nil_map"); err != nil || got != nil {
		t.Errorf("As(path.nil_map) = %#v, %v, want nil map", got, err)
	}
	if got, err := As[[]any](snap, "path.empty_list"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("As(path.empty_list) = %#v, %v, want non-nil empty list", got, err)
	}
}

func TestDiscover_typedRowFields(t *testing.T) {
	type key string
	type row map[key]string
	rows := [2]row{{"Label": "hidden", "size": "small"}, {"Label": "visible"}}
	config := filepath.Join(t.TempDir(), "facts.conf")
	if err := os.WriteFile(config, []byte(`facts : { disable : ["path.0.label"] }`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(WithConfigFile(config), WithFact("path", func(context.Context) (any, error) {
		return rows, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "path")
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{"path.0.size": "small", "path.1.Label": "visible"} {
		if got, err := snap.Value(query); got != want || err != nil {
			t.Errorf("%s = %v, %v, want %s", query, got, err, want)
		}
	}
	got, err := As[[]row](snap, "path")
	if err != nil || !reflect.DeepEqual(got, []row{{"size": "small"}, {"Label": "visible"}}) {
		t.Errorf("parent rows = %#v, %v", got, err)
	}
	if rows[0]["Label"] != "hidden" {
		t.Error("registered row was modified")
	}
}

func TestDiscover_nestedScalarReplacesLowerPriorityMap(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "source.json", `{"os.fixture.field":"external"}`)
	eng, err := New(WithExternalDirs(dir), WithFact("os.fixture", func(context.Context) (any, error) {
		return map[string]any{"field": map[string]any{"stale": true}}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "os.fixture")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := snap.Value("os.fixture.field"); got != "external" || err != nil {
		t.Errorf("field = %#v, %v", got, err)
	}
}

func TestAs_normalizesMixedMapsInTypedRows(t *testing.T) {
	type mixedRow map[any]any
	rows := [1]map[string]any{{"data": mixedRow{1: "one"}}}
	eng, err := New(WithFact("path", func(context.Context) (any, error) { return rows, nil }))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "path")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := snap.Value("path.0.data.1"); got != "one" || err != nil {
		t.Errorf("mixed row lookup = %v, %v", got, err)
	}
	got, err := As[[]map[string]map[string]string](snap, "path")
	if err != nil || len(got) != 1 || got[0]["data"]["1"] != "one" {
		t.Errorf("rows = %#v, %v", got, err)
	}
}

func TestDiscoverLiteralRetainsStructuredSiblings(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	snap, err := e.Discover(t.Context(), "os.name")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := snap.Value("os.family"); err != nil {
		t.Fatalf("scoped snapshot lost os.family: %v", err)
	}
}
