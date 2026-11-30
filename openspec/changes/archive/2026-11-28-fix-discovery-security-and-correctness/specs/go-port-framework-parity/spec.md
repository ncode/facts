## ADDED Requirements

### Requirement: Exact cached integer values

Persistent cache reads SHALL preserve the exact mathematical value of JSON integer tokens in the signed and unsigned 64-bit ranges, including nested values and valid entries written by earlier versions.

#### Scenario: Warm cache matches cold output

- **WHEN** an integer such as `9007199254740993` occurs in a cached fact
- **THEN** cold and warm discovery MUST yield identical integer digits in CLI JSON and identical values through the corresponding typed library decode
- **AND** signed minimum and unsigned maximum values MUST round-trip exactly

### Requirement: Filename TTLs cache a complete external source

With caching enabled, a configured filename TTL SHALL reuse all eligible facts from the selected external source while its cache entry is fresh. Source eligibility, precedence, and the current disabled set SHALL apply to hits and misses.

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
