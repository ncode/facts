## ADDED Requirements

### Requirement: Machine output preserves reserved keys and native scalars

HOCON SHALL encode a literal include object key as a quoted key. YAML SHALL emit float values and time values using spellings that decode to their corresponding scalar types, including integral floats, infinities, NaN and signed zero.

#### Scenario: A fact contains an include field

- **WHEN** a selected object or a nested object in a sequence contains a literal include key
- **THEN** the emitted HOCON can be parsed with that field intact

#### Scenario: An external YAML object is emitted

- **WHEN** its native values include an integral float, infinity, NaN and a timestamp
- **THEN** a YAML parser recovers floats and the same timestamp value while numeric-looking text remains text
