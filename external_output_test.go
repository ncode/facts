package facts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestStrictExternalOutput(t *testing.T) {
	for _, opts := range [][]Option{{WithExternalFormat("")}, {WithExternalFormat("yaml")}, {WithExternalFormat(ExternalAuto), WithExternalFormat(JSONOnly)}, {WithExternalFormat(JSONOnly), WithExternalFormat(ExternalAuto)}} {
		if _, err := New(opts...); err == nil {
			t.Fatal("invalid options accepted")
		}
	}
	dir := t.TempDir()
	path := collectorFile(t, dir, "collector")
	writeTestFile(t, dir, "malformed.json", "{")
	writeTestFile(t, dir, "static.yaml", "static: true")
	var output string
	var logs bytes.Buffer
	runner := WithExternalExecutor(func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
		io.WriteString(stderr, "private-marker")
		_, err := io.WriteString(out, output)
		return err
	})
	logger := WithLogger(slog.New(slog.NewTextHandler(&logs, nil)))
	eng := inventoryEngine(t, WithExternalDirs(dir), runner, logger, WithExternalFormat(JSONOnly), WithExternalFormat(JSONOnly))
	for _, output = range []string{"", "null", "1", "[]", "x=y", "x: y", "{", "{}{}", "{} trailing", `{"private-marker\u0000":1}`, `{"leaked":1,"private-marker":{"v":"\u0000"}}`, "{\"x\":\"\xff\"}"} {
		snap, err := eng.Discover(t.Context())
		var failure *ExternalError
		if !errors.Is(err, ErrExternalDecode) || !errors.As(err, &failure) || failure.Source != filepath.Base(path) || strings.Contains(err.Error(), "private-marker") || len(snap.Tree()) != 1 || snap.Tree()["static"] != true {
			t.Fatalf("%q: tree=%v error=%v", output, snap.Tree(), err)
		}
	}
	output = `{"site":1,"site.private-marker":2}`
	if _, err := eng.Discover(t.Context()); err != nil || strings.Contains(logs.String(), "private-marker") {
		t.Errorf("collision error=%v logs=%s", err, logs.String())
	}
	output = `{"nested":{"key":"\u0000","key":"ok"}}`
	if _, err := eng.Discover(t.Context()); !errors.Is(err, ErrExternalDecode) {
		t.Errorf("overwritten null byte error = %v", err)
	}
	output = `{"literal":"\\u0000"}`
	if _, err := eng.Discover(t.Context()); err != nil {
		t.Errorf("escaped literal: %v", err)
	}
	output = "{}"
	if _, err := eng.Discover(t.Context()); err != nil {
		t.Fatal(err)
	}
	output = " " + `{"SITE":[9007199254740993,null,{"nested":true}]}` + "\n"
	snap, err := eng.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	values := snap.Tree()["site"].([]any)
	if values[0] != int64(9007199254740993) || values[1] != nil || values[2].(map[string]any)["nested"] != true {
		t.Fatal(values)
	}
	output = "site=ok"
	snap, err = inventoryEngine(t, WithExternalDirs(dir), runner, logger).Discover(t.Context())
	if err != nil || snap.Tree()["site"] != "ok" || !strings.Contains(logs.String(), "stderr") || strings.Contains(logs.String(), "private-marker") {
		t.Fatalf("compatibility: %v %v %s", snap.Tree(), err, logs.String())
	}
}

func TestExternalErrors(t *testing.T) {
	dir := t.TempDir()
	collectorFile(t, dir, "collector")
	t.Setenv("FACTS_test_marker", "private-marker")
	for _, kind := range []error{ErrNoExternalSource, ErrExternalSelection, ErrExternalExecution, ErrExternalOutputLimit} {
		var opt Option
		switch kind {
		case ErrNoExternalSource, ErrExternalSelection:
			opt = WithExternalSelector(func(context.Context, []ExternalSource) ([]ExternalSourceID, error) {
				return nil, fmt.Errorf("private-marker: %w", kind)
			})
		default:
			opt = WithExternalExecutor(func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
				if kind == ErrExternalOutputLimit {
					_, _ = stderr.Write(make([]byte, 1<<20+1))
				}
				return errors.New(os.Getenv("FACTS_test_marker"))
			})
		}
		_, err := inventoryEngine(t, WithExternalDirs(dir), opt).Discover(t.Context())
		var failure *ExternalError
		if !errors.Is(err, kind) || !errors.As(err, &failure) || failure.Kind != kind || strings.Contains(err.Error(), "private-marker") || errors.Unwrap(failure) != nil {
			t.Fatalf("want %v, got %v", kind, err)
		}
	}
}

func TestExternalCommandFirstCause(t *testing.T) {
	dir := t.TempDir()
	collectorFile(t, dir, "collector")
	for _, tc := range []struct {
		name   string
		parent time.Duration
		want   error
	}{
		{"local", 31 * time.Second, ErrExternalTimeout}, {"overflow", time.Second, ErrExternalOutputLimit}, {"parent", time.Second, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), tc.parent)
				defer cancel()
				run := WithExternalExecutor(func(cmd context.Context, _ ExternalSource, out, stderr io.Writer) error {
					if tc.want == ErrExternalOutputLimit {
						out.Write(make([]byte, 1<<20+1))
					}
					<-cmd.Done()
					<-ctx.Done()
					if tc.want == nil {
						out.Write(make([]byte, 1<<20+1))
					}
					return cmd.Err()
				})
				_, err := inventoryEngine(t, WithExternalDirs(dir), run).Discover(ctx)
				if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrExternalTimeout) != (tc.want == ErrExternalTimeout) || errors.Is(err, ErrExternalOutputLimit) != (tc.want == ErrExternalOutputLimit) {
					t.Fatalf("want %v plus parent, got %v", tc.want, err)
				}
			})
		})
	}
}

func TestExternalFormatCaches(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("requires POSIX shell")
	}
	for _, ttl := range []string{"collector", "site"} {
		for _, first := range []ExternalFormat{ExternalAuto, JSONOnly} {
			t.Run(ttl+"/"+string(first), func(t *testing.T) {
				dir := t.TempDir()
				path := collectorFile(t, dir, "collector")
				_, defaults := cacheDefaults(t)
				opts := []Option{WithExternalDirs(dir), WithConfigFile(writeTTLConfig(t, ttl)), WithCache(), WithCacheNamespace("format"), defaults}
				second := JSONOnly
				if first == JSONOnly {
					second = ExternalAuto
				}
				for i, format := range []ExternalFormat{first, second, first, second} {
					script := fmt.Sprintf("#!/bin/sh\necho '{\"site\":\"step%d\"}'\n", i)
					if err := os.WriteFile(path, []byte(script), 0700); err != nil {
						t.Fatal(err)
					}
					eng := inventoryEngine(t, append(opts, WithExternalFormat(format))...)
					snap, err := eng.Discover(t.Context())
					if err != nil || snap.Tree()["site"] != fmt.Sprintf("step%d", i%2) {
						t.Fatalf("step %d: %v, %v", i, snap.Tree(), err)
					}
				}
				if err := os.WriteFile(path, []byte("#!/bin/sh\necho invalid\n"), 0700); err != nil {
					t.Fatal(err)
				}
				_, err := inventoryEngine(t, append(opts, WithExternalFormat(JSONOnly))...).Discover(t.Context())
				if errors.Is(err, ErrExternalDecode) != (ttl == "site") {
					t.Fatalf("strict hit or validation = %v", err)
				}
			})
		}
	}
}

func TestConcurrentStrictFailures(t *testing.T) {
	dir := t.TempDir()
	collectorFile(t, dir, "a")
	collectorFile(t, dir, "b")
	type badKey struct{}
	eng := inventoryEngine(t, WithExternalDirs(dir), WithExternalFormat(JSONOnly), WithExternalExecutor(func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
		if ctx.Value(badKey{}) == true {
			if strings.HasPrefix(filepath.Base(s.Path), "a") {
				return errors.New("failed")
			}
			return nil
		}
		_, err := io.WriteString(out, `{"ok":true}`)
		return err
	}))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			bad := i%2 == 0
			snap, err := eng.Discover(context.WithValue(t.Context(), badKey{}, bad))
			if errors.Is(err, ErrExternalDecode) != bad || errors.Is(err, ErrExternalExecution) != bad || (snap.Tree()["ok"] == true) == bad {
				t.Errorf("bad=%v, tree=%v, err=%v", bad, snap.Tree(), err)
			}
		})
	}
	wg.Wait()
}

func TestStaticScannerFailureCategory(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "limit.txt", strings.Repeat("x", 1<<20))
	_, err := inventoryEngine(t, WithExternalDirs(dir)).Discover(t.Context())
	if !errors.Is(err, ErrExternalDecode) {
		t.Fatalf("scanner failure = %v", err)
	}
}

func TestWrappedExecutorLimit(t *testing.T) {
	dir := t.TempDir()
	collectorFile(t, dir, "collector")
	eng := inventoryEngine(t, WithExternalDirs(dir), WithExternalExecutor(func(context.Context, ExternalSource, io.Writer, io.Writer) error {
		return fmt.Errorf("private-marker: %w", ErrExternalOutputLimit)
	}))
	_, err := eng.Discover(t.Context())
	if !errors.Is(err, ErrExternalOutputLimit) || strings.Contains(err.Error(), "private-marker") {
		t.Fatalf("wrapped limit: %v", err)
	}
}
