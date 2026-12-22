package facts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

func inventoryEngine(t *testing.T, opts ...Option) *Engine {
	t.Helper()
	eng, err := New(append([]Option{WithoutCoreFacts()}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return eng
}

func collectorFile(t *testing.T, dir, name string) string {
	t.Helper()
	t.Setenv("FACTER_EXTERNAL_FACTS_RUNNING", "")
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho site=original\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExternalSelection(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	first := collectorFile(t, a, "z")
	collectorFile(t, a, "a")
	last := collectorFile(t, b, "b")
	writeTestFile(t, a, "ignored.rb", "")
	writeTestFile(t, b, "data.json", `{"static":true}`)
	var calls []string
	var stale ExternalSourceID
	runner := WithExternalExecutor(func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
		calls = append(calls, s.Path)
		_, err := fmt.Fprintln(out, "site="+filepath.Base(s.Path))
		return err
	})
	for _, mode := range []string{"valid", "duplicate", "unknown", "stale", "reject", "cancel", "incomplete"} {
		calls = nil
		dirs := []string{a, a, b}
		if mode == "incomplete" {
			dirs = append(dirs, first)
		}
		ctx, cancel := context.WithCancel(t.Context())
		selector := WithExternalSelector(func(_ context.Context, s []ExternalSource) ([]ExternalSourceID, error) {
			if mode == "incomplete" || len(calls) != 0 || len(s) != 4 || s[0].Path != first || s[2].Kind != ExternalJSON || s[3].Path != last {
				t.Fatalf("%s candidates=%v calls=%v", mode, s, calls)
			}
			switch mode {
			case "reject":
				return []ExternalSourceID{s[0].ID}, errors.New("rejected")
			case "cancel":
				cancel()
			case "duplicate":
				return []ExternalSourceID{s[0].ID, s[0].ID}, nil
			case "unknown":
				return []ExternalSourceID{s[0].ID, {}}, nil
			case "stale":
				return []ExternalSourceID{stale}, nil
			}
			stale = s[0].ID
			slices.Reverse(s)
			s[0].Path = "changed"
			return []ExternalSourceID{s[0].ID, s[3].ID}, nil
		})
		eng := inventoryEngine(t, WithExternalDirs(dirs...), selector, runner, WithFact("keep", func(context.Context) (any, error) { return true, nil }))
		snap, err := eng.Discover(ctx)
		cancel()
		if mode == "valid" {
			if err != nil || !slices.Equal(calls, []string{first, last}) || snap.Tree()["site"] != filepath.Base(last) || snap.Tree()["static"] != nil {
				t.Fatalf("calls=%v tree=%v error=%v", calls, snap.Tree(), err)
			}
		} else if err == nil || len(calls) != 0 || len(snap.Tree()) > 1 || mode != "cancel" && snap.Tree()["keep"] != true || mode == "cancel" && !errors.Is(err, context.Canceled) {
			t.Fatalf("%s calls=%v tree=%v error=%v", mode, calls, snap.Tree(), err)
		}
	}
}

func TestExternalOptions(t *testing.T) {
	calls := 0
	selectFiles := WithExternalSelector(func(ctx context.Context, s []ExternalSource) ([]ExternalSourceID, error) {
		calls++
		if len(s) != 0 {
			t.Fatal(s)
		}
		return nil, nil
	})
	run := WithExternalExecutor(func(context.Context, ExternalSource, io.Writer, io.Writer) error {
		t.Fatal("unexpected execution")
		return nil
	})
	for _, opts := range [][]Option{{WithExternalSelector(nil)}, {WithExternalExecutor(nil)}, {selectFiles, selectFiles}, {run, run}} {
		if _, err := New(opts...); err == nil {
			t.Fatal("invalid options accepted")
		}
	}
	config := writeTestFile(t, t.TempDir(), "facts.conf", `global: { no-external-facts: true }`)
	for _, eng := range []*Engine{inventoryEngine(t, selectFiles), inventoryEngine(t, selectFiles, run, WithConfigFile(config))} {
		if _, err := eng.Discover(t.Context()); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("selector calls=%d", calls)
		}
	}
}

func TestCustomExecutorCaches(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("requires POSIX shell")
	}
	for _, ttl := range []string{"collector", "site"} {
		t.Run(ttl, func(t *testing.T) {
			dir := t.TempDir()
			collectorFile(t, dir, "collector")
			static := writeTestFile(t, dir, "data.json", `{"static":"old"}`)
			_, defaults := cacheDefaults(t)
			config := writeTestFile(t, t.TempDir(), "facts.conf", fmt.Sprintf(`facts: { ttls: [{%q:"1 day"},{"data.json":"1 day"}] }`, ttl))
			opts := []Option{defaults, WithConfigFile(config), WithCache(), WithCacheNamespace("fixture"), WithExternalDirs(dir)}
			original := inventoryEngine(t, opts...)
			calls := 0
			custom := inventoryEngine(t, append(opts, WithExternalExecutor(func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
				calls++
				fmt.Fprintf(out, "site=custom%d\n", calls)
				return nil
			}))...)
			for i, eng := range []*Engine{original, custom, custom, original} {
				want := []string{"original", "custom1", "custom2", "original"}[i]
				snap, err := eng.Discover(t.Context())
				if err != nil || snap.Tree()["site"] != want || snap.Tree()["static"] != "old" {
					t.Fatalf("step %d: %v %v", i, snap.Tree(), err)
				}
				if i == 0 {
					if err := os.WriteFile(static, []byte(`{"static":"new"}`), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			reject := inventoryEngine(t, append(opts, WithExternalSelector(func(context.Context, []ExternalSource) ([]ExternalSourceID, error) { return nil, errors.New("reject") }))...)
			if snap, err := reject.Discover(t.Context()); err == nil || len(snap.Tree()) != 0 {
				t.Fatalf("warm rejection = %v %v", snap.Tree(), err)
			}
		})
	}
}

func TestConcurrentExternalCallbacks(t *testing.T) {
	dir := t.TempDir()
	collectorFile(t, dir, "collector")
	type key struct{}
	eng := inventoryEngine(t, WithExternalDirs(dir), WithExternalSelector(func(ctx context.Context, s []ExternalSource) ([]ExternalSourceID, error) {
		if len(s) != 1 {
			return nil, errors.New("expected one candidate")
		}
		return []ExternalSourceID{s[0].ID}, nil
	}), WithExternalExecutor(func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
		_, err := fmt.Fprintf(out, "site=%s\n", ctx.Value(key{}))
		return err
	}))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			want := fmt.Sprint(i)
			snap, err := eng.Discover(context.WithValue(t.Context(), key{}, want))
			delete(snap.Tree(), "site")
			if err != nil || snap.Tree()["site"] != want {
				t.Errorf("want %s, got %v, %v", want, snap.Tree(), err)
			}
		})
	}
	wg.Wait()
}

func TestCustomExecutorPipeCleanupAndContinuation(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("requires POSIX shell")
	}
	dir := t.TempDir()
	failed := collectorFile(t, dir, "z")
	collectorFile(t, dir, "a")
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	var runErr error
	eng := inventoryEngine(t, WithExternalDirs(dir), WithExternalExecutor(func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
		if s.Path != failed {
			_, err := io.WriteString(out, "site=ready")
			return err
		}
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", `"$1" 2 & echo incomplete=yes`, "sh", sleep)
		cmd.WaitDelay = 100 * time.Millisecond
		cmd.Stdout, cmd.Stderr = out, stderr
		runErr = cmd.Run()
		return runErr
	}))
	start := time.Now()
	snap, err := eng.Discover(t.Context())
	if !errors.Is(runErr, exec.ErrWaitDelay) || err == nil || time.Since(start) >= 1500*time.Millisecond || snap.Tree()["site"] != "ready" || snap.Tree()["incomplete"] != nil {
		t.Fatalf("run=%v err=%v facts=%v elapsed=%v", runErr, err, snap.Tree(), time.Since(start))
	}
}
