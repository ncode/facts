## ADDED Requirements

### Requirement: Discovery-local metadata negotiation

Metadata retrieval SHALL reuse a failed token negotiation within a discovery when fallback is possible, permit recovery when authentication is required, and retry negotiation in a fresh discovery.

#### Scenario: Unreachable endpoint

- **WHEN** metadata and user data are collected in the same discovery with an unreachable token endpoint
- **THEN** duplicate unsuccessful negotiation is avoided

#### Scenario: Fallback and recovery

- **WHEN** the metadata service supports unauthenticated reads or subsequently requires a token
- **THEN** available facts remain retrievable under the supported protocol

#### Scenario: Fresh discovery

- **WHEN** the endpoint recovers between discovery calls
- **THEN** the next discovery negotiates normally
