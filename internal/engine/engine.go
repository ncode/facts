package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
)

// ProgrammaticFact is a fact registered on an Engine at construction.
// A nil Resolve registers a fact that resolves to nil. The resolved value is
// normalized like every registered fact value (times to RFC 3339, string-keyed
// maps to map[string]any); values containing null bytes are rejected with a
// warning and resolve to nil.
type ProgrammaticFact struct {
	Name    string
	Resolve func(ctx context.Context) (any, error)
}

// EngineConfig is the configuration an Engine is frozen from. The zero value
// is the hermetic default: core facts only — no config file, no fact
// directories, no script execution, no environment facts, no persistent
// cache.
type EngineConfig struct {
	// NoCoreFacts skips core resolution, including core cache lookups.
	NoCoreFacts      bool
	ExternalSelector ExternalSelector
	ExternalExecutor ExternalExecutor
	ExternalFormat   ExternalFormat
	// ConfigFile opts into reading the given facter.conf, honoring its
	// global.external-dir, no-external-facts toggle, fact blocklists,
	// and cache TTLs with CLI-identical semantics.
	ConfigFile string
	// ExternalDirs opts into loading external facts from exactly these
	// directories (no environment variables, no default directories).
	ExternalDirs []string
	// UseCache opts into the persistent fact cache with facter.conf TTL
	// semantics.
	UseCache bool
	// CacheNamespace scopes named caching of library-supplied facts.
	CacheNamespace string
	// SystemDefaults selects full CLI-equivalent system-following behavior:
	// the default config file (facts.conf first, facter.conf second),
	// default external fact directories (facts-native locations first), and
	// FACTS_*/FACTER_* environment facts (FACTS_* wins name collisions).
	SystemDefaults bool
	// Logger receives engine diagnostics; nil discards them.
	Logger *slog.Logger
	// Facts are registered facts, fixed at construction.
	Facts []ProgrammaticFact
	// Defaults supplies invocation-local ambient paths to internal callers.
	// A nil value derives fresh process defaults for each system-following or
	// cache-enabled discovery.
	Defaults *DiscoveryDefaults

	// The remaining fields are CLI-only knobs set by internal/app; the public
	// facts package exposes no options for them.

	// CLICompat selects the CLI's loader and error semantics: FACTS_*/FACTER_*
	// environment facts whenever external facts are on, silent skips for
	// failing external executables, and fail-fast on the first hard source
	// error.
	CLICompat bool
	Timing    bool
	// NoExternalFacts skips external-fact loading (--no-external-facts).
	NoExternalFacts bool
	// DisabledFacts overrides the config-derived disabled set when non-nil.
	// When set it is used verbatim, bypassing the union below — this is how the
	// CLI's --no-block clears everything (an empty non-nil map) and how a
	// library consumer forces an explicit disabled set.
	DisabledFacts map[string]bool
	// ExtraDisabled are additional disable entries (fact or group names) unioned
	// into the disabled set, carrying the CLI's --disable values. Names expand
	// through the configured fact groups like every other disable source.
	ExtraDisabled []string
	// ConfigLoaded carries an already parsed config from internal/app. Library
	// engines leave it false so ConfigFile/SystemDefaults are parsed fresh on
	// every Discover.
	ConfigLoaded bool
	Config       Config
	// IncludeTypedDotted enables CLI/config force-dot query projection.
	IncludeTypedDotted bool
}

// Engine is an immutable unit of fact-discovery configuration. All
// registration happens at construction; resolution happens only through
// Discover, and concurrent use is safe because nothing mutates after
// NewEngine except the once-only diagnostic dedup set, which has its own
// lock.
type Engine struct {
	cfg    EngineConfig
	logger *slog.Logger

	onceMu   sync.Mutex
	onceSeen map[string]bool
}

// NewEngine validates and freezes cfg into an Engine.
func NewEngine(cfg EngineConfig) (*Engine, error) {
	cfg.ExternalDirs = slices.Clone(cfg.ExternalDirs)
	cfg.DisabledFacts = cloneBoolMap(cfg.DisabledFacts)
	cfg.ExtraDisabled = slices.Clone(cfg.ExtraDisabled)
	cfg.Defaults = cloneDiscoveryDefaults(cfg.Defaults)
	cfg.Config = cloneConfig(cfg.Config)
	cfg.Facts = slices.Clone(cfg.Facts)
	for i, fact := range cfg.Facts {
		if fact.Name == "" {
			return nil, fmt.Errorf("fact %d: name is empty", i)
		}
		if strings.ContainsRune(fact.Name, '\x00') {
			return nil, fmt.Errorf("fact %q: name contains a null byte", fact.Name)
		}
		cfg.Facts[i].Name = strings.ToLower(fact.Name)
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Engine{cfg: cfg, logger: logger, onceSeen: map[string]bool{}}, nil
}

// diagnoseAmbientDisabledQueries emits a one-line warn diagnostic for each
// explicitly-queried fact suppressed by an ambient (FACTS_DISABLE or config)
// disable source. The disabled set is applied before query projection, so a
// silently-empty result is otherwise undiagnosable; --disable entries are
// excluded by planDiscovery so a disable on the same command line stays quiet.
func diagnoseAmbientDisabledQueries(logger *slog.Logger, queries []string, ambient map[string]string) {
	if logger == nil || len(ambient) == 0 {
		return
	}
	for _, query := range queries {
		name := strings.ToLower(query)
		if source, ok := ambientDisableSource(name, ambient); ok {
			logger.Warn(fmt.Sprintf("fact %q is disabled by %s", name, source))
		}
	}
}

// ambientDisableSource reports the ambient source that disables name, matching
// the full dotted name and then every ancestor (parent, grandparent, … root) so
// a config disable of `os.release` is reported for a query of
// `os.release.major`.
func ambientDisableSource(name string, ambient map[string]string) (string, bool) {
	_, source, ok := factHierarchyMatch(name, func(candidate string) (string, bool) {
		source, ok := ambient[candidate]
		return source, ok
	})
	return source, ok
}

// warnOnce emits message at warn level the first time it is seen on this
// Engine, within and across discoveries.
func (e *Engine) warnOnce(message string) {
	e.onceMu.Lock()
	seen := e.onceSeen[message]
	e.onceSeen[message] = true
	e.onceMu.Unlock()
	if !seen {
		e.logger.Warn(message)
	}
}

// Discover runs the configured resolvers and returns an immutable Snapshot of
// the canonical tree. Query matching follows the CLI's dot-notation
// semantics.
//
// The Snapshot is valid even when err != nil: discovery failures are partial,
// and err is the join of every per-source failure (including ctx.Err() when
// the context ends discovery early). Not-applicable facts are absent, never
// errors.
func (e *Engine) Discover(ctx context.Context, queries ...string) (*Snapshot, error) {
	return e.discover(NewSessionContext(ctx), coreFactDescriptors, queries)
}

func (e *Engine) discover(s *Session, descriptors []coreFactDescriptor, queries []string) (*Snapshot, error) {
	ctx := s.Context()
	s.logger = e.logger
	s.timing = e.cfg.Timing

	var failures []error
	var facts []ResolvedFact

	plan, planFailures := e.planDiscovery(s, queries)
	failures = append(failures, planFailures...)
	diagnoseAmbientDisabledQueries(s.logger, plan.queries, plan.ambientDisabled)
	var cache *FactCache
	var pendingExternal []externalCacheWrite
	if plan.useCache && len(plan.cacheTTLs) != 0 && ctx.Err() == nil {
		cache = NewFactCache(plan.cachePath, plan.cacheTTLs, plan.cacheGroups, s.logger)
	}

	finish := func() (*Snapshot, error) {
		facts = FilterDisabledFacts(facts, plan.disabledFacts)
		if cache != nil && ctx.Err() == nil {
			if err := cache.applyNamedCache(ctx, facts, e.cfg.CacheNamespace, e.cfg.CLICompat, plan.disabledFacts); err != nil {
				failures = append(failures, err)
			}
			facts = FilterDisabledFacts(facts, plan.disabledFacts)
			for _, write := range pendingExternal {
				if ctx.Err() != nil {
					break
				}
				if err := cache.writeExternalSource(write); err != nil {
					failures = append(failures, err)
				}
			}
		}
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
		}
		var dottedSelection []ResolvedFact
		if len(plan.queries) > 0 {
			selectQueries := func(dotted bool) []ResolvedFact {
				projection := NewProjection(facts, dotted)
				projection.disabled = plan.disabledFacts
				if s.timing {
					projection.timings = make(factTimings)
				}
				return projection.selectFacts(plan.queries)
			}
			if plan.includeTypedDotted {
				dottedSelection = selectQueries(true)
			}
			facts = selectQueries(false)
		}
		snapshot := newSnapshotForMode(facts, s.logger, plan.loaderMode)
		snapshot.projection.disabled = plan.disabledFacts
		pruneLiteralRoots(snapshot.tree, plan.disabledFacts)
		snapshot.dottedSelection = cloneFacts(dottedSelection)
		return snapshot, errors.Join(failures...)
	}

	var externalFacts []ResolvedFact
	if !plan.noExternalFacts {
		if len(plan.externalDirs) > 0 && ExternalFactResolutionRunning() {
			e.warnOnce("Recursion detected while resolving external facts; executable external facts will be skipped")
		}
		loader := externalFactLoader{
			format:      e.cfg.ExternalFormat,
			selector:    e.cfg.ExternalSelector,
			executor:    e.cfg.ExternalExecutor,
			s:           s,
			dirs:        plan.externalDirs,
			overrides:   plan.overrides,
			blocked:     plan.disabledFacts,
			mode:        plan.loaderMode,
			includeEnv:  plan.includeEnv,
			cache:       cache,
			cacheWrites: &pendingExternal,
		}
		loaded, err := loader.load()
		if err != nil && plan.loaderMode == externalFactLoaderCLI {
			// CLI mode aborts on the first loader error, discarding the facts
			// loaded before it and any earlier planFailures, and returns the bare
			// loader error (finish()'s ctx.Err() join is skipped).
			return newSnapshot(nil, s.logger), err
		}
		if err != nil {
			failures = append(failures, err)
		}
		externalFacts = loaded
	}
	if ctx.Err() != nil {
		facts = externalFacts
		return finish()
	}

	var registeredFacts []ResolvedFact
	var registeredCounts map[string]int
	var namedPolicy []string
	if cache != nil {
		namedPolicy = cacheDisablePolicy(plan.disabledFacts)
	}
	if cache != nil && e.cfg.CacheNamespace != "" {
		registeredCounts = make(map[string]int, len(e.cfg.Facts))
		for _, fact := range e.cfg.Facts {
			registeredCounts[fact.Name]++
		}
	}
	for _, fact := range e.cfg.Facts {
		if ctx.Err() != nil {
			break
		}
		if factDisabled(fact.Name, plan.disabledFacts) {
			continue
		}
		start := s.startTiming()
		resolvedFact := ResolvedFact{Name: fact.Name, Type: "custom"}
		if fact.Resolve != nil && registeredCounts[fact.Name] == 1 && len(failures) == 0 &&
			!hasOverlappingFact(fact.Name, externalFacts, plan.disabledFacts) {
			member := cache.namedMember(resolvedFact, e.cfg.CacheNamespace, e.cfg.CLICompat, namedPolicy)
			if value, ok := member.read(); ok && value != nil {
				resolvedFact.Value, resolvedFact.cacheHit = value, true
				registeredFacts = append(registeredFacts, resolvedFact)
				recordTiming(start, registeredFacts[len(registeredFacts)-1:])
				continue
			}
		}
		var value any
		if fact.Resolve != nil {
			resolved, err := fact.Resolve(ctx)
			if err != nil {
				failures = append(failures, fmt.Errorf("fact %s: %w", fact.Name, err))
				continue
			}
			value = NormalizeCustomValue(resolved)
			if CustomValueContainsNullByte(value) {
				s.warn("custom fact value contains a null byte reference")
				value = nil
				resolvedFact.rejected = true
			}
		}
		resolvedFact.Value = value
		registeredFacts = append(registeredFacts, resolvedFact)
		recordTiming(start, registeredFacts[len(registeredFacts)-1:])
	}
	if e.cfg.NoCoreFacts || ctx.Err() != nil {
		facts = append(registeredFacts, externalFacts...)
		return finish()
	}

	var cachedCore func(string) (any, bool)
	if cache != nil && len(failures) == 0 {
		cachedCore = func(name string) (any, bool) {
			if hasOverlappingFact(name, externalFacts, plan.disabledFacts) ||
				hasOverlappingFact(name, registeredFacts, plan.disabledFacts) {
				return nil, false
			}
			return cache.namedMember(ResolvedFact{Name: name}, e.cfg.CacheNamespace, e.cfg.CLICompat, namedPolicy).read()
		}
	}
	roots := coreQueryRoots(plan.queries)
	for root := range roots {
		// Resolving part of a root is safe for presentation only. A library
		// snapshot, a cache writer or a competing source can observe its siblings.
		if !e.cfg.CLICompat || cache != nil || hasOverlappingFact(root, registeredFacts, plan.disabledFacts) || hasOverlappingFact(root, externalFacts, plan.disabledFacts) {
			roots[root] = nil
		}
	}
	facts = resolveCoreFactDescriptors(newCoreFactBuild(s), plan.disabledFacts, descriptors, roots, cachedCore)
	facts = append(facts, registeredFacts...)
	facts = append(facts, externalFacts...)
	return finish()
}

func hasOverlappingFact(name string, facts []ResolvedFact, disabled map[string]bool) bool {
	for _, fact := range facts {
		if (factHierarchyCovers(fact.Name, name) || factHierarchyCovers(name, fact.Name)) &&
			hasResolvedValue(fact) && !factDisabled(fact.Name, disabled) {
			return true
		}
	}
	return false
}
