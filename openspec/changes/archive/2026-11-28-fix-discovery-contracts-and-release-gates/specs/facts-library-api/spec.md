## MODIFIED Requirements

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

## ADDED Requirements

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
