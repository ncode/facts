## ADDED Requirements

### Requirement: Lower allocation cost for large structured views

Typed decode and legacy rendering SHALL preserve isolation and existing output for large structured facts while reducing avoidable normalization or text rewriting.

#### Scenario: Ordinary typed rows

- **WHEN** a caller decodes a sequence of string-keyed records
- **THEN** the decoded values and numeric precision match the existing typed view

#### Scenario: Custom and mixed data

- **WHEN** a value uses custom marshaling or contains mixed keys
- **THEN** isolation, duplicate detection and error behavior remain intact

#### Scenario: Legacy text

- **WHEN** a nested value contains quoted keys, escaped backslashes, newlines or formatting delimiters
- **THEN** plain and colored output retain their established byte sequences
