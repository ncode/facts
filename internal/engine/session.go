package engine

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// coreCommandTimeout bounds each core probe command so one wedged subprocess
// (a hung wmic/powershell, a corrupted WMI repository, a stuck system_profiler)
// can't hang discovery forever. The CLI runs Discover with a background
// context, so without this a single stuck probe would block the whole run;
// external facts already cap themselves with externalFactCommandTimeout.
var coreCommandTimeout = 30 * time.Second

const commandPipeGrace = 250 * time.Millisecond

type hostOS interface {
	windowsAdministrator() *bool
	goos() string
	run(context.Context, string, ...string) string
	kernelRelease(context.Context) string
	readFile(string) ([]byte, error)
	readDir(string) ([]os.DirEntry, error)
	stat(string) (os.FileInfo, error)
	lstat(string) (os.FileInfo, error)
	glob(string) ([]string, error)
	statMountpoint(string) (mountStat, bool)
	environ() []string
}

type osHost struct{}

func (osHost) goos() string {
	return runtime.GOOS
}

func (osHost) run(ctx context.Context, name string, args ...string) string {
	cmdName, ok := coreCommandExecutable(name, runtime.GOOS)
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, coreCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, cmdName, args...)
	cmd.WaitDelay = commandPipeGrace
	cmd.Env = coreCommandEnv(os.Environ(), runtime.GOOS)
	data, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(data)
}

func coreCommandEnv(env []string, goos string) []string {
	if goos != "windows" {
		// Unix probes (uname, sysctl, ...) need nothing but a trusted PATH;
		// dropping the rest closes LD_PRELOAD/HOME-style hijacks of
		// dynamically linked probe binaries.
		return []string{"PATH=" + coreCommandSearchPath(goos, env)}
	}
	// ponytail: Windows probes shell out to powershell/wmic/CIM, which hang
	// with a near-empty environment, so keep the inherited env and override
	// only the hijackable Path/SystemRoot/WINDIR with trusted values.
	root := coreWindowsRoot()
	out := make([]string, 0, len(env)+3)
	for _, entry := range env {
		if name, _, ok := strings.Cut(entry, "="); ok && coreWindowsManagedEnv(name) {
			continue
		}
		out = append(out, entry)
	}
	return append(out,
		"SystemRoot="+root,
		"WINDIR="+root,
		"Path="+coreCommandSearchPath(goos, env),
	)
}

// coreWindowsManagedEnv reports whether coreCommandEnv overrides name with a
// trusted value, so the caller's copy is dropped before the override is added.
func coreWindowsManagedEnv(name string) bool {
	switch strings.ToLower(name) {
	case "path", "systemroot", "windir":
		return true
	}
	return false
}

func coreCommandExecutable(name, goos string) (string, bool) {
	if commandHasPathSeparator(name, goos) {
		return name, true
	}
	for _, dir := range strings.Split(coreCommandSearchPath(goos, os.Environ()), corePathListSeparator(goos)) {
		if dir == "" {
			continue
		}
		for _, candidate := range coreCommandCandidates(filepath.Join(dir, name), goos) {
			if coreCommandFileExecutable(candidate, goos) {
				return candidate, true
			}
		}
	}
	return "", false
}

func commandHasPathSeparator(name, goos string) bool {
	if strings.ContainsAny(name, `/\`) {
		return true
	}
	return goos == "windows" && strings.Contains(name, ":")
}

func coreCommandCandidates(path, goos string) []string {
	if goos != "windows" || filepath.Ext(path) != "" {
		return []string{path}
	}
	return []string{path + ".exe", path + ".com", path + ".bat", path + ".cmd"}
}

func coreCommandFileExecutable(path, goos string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return goos == "windows" || info.Mode()&0o111 != 0
}

func coreCommandSearchPath(goos string, env []string) string {
	sep := corePathListSeparator(goos)
	if goos == "windows" {
		root := coreWindowsRoot()
		return strings.Join([]string{
			root + `\System32`,
			root,
			root + `\System32\Wbem`,
			root + `\System32\WindowsPowerShell\v1.0`,
		}, sep)
	}
	return strings.Join([]string{"/usr/sbin", "/usr/bin", "/sbin", "/bin"}, sep)
}

func corePathListSeparator(goos string) string {
	if goos == "windows" {
		return ";"
	}
	return ":"
}

func (osHost) readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func (osHost) readDir(path string) ([]os.DirEntry, error) {
	return os.ReadDir(path)
}

func (osHost) stat(path string) (os.FileInfo, error) {
	return os.Stat(path)
}

func (osHost) lstat(path string) (os.FileInfo, error) {
	return os.Lstat(path)
}

func (osHost) glob(pattern string) ([]string, error) {
	return filepath.Glob(pattern)
}

func (osHost) statMountpoint(path string) (mountStat, bool) {
	return statMountpoint(path)
}

func (osHost) environ() []string {
	return os.Environ()
}

// Session carries the state of one resolution run: memoized host probes and
// resolution-scoped caches. Resolvers share a Session so facts derived from
// the same probe agree within a run; a fresh Session re-reads the host, which
// is how discovery stays current and how independent engines stay isolated.
type Session struct {
	timing      bool
	ctx         context.Context
	host        hostOS
	mountProbes *mountProbePool
	// logger receives engine diagnostics when the session belongs to an
	// Engine; when nil, diagnostics fall back to the process-wide handler
	// callbacks that back the CLI and the Ruby-compat API.
	logger *slog.Logger

	coreFacts struct {
		mu sync.Mutex
		// built distinguishes "never built" from "built with an empty disabled
		// set"; fingerprint identifies the disabled set the memo was built for so
		// a later call with a different set rebuilds instead of returning stale
		// gating.
		built       bool
		fingerprint string
		facts       []ResolvedFact
	}

	augeasVersion                memo[string]
	architectureName             memo[string]
	kernelRelease                memo[string]
	hardwareModel                memo[string]
	macOSModel                   memo[string]
	oSRelease                    memo[any]
	windowsOSVersionInput        memo[string]
	macOSInfo                    memo[macOSInfo]
	macOSSystemProfilerHardware  memo[macOSSystemProfilerHardware]
	macOSSystemProfilerSoftware  memo[macOSSystemProfilerSoftware]
	macOSSystemProfilerEthernet  memo[macOSSystemProfilerEthernet]
	linuxDistro                  memo[linuxDistro]
	totalPhysicalMemoryBytes     memo[int64]
	availablePhysicalMemoryBytes memo[int64]
	totalSwapMemoryBytes         memo[int64]
	availableSwapMemoryBytes     memo[int64]
	swapEncrypted                memo[bool]
	windowsMemory                memo[windowsMemory]
	freeBSDMemoryInfo            memo[freeBSDMemoryInfo]
	bsdMemoryInfo                memo[bsdMemoryInfo]
	darwinSwapUsage              memo[darwinSwapUsage]
	linuxMeminfo                 memo[string]
	processorSpeed               memo[string]
	processorModels              memo[[]string]
	processorTopology            memo2[int, int]
	platformProcessorInfo        memo[processorInfo]
	processorExtensions          memo[[]string]
	uptime                       memo[uptimeInfo]
	loadAverages                 memo[map[string]any]
	filesystems                  memo[[]string]
	identity                     memo[map[string]any]
	dmi                          memo[map[string]any]
	linuxVirtualization          memo[linuxVirtualizationInput]
	windowsVirtualization        memo[windowsVirtualizationInput]
}

// NewSession returns an empty Session; probes run on first use.
func NewSession() *Session {
	return NewSessionContext(context.Background())
}

// NewSessionContext returns an empty Session whose command executions and
// metadata requests are bound to ctx.
func NewSessionContext(ctx context.Context) *Session {
	if ctx == nil {
		ctx = context.Background()
	}
	return &Session{ctx: ctx, host: osHost{}, mountProbes: &mountProbes, logger: slog.New(slog.DiscardHandler)}
}

// Context returns the context this session's resolution work runs under.
func (s *Session) Context() context.Context {
	return s.ctx
}

func (s *Session) startTiming() time.Time {
	if !s.timing {
		return time.Time{}
	}
	return time.Now()
}

func recordTiming(start time.Time, facts []ResolvedFact) {
	if start.IsZero() {
		return
	}
	elapsed := time.Since(start)
	for i := range facts {
		facts[i].elapsed = elapsed
	}
}

func (s *Session) goos() string {
	return s.host.goos()
}

func (s *Session) readFile(path string) ([]byte, error) {
	return s.host.readFile(path)
}

func (s *Session) readDir(path string) ([]os.DirEntry, error) {
	return s.host.readDir(path)
}

func (s *Session) stat(path string) (os.FileInfo, error) {
	return s.host.stat(path)
}

func (s *Session) lstat(path string) (os.FileInfo, error) {
	return s.host.lstat(path)
}

func (s *Session) glob(pattern string) ([]string, error) {
	return s.host.glob(pattern)
}

func (s *Session) statMountpoint(path string) (mountStat, bool) {
	return s.statMountpointContext(s.ctx, path)
}

func (s *Session) statMountpointContext(ctx context.Context, path string) (mountStat, bool) {
	got, completed := s.mountProbes.probe(ctx, mountProbeKey{host: s.host, path: path}, func() mountProbeResult {
		stats, ok := s.host.statMountpoint(path)
		return mountProbeResult{stats: stats, ok: ok}
	})
	return got.stats, completed && got.ok
}

const mountProbeTimeout = 200 * time.Millisecond
const mountCollectionTimeout = 2 * time.Second
const mountProbeLimit = 4

type mountProbeKey struct {
	host hostOS
	path string
	bulk bool
}

type mountProbeResult struct {
	stats mountStat
	ok    bool
	bulk  map[string]mountStat
}

type mountProbeCall struct {
	done   chan struct{}
	result mountProbeResult
}

type mountProbePool struct {
	mu      sync.Mutex
	pending map[mountProbeKey]*mountProbeCall
	changed chan struct{}
}

var mountProbes mountProbePool

func (p *mountProbePool) probe(parent context.Context, key mountProbeKey, probe func() mountProbeResult) (mountProbeResult, bool) {
	ctx, cancel := context.WithTimeout(parent, mountProbeTimeout)
	defer cancel()
	call := p.start(ctx, key, probe)
	if call == nil {
		return mountProbeResult{}, false
	}
	select {
	case <-call.done:
		return call.result, ctx.Err() == nil
	case <-ctx.Done():
		return mountProbeResult{}, false
	}
}

func (p *mountProbePool) start(ctx context.Context, key mountProbeKey, probe func() mountProbeResult) *mountProbeCall {
	for {
		p.mu.Lock()
		if ctx.Err() != nil {
			p.mu.Unlock()
			return nil
		}
		if call := p.pending[key]; call != nil {
			p.mu.Unlock()
			return call
		}
		if len(p.pending) < mountProbeLimit {
			call := &mountProbeCall{done: make(chan struct{})}
			if p.pending == nil {
				p.pending = make(map[mountProbeKey]*mountProbeCall)
			}
			p.pending[key] = call
			p.signalChangeLocked()
			p.mu.Unlock()
			go p.run(key, call, probe)
			return call
		}
		if p.changed == nil {
			p.changed = make(chan struct{})
		}
		changed := p.changed
		p.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			return nil
		}
	}
}

func (p *mountProbePool) run(key mountProbeKey, call *mountProbeCall, probe func() mountProbeResult) {
	call.result = probe()
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.pending, key)
	close(call.done)
	p.signalChangeLocked()
}

// A newly published call can be joined even when it takes the last slot.
func (p *mountProbePool) signalChangeLocked() {
	if p.changed != nil {
		close(p.changed)
		p.changed = nil
	}
}

func (s *Session) getenv(name string) string {
	return envValue(s.host.environ(), s.goos(), name)
}

// envValue returns the value of name in env ("KEY=VALUE" entries, first match
// wins). Lookup is case-insensitive only on windows; every other platform —
// including plan9, whose conventional variables are lowercase — matches
// exactly. Empty names never match.
func envValue(env []string, goos, name string) string {
	if name == "" {
		return ""
	}
	windows := goos == "windows"
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if key == name || (windows && strings.EqualFold(key, name)) {
			return value
		}
	}
	return ""
}

// logr returns the session logger, defaulting to a discard logger so a Session
// built as a bare literal never panics. Sessions from NewSessionContext always
// carry a non-nil logger (a DiscardHandler unless an Engine supplies one).
func (s *Session) logr() *slog.Logger {
	if s.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.logger
}

func (s *Session) warn(message string) {
	s.logr().Warn(message)
}

func (s *Session) debug(message string) {
	s.logr().Debug(message)
}

func (s *Session) reportError(message string) {
	s.logr().Error(message)
}

type memo[T any] struct {
	once sync.Once
	v    T
}

func (m *memo[T]) get(f func() T) T {
	m.once.Do(func() { m.v = f() })
	return m.v
}

type memo2[T1, T2 any] struct {
	once sync.Once
	v1   T1
	v2   T2
}

func (m *memo2[T1, T2]) get(f func() (T1, T2)) (T1, T2) {
	m.once.Do(func() { m.v1, m.v2 = f() })
	return m.v1, m.v2
}

func (s *Session) cachedAugeasVersion() string {
	return s.augeasVersion.get(func() string { return probeAugeasVersion(s) })
}
func (s *Session) cachedArchitectureName() string {
	return s.architectureName.get(func() string { return probeArchitectureName(s) })
}
func (s *Session) cachedKernelRelease() string {
	return s.kernelRelease.get(func() string { return probeKernelRelease(s) })
}
func (s *Session) cachedHardwareModel() string {
	return s.hardwareModel.get(func() string { return probeHardwareModel(s) })
}
func (s *Session) cachedMacOSModel() string {
	return s.macOSModel.get(func() string { return probeMacOSModel(s) })
}
func (s *Session) cachedOSRelease() any {
	return s.oSRelease.get(func() any { return probeOSRelease(s) })
}
func (s *Session) cachedWindowsOSVersionInput() string {
	return s.windowsOSVersionInput.get(func() string { return probeWindowsOSVersionInput(s) })
}
func (s *Session) cachedMacOSInfo() macOSInfo {
	return s.macOSInfo.get(func() macOSInfo { return probeMacOSInfo(s) })
}
func (s *Session) cachedMacOSSystemProfilerHardware() macOSSystemProfilerHardware {
	return s.macOSSystemProfilerHardware.get(func() macOSSystemProfilerHardware { return probeMacOSSystemProfilerHardware(s) })
}
func (s *Session) cachedMacOSSystemProfilerSoftware() macOSSystemProfilerSoftware {
	return s.macOSSystemProfilerSoftware.get(func() macOSSystemProfilerSoftware { return probeMacOSSystemProfilerSoftware(s) })
}
func (s *Session) cachedMacOSSystemProfilerEthernet() macOSSystemProfilerEthernet {
	return s.macOSSystemProfilerEthernet.get(func() macOSSystemProfilerEthernet { return probeMacOSSystemProfilerEthernet(s) })
}
func (s *Session) cachedLinuxDistro() linuxDistro {
	return s.linuxDistro.get(func() linuxDistro { return probeLinuxDistro(s) })
}
func (s *Session) cachedTotalPhysicalMemoryBytes() int64 {
	return s.totalPhysicalMemoryBytes.get(func() int64 { return probeTotalPhysicalMemoryBytes(s) })
}
func (s *Session) cachedAvailablePhysicalMemoryBytes() int64 {
	return s.availablePhysicalMemoryBytes.get(func() int64 { return probeAvailablePhysicalMemoryBytes(s) })
}
func (s *Session) cachedTotalSwapMemoryBytes() int64 {
	return s.totalSwapMemoryBytes.get(func() int64 { return probeTotalSwapMemoryBytes(s) })
}
func (s *Session) cachedAvailableSwapMemoryBytes() int64 {
	return s.availableSwapMemoryBytes.get(func() int64 { return probeAvailableSwapMemoryBytes(s) })
}
func (s *Session) cachedSwapEncrypted() bool {
	return s.swapEncrypted.get(func() bool { return probeSwapEncrypted(s) })
}
func (s *Session) cachedWindowsMemory() windowsMemory {
	return s.windowsMemory.get(func() windowsMemory { return probeWindowsMemory(s) })
}
func (s *Session) cachedFreeBSDMemoryInfo() freeBSDMemoryInfo {
	return s.freeBSDMemoryInfo.get(func() freeBSDMemoryInfo { return probeFreeBSDMemoryInfo(s) })
}
func (s *Session) cachedBSDMemoryInfo() bsdMemoryInfo {
	return s.bsdMemoryInfo.get(func() bsdMemoryInfo { return probeBSDMemoryInfo(s) })
}
func (s *Session) cachedDarwinSwapUsage() darwinSwapUsage {
	return s.darwinSwapUsage.get(func() darwinSwapUsage { return probeDarwinSwapUsage(s) })
}
func (s *Session) cachedLinuxMeminfo() string {
	return s.linuxMeminfo.get(func() string { return probeLinuxMeminfo(s) })
}
func (s *Session) cachedProcessorSpeed() string {
	return s.processorSpeed.get(func() string { return probeProcessorSpeed(s) })
}
func (s *Session) cachedProcessorModels() []string {
	return s.processorModels.get(func() []string { return probeProcessorModels(s) })
}
func (s *Session) cachedProcessorTopology() (int, int) {
	return s.processorTopology.get(func() (int, int) { return probeProcessorTopology(s) })
}
func (s *Session) cachedPlatformProcessorInfo() processorInfo {
	return s.platformProcessorInfo.get(func() processorInfo { return probePlatformProcessorInfo(s) })
}
func (s *Session) cachedProcessorExtensions() []string {
	return s.processorExtensions.get(func() []string { return probeProcessorExtensions(s) })
}
func (s *Session) cachedUptime() uptimeInfo {
	return s.uptime.get(func() uptimeInfo { return probeUptime(s) })
}
func (s *Session) cachedLoadAverages() map[string]any {
	return s.loadAverages.get(func() map[string]any { return probeLoadAverages(s) })
}
func (s *Session) cachedFilesystems() []string {
	return s.filesystems.get(func() []string { return probeFilesystems(s) })
}

// cachedIdentity memoizes identityFact so the emitted identity fact and the
// SSH privilege gate share one probe result, as buildCoreFacts did before the
// per-category split (ADR-0010).
func (s *Session) cachedIdentity() map[string]any {
	return s.identity.get(func() map[string]any { return identityFact(s) })
}

// cachedDMI memoizes dmiFact so the emitted dmi fact and GCE BIOS-vendor
// detection share one read of /sys/class/dmi/id, as buildCoreFacts did before
// the per-category split (ADR-0010).
func (s *Session) cachedDMI() map[string]any {
	return s.dmi.get(func() map[string]any { return dmiFact("/sys/class/dmi/id", s.readFile) })
}

// cachedLinuxVirtualizationInput memoizes the Linux virtualization signal
// gather (DMI reads plus the dmidecode/virt-what/vmware/lspci command set) so
// the virtual fact, the hypervisors tree, and the uptime container gate share
// one gather per discovery. Classification stays a pure derivation over the
// memoized input.
func (s *Session) cachedLinuxVirtualizationInput() linuxVirtualizationInput {
	return s.linuxVirtualization.get(func() linuxVirtualizationInput { return currentLinuxVirtualizationInput(s) })
}

// cachedWindowsVirtualizationInput memoizes the Windows virtualization gather
// (wmic/CIM computersystem+bios plus the services registry query) shared by the
// virtual fact and the hypervisors tree.
func (s *Session) cachedWindowsVirtualizationInput() windowsVirtualizationInput {
	return s.windowsVirtualization.get(func() windowsVirtualizationInput { return currentWindowsVirtualizationInput(s.goos(), s.commandOutput) })
}
