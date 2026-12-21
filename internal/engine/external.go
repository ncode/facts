package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ErrNullByte reports an external fact name or value containing a NUL byte.
var ErrNullByte = errors.New("external fact contains a null byte reference")

// ErrExternalFactTooLarge reports an external fact source exceeding the byte cap.
var ErrExternalFactTooLarge = errors.New("external fact exceeds size limit")

const (
	externalFactResolutionEnv  = "FACTER_EXTERNAL_FACTS_RUNNING"
	externalFactCommandTimeout = 30 * time.Second
	externalFactMaxBytes       = 1 << 20
)

// reservedDisableControlName is the resolved external-fact name reserved for the
// disabled-set control variable. Any FACTS_*/FACTER_* variable resolving to this
// name (FACTS_DISABLE, FACTSDISABLE, FACTER_DISABLE, FACTERDISABLE) feeds the
// disabled set instead of becoming an external fact named "disable".
const reservedDisableControlName = "disable"

var errExternalFactOpen = errors.New("open external fact")

type externalFactLoaderMode int

const (
	externalFactLoaderCLI externalFactLoaderMode = iota
	externalFactLoaderLibrary
)

type externalFactLoaderHost interface {
	readDir(string) ([]os.DirEntry, error)
	open(string) (io.ReadCloser, error)
	fileReadable(string) bool
	environ() []string
	goos() string
	runCommand(context.Context, string, ...string) ([]byte, []byte, error)
	externalFactResolutionRunning() bool
}

type externalFactOSHost struct{}

func (externalFactOSHost) readDir(dir string) ([]os.DirEntry, error) {
	return os.ReadDir(dir)
}

func (externalFactOSHost) open(path string) (io.ReadCloser, error) {
	return os.Open(path)
}

func (externalFactOSHost) fileReadable(path string) bool {
	return fileReadable(path)
}

func (externalFactOSHost) environ() []string {
	return os.Environ()
}

func (externalFactOSHost) goos() string {
	return runtime.GOOS
}

func (externalFactOSHost) runCommand(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	return runExternalFactCommand(ctx, name, args...)
}

func (externalFactOSHost) externalFactResolutionRunning() bool {
	return ExternalFactResolutionRunning()
}

type externalFactLoader struct {
	format      ExternalFormat
	selector    ExternalSelector
	executor    ExternalExecutor
	s           *Session
	mode        externalFactLoaderMode
	dirs        []string
	overrides   []string
	blocked     map[string]bool
	host        externalFactLoaderHost
	includeEnv  bool
	cache       *FactCache
	cacheWrites *[]externalCacheWrite
}

func (l externalFactLoader) withDefaults() externalFactLoader {
	if l.s == nil {
		l.s = NewSession()
	}
	if l.host == nil {
		l.host = externalFactOSHost{}
	}
	return l
}

// ExternalFactResolutionRunning reports whether Facts is already resolving
// executable external facts in this process tree.
func ExternalFactResolutionRunning() bool {
	return os.Getenv(externalFactResolutionEnv) != ""
}

func (l externalFactLoader) load() ([]ResolvedFact, error) {
	l = l.withDefaults()
	facts, failures, err := l.loadDirFacts()
	if err != nil {
		return nil, err
	}
	if l.includeEnv && l.s.Context().Err() == nil {
		start := l.s.startTiming()
		envFacts, err := loadExternalEnvFacts(l.host.environ(), l.cache != nil)
		recordTiming(start, envFacts)
		if err != nil {
			if l.mode == externalFactLoaderCLI {
				return nil, err
			}
			failures = append(failures, sourceError("environment", err))
		} else {
			facts = append(facts, envFacts...)
		}
	}
	if l.mode == externalFactLoaderLibrary {
		return facts, errors.Join(failures...)
	}
	return facts, nil
}

func (l externalFactLoader) walk(yield func(externalCandidate, error) bool) {
	for i, dir := range l.dirs {
		if l.s.Context().Err() != nil {
			return
		}
		if dir == "" {
			continue
		}
		if l.selector != nil || l.executor != nil {
			abs, err := filepath.Abs(dir)
			if err != nil {
				if !yield(externalCandidate{}, err) {
					return
				}
				continue
			}
			dir = abs
		}
		// Windows can report a regular file as an empty directory to ReadDir.
		if l.selector != nil && l.host.goos() == "windows" && l.host.fileReadable(dir) {
			if !yield(externalCandidate{}, fmt.Errorf("read external dir %s: not a directory", dir)) {
				return
			}
			continue
		}
		entries, err := l.host.readDir(dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			err = fmt.Errorf("read external dir %s: %w", dir, err)
			if !yield(externalCandidate{}, err) {
				return
			}
			continue
		}
		slices.SortFunc(entries, func(a, b os.DirEntry) int {
			return strings.Compare(b.Name(), a.Name())
		})
		for _, entry := range entries {
			if l.s.Context().Err() != nil {
				return
			}
			if l.blocked[strings.ToLower(entry.Name())] {
				l.s.debug(fmt.Sprintf("External fact file %s blocked.", entry.Name()))
				continue
			}
			if entry.IsDir() {
				continue
			}
			if ignoredBackupExternalFactFile(entry.Name()) {
				l.s.debug(fmt.Sprintf("External fact file %s ignored: %s extension.", entry.Name(), strings.ToLower(filepath.Ext(entry.Name()))))
				continue
			}
			if ignoredExternalFactFile(entry.Name()) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			info, err := entry.Info()
			if err != nil {
				err = fmt.Errorf("stat external fact %s: %w", path, err)
				if !yield(externalCandidate{}, err) {
					return
				}
				continue
			}
			kind := l.sourceKind(path, info.Mode())
			if kind == "" {
				continue
			}
			source := ExternalSource{Path: path, Kind: kind}
			if l.selector != nil || l.executor != nil {
				source.ID = ExternalSourceID{new(byte)}
			}
			if !yield(externalCandidate{source, i}, nil) {
				return
			}
		}
	}
}

func (l externalFactLoader) loadDirFacts() ([]ResolvedFact, []error, error) {
	facts := []ResolvedFact{}
	var failures []error
	var nativeNames map[string]int
	for candidate, err := range l.sources {
		if l.s.Context().Err() != nil {
			return facts, failures, nil
		}
		if err != nil {
			if l.mode == externalFactLoaderCLI {
				return nil, nil, err
			}
			failures = append(failures, err)
			continue
		}
		path := candidate.Path
		// The first default directory is native. Keep execution order independent of precedence.
		if candidate.dir > 0 && nativeNames == nil && l.overrides != nil {
			nativeNames = factWinnerIndexes(facts)
			for _, name := range l.overrides {
				delete(nativeNames, name)
			}
		}
		start := l.s.startTiming()
		loaded, err := l.loadSource(candidate.ExternalSource)
		recordTiming(start, loaded)
		if err != nil {
			if l.mode == externalFactLoaderCLI {
				if errors.Is(err, errExternalFactExec) || l.s.Context().Err() != nil && errors.Is(err, l.s.Context().Err()) {
					continue
				}
				return nil, nil, err
			}
			switch {
			case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			// Discovery joins the parent error after collecting partial results.
			case candidate.Kind == ExternalExecutable, candidate.Kind == ExternalPowerShell,
				errors.Is(err, ErrNullByte), errors.Is(err, ErrExternalFactTooLarge), errors.Is(err, bufio.ErrTooLong):
				failures = append(failures, sourceError(path, err))
			default:
				failures = append(failures, err)
			}
			continue
		}
		if l.cache != nil {
			origin, err := filepath.Abs(path)
			if err != nil {
				origin = path
			}
			if l.strictSource(candidate.Kind) {
				origin = "json-only:" + origin
			}
			for i := range loaded {
				loaded[i].source = origin
			}
		}
		if len(nativeNames) != 0 {
			loaded = slices.DeleteFunc(loaded, func(fact ResolvedFact) bool {
				_, exists := nativeNames[fact.Name]
				return exists
			})
		}
		facts = append(facts, loaded...)
	}
	return facts, failures, nil
}

func loadExternalEnvFacts(env []string, recordSource bool) ([]ResolvedFact, error) {
	values := make(map[string]string)
	nativeNames := make(map[string]bool)
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if name == externalFactResolutionEnv {
			continue
		}
		factName, native, ok := environmentFactName(name)
		if !ok {
			continue
		}
		factName = strings.ToLower(factName)
		if factName == reservedDisableControlName {
			// FACTS_DISABLE / FACTER_DISABLE are reserved control keys that feed
			// the disabled set; they never resolve as external facts.
			continue
		}
		if err := validateExternalString(factName); err != nil {
			return nil, fmt.Errorf("external fact name %q: %w", factName, err)
		}
		if err := validateExternalString(value); err != nil {
			return nil, fmt.Errorf("external fact %s value: %w", factName, err)
		}
		// Facts-native FACTS_* variables win name collisions with the
		// facter-compatible FACTER_* variables, regardless of env order.
		if nativeNames[factName] && !native {
			continue
		}
		values[factName] = value
		if native {
			nativeNames[factName] = true
		}
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	facts := make([]ResolvedFact, 0, len(keys))
	for _, key := range keys {
		fact := ResolvedFact{Name: key, Value: values[key], Type: "external"}
		if recordSource {
			fact.source = "env:FACTER_"
			if nativeNames[key] {
				fact.source = "env:FACTS_"
			}
		}
		facts = append(facts, fact)
	}
	return facts, nil
}

// environmentDisabledFacts extracts the disabled-set entries from the reserved
// FACTS_DISABLE / FACTER_DISABLE control variables. The facts-native FACTS_*
// value wins over the facter-compatible FACTER_* value when both are set.
func environmentDisabledFacts(env []string) []string {
	var nativeValue, compatValue string
	var haveNative, haveCompat bool
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		factName, native, ok := environmentFactName(name)
		if !ok || strings.ToLower(factName) != reservedDisableControlName {
			continue
		}
		if native {
			nativeValue, haveNative = value, true
		} else {
			compatValue, haveCompat = value, true
		}
	}
	// Native-wins is presence-based, not value-based: an empty FACTS_DISABLE="" still
	// wins over a non-empty FACTER_DISABLE (it disables nothing), matching how the
	// FACTS_* external-fact value shadows FACTER_* regardless of content.
	switch {
	case haveNative:
		return splitDisableList(nativeValue)
	case haveCompat:
		return splitDisableList(compatValue)
	default:
		return nil
	}
}

// SplitDisableList splits a comma-separated --disable value into trimmed,
// lowercased entries, dropping empties, with the same semantics as the
// FACTS_DISABLE environment variable. It is the exported seam internal/app uses
// to feed EngineConfig.ExtraDisabled.
func SplitDisableList(value string) []string {
	return splitDisableList(value)
}

// splitDisableList splits a comma-separated disable list into trimmed,
// lowercased entries, dropping empties. It is shared by the FACTS_DISABLE
// environment variable and the --disable CLI option.
func splitDisableList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.ToLower(strings.TrimSpace(part)); part != "" {
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// environmentFactName maps an environment variable name to an external fact
// name. The facts-native FACTS_* prefix and the facter-compatible FACTER_*
// prefix are accepted with identical semantics; native reports whether the
// variable used the facts-native prefix.
func environmentFactName(name string) (factName string, native, ok bool) {
	lowerName := strings.ToLower(name)
	prefixes := []struct {
		prefix string
		native bool
	}{
		{prefix: "facts_", native: true},
		{prefix: "facts", native: true},
		{prefix: "facter_", native: false},
		{prefix: "facter", native: false},
	}
	for _, p := range prefixes {
		if rest, ok := strings.CutPrefix(lowerName, p.prefix); ok {
			return name[len(name)-len(rest):], p.native, isRubyWord(rest)
		}
	}
	return "", false, false
}

// HasExternalEnvFact reports whether an environment entry can supply the fact.
func HasExternalEnvFact(environ []string, fact string) bool {
	if strings.EqualFold(fact, reservedDisableControlName) {
		return false
	}
	for _, entry := range environ {
		name, _, assigned := strings.Cut(entry, "=")
		if !assigned || name == externalFactResolutionEnv {
			continue
		}
		if candidate, _, ok := environmentFactName(name); ok && strings.EqualFold(candidate, fact) {
			return true
		}
	}
	return false
}

func isRubyWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' {
			continue
		}
		return false
	}
	return true
}

func ignoredExternalFactFile(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	return ignoredBackupExternalFactFile(name)
}

func ignoredBackupExternalFactFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".bak", ".orig":
		return true
	default:
		return false
	}
}

// ExternalFactGroups returns fact group entries for loadable external fact files.
func ExternalFactGroups(dirs []string) ([]FactGroup, error) {
	groups := []FactGroup{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read external dir %s: %w", dir, err)
		}
		for _, entry := range entries {
			groups = append(groups, FactGroup{Name: entry.Name()})
		}
	}
	slices.SortFunc(groups, func(a, b FactGroup) int {
		return strings.Compare(a.Name, b.Name)
	})
	return groups, nil
}

func (l externalFactLoader) loadSource(source ExternalSource) ([]ResolvedFact, error) {
	path := source.Path
	var load func(string) ([]ResolvedFact, error)
	switch source.Kind {
	case ExternalText:
		load = l.loadExternalTxtFacts
	case ExternalJSON:
		load = l.loadExternalJSONFacts
	case ExternalYAML:
		load = l.loadExternalYAMLFacts
	default:
		if l.executor != nil {
			facts, err := l.executeCustom(source)
			for i := range facts {
				facts[i].skipNamedCache = true
			}
			return facts, err
		}
		if source.Kind == ExternalPowerShell {
			load = l.loadExternalPowerShellFacts
		} else {
			load = l.loadExternalExecutableFacts
		}
	}
	cachePath, ttl := l.cache.externalSourcePath(path, l.blocked)
	if cachePath != "" && l.strictSource(source.Kind) {
		cachePath += ".json-only"
	}
	var facts []ResolvedFact
	var cached bool
	if cachePath != "" {
		facts, cached = readExternalSource(cachePath, ttl)
	}
	var err error
	if !cached {
		facts, err = load(path)
		if cachePath != "" && l.cacheWrites != nil && facts != nil && err == nil && l.s.Context().Err() == nil {
			*l.cacheWrites = append(*l.cacheWrites, externalCacheWrite{
				path:  cachePath,
				facts: cloneFacts(FilterDisabledFacts(facts, l.blocked)),
			})
		}
	}
	if l.cache != nil {
		if _, configured := l.cache.ttls[filepath.Base(path)]; configured {
			for i := range facts {
				facts[i].skipNamedCache = true
			}
		}
	}
	return facts, err
}

func (l externalFactLoader) sourceKind(path string, mode os.FileMode) ExternalSourceKind {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".txt":
		if !mode.IsRegular() {
			return ""
		}
		return ExternalText
	case ".json":
		if !mode.IsRegular() {
			return ""
		}
		return ExternalJSON
	case ".yaml", ".yml":
		if !mode.IsRegular() {
			return ""
		}
		return ExternalYAML
	case ".rb":
		l.s.warn(fmt.Sprintf("Ruby fact files are not supported by the Go port; skipping %s. Rewrite it as an executable external fact (see docs/CUSTOM_FACT_MIGRATION.md).", path))
		return ""
	case ".ps1":
		if l.host.goos() == "windows" {
			if !l.host.externalFactResolutionRunning() {
				return ExternalPowerShell
			}
			return ""
		}
		if mode.IsRegular() && mode&0o111 != 0 && !l.host.externalFactResolutionRunning() {
			return ExternalExecutable
		}
		return ""
	default:
		if l.host.goos() != "windows" && windowsExecutableExternalFactExt(ext) {
			return ""
		}
		if l.host.goos() == "windows" && windowsExecutableExternalFactExt(ext) && mode.IsRegular() && !l.host.externalFactResolutionRunning() {
			return ExternalExecutable
		}
		if mode.IsRegular() && mode&0o111 != 0 && !l.host.externalFactResolutionRunning() {
			return ExternalExecutable
		}
		if mode.IsRegular() {
			reportEmptyStructuredExternalFact(l.s, path)
		}
		return ""
	}
}

func windowsExecutableExternalFactExt(ext string) bool {
	switch ext {
	case ".bat", ".cmd", ".exe", ".com":
		return true
	default:
		return false
	}
}

func (l externalFactLoader) loadExternalTxtFacts(path string) ([]ResolvedFact, error) {
	data, err := l.readExternalFactFile(path)
	if err != nil {
		if errors.Is(err, errExternalFactOpen) {
			return nil, nil
		}
		return nil, err
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	facts, err := parseKeyValueFacts(scanner)
	if err != nil {
		return nil, fmt.Errorf("scan external fact %s: %w", path, err)
	}
	return facts, nil
}

func parseKeyValueFacts(scanner *bufio.Scanner) ([]ResolvedFact, error) {
	scanner.Buffer(make([]byte, 0, 64*1024), externalFactMaxBytes)
	facts := []ResolvedFact{}
	for scanner.Scan() {
		name, value, ok := strings.Cut(scanner.Text(), "=")
		if !ok || value == "" {
			continue
		}
		name = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "\ufeff"))
		if name == "" {
			continue
		}
		if err := validateExternalString(name); err != nil {
			return nil, fmt.Errorf("external fact name %q: %w", name, err)
		}
		if err := validateExternalString(value); err != nil {
			return nil, fmt.Errorf("external fact %s value: %w", name, err)
		}
		facts = append(facts, ResolvedFact{Name: name, Value: value, Type: "external"})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return facts, nil
}

func (l externalFactLoader) loadExternalExecutableFacts(path string) ([]ResolvedFact, error) {
	return l.loadExternalCommandFacts(externalExecutableCommandName(path), path)
}

func externalExecutableCommandName(path string) string {
	if strings.ContainsAny(path, " \t") {
		return strconv.Quote(path)
	}
	return path
}

func (l externalFactLoader) loadExternalPowerShellFacts(path string) ([]ResolvedFact, error) {
	powershell := currentPowerShellPath(systemRootFromEnv(l.host.environ()), l.host.fileReadable)
	return l.loadExternalCommandFacts(
		powershell,
		`"`+powershell+`" -NoProfile -NonInteractive -NoLogo -ExecutionPolicy Bypass -File "`+path+`"`,
		"-NoProfile", "-NonInteractive", "-NoLogo", "-ExecutionPolicy", "Bypass", "-File", path,
	)
}

func systemRootFromEnv(env []string) string {
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, "SYSTEMROOT") {
			return value
		}
	}
	return ""
}

func currentPowerShellPath(systemRoot string, readable func(string) bool) string {
	if systemRoot != "" {
		sysnative := systemRoot + `\sysnative\WindowsPowershell\v1.0\powershell.exe`
		if readable(sysnative) {
			return sysnative
		}
		system32 := systemRoot + `\system32\WindowsPowershell\v1.0\powershell.exe`
		if readable(system32) {
			return system32
		}
	}
	return "powershell.exe"
}

func fileReadable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// errExternalFactExec marks an executable external fact that failed to run;
// the CLI path skips these silently while engines surface them as discovery
// failures.
var errExternalFactExec = ErrExternalExecution

func (l externalFactLoader) loadExternalCommandFacts(name, warningName string, args ...string) ([]ResolvedFact, error) {
	return l.commandFacts(warningName, func(ctx context.Context) ([]byte, []byte, error) {
		return l.host.runCommand(ctx, name, args...)
	})
}

func (l externalFactLoader) executeCustom(source ExternalSource) ([]ResolvedFact, error) {
	return l.commandFacts(source.Path, func(ctx context.Context) ([]byte, []byte, error) {
		return captureExternalOutput(ctx, func(ctx context.Context, stdout, stderr io.Writer) error {
			return l.executor(ctx, source, stdout, stderr)
		})
	})
}

func (l externalFactLoader) commandFacts(warningName string, run func(context.Context) ([]byte, []byte, error)) ([]ResolvedFact, error) {
	ctx, cancel := context.WithTimeoutCause(l.s.Context(), externalFactCommandTimeout, commandDeadline)
	defer cancel()

	out, stderr, err := run(ctx)
	// The first cause survives a parent deadline that expires during cleanup.
	if errors.Is(err, ErrExternalFactTooLarge) {
		return nil, fmt.Errorf("%w: %s: %w", errExternalFactExec, warningName, ErrExternalFactTooLarge)
	}
	if context.Cause(ctx) == commandDeadline {
		return nil, fmt.Errorf("%w: %s: %w", errExternalFactExec, warningName, ErrExternalTimeout)
	}
	if parentErr := l.s.Context().Err(); parentErr != nil {
		return nil, fmt.Errorf("execute external fact %s: %w", warningName, parentErr)
	}
	if err != nil {
		return nil, errExternalFactExec
	}
	if len(bytes.TrimSpace(stderr)) != 0 {
		if l.mode == externalFactLoaderCLI {
			l.s.warn(fmt.Sprintf("Command %s completed with the following stderr message: %s", warningName, strings.TrimSpace(string(stderr))))
		} else {
			l.s.warn("External command wrote to stderr")
		}
	}
	if l.format == JSONOnly {
		return strictExternalFacts(out)
	}
	if len(out) == 0 {
		return []ResolvedFact{}, nil
	}

	var values map[string]any
	if err := yaml.NewDecoder(bytes.NewReader(out)).Decode(&values); err == nil && len(values) > 0 {
		return externalExecutableYAMLFactsFromMap(values)
	} else if yamlErrorIsNullByte(err) {
		return nil, fmt.Errorf("decode executable external fact %s: %w", warningName, ErrNullByte)
	}
	facts, err := parseKeyValueFacts(bufio.NewScanner(bytes.NewReader(out)))
	if err != nil {
		return nil, fmt.Errorf("parse executable external fact %s: %w", warningName, err)
	}
	return facts, nil
}

func runExternalFactCommand(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	cmdName := name
	if unquoted, err := strconv.Unquote(name); err == nil {
		cmdName = unquoted
	}
	return captureExternalOutput(ctx, func(ctx context.Context, stdout, stderr io.Writer) error {
		cmd := exec.CommandContext(ctx, cmdName, args...)
		cmd.WaitDelay = commandPipeGrace
		cmd.Env = append(os.Environ(), externalFactResolutionEnv+"=1")
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		return cmd.Run()
	})
}

func captureExternalOutput(ctx context.Context, run func(context.Context, io.Writer, io.Writer) error) ([]byte, []byte, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	cancel := func() { stop(streamOverflow) }
	stdout := limitedBuffer{limit: externalFactMaxBytes, cancel: cancel}
	stderr := limitedBuffer{limit: externalFactMaxBytes, cancel: cancel}
	err := run(ctx, &stdout, &stderr)
	if context.Cause(ctx) == streamOverflow {
		err = ErrExternalFactTooLarge
	} else if ctx.Err() != nil {
		err = ctx.Err()
	}
	return stdout.Bytes(), stderr.Bytes(), err
}

func (l externalFactLoader) loadExternalJSONFacts(path string) ([]ResolvedFact, error) {
	data, err := l.readExternalFactFile(path)
	if err != nil {
		if errors.Is(err, errExternalFactOpen) {
			return nil, nil
		}
		return nil, err
	}

	value, err := decodeExternalJSON(data)
	if err != nil {
		return nil, nil
	}
	values, ok := value.(map[string]any)
	if !ok {
		reportStructuredExternalFactWithoutKeyValueData(l.s, path)
		return nil, nil
	}
	if len(values) == 0 {
		reportEmptyStructuredExternalFact(l.s, path)
		return []ResolvedFact{}, nil
	}
	return externalFactsFromMap(values)
}

func (l externalFactLoader) loadExternalYAMLFacts(path string) ([]ResolvedFact, error) {
	data, err := l.readExternalFactFile(path)
	if err != nil {
		if errors.Is(err, errExternalFactOpen) {
			return nil, nil
		}
		return nil, err
	}

	var value any
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&value); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if yamlErrorIsNullByte(err) {
			return nil, fmt.Errorf("decode external fact %s: %w", path, ErrNullByte)
		}
		return nil, nil
	}
	values, ok := value.(map[string]any)
	if !ok {
		reportStructuredExternalFactWithoutKeyValueData(l.s, path)
		return nil, nil
	}
	if len(values) == 0 {
		reportEmptyStructuredExternalFact(l.s, path)
		return []ResolvedFact{}, nil
	}
	return externalYAMLFactsFromMap(values)
}

func reportEmptyStructuredExternalFact(s *Session, path string) {
	s.debug(fmt.Sprintf("Structured data fact file %s was parsed but was either empty or an invalid filetype (valid filetypes are .yaml, .json, and .txt).", path))
}

func reportStructuredExternalFactWithoutKeyValueData(s *Session, path string) {
	s.reportError(fmt.Sprintf("Structured data fact file %s was parsed but no key=>value data was returned.", path))
}

func externalYAMLFactsFromMap(values map[string]any) ([]ResolvedFact, error) {
	return externalFactsFromMap(normalizeYAMLSymbolMap(values))
}

func externalExecutableYAMLFactsFromMap(values map[string]any) ([]ResolvedFact, error) {
	return externalFactsFromMap(normalizeExecutableYAMLValue(normalizeYAMLSymbolMap(values)).(map[string]any))
}

func normalizeExecutableYAMLValue(value any) any {
	switch v := value.(type) {
	case string:
		if parsed, ok := parseExecutableYAMLTime(v); ok {
			return parsed.Format(time.RFC3339)
		}
		return v
	case []any:
		for i := range v {
			v[i] = normalizeExecutableYAMLValue(v[i])
		}
		return v
	case map[string]any:
		for key := range v {
			v[key] = normalizeExecutableYAMLValue(v[key])
		}
		return v
	default:
		return v
	}
}

func (l externalFactLoader) readExternalFactFile(path string) ([]byte, error) {
	file, err := l.host.open(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errExternalFactOpen, err)
	}
	defer file.Close()
	data, err := readExternalFactData(file)
	if err != nil {
		return nil, fmt.Errorf("read external fact %s: %w", path, err)
	}
	return data, nil
}

func readExternalFactData(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(externalFactMaxBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > externalFactMaxBytes {
		return nil, ErrExternalFactTooLarge
	}
	return data, nil
}

type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	tooLarge bool
	cancel   context.CancelFunc
}

func (b *limitedBuffer) Bytes() []byte {
	return b.buf.Bytes()
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.limit <= 0 {
		b.markTooLarge()
		return 0, ErrExternalFactTooLarge
	}
	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		b.markTooLarge()
		return 0, ErrExternalFactTooLarge
	}
	if len(p) <= remaining {
		_, _ = b.buf.Write(p)
		return len(p), nil
	}
	_, _ = b.buf.Write(p[:remaining])
	b.markTooLarge()
	return remaining, ErrExternalFactTooLarge
}

func (b *limitedBuffer) markTooLarge() {
	if b.tooLarge {
		return
	}
	b.tooLarge = true
	if b.cancel != nil {
		b.cancel()
	}
}

func parseExecutableYAMLTime(value string) (time.Time, bool) {
	layouts := []string{
		"2006-01-02 15:04:05.999999999 -07:00",
		"2006-01-02 15:04:05 -07:00",
		"2006-01-02T15:04:05.999999999-07:00",
		"2006-01-02T15:04:05-07:00",
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999 Z",
		"2006-01-02 15:04:05 Z",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func normalizeYAMLSymbolMap[K comparable](values map[K]any) map[K]any {
	normalized := make(map[K]any, len(values))
	for key, value := range values {
		if name, ok := any(key).(string); ok {
			canonical := trimYAMLSymbol(name)
			if canonical != name {
				// A string key implies K can also hold its normalized spelling.
				key = any(canonical).(K)
				if _, literal := values[key]; literal && trimYAMLSymbol(canonical) == canonical {
					continue
				}
			}
		}
		normalized[key] = normalizeYAMLSymbolValue(value)
	}
	return normalized
}

func normalizeYAMLSymbolValue(value any) any {
	switch v := value.(type) {
	case string:
		return trimYAMLSymbol(v)
	case []any:
		for i := range v {
			v[i] = normalizeYAMLSymbolValue(v[i])
		}
		return v
	case map[string]any:
		return normalizeYAMLSymbolMap(v)
	case map[any]any:
		return normalizeYAMLSymbolMap(v)
	default:
		return value
	}
}

func trimYAMLSymbol(value string) string {
	trimmed, ok := strings.CutPrefix(value, ":")
	if !ok || trimmed == "" {
		return value
	}
	return trimmed
}

func externalFactsFromMap(values map[string]any) ([]ResolvedFact, error) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	facts := make([]ResolvedFact, 0, len(values))
	for _, key := range keys {
		name := strings.ToLower(key)
		if err := validateExternalString(name); err != nil {
			return nil, fmt.Errorf("external fact name %q: %w", name, err)
		}
		value, err := normalizeStructuredValue(values[key])
		if err != nil {
			return nil, fmt.Errorf("external fact %s value: %w", name, err)
		}
		facts = append(facts, ResolvedFact{Name: name, Value: value, Type: "external"})
	}
	return facts, nil
}

func validateExternalString(value string) error {
	if strings.ContainsRune(value, '\x00') {
		return ErrNullByte
	}
	return nil
}

func yamlErrorIsNullByte(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "control") || strings.Contains(message, "#x0000")
}

func normalizeStructuredValue(value any) (any, error) {
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			if i > 1<<31-1 || i < -1<<31 {
				return i, nil
			}
			return int(i), nil
		}
		if n, err := strconv.ParseUint(v.String(), 10, 64); err == nil {
			return n, nil
		}
		if f, err := v.Float64(); err == nil {
			return f, nil
		}
		return v.String(), nil
	case string:
		if err := validateExternalString(v); err != nil {
			return nil, err
		}
		return v, nil
	case []any:
		for i := range v {
			value, err := normalizeStructuredValue(v[i])
			if err != nil {
				return nil, err
			}
			v[i] = value
		}
		return v, nil
	case map[string]any:
		for key := range v {
			if err := validateExternalString(key); err != nil {
				return nil, err
			}
			value, err := normalizeStructuredValue(v[key])
			if err != nil {
				return nil, err
			}
			v[key] = value
		}
		return v, nil
	case time.Time:
		if v.Hour() == 0 && v.Minute() == 0 && v.Second() == 0 && v.Nanosecond() == 0 {
			return v, nil
		}
		return v.Format("2006-01-02 15:04:05.000000000"), nil
	default:
		return value, nil
	}
}
