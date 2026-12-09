## MODIFIED Requirements

### Requirement: Structured output and queries handle mixed maps predictably

YAML and HOCON SHALL render supported mixed YAML mappings as structured maps with string keys. JSON, YAML, and HOCON SHALL reject colliding normalized keys before emitting output. Dotted lookup SHALL prefer an exact string key and SHALL report an ambiguous non-string alias as missing.

#### Scenario: Render a mixed mapping

- **WHEN** an external YAML map contains a string key and a numeric key with distinct string spellings
- **THEN** JSON, YAML, and HOCON output MUST represent both entries as members of the mapping

#### Scenario: Normalize colliding map keys

- **WHEN** two distinct scalar keys have the same string spelling
- **THEN** machine-format requests for the mapping MUST fail without output
- **AND** a query using that spelling MUST report a missing fact unless an exact string key exists

#### Scenario: A selected sequence contains a nested ambiguous mapping

- **WHEN** a JSON request selects a sequence containing a mixed mapping with two keys that normalize to the same name
- **THEN** the CLI MUST report the normalized-key collision and emit no stdout on every supported Go toolchain
- **AND** selecting an unaffected scalar from the same external input MUST still succeed
