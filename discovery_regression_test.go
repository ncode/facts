package facts

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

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
	redirectCacheDir(t)
	eng, err := New(WithCache(), WithConfigFile(writeTTLConfig(t, "sample")),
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
	cache := redirectCacheDir(t)
	conf := filepath.Join(t.TempDir(), "facts.conf")
	err := os.WriteFile(conf, []byte(`facts : {
		disable : ["sample.private"]
		ttls : [{"sample" : "30 days"}]
	}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sourceErr := errors.New("fixture resolver failed")
	eng, err := New(WithCache(), WithConfigFile(conf),
		WithFact("sample", func(context.Context) (any, error) {
			return map[string]any{"public": "ok", "private": "blocked"}, nil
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
	want := map[string]any{"sample": map[string]any{"public": "ok"}}
	if got := snap.Tree(); !reflect.DeepEqual(got, want) {
		t.Errorf("partial tree = %#v, want %#v", got, want)
	}
	if _, err := snap.Value("sample.private.label"); !errors.Is(err, ErrFactNotFound) {
		t.Errorf("lookup of disabled descendant returned %v", err)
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
	cache := redirectCacheDir(t)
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
	eng, err := New(WithCache(), WithExternalDirs(dir), WithConfigFile(writeTTLConfig(t, "z.txt")))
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
			cache := redirectCacheDir(t)
			dir := t.TempDir()
			path := filepath.Join(dir, fixture.name)
			conf := writeTTLConfig(t, fixture.name)
			eng, err := New(WithCache(), WithExternalDirs(dir), WithConfigFile(conf))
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
	redirectCacheDir(t)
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
	eng, err := New(WithCache(), WithExternalDirs(dir), WithConfigFile(writeTTLConfig(t, "z.json")))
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
	redirectCacheDir(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source.json"), []byte(`{"sample":{"origin":"external"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(WithExternalDirs(dir), WithCache(), WithConfigFile(writeTTLConfig(t, "sample")),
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
