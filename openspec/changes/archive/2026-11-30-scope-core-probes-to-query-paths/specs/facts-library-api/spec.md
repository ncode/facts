## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Literal roots constrain core discovery

For literal queries the planner SHALL select only core descriptors that emit a requested root. A missing or operator-supplied root SHALL NOT widen core discovery. Wildcards within a known literal root SHALL retain all descriptors that emit that root. Ambiguous root patterns and requests without queries SHALL retain conservative discovery.

#### Scenario: Mixed known and unknown roots

- **WHEN** a caller requests a core root and an unknown literal root together
- **THEN** only descriptors intersecting the requested roots run and the missing value keeps its normal result

#### Scenario: External-only or registered-only query

- **WHEN** the requested literal root is supplied outside the core catalog
- **THEN** source precedence and retrieval work without unrelated core probes
