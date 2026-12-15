## ADDED Requirements

### Requirement: Trusted Windows command environment

Native tests SHALL enforce the Windows contract. Compare both managed root variables to the trusted system lookup. Retain the unrelated variable and untrusted input checks.

#### Scenario: Native environment
- **WHEN** the system reports a non-default directory spelling
- **THEN** require SystemRoot and WINDIR to match that directory exactly

#### Scenario: Coverage boundaries
- **WHEN** inherited managed variables contain an untrusted path
- **THEN** reject propagation of that path and require unrelated TEMP to survive
