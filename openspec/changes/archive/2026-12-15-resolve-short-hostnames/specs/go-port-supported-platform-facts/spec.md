## ADDED Requirements

### Requirement: Context-aware hostname resolution

For short Unix hostnames Facts SHALL resolve addresses before reverse lookup and honor discovery cancellation throughout.

#### Scenario: Short node name

- **WHEN** a forward result has a qualified reverse name
- **THEN** the resolved domain participates in hostname facts without a trailing dot

#### Scenario: Failure or cancellation

- **WHEN** resolution fails, times out or is canceled
- **THEN** Facts retains the hostname and stops further DNS work on cancellation
