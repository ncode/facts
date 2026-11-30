## ADDED Requirements

### Requirement: Cache TTL diagnostics come from discovery

An Engine with a configured logger SHALL report an unsupported cache TTL unit at error severity during cache policy construction.

#### Scenario: Unknown duration unit

- **WHEN** a cache-enabled engine discovers facts with a configured TTL unit it does not recognize
- **THEN** the supplied logger MUST receive the diagnostic and discovery MUST proceed without caching under that invalid rule
