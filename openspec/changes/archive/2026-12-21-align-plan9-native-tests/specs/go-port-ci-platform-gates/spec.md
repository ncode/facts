## ADDED Requirements

### Requirement: Native Plan 9 test coverage

Native tests SHALL enforce the Plan 9 contract. Check supported fields and explicit unavailable values against the platform contract. Exercise native script fixtures where possible and isolate listener limitations to HTTP fixtures. Keep existing checks elsewhere.

#### Scenario: Native environment
- **WHEN** the Plan 9 test suite queries native facts
- **THEN** check supported values and distinguish unavailable query results from missing keys

#### Scenario: Coverage boundaries
- **WHEN** the suite exercises command and HTTP fixtures
- **THEN** run the executable and metadata cases with compatible fixtures without requiring a system loopback listener

#### Scenario: Explicitly unavailable facts
- **WHEN** the CLI queries os.release, kernel.release.full, kernel.release.major, kernel.version.full, virtual and is_virtual on Plan 9
- **THEN** each key is present with a null value and kernel.name resolves to Plan 9 when queried

#### Scenario: External commands
- **WHEN** Plan 9 runs executable fact fixtures
- **THEN** recursion warnings, stderr formatting, output parsing, size limits and NUL rejection remain covered

#### Scenario: HTTP transport
- **WHEN** the metadata client receives a redirect on Plan 9
- **THEN** the fixture observes the initial request and no follow-up request
