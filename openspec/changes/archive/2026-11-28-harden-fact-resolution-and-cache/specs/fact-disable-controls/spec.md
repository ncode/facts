## ADDED Requirements

### Requirement: Indexed disable paths follow lookup semantics

Facts SHALL apply disable rules to every path addressable by dotted lookup, including entries and fields in arrays. Filtering SHALL apply to discovered, cached, and partial values.

#### Scenario: Disable a field inside an array

- **WHEN** a result contains two service objects and `services.0.label` is disabled
- **THEN** full output, the parent query, and cache writes MUST omit the first label
- **AND** the explicit first-label query MUST report missing while the second label remains reachable at its original index

#### Scenario: Disable a whole array element

- **WHEN** an array element is disabled by index
- **THEN** its position MUST be represented as null in parent output and cache data
- **AND** direct queries for that element, its descendants, and equivalent accepted index spellings MUST report missing
- **AND** a separately resolved null value outside the disabled path MUST retain its existing behavior

#### Scenario: Filter a cached source and a cancelled discovery

- **WHEN** a warm filename or named cache contains a nested value covered by the current disable policy, or cancellation interrupts discovery after that value was collected
- **THEN** the value MUST be absent from the returned results and MUST NOT appear in a fresh cache write
