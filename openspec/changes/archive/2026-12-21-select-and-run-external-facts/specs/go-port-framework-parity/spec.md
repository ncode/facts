## MODIFIED Requirements

### Requirement: Filename TTLs cache a complete external source

The following TTL rules apply to static files and built-in execution. Custom executors MUST bypass filename and named cache reads and writes for their executable sources, including when a namespace is configured.

With caching enabled, a configured filename TTL SHALL reuse all eligible facts from the selected external source while its cache entry is fresh. Source eligibility, precedence, and the current disabled set SHALL apply to hits and misses.

When a fact has both a filename TTL and a named TTL, the filename TTL SHALL control the freshness of the value from that source. A zero filename TTL SHALL disable persistent caching for that source.

#### Scenario: Repeated queries reuse one source evaluation

- **WHEN** a data file or built-in execution emits two fact names and callers query the first then the second within the file's TTL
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

#### Scenario: Custom executor with a warm filename cache
- **WHEN** two discoveries select a custom executor for a file with fresh built-in entries
- **THEN** each discovery MUST invoke the custom executor and leave the built-in entries untouched
- **AND** eligible static files and unrelated named entries MUST retain their usual cache behavior
