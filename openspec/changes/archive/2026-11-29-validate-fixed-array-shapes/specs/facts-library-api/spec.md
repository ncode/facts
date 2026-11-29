## ADDED Requirements

### Requirement: Typed views require exact fixed array lengths

As SHALL return an error and the zero destination value when a source sequence has a different length than its destination fixed array at any decoded depth. Slices SHALL accept variable lengths and custom JSON unmarshallers SHALL retain control of their own representation.

#### Scenario: Short and long source sequences

- **WHEN** a three-element fact is decoded into a two- or four-element array
- **THEN** both decodes return an error and the zero array

#### Scenario: Nested dimension mismatch

- **WHEN** an array inside a struct, map, pointer or sequence has an incorrect dimension
- **THEN** the entire decode fails and reports the affected fact and nested location
