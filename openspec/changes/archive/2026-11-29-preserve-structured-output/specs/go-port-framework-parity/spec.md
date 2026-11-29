## ADDED Requirements

### Requirement: Structured output and queries handle mixed maps predictably

YAML and HOCON SHALL render supported mixed YAML mappings as structured maps with string keys. JSON, YAML, and HOCON SHALL reject colliding normalized keys before emitting output. Dotted lookup SHALL prefer an exact string key and SHALL report an ambiguous non-string alias as missing.

#### Scenario: Render a mixed mapping

- **WHEN** an external YAML map contains a string key and a numeric key with distinct string spellings
- **THEN** JSON, YAML, and HOCON output MUST represent both entries as members of the mapping

#### Scenario: Normalize colliding map keys

- **WHEN** two distinct scalar keys have the same string spelling
- **THEN** machine-format requests for the mapping MUST fail without output
- **AND** a query using that spelling MUST report a missing fact unless an exact string key exists

### Requirement: HOCON strings survive parsing

HOCON output SHALL preserve string values that resemble booleans, null, or numbers and SHALL use HOCON-compatible string escaping.

#### Scenario: Render a string that looks like another type

- **WHEN** a selected fact contains a string such as true, null, or 123
- **THEN** a HOCON parser MUST recover the original string
