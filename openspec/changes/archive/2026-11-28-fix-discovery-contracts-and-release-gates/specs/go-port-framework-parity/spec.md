## ADDED Requirements

### Requirement: Machine formats preserve collection types and nested nulls

YAML and HOCON output SHALL preserve the shape of resolved maps and arrays, including empty collections and actual null values inside them. YAML map keys SHALL round-trip as strings. Missing-query placeholders SHALL follow the established CLI format contract.

#### Scenario: Empty collections remain distinct from null

- **WHEN** a whole-tree or selected result contains an empty map and an empty list
- **THEN** parsing the YAML or HOCON output MUST recover a map and a list respectively

#### Scenario: Masked array elements retain their positions

- **WHEN** indexed disable masks an element in an array with a kept sibling
- **THEN** parsing either machine format MUST recover a null at the masked index and the sibling at its original index
- **AND** an ordinary nested null MUST also parse as null

#### Scenario: YAML map keys resemble other scalar types

- **WHEN** a map contains a string key that a YAML consumer would otherwise interpret as a date, number, boolean, or null
- **THEN** the key MUST parse as the original string
