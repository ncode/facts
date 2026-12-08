## ADDED Requirements

### Requirement: Typed rows and nested fact winners

A higher-priority scalar or sequence SHALL be eligible to replace a lower-priority map at the same nested path. Machine conversion SHALL normalize mixed-key maps nested in supported typed maps and sequences.

#### Scenario: External scalar replaces a registered field

- **WHEN** a registered map contains a nested object and an external dotted fact defines a scalar at that path
- **THEN** lookup returns the external scalar

#### Scenario: Decode a typed row with a mixed-key child

- **WHEN** a registered array contains a string-keyed row with a mixed-key child
- **THEN** a typed view returns the child under its normalized keys

#### Scenario: An explicit ancestor already supplies a field

- **WHEN** an external map is collected before a registered dotted fact targeting an existing field
- **THEN** the external field keeps its value and the registered source can still add missing siblings

#### Scenario: Address and mask a named mixed-key row

- **WHEN** a dotted lookup reaches a named map with interface keys
- **THEN** an exact string key wins and a unique string representation can select a non-string key
- **AND** disabling that path removes matching fields from the returned parent

#### Scenario: A typed row implements custom serialization

- **WHEN** an addressable row implements a JSON marshaler on its pointer receiver
- **THEN** machine conversion preserves its custom JSON representation
