## ADDED Requirements

### Requirement: Typed row fields participate in dotted traversal

Snapshot lookups and disable rules SHALL traverse string-keyed Go maps inside registered sequences, including named string keys and named map types. Masking SHALL preserve sibling entries, positions and caller-owned data.

#### Scenario: A row field is queried

- **WHEN** a snapshot contains a typed row under an array or slice
- **THEN** an exact dotted query resolves the selected field

#### Scenario: A row field is disabled

- **WHEN** a case-insensitive disable rule matches an indexed row field
- **THEN** parent views omit every matching field while sibling fields and other rows remain available
