## MODIFIED Requirements

### Requirement: Exact cached integer values

Persistent cache reads SHALL preserve the exact mathematical value of JSON integer tokens in the signed and unsigned 64-bit ranges, including nested values and compatible versioned entries from earlier releases. Named entries whose origin cannot be established SHALL be treated as misses.

#### Scenario: Warm cache matches cold output

- **WHEN** an integer such as `9007199254740993` occurs in a cached fact
- **THEN** cold and warm discovery MUST yield identical integer digits in CLI JSON and identical values through the corresponding typed library decode
- **AND** signed minimum and unsigned maximum values MUST round-trip exactly


### Requirement: Filename TTLs cache a complete external source

With caching enabled, a configured filename TTL SHALL reuse all eligible facts from the selected external source while its cache entry is fresh. Source eligibility, precedence, and the current disabled set SHALL apply to hits and misses.

When a fact has both a filename TTL and a named TTL, the filename TTL SHALL control the freshness of the value from that source. A zero filename TTL SHALL disable persistent caching for that source.

#### Scenario: Repeated queries reuse one source evaluation

- **WHEN** a data file or executable emits two fact names and callers query the first then the second within the file's TTL
- **THEN** the second result MUST come from the first collection without re-reading file contents or rerunning the executable
- **AND** the result MUST have the same source precedence as a fresh evaluation

#### Scenario: Expiry and invalidation

- **WHEN** the selected source has an expired, invalid, or incomplete entry
- **THEN** discovery MUST evaluate it once and atomically replace the entry after successful collection
- **AND** interrupted or failed collection MUST NOT publish partial source data as a fresh entry

#### Scenario: Source identity and disable changes

- **WHEN** eligible directories contain different sources with the same basename, or disable rules change between calls
- **THEN** each source MUST contribute according to normal directory precedence and the current disable rules
- **AND** a previously blocked value MUST become discoverable again when enabled, and disabling a file MUST suppress it even on a cache hit

#### Scenario: Numeric type fidelity on filename hits

- **WHEN** a filename-cached value contains an integral-valued float or a wide signed or unsigned integer
- **THEN** warm discovery MUST preserve each normalized Go numeric type and its exact supported value at every nesting depth
- **AND** entries from the earlier lossy format MUST be evaluated again through the source before a new entry is published

#### Scenario: Filename and fact-name TTLs overlap

- **WHEN** a filename entry expires while its facts also match a longer named TTL
- **THEN** discovery MUST return the refreshed source values

## ADDED Requirements

### Requirement: Configuration keys are recognized where they are defined

Both configuration filenames SHALL use a shared parser for the documented subset. Supported keys SHALL be recognized only as keys at supported locations, including pinned compatibility placements. Quoted values, comments, and unsupported sections SHALL have no configuration effect.

#### Scenario: A note contains configuration-like text

- **WHEN** a quoted note mentions `no-external-facts` and an unrelated section contains `disable`
- **THEN** eligible facts MUST remain discoverable unless a supported setting disables them
- **AND** quoted paths with spaces or brackets MUST be read as complete values

#### Scenario: Intentional compatibility placements are repeated

- **WHEN** documented or compatibility-supported options occur multiple times
- **THEN** discovery MUST preserve their existing combination and precedence rules, including repeated external directories and the native disable alias behavior

### Requirement: Named cache group members have independent freshness

Querying a missing, expired, or updated member SHALL preserve fresh siblings in the same group and SHALL preserve the siblings' original expiry times. A fact's configured cache group SHALL be selected deterministically using longest match, direct TTL over an equally specific group, and ascending group name among equally specific groups.

#### Scenario: Alternate targeted queries in one cache group

- **WHEN** separate discoveries query alternating members of the same group within each member's TTL
- **THEN** every populated fresh member MUST remain reusable until its own expiry
- **AND** concurrent successful writes for different members MUST leave both members readable

#### Scenario: Two equally specific groups match a fact

- **WHEN** a fact has two equally specific TTL groups or a direct TTL of the same specificity
- **THEN** repeated discoveries MUST use the same winning TTL and group identity according to the defined precedence
