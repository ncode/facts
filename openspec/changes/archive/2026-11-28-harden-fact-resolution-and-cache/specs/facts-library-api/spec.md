## ADDED Requirements

### Requirement: Persistent named cache entries are isolated by source

`WithCache()` SHALL permit shared named caching for core facts and source-identified filename caching. Persistent fact-name caching for library-registered and external facts SHALL require an explicit `WithCacheNamespace` option. An entry MUST agree with the current winning fact source before it can substitute a resolved value. Library namespace entries MUST be isolated from the CLI and core cache.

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
