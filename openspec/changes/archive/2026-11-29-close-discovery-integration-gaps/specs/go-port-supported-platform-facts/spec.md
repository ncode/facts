## ADDED Requirements

### Requirement: Partial bulk filesystem measurements

A missing bulk mount measurement SHALL be eligible for an individual probe under the existing collection and concurrency limits.

#### Scenario: A responsive mount is missing from the bulk result

- **WHEN** a bulk snapshot contains one mount and omits another listed mount
- **THEN** the cached mount uses its bulk measurement and the omitted mount uses any capacity obtained within the remaining budget
