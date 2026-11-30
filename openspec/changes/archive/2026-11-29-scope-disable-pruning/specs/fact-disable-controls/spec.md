## ADDED Requirements

### Requirement: Disable pruning isolates fact paths

Facts SHALL prune only the matched path in a structured value. Indexed pruning and lookup SHALL support registered arrays and slices, including typed collections. A disabled index SHALL occupy a null slot without shifting other values.

#### Scenario: Disable a field in one branch of a shared value

- **WHEN** two fact paths refer to the same registered map and a rule disables a field in one branch
- **THEN** the other branch and the resolver's original value MUST retain that field

#### Scenario: Mask an element in a typed collection

- **WHEN** a rule disables an element of a registered typed array or slice
- **THEN** the parent list MUST contain null at that index and unchanged sibling values
- **AND** explicit queries for that element, including alternate spellings of its index, MUST report it missing

#### Scenario: Disable a missing descendant

- **WHEN** a disable rule names a missing child in an empty map
- **THEN** the existing empty map MUST remain visible
