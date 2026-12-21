# fact-disable-controls Specification

## Purpose
Define the all-on fact model with subtractive disabling: the disabled-set inputs (`--disable`, `FACTS_DISABLE`, config `disable`/`blocklist`), resolution-gating semantics, the `--no-block` override, and the cache interaction.

## Requirements

### Requirement: Facts are on by default and removed only by disabling

Unqueried discovery SHALL resolve every applicable fact by default and SHALL remove a fact only when it is named in the disabled set, with no opt-in, allowlist, or default-off tier. Queried discovery SHALL keep the same eligibility rules while scoping core resolution to the requested results and their dependencies.

#### Scenario: Default discovery resolves everything

- **WHEN** discovery runs without queries and with an empty disabled set
- **THEN** every applicable fact MUST resolve, including voluminous facts such as `packages`

#### Scenario: A disabled fact is absent

- **WHEN** a fact name or group name is in the disabled set
- **THEN** that fact, or the group's member facts, MUST be absent from the result

### Requirement: The disabled set unions the CLI, environment, and config inputs

Facts SHALL build the disabled set as the union of `--disable`, `FACTS_DISABLE`, and the `facts.conf` `disable` key (with the Facter `blocklist` key as its compatibility alias), accepting fact names and group names.

#### Scenario: Three sources union

- **WHEN** `--disable a`, `FACTS_DISABLE=b`, and config `disable: [c]` are all present
- **THEN** the disabled set MUST contain `a`, `b`, and `c`
- **AND** a group name MUST expand to its member facts

#### Scenario: Native disable wins over the compat alias

- **WHEN** both the `disable` key and the Facter `blocklist` key are present in config
- **THEN** the `disable` key MUST take precedence
- **AND** the `blocklist` key MUST still be honored when it is the only one present

### Requirement: Disabling skips resolution for a dedicated resolver

Facts SHALL skip a fact's resolution when every fact its resolver produces is disabled, and otherwise fall back to resolve-then-prune. A registered resolver SHALL be gated by its registered name and the effective disabled set.

#### Scenario: A standalone-resolver fact is resolution-gated

- **WHEN** a fact produced by its own resolver (such as `packages`) is disabled
- **THEN** its resolver MUST NOT run and its collection work MUST be skipped

#### Scenario: A shared resolver still runs for kept siblings

- **WHEN** a disabled fact shares a resolver that also produces a fact not in the disabled set
- **THEN** the resolver MUST run and the disabled output MUST be pruned from the result

#### Scenario: A disabled sub-fact is pruned

- **WHEN** a disabled target names a sub-fact such as `os.release`
- **THEN** its parent resolver MUST run and the sub-fact MUST be pruned from the value

#### Scenario: Disabling a registered fact or its ancestor skips the callback

- **WHEN** the effective disabled set covers the registered fact name directly or through an ancestor or group
- **THEN** discovery MUST skip the callback and omit its value in full, queried, and cache-enabled discovery
- **AND** disabling only a descendant MUST leave the callback eligible and prune the descendant after resolution

### Requirement: --no-block clears the disabled set and disable beats query

Facts SHALL treat `--no-block` as the master override of the disabled set, and SHALL let a disable override an explicit query while surfacing the cause.

#### Scenario: --no-block resolves everything

- **WHEN** `--no-block` is given alongside any disable inputs and without queries
- **THEN** the disabled set MUST be empty for that run and all applicable facts MUST resolve

#### Scenario: --no-block restores eligibility for selected facts

- **WHEN** `--no-block` is given alongside disable inputs and a narrow query
- **THEN** the disabled set MUST be empty and query scoping MUST apply to the re-enabled fact set

#### Scenario: A disabled fact named in a query returns nothing

- **WHEN** a fact is in the disabled set and is also named as a query
- **THEN** the result MUST be empty for that fact

#### Scenario: An ambient disable is diagnosed

- **WHEN** an explicitly queried fact is suppressed by a disable sourced from `FACTS_DISABLE` or config rather than the same command line
- **THEN** a one-line stderr diagnostic MUST name the fact and the disabling source
- **AND** stdout MUST stay empty

### Requirement: Disabled facts are never served from cache

Facts SHALL subtract the disabled set before the cache is consulted and before any cache write.

#### Scenario: Cache does not serve a disabled fact

- **WHEN** a fact is disabled and a cached value for it exists
- **THEN** discovery MUST NOT serve the cached value
- **AND** a pruned sub-fact MUST NOT be written into a cached group

### Requirement: Disable semantics derive from one gating descriptor table

The engine SHALL derive resolver gating, fact-group expansion, disabled-fact filtering and pruning, and ambient-disable diagnostics from a single gating descriptor table describing each core fact category — root fact name, Facter-compatible group name, gating class (standalone, multi-output, shared-probe, inline-eager), emitted roots, probe consumers, and emits-under root. The fact-name hierarchy SHALL be walked through one shared helper wherever ancestor or descendant relationships are evaluated. Agreement between gate names, group membership, and emitted roots MUST be structurally enforced by tests, not by convention.

#### Scenario: Descriptor agreement is enforced

- **WHEN** a category's gate name, group membership, or emitted roots disagree with the gating descriptor table
- **THEN** an engine test MUST fail rather than silently mis-gating or mis-expanding

#### Scenario: Hierarchy walks agree

- **WHEN** a disabled name is evaluated for post-resolution filtering, descendant pruning, ambient-source attribution, or CLI-disable subsumption
- **THEN** every path MUST reach the same ancestor and descendant conclusions through the shared hierarchy helper

#### Scenario: Gating behavior is preserved

- **WHEN** discovery runs with any disabled set
- **THEN** resolved fact names, resolution-gating decisions, group expansion, and diagnostic bytes MUST follow the existing gating rules, including suppression of all descendants of a disabled ancestor
- **AND** per-probe semantics hold: a disabled fact that shares a memoized probe with a kept fact skips only its own resolution while the shared probe still runs for the kept consumer
- **AND** disabling `selinux` by name remains a no-op because its facts emit under `os.selinux`

#### Scenario: Separately emitted dotted descendant

- **WHEN** `inventory.private` is disabled and a source emits `inventory.private.label` as a separate fact alongside `inventory.public`
- **THEN** full discovery and explicit lookup MUST omit the disabled descendant and retain the public sibling when selected

#### Scenario: Returning a partial snapshot

- **WHEN** discovery is cancelled after collecting a disabled fact or a map with a disabled descendant
- **THEN** the same disabled-name filtering MUST apply to the partial snapshot as to a completed snapshot
- **AND** cancellation MUST NOT publish a partial cache entry

### Requirement: Indexed disable paths follow lookup semantics

Facts SHALL apply disable rules to every path addressable by dotted lookup, including entries and fields in arrays. Filtering SHALL apply to discovered, cached, and partial values.

#### Scenario: Disable a field inside an array

- **WHEN** a result contains two service objects and `services.0.label` is disabled
- **THEN** full output, the parent query, and cache writes MUST omit the first label
- **AND** the explicit first-label query MUST report missing while the second label remains reachable at its original index

#### Scenario: Disable a whole array element

- **WHEN** an array element is disabled by index
- **THEN** its position MUST be represented as null in parent output and cache data
- **AND** direct queries for that element, its descendants, and equivalent accepted index spellings MUST report missing
- **AND** a separately resolved null value outside the disabled path MUST retain its existing behavior

#### Scenario: Filter a cached source and a cancelled discovery

- **WHEN** a warm filename or named cache contains a nested value covered by the current disable policy, or cancellation interrupts discovery after that value was collected
- **THEN** the value MUST be absent from the returned results and MUST NOT appear in a fresh cache write

### Requirement: External filenames use consistent disable matching

Matching a disabled entry against an external basename SHALL use the same case folding as the disable input. The match SHALL be applied before a source can be opened, executed, or read from the filename cache.

#### Scenario: A disabled external basename contains mixed case

- **WHEN** an effective disable entry matches the external basename after case folding
- **THEN** discovery MUST skip that file in cold and warm runs even when the basename contains uppercase letters
- **AND** clearing the disabled set through `--no-block` MUST restore the file's ordinary eligibility

### Requirement: Disable groups use canonical spelling

Fact-group expansion SHALL use case-insensitive matching for the configured group name and canonical fact names for its members, consistently for CLI, environment, and configuration inputs.

#### Scenario: Mixed-case group and member

- **WHEN** an operator disables a group whose declared name or member uses uppercase letters
- **THEN** the same canonical facts MUST be disabled as for the lowercase spelling
- **AND** a mixed-case child matched by a disabled group member MUST be pruned from its parent

### Requirement: Disable pruning isolates fact paths

Facts SHALL prune only the matched path in a structured value. Indexed pruning and lookup SHALL support registered arrays and slices, including typed collections. A disabled index SHALL occupy a null slot without shifting other values.

#### Scenario: Disable a field in one branch of a shared value

- **WHEN** two fact paths refer to the same registered map and a rule disables a field in one branch
- **THEN** the other branch and the resolver's original value MUST retain that field

#### Scenario: Mask an element in a typed collection

- **WHEN** a rule disables an element of a registered typed array or slice
- **THEN** the parent list MUST contain null at that index and unchanged sibling values
- **AND** explicit queries for that element, including alternate spellings of its index, MUST report it missing

#### Scenario: Disable a missing descendant

- **WHEN** a disable rule names a missing child in an empty map
- **THEN** the existing empty map MUST remain visible

### Requirement: Typed row fields participate in dotted traversal

Snapshot lookups and disable rules SHALL traverse string-keyed Go maps inside registered sequences, including named string keys and named map types. Masking SHALL preserve sibling entries, positions and caller-owned data.

#### Scenario: A row field is queried

- **WHEN** a snapshot contains a typed row under an array or slice
- **THEN** an exact dotted query resolves the selected field

#### Scenario: A row field is disabled

- **WHEN** a case-insensitive disable rule matches an indexed row field
- **THEN** parent views omit every matching field while sibling fields and other rows remain available

### Requirement: Literal dots in structured paths

Facts SHALL interpret a backslash-escaped dot in a query or disable path as a literal dot within one segment.

#### Scenario: Query a VLAN

- **WHEN** a strict query selects the MTU under the escaped eth0.100 segment
- **THEN** the scalar is returned even if the corresponding nested path also exists

#### Scenario: Disable a VLAN

- **WHEN** the escaped interface path is disabled
- **THEN** parent output omits that interface, siblings remain and strict lookup reports the disabled path missing

#### Scenario: Literal external root

- **WHEN** a flat external fact has a dotted name
- **THEN** the escaped spelling selects the literal root or a structured child and can disable the root
- **AND** ordinary unescaped query spelling remains supported
