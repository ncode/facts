## ADDED Requirements

### Requirement: Resolver-specific timing output

With --timing the CLI SHALL attribute elapsed time to the source or resolver producing each presented fact, preserving line format and output order.

#### Scenario: Independent sources

- **WHEN** a slow external source and a fast version fact are queried together
- **THEN** the external measurement includes its delay and the version line excludes it

#### Scenario: Normal invocation

- **WHEN** timing is disabled
- **THEN** the usual output contains no timing lines

#### Scenario: Shared and assembled values

- **WHEN** a file supplies several values or a query selects a parent with independently resolved children
- **THEN** values from the same file share its duration and the parent reports the slowest contributing duration
- **AND** shadowed definitions do not contribute to a selected winner and missing queries report zero
