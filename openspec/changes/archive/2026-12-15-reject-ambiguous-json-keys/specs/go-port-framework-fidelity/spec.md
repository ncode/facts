## ADDED Requirements

### Requirement: Unambiguous JSON member names

JSON formatting SHALL reject distinct keys that normalize to the same string before writing any output.

#### Scenario: Conflicting YAML keys

- **WHEN** an external map contains integer 1 and string 1
- **THEN** JSON formatting fails with the duplicate key diagnostic and stdout is empty

#### Scenario: Distinct keys

- **WHEN** mixed keys normalize to distinct names in a nested row
- **THEN** the output preserves both values and normal indentation
