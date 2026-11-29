## ADDED Requirements

### Requirement: Linux distribution release requires a reported version

Linux operating-system and distribution release fields SHALL be conditional on the system publishing a release value.

#### Scenario: Rolling distribution omits its version

- **WHEN** the Linux distribution does not provide a VERSION_ID or other supported release value
- **THEN** missing operating-system and distribution release numbers MUST pass schema conformance
