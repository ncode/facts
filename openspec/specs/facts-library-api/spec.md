# facts-library-api Specification

## Purpose
TBD - created by archiving change introduce-facts-library-api. Update Purpose after archive.

## Requirements

### Requirement: Hermetic engine construction
By default, `facts.New` SHALL return an Engine that resolves core facts only. Regardless of core selection, it MUST NOT read configuration files, scan external fact directories, execute external-fact scripts, read external-fact environment variables, or touch the persistent cache unless the corresponding functional option is supplied. A `WithSystemDefaults` option SHALL configure an Engine with CLI-equivalent system-following behavior except where explicitly overridden by library options. The library SHALL expose no option for loading Ruby DSL fact files; `WithCustomDirs` does not exist.

#### Scenario: Default engine performs no implicit host configuration
- **WHEN** a consumer calls `facts.New()` with no options on a host that has a configuration file, populated default fact directories, and executable external facts
- **THEN** discovery resolves core facts only, executes no scripts, reads no config file, and the resolved facts are unaffected by the host's configuration

#### Scenario: Explicit opt-in to fact sources
- **WHEN** an Engine is constructed with `WithExternalDirs`, `WithConfigFile`, or `WithFact` options and no explicit library overrides to external selection, execution or decoding
- **THEN** discovery loads exactly the opted-in sources with input-contract semantics (external-fact parsing, precedence, configuration interpretation) identical to the CLI's

#### Scenario: System-following engine matches CLI behavior
- **WHEN** an Engine is constructed with `WithSystemDefaults` alone
- **THEN** its resolved canonical tree matches what the `facts` CLI resolves on the same host

#### Scenario: Ambient sources remain untouched
- **WHEN** configuration files, environment facts, external files and cache entries exist and the caller uses only `WithoutCoreFacts()` with optional registered facts
- **THEN** the engine MUST perform zero config reads, environment fact scans, external directory scans and persistent cache accesses

#### Scenario: Explicit core opt-out with system defaults
- **WHEN** a caller supplies `WithSystemDefaults()` and `WithoutCoreFacts()` in either order
- **THEN** discovery MUST honor system configuration, enabled external directories and environment facts while skipping all core resolvers and core cache reads

### Requirement: Immutable engine with explicit snapshot discovery

An Engine SHALL be immutable after construction, with all fact registrations and configuration fixed at `New`. Resolution SHALL happen only through `Discover(ctx)`, which returns an immutable Snapshot of the canonical tree. Engines and Snapshots SHALL be safe for concurrent use. Discovery values, configuration, and mutable discovery state SHALL remain isolated. A process-wide host probe limit SHALL track only outstanding work and SHALL NOT retain engine configuration, fact values, or results.

#### Scenario: Discovery honors context cancellation
- **WHEN** the context passed to `Discover` is cancelled or exceeds its deadline while resolvers (including command execution and cloud-metadata requests) are running
- **THEN** `Discover` returns promptly with an error satisfying `errors.Is(err, ctx.Err())`

#### Scenario: Freshness requires re-discovery
- **WHEN** system state changes after a Snapshot was discovered
- **THEN** the existing Snapshot is unchanged, and a new `Discover` call returns a new Snapshot reflecting the new state

#### Scenario: Engines are isolated
- **WHEN** two Engines with different configurations (e.g. different registered facts for the same fact name) discover concurrently in one process
- **THEN** each Snapshot reflects only its own Engine's configuration, with no cross-engine interference and no data races

### Requirement: Canonical tree queries and generic decode
A Snapshot SHALL expose the canonical tree — the same fact names, nesting, and value normalization the output contract pins — through pure query operations using Facter dot-notation, and a generic decode (`facts.As[T]`) SHALL convert any queried subtree into a caller-supplied type. Decode MUST read from the resolved canonical tree and MUST NOT resolve facts independently. Snapshot value lookup SHALL use the same internal projection semantics as CLI query projection where their contracts overlap, while preserving the library distinction between missing facts and resolved nil registered/external facts. Internal presentation consumers MUST receive a defensive Projection rather than raw Snapshot records, and that Projection MUST NOT expand the public Snapshot API or permit mutation of Snapshot state.

#### Scenario: Dotted query resolution
- **WHEN** a consumer queries `snapshot.Value("os.release.major")`
- **THEN** the returned value equals the corresponding node of the canonical tree, identical to the value the CLI would report for the same query

#### Scenario: Generic decode of any fact kind
- **WHEN** a consumer decodes a core, registered, or external fact subtree into a matching struct type via `facts.As[T]`
- **THEN** the populated value reflects the canonical tree, regardless of which source (core, registered, external) won precedence

#### Scenario: Decode shape mismatch fails loudly
- **WHEN** an operator-supplied fact has reshaped a name (e.g. an external fact redefines `os` as a string) and a consumer decodes it into an incompatible type
- **THEN** `facts.As[T]` returns a non-nil error describing the mismatch and never returns a partially or silently coerced value

#### Scenario: Presentation cannot mutate a Snapshot
- **WHEN** the internal CLI adapter formats a Snapshot through a presentation Projection and formatter or custom-value code mutates a returned map, slice, pointer, array, or exported struct field
- **THEN** subsequent `Snapshot.Value`, `Snapshot.Tree`, `Snapshot.All`, and `facts.As[T]` calls MUST observe the original immutable Snapshot values

#### Scenario: Internal presentation boundary hides resolved records
- **WHEN** `internal/app` obtains a Snapshot's defensive presentation Projection
- **THEN** no Snapshot method or app-visible Projection selection or iterator operation SHALL expose its backing `[]ResolvedFact` records
- **AND** normal app and formatter paths MUST consume only Projection shape, value, name, and missing-query views
- **AND** the version-query fast path MAY construct its separate synthetic resolved fact solely to build its independent presentation Projection

#### Scenario: Force-dot presentation does not replace the canonical tree
- **WHEN** the CLI requests force-dot presentation for dotted external or registered facts
- **THEN** the internal presentation Projection MAY merge those dotted facts for query/output behavior
- **AND** the Snapshot's canonical tree and public query/decode results MUST retain the existing non-force-dot semantics

#### Scenario: Public Snapshot surface remains unchanged
- **WHEN** the internal raw-fact formatter escape is replaced by a presentation Projection
- **THEN** the public Snapshot SHALL continue to expose only its existing canonical tree, value lookup, ordered iteration, and generic decode operations
- **AND** no public raw resolved-fact or Projection accessor SHALL be added

### Requirement: Error semantics
The library SHALL distinguish missing facts from nil-valued facts via an `ErrFactNotFound` sentinel, SHALL return partial results with aggregated errors on partial discovery failure, and SHALL NOT treat not-applicable facts as failures.

#### Scenario: Missing fact versus nil-valued fact
- **WHEN** a consumer queries a name no fact resolved (`ErrFactNotFound` case) and separately queries a registered fact that legitimately resolved to nil
- **THEN** the former returns an error satisfying `errors.Is(err, facts.ErrFactNotFound)` and the latter returns `(nil, nil)`

#### Scenario: Partial discovery failure
- **WHEN** one configured source fails during discovery (e.g. an opted-in external-fact script exits non-zero) while other resolvers succeed
- **THEN** `Discover` returns a Snapshot containing every successfully resolved fact together with a non-nil joined error identifying each failure

#### Scenario: Not-applicable facts are not errors
- **WHEN** discovery runs on a host where a fact's preconditions do not hold (e.g. EC2 metadata facts off-cloud)
- **THEN** those facts are absent from the Snapshot and contribute nothing to the returned error

### Requirement: Diagnostics via structured logging

Engine diagnostics SHALL flow through `log/slog` with mapped severities and contract-pinned text except for sanitized library external diagnostics, SHALL be discarded by default, and SHALL preserve once-only emission semantics per Engine. There SHALL be no package-global diagnostic sink: every diagnostic raised during discovery — including those from config-file parsing, the persistent cache, fact-group TTL parsing, and canonical-tree collection collisions (the default collection the Snapshot exposes) — SHALL be routed to the Engine's logger, not to a process-global handler. Collisions that arise only from a format-time transform (the CLI's `--force-dot-resolution`), not from the canonical tree, are out of scope of this requirement.

#### Scenario: Silent by default

- **WHEN** an Engine constructed without `WithLogger` encounters warn-class conditions (e.g. an invalid external-fact file in an opted-in directory)
- **THEN** discovery proceeds, the fact is skipped per input-contract semantics, and nothing is written to any process-global logger or stderr

#### Scenario: Diagnostics routed to the consumer's logger

- **WHEN** an Engine is constructed with `WithLogger` and a once-only diagnostic condition occurs repeatedly within and across discoveries on that Engine
- **THEN** the diagnostic is emitted to the supplied logger with the applicable safe message text and mapped severity, exactly once per Engine

#### Scenario: Config, cache, and group diagnostics reach the logger

- **WHEN** an Engine constructed with `WithLogger`, `WithConfigFile`, and `WithCache` encounters a config read failure, a cache write failure, or an unparseable group TTL during discovery
- **THEN** each diagnostic is emitted to the supplied logger with its mapped severity, rather than discarded or sent to a process-global handler

#### Scenario: Canonical-tree collision is reported once at discovery

- **WHEN** a resolved fact value collides with a dotted child in the canonical tree (e.g. `os` resolves to a scalar while `os.name` also resolves)
- **THEN** the collision is emitted once to the Engine's logger at error severity during discovery, and is not re-emitted when the resulting Snapshot is formatted

#### Scenario: Format-time-only collisions under force-dot resolution are out of scope

- **WHEN** two typed (custom or external) facts collide only when `--force-dot-resolution` expands their dotted names (e.g. `myapp.version` and `myapp.version.major` with no plain `myapp`), so they do not collide in the canonical tree and both appear in the Snapshot as flat keys
- **THEN** no collision diagnostic is emitted at discovery, matching Facter 4.10.0, which under `global.force-dot-resolution` also silently drops the colliding fact with no diagnostic on stderr at any log level (the facts CLI drops error-class diagnostics regardless)

#### Scenario: Error-class diagnostics reach the library logger

- **WHEN** an Engine constructed with `WithLogger` raises an error-class diagnostic (a collection collision, an unsupported cache group for an external fact, or an unparseable TTL unit)
- **THEN** the diagnostic is emitted to the supplied logger at error severity, even though the facts CLI's stderr handler drops error-class lines

#### Scenario: Successful command emits sensitive stderr
- **WHEN** an executable succeeds with nonempty stderr in either library decoding mode
- **THEN** the engine MUST warn without including stderr content and retain the decoded facts
- **AND** library errors, their exposed causes and logs MUST omit raw output, environment values, unsafe callback text and rejected data

### Requirement: Discovery uses one input plan per run
The library SHALL derive source loading, blocklist, cache, and query-selection policy from one internal discovery plan for each `Discover` call. The plan MUST be recomputed per discovery so config files, external fact directories, environment facts, executable facts, and cache contents remain fresh across repeated discovery on the same immutable Engine.

#### Scenario: Config is read at discovery time
- **WHEN** an Engine configured with `WithConfigFile` discovers facts, the config file changes, and the same Engine discovers facts again
- **THEN** the second Snapshot reflects the updated config-derived external dirs, blocklists, and cache TTL/group policy

#### Scenario: Query selection happens in discovery
- **WHEN** a consumer calls `Discover(ctx, "os.family")`
- **THEN** the returned Snapshot is backed by facts selected with the same projection semantics used by CLI query projection where the contracts overlap
- **AND** the public `Discover(ctx, queries...)` method shape remains unchanged

#### Scenario: Cache policy stays discovery-scoped
- **WHEN** an Engine is configured with cache enabled and config-derived TTL/group policy
- **THEN** discovery applies cache resolution and cache refresh according to the per-discovery plan
- **AND** the Engine does not memoize resolved fact values between discoveries

#### Scenario: Force-dot resolution is not public library configuration
- **WHEN** a library consumer constructs an Engine through public `facts` options
- **THEN** no public option exists for force-dot resolution
- **AND** the canonical Snapshot tree preserves existing dotted external and registered fact behavior

### Requirement: Query scope applies to partial snapshots

Discovery SHALL apply the effective query selection to successfully collected facts when cancellation interrupts source loading or resolver execution.

#### Scenario: Cancellation between sources or registered resolvers

- **WHEN** a queried discovery has collected requested and unrelated values and cancellation interrupts the external or registered resolution stage
- **THEN** the snapshot MUST expose the completed requested values according to normal selection semantics and MUST omit unrelated facts
- **AND** the joined error MUST match the context error and retain earlier reportable source errors

### Requirement: One structured winner per fact name

Whole-tree output, iteration, lookup, generic decode, and CLI projection SHALL select the same winner for multiple definitions of an identical fact name, following external over registered over core precedence and existing ordering within each source tier. A successfully resolved nil registered or external definition SHALL participate in precedence. Absent core values SHALL remain absent.

#### Scenario: Competing maps define the same fact

- **WHEN** a registered map and an external map define the same fact with different values for a child and the registered map also contains a unique child
- **THEN** the whole tree, iteration, explicit query, and typed decode MUST expose the external map and its child value
- **AND** the lower-priority map's unique child MUST be absent from full and queried results

#### Scenario: A winning fact explicitly resolves to nil

- **WHEN** a higher-priority eligible registered or external definition successfully resolves an identical name to nil
- **THEN** the library's snapshot MUST expose the winning name with a nil value through full and queried discovery
- **AND** a lower-priority value for that name or a child of its replaced subtree MUST NOT substitute for the winning nil
- **AND** the CLI MUST render and report that result according to its established nil and strict-query rules

### Requirement: Managed commands have a bounded pipe drain

Core probes and executable external facts SHALL bound the time spent waiting for inherited output pipes after a deadline, cancellation, or direct-child exit.

#### Scenario: A descendant holds an output pipe

- **WHEN** a managed command times out or its direct child exits and a descendant keeps stdout or stderr open beyond the drain grace period
- **THEN** the runner MUST return by the end of that bounded grace period subject to scheduling tolerance and MUST classify incomplete output as a command failure
- **AND** caller cancellation MUST remain observable through the existing discovery error contract

### Requirement: Registered cyclic values survive discovery

Discovery and copying accessors SHALL preserve cycles in supported registered maps, slices, and pointers while isolating the source, snapshot, and returned graphs. Operations requiring JSON encoding SHALL report an error for cyclic data.

#### Scenario: Discover and access a cyclic fact

- **WHEN** a registered fact supplies a self-referencing map or slice
- **THEN** discovery MUST finish and copied values from tree, iteration, and lookup MUST preserve the cycle within each returned copy
- **AND** mutating a copy or the original value MUST leave the snapshot intact

#### Scenario: Decode a cycle or shared child

- **WHEN** a caller uses `As[T]` on a cyclic subtree
- **THEN** it MUST return the zero value and an error
- **AND** a compatible acyclic subtree containing a child shared by two branches MUST decode successfully

### Requirement: Persistent named cache entries are isolated by source

`WithCache()` SHALL permit shared named caching for core facts and source-identified filename caching. Persistent fact-name caching for library-registered and external facts SHALL require an explicit `WithCacheNamespace` option. An entry MUST agree with the current winning fact source before it can substitute a value. Library namespace entries MUST be isolated from the CLI and core cache. A fresh entry SHALL skip resolution when discovery can establish the eligible winner and its applicability before evaluating the value, including an eligible registered resolver. Where source evaluation is needed to establish eligibility or precedence, discovery SHALL evaluate it and preserve its reportable errors.

#### Scenario: Independent engines use the same fact name

- **WHEN** two cache-enabled engines register the same fact name with different resolvers and have no explicit namespace or distinct namespaces
- **THEN** each discovery MUST return the value from its own source and entries originating from one engine MUST NOT appear in the other's results
- **AND** the guarantee MUST hold when the discoveries overlap

#### Scenario: Explicit sharing and CLI isolation

- **WHEN** cache-enabled library consumers configure the same namespace for a compatible set of sources
- **THEN** they MUST be able to reuse eligible named entries across engine instances
- **AND** a CLI discovery or a library consumer in a different namespace MUST NOT reuse those entries

#### Scenario: The winning fact changes source

- **WHEN** a source with higher precedence supplies a name that has a fresh entry from a different source
- **THEN** the higher-priority fact MUST be returned without substituting the incompatible entry

#### Scenario: A compatible named cache hit skips an eligible resolver

- **WHEN** a fresh named entry matches an enabled registered fact that wins precedence under the current discovery policy
- **THEN** discovery MUST return the cached value without invoking its resolver
- **AND** after expiry discovery MUST invoke the resolver, report any resolution error, and leave the expired value out of the result

#### Scenario: Registered values are stable across cold and warm discovery

- **WHEN** a named-cache value contains supported scalar values, maps, or lists, including wide integers and integral-valued floats
- **THEN** warm discovery MUST preserve the cold Go types and exact values throughout the supported value graph
- **AND** an unsupported representation MUST remain discoverable without being reused in a form that changes its type or value

### Requirement: Exact and dotted queries agree with visible facts

Within the selected dotted mode, library lookup, typed decode, and CLI queries SHALL resolve against the same visible facts as full output. An exact visible flat key SHALL win over a nested interpretation of the same query.

#### Scenario: A flat key and structured parent coexist

- **WHEN** the ordinary full result contains an exact flat key `inventory.branch.leaf` alongside an `inventory` object that lacks that nested child
- **THEN** `Value`, `As`, and default CLI query output MUST return the visible flat value
- **AND** a genuine missing key MUST still report missing

#### Scenario: Look up values in the effective dotted mode

- **WHEN** a dotted key is merged or rejected by the effective CLI dotted mode
- **THEN** single and multi-query CLI output MUST use that same merged or rejected result
- **AND** legitimately resolved nil values and supported wildcards MUST retain their query behavior

### Requirement: Generic decode preserves null and number semantics

`facts.As[T]` SHALL reject explicit null at a decoded position whose target cannot represent null, returning the zero `T` and a descriptive error. Built-in null-capable destinations SHALL receive nil, and custom JSON decoders SHALL retain their null handling. A numeric value decoded into a dynamic interface SHALL retain its exact canonical numeric representation as a `json.Number`.

#### Scenario: Null is decoded into a non-nullable target

- **WHEN** a selected fact or a present child is explicitly null and its destination is an integer, string, boolean, array, or struct using default JSON decoding
- **THEN** decoding MUST return the zero result and an error identifying the mismatched position
- **AND** a missing optional member MUST continue to follow ordinary struct decoding behavior

#### Scenario: Dynamic fields contain wide integers

- **WHEN** a dynamic interface field or collection element is decoded from a signed or unsigned integer outside the exact range of a binary64 float
- **THEN** the result MUST contain the exact integer digits in a `json.Number`
- **AND** a matching concrete signed or unsigned destination MUST still decode to its requested Go type with ordinary range validation

### Requirement: Narrow queries limit unrelated core work

For queries that can be mapped safely to core fact categories, discovery SHALL run only core categories that can affect the selected paths, their necessary siblings, or their probe dependencies. Source precedence, query projection, cancellation, and disable behavior SHALL match full discovery for the requested paths.

#### Scenario: A narrow core query skips unrelated probes

- **WHEN** discovery requests `os.name` and no other fact
- **THEN** the result MUST agree with the full discovery value, and unrelated package and disk probes MUST be skipped

#### Scenario: Queries span dependencies or have ambiguous matches

- **WHEN** a query needs shared probes, multiple contributing categories, or a match that cannot be safely scoped
- **THEN** discovery MUST retain every category needed for the same result as full discovery and reuse each required shared probe within the run

### Requirement: Source precedence applies to nested structured winners

A higher-priority explicit map definition SHALL replace a map supplied by lower-priority sources at that path. This applies to maps assembled from child facts and maps contained in a lower-priority ancestor definition.

#### Scenario: An external map wins at a nested path

- **WHEN** a registered child assembles its parent map and an external definition wins the parent fact
- **THEN** full and scoped discovery MUST expose the external map and omit the displaced lower-priority children

#### Scenario: An ancestor supplies the lower-priority child map

- **WHEN** a registered ancestor contains a child map that an external fact defines at its own dotted path
- **THEN** the child's value MUST come from the external fact

### Requirement: Queries preserve exact child key spelling

Snapshot and CLI fact queries SHALL select an exact visible child key when it exists. Existing lowercase aliases for canonical fact paths SHALL remain usable.

#### Scenario: Mixed-case child

- **WHEN** a visible fact map contains a child named BuildID
- **THEN** a query using that spelling MUST return the child value in full and scoped discovery
- **AND** a distinct lowercase literal fact MUST remain available through its exact spelling

### Requirement: Typed nil collections remain nil

Registered fact normalization and typed decoding SHALL distinguish nil maps and slices from non-nil empty collections.

#### Scenario: Registered typed nil values

- **WHEN** a resolver returns a typed nil collection at the root or within a fact
- **THEN** the canonical tree MUST preserve its nil state
- **AND** decoding into a compatible nullable destination MUST preserve nil and a non-nil empty input MUST remain empty

### Requirement: Cache TTL diagnostics come from discovery

An Engine with a configured logger SHALL report an unsupported cache TTL unit at error severity during cache policy construction.

#### Scenario: Unknown duration unit

- **WHEN** a cache-enabled engine discovers facts with a configured TTL unit it does not recognize
- **THEN** the supplied logger MUST receive the diagnostic and discovery MUST proceed without caching under that invalid rule

### Requirement: Literal roots constrain core discovery

For literal queries the planner SHALL select only core descriptors that emit a requested root. A missing or operator-supplied root SHALL NOT widen core discovery. Wildcards within a known literal root SHALL retain all descriptors that emit that root. Ambiguous root patterns and requests without queries SHALL retain conservative discovery.

#### Scenario: Mixed known and unknown roots

- **WHEN** a caller requests a core root and an unknown literal root together
- **THEN** only descriptors intersecting the requested roots run and the missing value keeps its normal result

#### Scenario: External-only or registered-only query

- **WHEN** the requested literal root is supplied outside the core catalog
- **THEN** source precedence and retrieval work without unrelated core probes

### Requirement: Typed views require exact fixed array lengths

As SHALL return an error and the zero destination value when a source sequence has a different length than its destination fixed array at any decoded depth. Slices SHALL accept variable lengths and custom JSON unmarshallers SHALL retain control of their own representation.

#### Scenario: Short and long source sequences

- **WHEN** a three-element fact is decoded into a two- or four-element array
- **THEN** both decodes return an error and the zero array

#### Scenario: Nested dimension mismatch

- **WHEN** an array inside a struct, map, pointer or sequence has an incorrect dimension
- **THEN** the entire decode fails and reports the affected fact and nested location

### Requirement: Typed rows and nested fact winners

A higher-priority scalar or sequence SHALL be eligible to replace a lower-priority map at the same nested path. Machine conversion SHALL normalize mixed-key maps nested in supported typed maps and sequences.

#### Scenario: External scalar replaces a registered field

- **WHEN** a registered map contains a nested object and an external dotted fact defines a scalar at that path
- **THEN** lookup returns the external scalar

#### Scenario: Decode a typed row with a mixed-key child

- **WHEN** a registered array contains a string-keyed row with a mixed-key child
- **THEN** a typed view returns the child under its normalized keys

#### Scenario: An explicit ancestor already supplies a field

- **WHEN** an external map is collected before a registered dotted fact targeting an existing field
- **THEN** the external field keeps its value and the registered source can still add missing siblings

#### Scenario: Address and mask a named mixed-key row

- **WHEN** a dotted lookup reaches a named map with interface keys
- **THEN** an exact string key wins and a unique string representation can select a non-string key
- **AND** disabling that path removes matching fields from the returned parent

#### Scenario: A typed row implements custom serialization

- **WHEN** an addressable row implements a JSON marshaler on its pointer receiver
- **THEN** machine conversion preserves its custom JSON representation

### Requirement: Bounded work for independent subtree replacements

Replacing an assembled subtree SHALL invalidate only ranks below that path and preserve independent siblings and ancestor ownership.

#### Scenario: Independent parents

- **WHEN** external facts replace many registered subtrees
- **THEN** each replacement retains its value and the work for one replacement is independent of unrelated parents

#### Scenario: Later nested writes

- **WHEN** a replacement is followed by a dotted write
- **THEN** obsolete descendant ranks cannot affect the result and the new ancestor governs precedence

### Requirement: Path-aware probe selection

The scheduler SHALL avoid unrelated core categories for a wildcard inside a known root and avoid system inventory and interface probes for eligible literal OS name and hostname outputs. Full discovery, scoped snapshot contents and output selection SHALL preserve their existing semantics.

#### Scenario: Simple literals

- **WHEN** the CLI requests only a macOS OS name or a supported short hostname
- **THEN** the returned scalar matches full discovery without unrelated profiler or interface probes

#### Scenario: Mixed and ambiguous queries

- **WHEN** a request contains multiple roots or a wildcard in its root
- **THEN** all contributing descriptors remain eligible

#### Scenario: Structured overrides and caching

- **WHEN** an operator supplies competing roots or configures a persistent cache
- **THEN** the visible winner and cache contents agree with full resolution

### Requirement: Lower allocation cost for large structured views

Typed decode and legacy rendering SHALL preserve isolation and existing output for large structured facts while reducing avoidable normalization or text rewriting.

#### Scenario: Ordinary typed rows

- **WHEN** a caller decodes a sequence of string-keyed records
- **THEN** the decoded values and numeric precision match the existing typed view

#### Scenario: Custom and mixed data

- **WHEN** a value uses custom marshaling or contains mixed keys
- **THEN** isolation, duplicate detection and error behavior remain intact

#### Scenario: Legacy text

- **WHEN** a nested value contains quoted keys, escaped backslashes, newlines or formatting delimiters
- **THEN** plain and colored output retain their established byte sequences

### Requirement: Scope macOS System Profiler discovery to its consumers

On macOS the core planner SHALL collect System Profiler reports only for a selected profiler root, full or conservative discovery, or a requested fact that consumes the report.

#### Scenario: An OS name query

- **WHEN** a caller requests only `os.name`
- **THEN** the CLI and library MUST return the same OS name as full discovery without invoking the hardware, software or Ethernet System Profiler commands

#### Scenario: Profiler results remain available

- **WHEN** a full discovery, wildcard fallback, or a literal `system_profiler` root or descendant requires the profiler category
- **THEN** the planner MUST preserve its available values from all three reports

#### Scenario: Virtualization shares hardware data

- **WHEN** virtualization and OS name are requested together on macOS
- **THEN** hardware discovery MUST remain available without running the unrelated software or Ethernet reports
- **AND** requesting profiler facts in the same discovery MUST reuse the hardware report

### Requirement: Explicit core opt-out

An engine constructed with `WithoutCoreFacts()` SHALL skip all core resolvers and core cache lookups for every discovery. The option SHALL be idempotent and independent of option order, including with `WithSystemDefaults()`. It SHALL preserve the configured sources, disabled names, cache policy, query projection, precedence and partial failure handling for registered and external facts.

#### Scenario: Empty inventory
- **WHEN** a caller uses only the core opt-out and discovers without queries
- **THEN** discovery succeeds with an empty snapshot and no implicit sources

#### Scenario: Queries overlap core names
- **WHEN** a caller opts out of core facts and queries a registered or external fact sharing a core name by literal or wildcard
- **THEN** only the configured non-core sources participate and no core resolver runs

#### Scenario: Mixed inventory
- **WHEN** a caller opts out of core facts and registers a fact also supplied by an external file
- **THEN** the external value wins even when an unrelated registered resolver fails

### Requirement: Select eligible external files before loading

When external loading is enabled, a configured selector SHALL see all eligible static files and executables across configured directories before any file cache lookup, decoding or execution. The engine SHALL preserve standard eligibility, configured directory order, descending filename order and original precedence. It SHALL retain only the first occurrence of each cleaned absolute path for selection.

If external loading is disabled, discovery SHALL skip both callbacks. Otherwise, after successful enumeration while the context remains active, the engine SHALL invoke the configured selector once even for an empty set. Each candidate SHALL have an opaque discovery-scoped ID. The engine SHALL validate the complete selection against its original candidates before loading any file.

#### Scenario: Reordered or edited candidate copy
- **WHEN** a callback reorders its copy, changes a path and returns a candidate ID
- **THEN** the engine loads only the original source for that ID, ignoring callback edits

#### Scenario: Cancellation during selection
- **WHEN** the parent is canceled before the selector returns valid IDs
- **THEN** discovery returns the parent error without reading file caches, loading files or starting commands

#### Scenario: Exactly one required
- **WHEN** a selector requires one source and receives zero or multiple candidates
- **THEN** discovery reports the rejection, loads no directory facts and retains successful environment, registered and core facts

#### Scenario: Subset selected
- **WHEN** the selector returns valid distinct IDs in arbitrary order
- **THEN** only those sources participate, once each in original order without a second directory scan

#### Scenario: Collection cannot be validated
- **WHEN** enumeration fails for a reason other than a missing directory, or the selector returns an error or duplicate, unknown or stale IDs
- **THEN** no directory source runs and discovery reports the error

### Requirement: Bounded external execution

The library SHALL allow a custom executor independently of selection. The engine SHALL provide the selected executable descriptor, a derived context and bounded stdout and stderr writers. Both runners SHALL share decoding, normalization, precedence and partial failure handling. Static files SHALL bypass the executor.

#### Scenario: Bounds and cleanup
- **WHEN** either stream exceeds its own limit or the local deadline expires
- **THEN** the engine cancels the command context, rejects its output and allows unrelated work while the parent remains active

#### Scenario: Descendant holds an inherited pipe
- **WHEN** a custom process runner encounters an open pipe after direct-child exit, cancellation or timeout
- **THEN** the runner MUST bound pipe draining, reap its direct child and report incomplete output as failure before returning control

#### Scenario: Parent cancellation
- **WHEN** the discovery context ends during execution
- **THEN** discovery starts no further commands and returns completed facts and the parent context error

#### Scenario: Concurrent discoveries
- **WHEN** two discoveries use the same callbacks
- **THEN** selection, writers, results and errors remain isolated and custom executor results never reuse or populate persistent caches

### Requirement: Strict JSON executable output

When JSON-only mode is selected, the library SHALL require exactly one JSON object with optional surrounding whitespace from any executor and apply existing fact name and value validation before accepting it. It SHALL reject other output without fallback and SHALL prevent cached values from bypassing validation.

#### Scenario: Valid objects
- **WHEN** either runner emits an empty object or an object containing nested arrays, numbers and nulls
- **THEN** discovery succeeds using the standard JSON value normalization

#### Scenario: Invalid output
- **WHEN** output is empty, malformed, a non-object, YAML-only, key-value text or followed by non-whitespace
- **THEN** discovery reports a decoding failure and preserves unrelated successes

#### Scenario: Invalid fact in valid JSON
- **WHEN** a syntactically valid object contains a rejected name or value such as an escaped null byte
- **THEN** discovery reports a decoding failure, publishes and caches no facts from that source and omits the offending data from diagnostics

#### Scenario: Compatibility
- **WHEN** no format option is provided or a static file is loaded
- **THEN** the existing decoding rules apply, including silently skipping malformed static JSON

### Requirement: Executable caches respect decoding policy

Built-in executors SHALL isolate both filename and named entries by decoding policy. Custom execution SHALL remain uncached. Static files SHALL retain their existing cache behavior.

#### Scenario: Reuse within a policy
- **WHEN** the same eligible executable is selected twice within a positive filename TTL under the same decoding policy
- **THEN** the second discovery MUST reuse the first successful result without executing again

#### Scenario: Change decoding policy
- **WHEN** a fresh filename or named entry exists only for the other decoding policy
- **THEN** neither policy may read or overwrite the other's values, even in a shared namespace
- **AND** an executable entry predating strict decoding MUST be eligible only for compatibility mode

### Requirement: Inspectable external failures

For reported failures, library errors SHALL distinguish no eligible source when required, selection rejection, execution failure, local timeout, parent cancellation or deadline, output overflow and decoding failure via Go error inspection. Library-generated diagnostics SHALL omit raw output and environment values.

The engine SHALL retain the first command cancellation cause through cleanup and report any subsequent parent error separately. Existing silent compatibility skips SHALL remain successful.

#### Scenario: Cleanup outlasts the parent deadline
- **WHEN** the local timeout or output limit cancels execution first and the parent deadline expires during cleanup
- **THEN** callers can inspect both the original command failure and the parent deadline error
- **AND** a parent cancellation that occurred first MUST NOT be classified as a local timeout

#### Scenario: Empty collection
- **WHEN** no eligible source exists
- **THEN** default discovery succeeds and a selector requiring a source can report the distinct no-source error

#### Scenario: Concurrent source failures
- **WHEN** several sources fail in one discovery while another discovery succeeds
- **THEN** joined errors retain inspectable causes, successful facts remain available and no failures leak to the other discovery
