## MODIFIED Requirements

### Requirement: Facts are on by default and removed only by disabling

Unqueried discovery SHALL resolve every applicable fact by default and SHALL remove a fact only when it is named in the disabled set, with no opt-in, allowlist, or default-off tier. Queried discovery SHALL keep the same eligibility rules while scoping core resolution to the requested results and their dependencies.

#### Scenario: Default discovery resolves everything

- **WHEN** discovery runs without queries and with an empty disabled set
- **THEN** every applicable fact MUST resolve, including voluminous facts such as `packages`

#### Scenario: A disabled fact is absent

- **WHEN** a fact name or group name is in the disabled set
- **THEN** that fact, or the group's member facts, MUST be absent from the result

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

## ADDED Requirements

### Requirement: External filenames use consistent disable matching

Matching a disabled entry against an external basename SHALL use the same case folding as the disable input. The match SHALL be applied before a source can be opened, executed, or read from the filename cache.

#### Scenario: A disabled external basename contains mixed case

- **WHEN** an effective disable entry matches the external basename after case folding
- **THEN** discovery MUST skip that file in cold and warm runs even when the basename contains uppercase letters
- **AND** clearing the disabled set through `--no-block` MUST restore the file's ordinary eligibility
