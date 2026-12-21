## ADDED Requirements

### Requirement: Measured Linux available memory

Linux SHALL use a measured MemAvailable value including zero and estimate availability only when a valid measurement is unavailable.

#### Scenario: Exhaustion

- **WHEN** MemAvailable is zero and cache and buffers are nonzero
- **THEN** available bytes are zero, used bytes equal total and capacity is full

#### Scenario: Legacy kernel

- **WHEN** the available field is missing
- **THEN** free, buffers and cached bytes supply the estimate
