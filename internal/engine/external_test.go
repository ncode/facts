package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// loadExternalFactsForTest mirrors the deleted LoadExternalFacts facade
// field-for-field (CLI mode, env included, default host) so these tests keep
// exercising the CLI loader path through a stable in-package entry point.
func loadExternalFactsForTest(s *Session, dirs []string) ([]ResolvedFact, error) {
	return loadExternalFactsForTestWithBlocklist(s, dirs, nil)
}

func loadExternalFactsForTestWithBlocklist(s *Session, dirs []string, blocked map[string]bool) ([]ResolvedFact, error) {
	return externalFactLoader{
		s:          s,
		mode:       externalFactLoaderCLI,
		dirs:       dirs,
		blocked:    blocked,
		includeEnv: true,
	}.load()
}

type fakeExternalFactLoaderHost struct {
	externalFactOSHost

	goosValue         string
	env               []string
	recursive         bool
	openFunc          func(string) (io.ReadCloser, error)
	fileReadableFunc  func(string) bool
	runCommandFunc    func(context.Context, string, ...string) ([]byte, []byte, error)
	readDirFunc       func(string) ([]os.DirEntry, error)
	runCommandNames   []string
	runCommandArgsets [][]string
}

func (h *fakeExternalFactLoaderHost) goos() string {
	if h.goosValue != "" {
		return h.goosValue
	}
	return h.externalFactOSHost.goos()
}

func (h *fakeExternalFactLoaderHost) environ() []string {
	if h.env != nil {
		return slices.Clone(h.env)
	}
	return h.externalFactOSHost.environ()
}

func (h *fakeExternalFactLoaderHost) externalFactResolutionRunning() bool {
	return h.recursive
}

func (h *fakeExternalFactLoaderHost) open(path string) (io.ReadCloser, error) {
	if h.openFunc != nil {
		return h.openFunc(path)
	}
	return h.externalFactOSHost.open(path)
}

func (h *fakeExternalFactLoaderHost) fileReadable(path string) bool {
	if h.fileReadableFunc != nil {
		return h.fileReadableFunc(path)
	}
	return h.externalFactOSHost.fileReadable(path)
}

func (h *fakeExternalFactLoaderHost) runCommand(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	h.runCommandNames = append(h.runCommandNames, name)
	h.runCommandArgsets = append(h.runCommandArgsets, slices.Clone(args))
	if h.runCommandFunc != nil {
		return h.runCommandFunc(ctx, name, args...)
	}
	return h.externalFactOSHost.runCommand(ctx, name, args...)
}

func (h *fakeExternalFactLoaderHost) readDir(dir string) ([]os.DirEntry, error) {
	if h.readDirFunc != nil {
		return h.readDirFunc(dir)
	}
	return h.externalFactOSHost.readDir(dir)
}

type errorInfoDirEntry struct {
	name string
	err  error
}

func (de errorInfoDirEntry) Name() string               { return de.name }
func (de errorInfoDirEntry) IsDir() bool                { return false }
func (de errorInfoDirEntry) Type() os.FileMode          { return 0 }
func (de errorInfoDirEntry) Info() (os.FileInfo, error) { return nil, de.err }

func TestExternalFactFileReadableRequiresRegularFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "site.txt")
	if err := os.WriteFile(path, []byte("site=lab\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	host := externalFactOSHost{}
	if !host.fileReadable(path) {
		t.Fatalf("externalFactOSHost.fileReadable(%q) = false, want true", path)
	}
	if !fileReadable(path) {
		t.Fatalf("fileReadable(%q) = false, want true", path)
	}
	if host.fileReadable(dir) {
		t.Fatalf("externalFactOSHost.fileReadable(%q) = true, want false for directory", dir)
	}
	if fileReadable(dir) {
		t.Fatalf("fileReadable(%q) = true, want false for directory", dir)
	}
	if fileReadable(filepath.Join(dir, "missing.txt")) {
		t.Fatal("fileReadable(missing) = true, want false")
	}
}

func TestExternalFactLoader_cliModeIncludesEnvironmentAndSkipsExecutableFailures(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte("site=lab\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken_fact.exe"), []byte("ignored=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	host := &fakeExternalFactLoaderHost{
		goosValue: "windows",
		env:       []string{"FACTS_from_env=yes"},
		runCommandFunc: func(context.Context, string, ...string) ([]byte, []byte, error) {
			return nil, nil, errors.New("boom")
		},
	}
	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatalf("externalFactLoader.load() err = %v, want nil", err)
	}
	want := []ResolvedFact{
		{Name: "site", Value: "lab", Type: "external"},
		{Name: "from_env", Value: "yes", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("externalFactLoader.load() = %#v, want %#v", got, want)
	}
	if len(host.runCommandNames) != 1 {
		t.Fatalf("runCommand calls = %#v, want one failed executable call", host.runCommandNames)
	}
}

func TestExternalFactLoader_libraryModeReturnsPartialFailuresAndControlsEnvironment(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte("site=lab\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken_fact.exe"), []byte("ignored=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	host := &fakeExternalFactLoaderHost{
		goosValue: "windows",
		env:       []string{"FACTS_from_env=yes"},
		runCommandFunc: func(context.Context, string, ...string) ([]byte, []byte, error) {
			return nil, nil, errors.New("boom")
		},
	}
	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderLibrary,
		dirs:       []string{dir},
		host:       host,
		includeEnv: false,
	}.load()
	if !errors.Is(err, errExternalFactExec) {
		t.Fatalf("externalFactLoader.load() err = %v, want errExternalFactExec", err)
	}
	want := []ResolvedFact{{Name: "site", Value: "lab", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("externalFactLoader.load() = %#v, want %#v", got, want)
	}

	host.runCommandNames = nil
	got, err = externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderLibrary,
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatalf("externalFactLoader.load() env-only err = %v, want nil", err)
	}
	want = []ResolvedFact{{Name: "from_env", Value: "yes", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("externalFactLoader.load() env-only = %#v, want %#v", got, want)
	}
}

func TestExternalFactLoader_libraryModeCollectsDirectoryAndStatFailures(t *testing.T) {
	host := &fakeExternalFactLoaderHost{
		readDirFunc: func(dir string) ([]os.DirEntry, error) {
			switch dir {
			case "missing":
				return nil, os.ErrNotExist
			case "bad":
				return nil, os.ErrPermission
			case "stat":
				return []os.DirEntry{errorInfoDirEntry{name: "site.txt", err: os.ErrPermission}}, nil
			default:
				t.Fatalf("readDir(%q) called, want only configured directories", dir)
				return nil, nil
			}
		},
	}

	got, err := externalFactLoader{
		s:    testSession,
		mode: externalFactLoaderLibrary,
		dirs: []string{"missing", "bad", "stat"},
		host: host,
	}.load()
	if err == nil {
		t.Fatal("externalFactLoader.load() err = nil, want joined library-mode failures")
	}
	if len(got) != 0 {
		t.Fatalf("externalFactLoader.load() = %#v, want no facts", got)
	}
	for _, want := range []string{"read external dir bad", filepath.Join("stat", "site.txt")} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("externalFactLoader.load() err = %v, want message containing %q", err, want)
		}
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("externalFactLoader.load() err = %v, want os.ErrPermission", err)
	}
}

func TestExternalFactLoader_cliModeReturnsDirectoryReadFailure(t *testing.T) {
	host := &fakeExternalFactLoaderHost{
		readDirFunc: func(dir string) ([]os.DirEntry, error) {
			if dir != "bad" {
				t.Fatalf("readDir(%q), want bad", dir)
			}
			return nil, os.ErrPermission
		},
	}

	got, err := externalFactLoader{
		s:    testSession,
		mode: externalFactLoaderCLI,
		dirs: []string{"bad"},
		host: host,
	}.load()
	if err == nil || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("externalFactLoader.load() err = %v, want os.ErrPermission", err)
	}
	if got != nil {
		t.Fatalf("externalFactLoader.load() = %#v, want nil facts", got)
	}
}

func TestExternalFactLoader_handlesInvalidEnvironmentFactsByMode(t *testing.T) {
	host := &fakeExternalFactLoaderHost{env: []string{"FACTS_bad=bad\x00value"}}

	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		host:       host,
		includeEnv: true,
	}.load()
	if err == nil || !errors.Is(err, ErrNullByte) {
		t.Fatalf("CLI load err = %v, want ErrNullByte", err)
	}
	if got != nil {
		t.Fatalf("CLI load facts = %#v, want nil", got)
	}

	got, err = externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderLibrary,
		host:       host,
		includeEnv: true,
	}.load()
	if err == nil || !errors.Is(err, ErrNullByte) {
		t.Fatalf("library load err = %v, want ErrNullByte", err)
	}
	if len(got) != 0 {
		t.Fatalf("library load facts = %#v, want none", got)
	}
}

func TestExternalFactLoader_skipsBlockedDirsHiddenAndBackupFilesBeforeOpen(t *testing.T) {
	var debugMessages []string
	s := NewSession()
	s.logger = captureLogger(&debugMessages, nil, nil)

	var opened []string
	sitePath := filepath.Join("facts.d", "site.txt")
	host := &fakeExternalFactLoaderHost{
		readDirFunc: func(dir string) ([]os.DirEntry, error) {
			if dir != "facts.d" {
				t.Fatalf("readDir(%q) called, want facts.d", dir)
			}
			return []os.DirEntry{
				fakeDirEntry{name: "site.txt"},
				fakeDirEntry{name: "old.bak"},
				fakeDirEntry{name: ".hidden.txt"},
				fakeDirEntry{name: "subdir", mode: os.ModeDir, isDir: true},
				fakeDirEntry{name: "blocked.txt"},
			}, nil
		},
		openFunc: func(path string) (io.ReadCloser, error) {
			opened = append(opened, path)
			if path != sitePath {
				return nil, fmt.Errorf("unexpected open %s", path)
			}
			return io.NopCloser(strings.NewReader("site=lab\n")), nil
		},
	}

	got, err := externalFactLoader{
		s:       s,
		mode:    externalFactLoaderCLI,
		dirs:    []string{"facts.d"},
		blocked: map[string]bool{"blocked.txt": true},
		host:    host,
	}.load()
	if err != nil {
		t.Fatalf("externalFactLoader.load() err = %v, want nil", err)
	}
	wantFacts := []ResolvedFact{{Name: "site", Value: "lab", Type: "external"}}
	if !reflect.DeepEqual(got, wantFacts) {
		t.Fatalf("externalFactLoader.load() = %#v, want %#v", got, wantFacts)
	}
	if !reflect.DeepEqual(opened, []string{sitePath}) {
		t.Fatalf("opened paths = %#v, want only %#v", opened, []string{sitePath})
	}
	for _, want := range []string{
		"External fact file blocked.txt blocked.",
		"External fact file old.bak ignored: .bak extension.",
	} {
		if !slices.Contains(debugMessages, want) {
			t.Fatalf("debug messages = %#v, want %q", debugMessages, want)
		}
	}
}

func TestExternalFactLoader_cliModeSkipsCancelledExecutableFailures(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cancelled_fact"), []byte("ignored=true\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := NewSessionContext(ctx)
	host := &fakeExternalFactLoaderHost{
		goosValue: "linux",
		runCommandFunc: func(ctx context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return nil, nil, ctx.Err()
		},
	}

	got, err := externalFactLoader{
		s:    s,
		mode: externalFactLoaderCLI,
		dirs: []string{dir},
		host: host,
	}.load()
	if err != nil {
		t.Fatalf("externalFactLoader.load() err = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("externalFactLoader.load() = %#v, want no facts", got)
	}
}

func TestExternalLoader_gatesCaseFoldedFilenameBeforeSourceAccess(t *testing.T) {
	for _, source := range []struct {
		name string
		set  map[string]bool
	}{
		{"flag", DisabledUnion(Config{}, SplitDisableList("Sample.PS1"), nil)},
		{"environment", DisabledUnion(Config{}, nil, []string{"FACTS_DISABLE=Sample.PS1"})},
		{"config", DisabledUnion(parseConfigFields(`facts : { disable : ["Sample.PS1"] }`), nil, nil)},
	} {
		t.Run(source.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "Sample.PS1")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			host := &fakeExternalFactLoaderHost{
				goosValue: "windows",
				runCommandFunc: func(context.Context, string, ...string) ([]byte, []byte, error) {
					return []byte("fixture=value"), nil, nil
				},
				openFunc: func(string) (io.ReadCloser, error) {
					t.Fatal("unexpected data file open")
					return nil, nil
				},
			}
			fc := NewFactCache(t.TempDir(), []FactTTL{{Fact: "Sample.PS1", TTL: "1 hour"}}, nil, discardLog())
			loader := externalFactLoader{s: NewSessionContext(t.Context()), dirs: []string{dir}, host: host, cache: fc, blocked: source.set}
			check := func() {
				t.Helper()
				facts, err := loader.load()
				if err != nil || len(facts) != 0 || len(host.runCommandNames) != 0 {
					t.Fatalf("disabled source returned %d facts, executed %d times, error %v", len(facts), len(host.runCommandNames), err)
				}
			}
			check()
			cachePath, _ := fc.externalSourcePath(path, source.set)
			if err := fc.writeExternalSource(externalCacheWrite{path: cachePath,
				facts: []ResolvedFact{{Name: "fixture", Value: "cached"}}}); err != nil {
				t.Fatal(err)
			}
			check()
			loader.blocked = nil
			if facts, err := loader.load(); err != nil || len(facts) != 1 || len(host.runCommandNames) != 1 {
				t.Fatalf("re-enabled source returned %d facts, executed %d times, error %v", len(facts), len(host.runCommandNames), err)
			}
		})
	}
}

func TestExternalFileCache_checksSourceAndEligibility(t *testing.T) {
	cacheDir, first, second := t.TempDir(), t.TempDir(), t.TempDir()
	cache := NewFactCache(cacheDir, []FactTTL{{Fact: "sample.ps1", TTL: "1 hour"}}, nil, discardLog())
	for _, dir := range []string{first, second} {
		if err := os.WriteFile(filepath.Join(dir, "sample.ps1"), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var fail bool
	host := &fakeExternalFactLoaderHost{
		goosValue: "windows",
		runCommandFunc: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			if fail {
				return nil, nil, errors.New("fixture failed")
			}
			return fmt.Appendf(nil, "fixture=%s\nsecret=value\n", filepath.Base(filepath.Dir(args[len(args)-1]))), nil, nil
		},
	}
	var writes []externalCacheWrite
	loader := externalFactLoader{
		s: NewSessionContext(t.Context()), mode: externalFactLoaderLibrary, dirs: []string{first, second},
		host: host, cache: cache, cacheWrites: &writes,
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "sample.ps1"), []byte(`{"cache_format_version":1,"fixture":"legacy"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	discover := func(wantExecs int) []ResolvedFact {
		t.Helper()
		host.runCommandNames = nil
		writes = nil
		facts, err := loader.load()
		if err != nil || len(host.runCommandNames) != wantExecs {
			t.Fatalf("load returned %v after %d executions, want %d", err, len(host.runCommandNames), wantExecs)
		}
		for _, write := range writes {
			if err := cache.writeExternalSource(write); err != nil {
				t.Fatal(err)
			}
		}
		return facts
	}
	loader.blocked = map[string]bool{"secret": true}
	legacy, _ := cache.externalSourcePath(filepath.Join(first, "sample.ps1"), loader.blocked)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("version: 1\nfacts: [{name: fixture, value: legacy}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = discover(2)
	got := discover(0)
	if len(got) != 2 || got[0].Value != filepath.Base(first) || got[1].Value != filepath.Base(second) {
		t.Fatalf("cached source ordering = %#v", got)
	}
	loader.blocked = nil
	_ = discover(2)
	if got := discover(0); len(got) != 4 {
		t.Errorf("re-enabled field missing from cached facts: %#v", got)
	}
	host.recursive = true
	if got := discover(0); len(got) != 0 {
		t.Errorf("recursive discovery loaded cached executable: %#v", got)
	}
	host.recursive = false
	loader.blocked = map[string]bool{"sample.ps1": true}
	if got := discover(0); len(got) != 0 {
		t.Errorf("disabled file returned cached executable: %#v", got)
	}
	loader.blocked = nil
	path, _ := cache.externalSourcePath(filepath.Join(first, "sample.ps1"), nil)
	if err := os.WriteFile(path, []byte("invalid entry"), 0o600); err != nil {
		t.Fatal(err)
	}
	fail = true
	writes = nil
	if _, err := loader.load(); err == nil || len(writes) != 0 {
		t.Errorf("failed refresh returned %v and queued %d writes", err, len(writes))
	}
	fail = false
	_ = discover(1)
	loader.cache = nil
	_ = discover(2)
}

func TestExternalCachePathIncludesFalseDisableEntries(t *testing.T) {
	cache := NewFactCache(t.TempDir(), []FactTTL{{Fact: "sample.json", TTL: "1 hour"}}, nil, discardLog())
	empty, _ := cache.externalSourcePath("sample.json", nil)
	falseEntry, _ := cache.externalSourcePath("sample.json", map[string]bool{"sample.child": false})
	trueEntry, _ := cache.externalSourcePath("sample.json", map[string]bool{"sample.child": true})
	if empty == falseEntry || falseEntry == trueEntry || empty == trueEntry {
		t.Errorf("cache paths alias across distinct disable policies")
	}
}

func TestLoadExternalFacts_txtFacts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte("one=two\nthree=four=five\nempty=\n=value\ninvalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignored.toml"), []byte("toml_fact = ignored"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "one", Value: "two", Type: "external"},
		{Name: "three", Value: "four=five", Type: "external"},
	}
	if len(got) != len(want) {
		t.Fatalf("loadExternalFactsForTest(testSession) len = %d, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("loadExternalFactsForTest(testSession)[%d] = %#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestLoadExternalFacts_processesDirectoryEntriesInReverseLexicographicOrderLikeRubyDirectoryLoader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("first=a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z.txt"), []byte("last=z\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "last", Value: "z", Type: "external"},
		{Name: "first", Value: "a", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_reportsBlockedFilesLikeRubyDirectoryLoader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.yaml"), []byte("f1: one\nf2: two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "visible.txt"), []byte("f3=three\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var debugMessages []string
	s := NewSession()
	s.logger = captureLogger(&debugMessages, nil, nil)

	got, err := loadExternalFactsForTestWithBlocklist(s, []string{dir}, map[string]bool{"data.yaml": true})
	if err != nil {
		t.Fatal(err)
	}
	wantFacts := []ResolvedFact{{Name: "f3", Value: "three", Type: "external"}}
	if !reflect.DeepEqual(got, wantFacts) {
		t.Fatalf("loadExternalFactsForTestWithBlocklist(testSession) = %#v, want %#v", got, wantFacts)
	}
	wantDebug := []string{"External fact file data.yaml blocked."}
	if !reflect.DeepEqual(debugMessages, wantDebug) {
		t.Fatalf("debug messages = %#v, want %#v", debugMessages, wantDebug)
	}
}

func TestLoadExternalFacts_reportsIgnoredBackupFilesLikeRubyDirectoryLoader(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"data.bak", "data.orig"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("foo=bar\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var debugMessages []string
	s := NewSession()
	s.logger = captureLogger(&debugMessages, nil, nil)

	got, err := loadExternalFactsForTest(s, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
	}
	for _, ext := range []string{"orig", "bak"} {
		found := false
		for _, message := range debugMessages {
			if strings.Contains(message, ext) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("debug messages = %#v, want message mentioning %s", debugMessages, ext)
		}
	}
}

func TestLoadExternalFacts_ignoresMissingDirectories(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
	}
}

func TestLoadExternalFacts_loadsEnvironmentFactsWithoutUnderscore(t *testing.T) {
	t.Setenv("FACTERsite_location", "lab")

	got, err := loadExternalFactsForTest(testSession, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "site_location", Value: "lab", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_ignoresEnvironmentFactsWithoutRubyWordNames(t *testing.T) {
	env := []string{
		"FACTER_role=web",
		"FACTER_TWO=boo",
		"FACTER_os.name=ignored",
		"FACTER_role-name=ignored",
		"FACTER_foo bar=ignored",
	}

	got, err := loadExternalEnvFacts(env, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "role", Value: "web", Type: "external"},
		{Name: "two", Value: "boo", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalEnvFacts() = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_loadsFactsNativeEnvironmentFacts(t *testing.T) {
	env := []string{
		"FACTS_site_role=native",
		"FACTSsite_location=lab",
		"FACTS_os.name=ignored",
	}

	got, err := loadExternalEnvFacts(env, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "site_location", Value: "lab", Type: "external"},
		{Name: "site_role", Value: "native", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalEnvFacts() = %#v, want %#v", got, want)
	}
}

func TestLoadExternalEnvFacts_reservesDisableControlKey(t *testing.T) {
	got, err := loadExternalEnvFacts([]string{"FACTS_DISABLE=packages,os", "FACTS_site_role=web"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "site_role", Value: "web", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalEnvFacts() = %#v, want %#v (FACTS_DISABLE must be reserved, not a fact)", got, want)
	}
}

func TestLoadExternalEnvFacts_reservesDisableAcrossAllPrefixes(t *testing.T) {
	for _, name := range []string{"FACTS_DISABLE", "FACTSDISABLE", "FACTER_DISABLE", "FACTERDISABLE"} {
		got, err := loadExternalEnvFacts([]string{name + "=packages"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("%s produced %#v, want no facts (reserved control key)", name, got)
		}
	}
}

func TestEnvironmentDisabledFacts_extractsNativeWinningCommaList(t *testing.T) {
	got := environmentDisabledFacts([]string{"FACTER_DISABLE=os", "FACTS_DISABLE=Packages, networking"})
	want := []string{"packages", "networking"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environmentDisabledFacts() = %#v, want %#v (native wins, comma-split, trimmed, lowercased)", got, want)
	}
}

func TestEnvironmentDisabledFacts_compatWhenNoNative(t *testing.T) {
	got := environmentDisabledFacts([]string{"FACTER_DISABLE=os,dmi"})
	want := []string{"os", "dmi"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environmentDisabledFacts() = %#v, want %#v (facter compat when no native)", got, want)
	}
}

func TestEnvironmentDisabledFacts_absentReturnsNil(t *testing.T) {
	if got := environmentDisabledFacts([]string{"FACTS_site_role=web"}); got != nil {
		t.Fatalf("environmentDisabledFacts() = %#v, want nil when unset", got)
	}
}

func TestLoadExternalFacts_factsNativeEnvironmentFactsWinCollisions(t *testing.T) {
	// Native wins regardless of environment ordering; names set through only
	// one prefix resolve from that prefix.
	for _, env := range [][]string{
		{"FACTS_site_role=native", "FACTER_site_role=compat", "FACTER_compat_only=compat", "FACTS_native_only=native"},
		{"FACTER_site_role=compat", "FACTS_site_role=native", "FACTS_native_only=native", "FACTER_compat_only=compat"},
	} {
		got, err := loadExternalEnvFacts(env, false)
		if err != nil {
			t.Fatal(err)
		}
		want := []ResolvedFact{
			{Name: "compat_only", Value: "compat", Type: "external"},
			{Name: "native_only", Value: "native", Type: "external"},
			{Name: "site_role", Value: "native", Type: "external"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("loadExternalEnvFacts(%v) = %#v, want %#v", env, got, want)
		}
	}
}

func TestLoadExternalFacts_jsonFacts(t *testing.T) {
	dir := t.TempDir()
	content := []byte(`{"site":"lab","features":["json","external"],"nested":{"enabled":true}}`)
	if err := os.WriteFile(filepath.Join(dir, "site.json"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"features": []any{"json", "external"},
		"nested":   map[string]any{"enabled": true},
		"site":     "lab",
	}
	if len(got) != len(want) {
		t.Fatalf("loadExternalFactsForTest(testSession) len = %d, want %d: %#v", len(got), len(want), got)
	}
	for _, fact := range got {
		if fact.Type != "external" {
			t.Fatalf("fact %q type = %q, want external", fact.Name, fact.Type)
		}
		if !reflect.DeepEqual(fact.Value, want[fact.Name]) {
			t.Fatalf("fact %q value = %#v, want %#v", fact.Name, fact.Value, want[fact.Name])
		}
		delete(want, fact.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing facts: %#v", want)
	}
}

func TestLoadExternalFacts_ignoresJSONWithTrailingTokens(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.json"), []byte(`{"site":"lab"} garbage`), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil for malformed structured file", err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
	}
}

func TestLoadExternalFacts_preservesLargeJSONIntegerAsInt64(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.json"), []byte(`{"big":2147483648}`), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "big", Value: int64(2147483648), Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_yamlFacts(t *testing.T) {
	dir := t.TempDir()
	content := []byte("site: lab\nfeatures:\n  - yaml\n  - external\nnested:\n  enabled: true\ncount: 3\n")
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"count":    3,
		"features": []any{"yaml", "external"},
		"nested":   map[string]any{"enabled": true},
		"site":     "lab",
	}
	if len(got) != len(want) {
		t.Fatalf("loadExternalFactsForTest(testSession) len = %d, want %d: %#v", len(got), len(want), got)
	}
	for _, fact := range got {
		if fact.Type != "external" {
			t.Fatalf("fact %q type = %q, want external", fact.Name, fact.Type)
		}
		if !reflect.DeepEqual(fact.Value, want[fact.Name]) {
			t.Fatalf("fact %q value = %#v, want %#v", fact.Name, fact.Value, want[fact.Name])
		}
		delete(want, fact.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing facts: %#v", want)
	}
}

func TestExternalFactLoader_ignoresNonRegularStructuredFiles(t *testing.T) {
	loader := externalFactLoader{s: testSession, host: &fakeExternalFactLoaderHost{}}
	if kind := loader.sourceKind("site.json", os.ModeNamedPipe); kind != "" {
		t.Fatalf("non-regular file eligible as %q", kind)
	}
}

func TestLoadExternalFacts_acceptsLongKeyValueLineWithinLimit(t *testing.T) {
	dir := t.TempDir()
	value := strings.Repeat("x", 70*1024)
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte("site="+value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	want := []ResolvedFact{{Name: "site", Value: value, Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want long site fact", got)
	}
}

func TestLoadExternalFacts_yamlTimestampValuesStayStrings(t *testing.T) {
	dir := t.TempDir()
	content := []byte("testsfact:\n  time: 2020-04-28 01:44:08.148119000 +01:01\n")
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "testsfact", Value: map[string]any{"time": "2020-04-28 01:44:08.148119000 +01:01"}, Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_yamlTimestampWithoutZoneStaysString(t *testing.T) {
	dir := t.TempDir()
	content := []byte("testsfact:\n  time: 2020-04-28 01:44:08.148119000\n")
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "testsfact", Value: map[string]any{"time": "2020-04-28 01:44:08.148119000"}, Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_yamlDateLoadsAsDateLikeRubyParser(t *testing.T) {
	dir := t.TempDir()
	content := []byte("testsfact:\n  date: 2020-04-28\n")
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "testsfact", Value: map[string]any{"date": time.Date(2020, 4, 28, 0, 0, 0, 0, time.UTC)}, Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_yamlAnchors(t *testing.T) {
	dir := t.TempDir()
	content := []byte("one:\n  test: &anchored\n    a:\n      - foo\ntwo:\n  TEST: *anchored\n")
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "one", Value: map[string]any{"test": map[string]any{"a": []any{"foo"}}}, Type: "external"},
		{Name: "two", Value: map[string]any{"TEST": map[string]any{"a": []any{"foo"}}}, Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_ignoresStructuredFilesWithoutKeyValueData(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"empty.yaml":  []byte(""),
		"scalar.yaml": []byte("foo\n"),
		"array.json":  []byte(`["foo"]`),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
	}
}

func TestLoadExternalFacts_reportsStructuredFilesWithoutKeyValueData(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"array.json":  []byte(`["foo"]`),
		"scalar.yaml": []byte("foo\n"),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var messages []string
	s := NewSession()
	s.logger = captureLogger(nil, nil, &messages)

	got, err := loadExternalFactsForTest(s, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
	}
	want := []string{
		fmt.Sprintf("Structured data fact file %s was parsed but no key=>value data was returned.", filepath.Join(dir, "scalar.yaml")),
		fmt.Sprintf("Structured data fact file %s was parsed but no key=>value data was returned.", filepath.Join(dir, "array.json")),
	}
	if !reflect.DeepEqual(messages, want) {
		t.Fatalf("error messages = %#v, want %#v", messages, want)
	}
}

func TestLoadExternalFacts_reportsEmptyStructuredFilesLikeRubyDirectoryLoader(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"empty.json": []byte(`{}`),
		"empty.yaml": []byte("{}\n"),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var messages []string
	s := NewSession()
	s.logger = captureLogger(&messages, nil, nil)

	got, err := loadExternalFactsForTest(s, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
	}
	want := []string{
		fmt.Sprintf("Structured data fact file %s was parsed but was either empty or an invalid filetype (valid filetypes are .yaml, .json, and .txt).", filepath.Join(dir, "empty.yaml")),
		fmt.Sprintf("Structured data fact file %s was parsed but was either empty or an invalid filetype (valid filetypes are .yaml, .json, and .txt).", filepath.Join(dir, "empty.json")),
	}
	if !reflect.DeepEqual(messages, want) {
		t.Fatalf("debug messages = %#v, want %#v", messages, want)
	}
}

func TestLoadExternalFacts_reportsUnsupportedVisibleFilesLikeRubyDirectoryLoader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.unknownfiletype")
	if err := os.WriteFile(path, []byte("stuff=bar\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var messages []string
	s := NewSession()
	s.logger = captureLogger(&messages, nil, nil)

	got, err := loadExternalFactsForTest(s, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
	}
	want := []string{
		fmt.Sprintf("Structured data fact file %s was parsed but was either empty or an invalid filetype (valid filetypes are .yaml, .json, and .txt).", path),
	}
	if !reflect.DeepEqual(messages, want) {
		t.Fatalf("debug messages = %#v, want %#v", messages, want)
	}
}

func TestLoadExternalFacts_skipsRubyFactFileWithWarningNamingTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fact.rb")
	if err := os.WriteFile(path, []byte("Facter.add(:rb_fact) do\n  setcode { 'x' }\nend\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var warnings []string
	s := NewSession()
	s.logger = captureLogger(nil, &warnings, nil)

	got, err := loadExternalFactsForTest(s, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want Ruby fact file unread", got)
	}
	want := []string{
		fmt.Sprintf("Ruby fact files are not supported by the Go port; skipping %s. Rewrite it as an executable external fact (see docs/CUSTOM_FACT_MIGRATION.md).", path),
	}
	if !reflect.DeepEqual(warnings, want) {
		t.Fatalf("warnings = %#v, want %#v", warnings, want)
	}
}

func TestLoadExternalFacts_ignoresUnreadableStaticFactFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"unreadable.txt":  []byte("txt_fact=ignored\n"),
		"unreadable.json": []byte(`{"json_fact":"ignored"}`),
		"unreadable.yaml": []byte("yaml_fact: ignored\n"),
		"site.txt":        []byte("site=lab\n"),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	host := &fakeExternalFactLoaderHost{
		env: []string{},
		openFunc: func(path string) (io.ReadCloser, error) {
			if strings.HasPrefix(filepath.Base(path), "unreadable.") {
				return nil, os.ErrPermission
			}
			return externalFactOSHost{}.open(path)
		},
	}

	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil", err)
	}
	want := []ResolvedFact{{Name: "site", Value: "lab", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_ignoresMalformedStructuredFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"good.txt": []byte("site=lab\n"),
		"bad.json": []byte(`{"broken":`),
		"bad.yaml": []byte("broken: [unterminated\n"),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil for malformed structured files", err)
	}
	want := []ResolvedFact{{Name: "site", Value: "lab", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_matchesExtensionsCaseInsensitively(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"site.TXT":      []byte("txt_fact=loaded\n"),
		"metadata.JSON": []byte(`{"json_fact":"loaded"}`),
		"region.YAML":   []byte("yaml_fact: loaded\n"),
		"zone.YML":      []byte("yml_fact: loaded\n"),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"json_fact": "loaded",
		"txt_fact":  "loaded",
		"yaml_fact": "loaded",
		"yml_fact":  "loaded",
	}
	if len(got) != len(want) {
		t.Fatalf("loadExternalFactsForTest(testSession) len = %d, want %d: %#v", len(got), len(want), got)
	}
	for _, fact := range got {
		if fact.Type != "external" {
			t.Fatalf("fact %q type = %q, want external", fact.Name, fact.Type)
		}
		if fact.Value != want[fact.Name] {
			t.Fatalf("fact %q value = %#v, want %#v", fact.Name, fact.Value, want[fact.Name])
		}
		delete(want, fact.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing facts: %#v", want)
	}
}

func TestLoadExternalFacts_ignoresHiddenAndBackupFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"visible.txt":     "visible=true\n",
		".hidden.txt":     "hidden=true\n",
		"ignored.bak":     "backup=true\n",
		"ignored.orig":    "original=true\n",
		"ignored.txt.bak": "backup_txt=true\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "visible", Value: "true", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_txtFactsNormalizeNamesAndPreserveValueWhitespace(t *testing.T) {
	dir := t.TempDir()
	content := []byte(" Site_Location = lab \nOWNER = platform team\n")
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "site_location", Value: " lab ", Type: "external"},
		{Name: "owner", Value: " platform team", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_txtFactsPreserveValueWhitespaceLikeRubyParser(t *testing.T) {
	dir := t.TempDir()
	content := []byte("site= lab \n")
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "site", Value: " lab ", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_txtFactsIgnoreUTF8BOM(t *testing.T) {
	dir := t.TempDir()
	content := []byte("\xef\xbb\xbfsite_location=lab\nowner=platform\n")
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "site_location", Value: "lab", Type: "external"},
		{Name: "owner", Value: "platform", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func externalTestShell() string {
	if runtime.GOOS == "plan9" {
		return "/bin/ape/sh"
	}
	return "/bin/sh"
}

func TestLoadExternalFacts_executableKeyValueFacts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extensionless shell-script external facts are a POSIX mechanism; Windows executables use .bat/.cmd/.exe/.ps1")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "site_fact")
	content := "#!" + externalTestShell() + "\necho 'script_one=two\nscript_three=four=five'\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "script_one", Value: "two", Type: "external"},
		{Name: "script_three", Value: "four=five", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_executableScriptPathWithSpacesMatchesRubyParser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extensionless shell-script external facts are a POSIX mechanism; Windows executables use .bat/.cmd/.exe/.ps1")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "site fact")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'script_fact=loaded\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	host := &fakeExternalFactLoaderHost{
		goosValue: "linux",
		env:       []string{},
		runCommandFunc: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			if len(args) != 0 {
				t.Fatalf("script args = %#v, want none", args)
			}
			return []byte("script_fact=loaded\n"), nil, nil
		},
	}

	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "script_fact", Value: "loaded", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
	wantName := `"` + path + `"`
	if gotName := host.runCommandNames[0]; gotName != wantName {
		t.Fatalf("script command = %q, want %q", gotName, wantName)
	}
}

func TestLoadExternalFacts_skipsWindowsExecutableExtensionsOnNonWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows executable extensions are script facts on Windows")
	}

	dir := t.TempDir()
	for _, ext := range []string{".bat", ".cmd", ".exe", ".com"} {
		path := filepath.Join(dir, "windows_fact"+ext)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'windows_fact=loaded\\n'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts from Windows executable extensions", got)
	}
}

func TestLoadExternalFacts_windowsScriptExtensionsDoNotRequireUnixExecutableBit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "site.bat")
	if err := os.WriteFile(path, []byte("win_fact=loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	host := &fakeExternalFactLoaderHost{
		goosValue: "windows",
		env:       []string{},
		runCommandFunc: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			if len(args) != 0 {
				t.Fatalf("script args = %#v, want none", args)
			}
			return []byte("win_fact=loaded\n"), nil, nil
		},
	}

	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "win_fact", Value: "loaded", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
	if gotName := host.runCommandNames[0]; gotName != path {
		t.Fatalf("script command = %q, want %q", gotName, path)
	}
}

func TestLoadExternalFacts_windowsPowerShellFacts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "site.ps1")
	if err := os.WriteFile(path, []byte("Write-Output 'ps_fact=loaded'\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	host := &fakeExternalFactLoaderHost{
		goosValue:        "windows",
		env:              []string{`SYSTEMROOT=C:\Windows`},
		fileReadableFunc: func(string) bool { return false },
		runCommandFunc: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return []byte("ps_fact=loaded\n"), nil, nil
		},
	}

	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "ps_fact", Value: "loaded", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
	if gotName := host.runCommandNames[0]; gotName != "powershell.exe" {
		t.Fatalf("PowerShell command = %q, want powershell.exe", gotName)
	}
	wantArgs := []string{"-NoProfile", "-NonInteractive", "-NoLogo", "-ExecutionPolicy", "Bypass", "-File", path}
	if gotArgs := host.runCommandArgsets[0]; !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("PowerShell args = %#v, want %#v", gotArgs, wantArgs)
	}
}

func TestLoadExternalFacts_windowsPowerShellExtensionIsCaseInsensitiveLikeRubyParser(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "site.PS1")
	if err := os.WriteFile(path, []byte("Write-Output 'ps_fact=loaded'\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	host := &fakeExternalFactLoaderHost{
		goosValue:        "windows",
		env:              []string{`SYSTEMROOT=C:\Windows`},
		fileReadableFunc: func(string) bool { return false },
		runCommandFunc: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return []byte("ps_fact=loaded\n"), nil, nil
		},
	}

	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "ps_fact", Value: "loaded", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
	wantArgs := []string{"-NoProfile", "-NonInteractive", "-NoLogo", "-ExecutionPolicy", "Bypass", "-File", path}
	if gotName := host.runCommandNames[0]; gotName != "powershell.exe" {
		t.Fatalf("PowerShell command = %q, want powershell.exe", gotName)
	}
	if gotArgs := host.runCommandArgsets[0]; !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("PowerShell args = %#v, want %#v", gotArgs, wantArgs)
	}
}

func TestLoadExternalFacts_windowsPowerShellSkipsDirectories(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "site.ps1")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}

	host := &fakeExternalFactLoaderHost{
		goosValue: "windows",
		env:       []string{},
		runCommandFunc: func(_ context.Context, name string, args ...string) ([]byte, []byte, error) {
			t.Fatalf("PowerShell command ran for directory: %s %#v", name, args)
			return nil, nil, nil
		},
	}

	got, err := externalFactLoader{
		s:          testSession,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts from PowerShell directory", got)
	}
}

func TestLoadExternalFacts_windowsPowerShellWarnsWithRubyCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "foo.ps1")
	if err := os.WriteFile(path, []byte("Write-Output 'ps_fact=loaded'\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	warnings := []string{}
	s := NewSession()
	s.logger = captureLogger(nil, &warnings, nil)
	host := &fakeExternalFactLoaderHost{
		goosValue:        "windows",
		env:              []string{},
		fileReadableFunc: func(string) bool { return false },
		runCommandFunc: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return []byte("ps_fact=loaded\n"), []byte("some error\n"), nil
		},
	}

	got, err := externalFactLoader{
		s:          s,
		mode:       externalFactLoaderCLI,
		dirs:       []string{dir},
		host:       host,
		includeEnv: true,
	}.load()
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "ps_fact", Value: "loaded", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
	wantWarning := "Command \"powershell.exe\" -NoProfile -NonInteractive -NoLogo -ExecutionPolicy Bypass -File \"" + path + "\" completed with the following stderr message: some error"
	if !reflect.DeepEqual(warnings, []string{wantWarning}) {
		t.Fatalf("warnings = %#v, want %#v", warnings, []string{wantWarning})
	}
}

func TestCurrentPowerShellPathPrefersSysnativeThenSystem32(t *testing.T) {
	readable := map[string]bool{
		`C:\Windows\sysnative\WindowsPowershell\v1.0\powershell.exe`: true,
		`C:\Windows\system32\WindowsPowershell\v1.0\powershell.exe`:  true,
	}
	readableFunc := func(path string) bool { return readable[path] }

	got := currentPowerShellPath(`C:\Windows`, readableFunc)
	want := `C:\Windows\sysnative\WindowsPowershell\v1.0\powershell.exe`
	if got != want {
		t.Fatalf("currentPowerShellPath() = %q, want %q", got, want)
	}

	delete(readable, want)
	got = currentPowerShellPath(`C:\Windows`, readableFunc)
	want = `C:\Windows\system32\WindowsPowershell\v1.0\powershell.exe`
	if got != want {
		t.Fatalf("currentPowerShellPath() = %q, want %q", got, want)
	}
}

func TestLoadExternalFacts_executableInvalidOrEmptyOutputReturnsNoFacts(t *testing.T) {
	tests := []struct {
		name   string
		output string
	}{
		{name: "invalid", output: "random"},
		{name: "empty", output: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "site_fact")
			content := "#!/bin/sh\n"
			if tt.output != "" {
				content += "printf '" + tt.output + "'\n"
			}
			if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
				t.Fatal(err)
			}

			got, err := loadExternalFactsForTest(testSession, []string{dir})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 0 {
				t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want no facts", got)
			}
		})
	}
}

func TestLoadExternalFacts_executableWarnsWhenCommandWritesStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extensionless shell-script external facts are a POSIX mechanism; Windows executables use .bat/.cmd/.exe/.ps1")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "site_fact")
	content := "#!" + externalTestShell() + "\necho 'script_one=two'\necho 'some error' >&2\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	warnings := []string{}
	s := NewSession()
	s.logger = captureLogger(nil, &warnings, nil)

	got, err := loadExternalFactsForTest(s, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "script_one", Value: "two", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %#v, want one warning", warnings)
	}
	if !strings.Contains(warnings[0], "Command "+path+" completed with the following stderr message: some error") {
		t.Fatalf("warning = %q, want command stderr warning", warnings[0])
	}
}

func TestLoadExternalFacts_ignoresFailedExecutableFact(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte("site=lab\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "broken_fact")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'ignored=true\\n'\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want nil for failed executable fact", err)
	}
	want := []ResolvedFact{{Name: "site", Value: "lab", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_timesOutHungExecutableFact(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var deadlineAfter time.Duration
		host := &fakeExternalFactLoaderHost{
			runCommandFunc: func(ctx context.Context, _ string, _ ...string) ([]byte, []byte, error) {
				deadline, ok := ctx.Deadline()
				if !ok {
					t.Fatal("external executable context has no deadline")
				}
				deadlineAfter = time.Until(deadline)
				<-ctx.Done()
				return nil, nil, ctx.Err()
			},
		}
		loader := externalFactLoader{s: NewSession(), host: host}

		_, err := loader.loadExternalCommandFacts("hung_fact", "hung_fact")
		if !errors.Is(err, errExternalFactExec) {
			t.Fatalf("loadExternalCommandFacts() error = %v, want errExternalFactExec", err)
		}
		if deadlineAfter != externalFactCommandTimeout {
			t.Fatalf("executable deadline = %v, want %v", deadlineAfter, externalFactCommandTimeout)
		}
	})
}

func TestExternalFactLoader_rejectsOversizedStructuredFactFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "huge.json"), bytes.Repeat([]byte{'x'}, externalFactMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := externalFactLoader{
		s:    NewSession(),
		mode: externalFactLoaderLibrary,
		dirs: []string{dir},
	}.load()
	if !errors.Is(err, ErrExternalFactTooLarge) {
		t.Fatalf("load() err = %v, want ErrExternalFactTooLarge", err)
	}
}

func TestExternalFactLoader_reportsReadErrorsAfterOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "site.txt")
	if err := os.WriteFile(path, []byte("site=lab\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	readErr := errors.New("read exploded")
	host := &fakeExternalFactLoaderHost{
		openFunc: func(string) (io.ReadCloser, error) {
			return io.NopCloser(errorReader{err: readErr}), nil
		},
	}

	_, err := externalFactLoader{
		s:    NewSession(),
		mode: externalFactLoaderLibrary,
		dirs: []string{dir},
		host: host,
	}.load()
	if !errors.Is(err, readErr) {
		t.Fatalf("load() err = %v, want read error", err)
	}
}

type errorReader struct {
	err error
}

func (r errorReader) Read([]byte) (int, error) {
	return 0, r.err
}

func TestExternalFactLoader_rejectsOversizedExecutableFactOutput(t *testing.T) {
	dir := t.TempDir()
	// Windows classifies external executable facts by extension, not the mode
	// bit, so name the file accordingly to exercise the executable path there.
	name := "huge_fact"
	if runtime.GOOS == "windows" {
		name = "huge_fact.bat"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'site=larger-than-limit\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	host := &fakeExternalFactLoaderHost{
		runCommandFunc: func(context.Context, string, ...string) ([]byte, []byte, error) {
			return []byte("site=lar"), nil, ErrExternalFactTooLarge
		},
	}

	_, err := externalFactLoader{
		s:    NewSession(),
		mode: externalFactLoaderLibrary,
		dirs: []string{dir},
		host: host,
	}.load()
	if !errors.Is(err, ErrExternalFactTooLarge) {
		t.Fatalf("load() err = %v, want ErrExternalFactTooLarge", err)
	}
}

func TestReadExternalFactData_rejectsLimitPlusOne(t *testing.T) {
	_, err := readExternalFactData(bytes.NewReader(bytes.Repeat([]byte{'x'}, externalFactMaxBytes+1)))
	if !errors.Is(err, ErrExternalFactTooLarge) {
		t.Fatalf("readExternalFactData() error = %v, want ErrExternalFactTooLarge", err)
	}
}

func TestLimitedBuffer_marksOverflowAndRetainsPrefix(t *testing.T) {
	var buf limitedBuffer
	buf.limit = 8

	n, err := buf.Write([]byte("site=larger-than-limit\n"))
	if !errors.Is(err, ErrExternalFactTooLarge) {
		t.Fatalf("Write() err = %v, want ErrExternalFactTooLarge", err)
	}
	if n != 8 {
		t.Fatalf("Write() n = %d, want retained byte count", n)
	}
	if !buf.tooLarge {
		t.Fatal("limitedBuffer did not mark overflow")
	}
	if got := string(buf.Bytes()); got != "site=lar" {
		t.Fatalf("limitedBuffer bytes = %q, want retained prefix", got)
	}
}

func TestLimitedBuffer_enforcesLimitAndCancelsOnce(t *testing.T) {
	cancelled := 0
	buf := limitedBuffer{
		limit:  5,
		cancel: func() { cancelled++ },
	}

	n, err := buf.Write([]byte("hello!"))
	if !errors.Is(err, ErrExternalFactTooLarge) {
		t.Fatalf("Write() err = %v, want ErrExternalFactTooLarge", err)
	}
	if n != 5 {
		t.Fatalf("Write() n = %d, want retained byte count", n)
	}
	if got := string(buf.Bytes()); got != "hello" {
		t.Fatalf("limitedBuffer bytes = %q, want retained prefix", got)
	}
	if cancelled != 1 {
		t.Fatalf("cancel count = %d, want 1", cancelled)
	}

	n, err = buf.Write([]byte("again"))
	if !errors.Is(err, ErrExternalFactTooLarge) {
		t.Fatalf("second Write() err = %v, want ErrExternalFactTooLarge", err)
	}
	if n != 0 {
		t.Fatalf("second Write() n = %d, want 0", n)
	}
	if cancelled != 1 {
		t.Fatalf("cancel count after second Write = %d, want still 1", cancelled)
	}

	var empty limitedBuffer
	n, err = empty.Write([]byte("x"))
	if !errors.Is(err, ErrExternalFactTooLarge) {
		t.Fatalf("zero-limit Write() err = %v, want ErrExternalFactTooLarge", err)
	}
	if n != 0 {
		t.Fatalf("zero-limit Write() n = %d, want 0", n)
	}
}

func TestLoadExternalFacts_executableYAMLFacts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extensionless shell-script external facts are a POSIX mechanism; Windows executables use .bat/.cmd/.exe/.ps1")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "site_fact")
	content := "#!" + externalTestShell() + "\necho 'script_one: two\nscript_three: four'\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "script_one", Value: "two", Type: "external"},
		{Name: "script_three", Value: "four", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_executableYAMLSymbolFacts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extensionless shell-script external facts are a POSIX mechanism; Windows executables use .bat/.cmd/.exe/.ps1")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "site_fact")
	content := "#!" + externalTestShell() + "\necho '---\n:script_one: :two\nscript_three: four'\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "script_one", Value: "two", Type: "external"},
		{Name: "script_three", Value: "four", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_executableYAMLTimestampNormalizesLikeRubyParser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extensionless shell-script external facts are a POSIX mechanism; Windows executables use .bat/.cmd/.exe/.ps1")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "site_fact")
	content := "#!" + externalTestShell() + "\necho '---\nfirst: 2020-07-15 05:38:12.427678398 +00:00'\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "first", Value: "2020-07-15T05:38:12Z", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestNormalizeExecutableYAMLValueNormalizesNestedTimestamps(t *testing.T) {
	t.Parallel()

	input := map[string]any{
		"timestamps": []any{
			"2020-07-15 05:38:12.427678398 +00:00",
			map[string]any{"plain": "not a timestamp"},
		},
		"count": 2,
	}
	got := normalizeExecutableYAMLValue(input)
	want := map[string]any{
		"timestamps": []any{
			"2020-07-15T05:38:12Z",
			map[string]any{"plain": "not a timestamp"},
		},
		"count": 2,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeExecutableYAMLValue() = %#v, want %#v", got, want)
	}
}

func TestNormalizeStructuredValueConvertsJSONNumbersRecursively(t *testing.T) {
	t.Parallel()

	input := map[string]any{
		"small": json.Number("42"),
		"big":   json.Number("2147483648"),
		"float": []any{json.Number("3.5"), json.Number("not-a-number")},
	}
	got, err := normalizeStructuredValue(input)
	if err != nil {
		t.Fatalf("normalizeStructuredValue() err = %v, want nil", err)
	}
	want := map[string]any{
		"small": 42,
		"big":   int64(2147483648),
		"float": []any{3.5, "not-a-number"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeStructuredValue() = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_executableJSONFacts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extensionless shell-script external facts are a POSIX mechanism; Windows executables use .bat/.cmd/.exe/.ps1")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "site_fact")
	content := "#!" + externalTestShell() + "\necho '{\"script_one\":\"two\",\"script_count\":3}'\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{
		{Name: "script_count", Value: 3, Type: "external"},
		{Name: "script_one", Value: "two", Type: "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_skipsExecutableFactsDuringRecursiveResolution(t *testing.T) {
	t.Setenv(externalFactResolutionEnv, "1")
	dir := t.TempDir()
	executablePath := filepath.Join(dir, "dynamic_fact")
	if err := os.WriteFile(executablePath, []byte("#!/bin/sh\nprintf 'dynamic=true\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	staticPath := filepath.Join(dir, "site.txt")
	if err := os.WriteFile(staticPath, []byte("static=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadExternalFactsForTest(testSession, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []ResolvedFact{{Name: "static", Value: "true", Type: "external"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadExternalFactsForTest(testSession) = %#v, want %#v", got, want)
	}
}

func TestLoadExternalFacts_rejectsNullBytes(t *testing.T) {
	tests := []struct {
		name      string
		fileName  string
		content   []byte
		mode      os.FileMode
		posixOnly bool
	}{
		{name: "txt key", fileName: "bad.txt", content: []byte("bad\x00key=value\n"), mode: 0o600},
		{name: "txt value", fileName: "bad.txt", content: []byte("good=bad\x00value\n"), mode: 0o600},
		{name: "json key", fileName: "bad.json", content: []byte(`{"bad\u0000key":"value"}`), mode: 0o600},
		{name: "json value", fileName: "bad.json", content: []byte(`{"good":"bad\u0000value"}`), mode: 0o600},
		{name: "yaml key", fileName: "bad.yaml", content: []byte("bad\x00key: value\n"), mode: 0o600},
		{name: "yaml value", fileName: "bad.yaml", content: []byte("good: bad\x00value\n"), mode: 0o600},
		{name: "executable yaml", fileName: "bad_fact", content: []byte("#!/bin/sh\nprintf 'good: bad\\0value\\n'\n"), mode: 0o700, posixOnly: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.posixOnly && runtime.GOOS == "windows" {
				t.Skip("extensionless executable external facts are a POSIX mechanism")
			}
			dir := t.TempDir()
			if tt.posixOnly && runtime.GOOS == "plan9" {
				payload := filepath.Join(t.TempDir(), "payload")
				if err := os.WriteFile(payload, []byte("good: bad\x00value\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				tt.content = []byte("#!/bin/ape/sh\n/bin/cat '" + payload + "'\n")
			}
			if err := os.WriteFile(filepath.Join(dir, tt.fileName), tt.content, tt.mode); err != nil {
				t.Fatal(err)
			}

			_, err := loadExternalFactsForTest(testSession, []string{dir})
			if !errors.Is(err, ErrNullByte) {
				t.Fatalf("loadExternalFactsForTest(testSession) err = %v, want ErrNullByte", err)
			}
		})
	}
}

func TestYAMLErrorIsNullByteRecognizesParserMessages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "yaml control character", err: errors.New("yaml: control characters are not allowed"), want: true},
		{name: "yaml null codepoint", err: errors.New("yaml: did not find expected key near #x0000"), want: true},
		{name: "ordinary parse error", err: errors.New("yaml: did not find expected key"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := yamlErrorIsNullByte(tt.err); got != tt.want {
				t.Fatalf("yamlErrorIsNullByte(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestExternalFactGroups_includesEveryExternalDirectoryEntry(t *testing.T) {
	dir := t.TempDir()
	entries := map[string]os.FileMode{
		"external.sh": 0o700,
		".hidden":     0o600,
		"ignored.bak": 0o600,
	}
	for name, mode := range entries {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("ignored=true\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := ExternalFactGroups([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []FactGroup{
		{Name: ".hidden"},
		{Name: "external.sh"},
		{Name: "ignored.bak"},
		{Name: "nested"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExternalFactGroups() = %#v, want %#v", got, want)
	}
}

func TestExternalFactGroupsSkipsMissingDirectories(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.txt"), []byte("site=lab\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ExternalFactGroups([]string{filepath.Join(t.TempDir(), "missing"), dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []FactGroup{{Name: "site.txt"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExternalFactGroups() = %#v, want %#v", got, want)
	}
}

func BenchmarkLoadExternalFactsForTest(b *testing.B) {
	dir := b.TempDir()
	files := map[string]string{
		"site.txt":      "site=lab\nowner=platform=team\n",
		"metadata.json": `{"roles":["web","db"],"enabled":true,"count":3}`,
		"region.yaml":   "region: us-west\nnested:\n  enabled: true\n",
		"ignored.bak":   "ignored=true\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		facts, err := loadExternalFactsForTest(testSession, []string{dir})
		if err != nil {
			b.Fatal(err)
		}
		if len(facts) != 7 {
			b.Fatalf("loadExternalFactsForTest(testSession) len = %d, want 7", len(facts))
		}
	}
}

func TestCustomExternalExecutionBounds(t *testing.T) {
	for _, mode := range []string{"stdout", "stderr", "deadline", "parent"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				loader := externalFactLoader{s: NewSessionContext(ctx), executor: func(ctx context.Context, s ExternalSource, out, stderr io.Writer) error {
					switch mode {
					case "parent":
						cancel()
					case "deadline":
					default:
						if mode == "stderr" {
							out = stderr
						}
						if n, err := out.Write(make([]byte, externalFactMaxBytes)); n != externalFactMaxBytes || err != nil {
							t.Fatalf("boundary write = %d, %v", n, err)
						}
						if n, err := out.Write(nil); n != 0 || err != nil || ctx.Err() != nil {
							t.Fatalf("empty write = %d, %v, context %v", n, err, ctx.Err())
						}
						if _, err := out.Write([]byte{1}); !errors.Is(err, ErrExternalFactTooLarge) {
							t.Fatal(err)
						}
					}
					<-ctx.Done()
					return nil
				}}
				facts, err := loader.executeCustom(ExternalSource{Path: "fixture", Kind: ExternalExecutable})
				if err == nil || len(facts) != 0 || mode == "parent" && !errors.Is(err, context.Canceled) || (mode == "stdout" || mode == "stderr") && !errors.Is(err, ErrExternalFactTooLarge) {
					t.Fatalf("facts=%v error=%v", facts, err)
				}
			})
		})
	}
}

func TestCustomPowerShellSelection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.ps1")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	host := &fakeExternalFactLoaderHost{goosValue: "windows"}
	loader := externalFactLoader{dirs: []string{dir}, host: host, mode: externalFactLoaderLibrary, executor: func(ctx context.Context, source ExternalSource, out, stderr io.Writer) error {
		if source.Kind != ExternalPowerShell || source.Path != path {
			t.Fatalf("source=%v", source)
		}
		_, err := io.WriteString(out, "site=fixture")
		return err
	}}
	facts, err := loader.load()
	if err != nil || len(facts) != 1 || facts[0].Value != "fixture" || len(host.runCommandNames) != 0 {
		t.Fatalf("facts=%v error=%v", facts, err)
	}
}

func TestWindowsSelectionRejectsFileAsDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "collector.exe")
	missing := filepath.Join(dir, "missing")
	host := &fakeExternalFactLoaderHost{
		goosValue:        "windows",
		fileReadableFunc: func(path string) bool { return path == file },
		readDirFunc: func(path string) ([]os.DirEntry, error) {
			if path == missing {
				return nil, os.ErrNotExist
			}
			return nil, nil
		},
	}
	calls := 0
	loader := externalFactLoader{
		host: host, mode: externalFactLoaderLibrary, dirs: []string{missing, dir},
		selector: func(context.Context, []ExternalSource) ([]ExternalSourceID, error) {
			calls++
			return nil, nil
		},
	}
	if _, err := loader.load(); err != nil || calls != 1 {
		t.Fatalf("missing and empty directories: calls=%d err=%v", calls, err)
	}
	loader.dirs = append(loader.dirs, file)
	if _, err := loader.load(); err == nil || calls != 1 {
		t.Fatalf("regular file: calls=%d err=%v", calls, err)
	}
}
