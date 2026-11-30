## ADDED Requirements

### Requirement: Cache TTL uses consistent duration parsing

Cache policy SHALL interpret supported duration units case-insensitively and reject out-of-range durations without wrapping.

#### Scenario: Valid and invalid unit forms

- **WHEN** operators configure equivalent uppercase and lowercase duration units alongside an invalid unit
- **THEN** the valid forms MUST produce the same freshness rule and the invalid unit MUST produce no rule
