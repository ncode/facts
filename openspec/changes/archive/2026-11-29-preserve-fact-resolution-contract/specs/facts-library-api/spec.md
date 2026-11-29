## ADDED Requirements

### Requirement: Source precedence applies to nested structured winners

A higher-priority explicit map definition SHALL replace a map supplied by lower-priority sources at that path. This applies to maps assembled from child facts and maps contained in a lower-priority ancestor definition.

#### Scenario: An external map wins at a nested path

- **WHEN** a registered child assembles its parent map and an external definition wins the parent fact
- **THEN** full and scoped discovery MUST expose the external map and omit the displaced lower-priority children

#### Scenario: An ancestor supplies the lower-priority child map

- **WHEN** a registered ancestor contains a child map that an external fact defines at its own dotted path
- **THEN** the child's value MUST come from the external fact

### Requirement: Queries preserve exact child key spelling

Snapshot and CLI fact queries SHALL select an exact visible child key when it exists. Existing lowercase aliases for canonical fact paths SHALL remain usable.

#### Scenario: Mixed-case child

- **WHEN** a visible fact map contains a child named BuildID
- **THEN** a query using that spelling MUST return the child value in full and scoped discovery
- **AND** a distinct lowercase literal fact MUST remain available through its exact spelling

### Requirement: Typed nil collections remain nil

Registered fact normalization and typed decoding SHALL distinguish nil maps and slices from non-nil empty collections.

#### Scenario: Registered typed nil values

- **WHEN** a resolver returns a typed nil collection at the root or within a fact
- **THEN** the canonical tree MUST preserve its nil state
- **AND** decoding into a compatible nullable destination MUST preserve nil and a non-nil empty input MUST remain empty
