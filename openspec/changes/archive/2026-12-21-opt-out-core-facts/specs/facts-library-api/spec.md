## ADDED Requirements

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

## MODIFIED Requirements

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
