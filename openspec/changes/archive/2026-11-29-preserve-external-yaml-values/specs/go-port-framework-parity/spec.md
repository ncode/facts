## ADDED Requirements

### Requirement: External YAML has deterministic normalization and JSON representation

YAML symbol normalization SHALL produce a deterministic mapping. When a literal key and symbol alias map to the same spelling, the literal key SHALL win. JSON output SHALL represent supported non-string YAML keys as strings and report collisions before emitting output.

#### Scenario: A literal key and a symbol alias coexist

- **WHEN** the YAML mapping contains phase and its symbol alias with different values
- **THEN** repeated discovery MUST report the literal value

#### Scenario: A mapping contains numeric keys

- **WHEN** an accepted YAML fact includes string and numeric mapping keys
- **THEN** full and scoped JSON output MUST render the mapping if the resulting keys are unique
- **AND** colliding converted keys MUST produce a clear formatter error

### Requirement: YAML scalar string values round-trip

YAML output SHALL preserve exact string contents and scalar types when parsed.

#### Scenario: A plain scalar would change the value

- **WHEN** a fact contains a string with leading or trailing spaces or numeric-looking exponent notation
- **THEN** the YAML value MUST parse as the original string
