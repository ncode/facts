## ADDED Requirements

### Requirement: Selective and batched Windows inventory

Windows inventory SHALL avoid unrelated package sources and DMI classes for eligible leaf queries and reduce redundant PowerShell launches for complete inventory while preserving results from responsive sources.

#### Scenario: One package source

- **WHEN** only registry or AppX output is requested
- **THEN** the other package source is skipped and the requested records retain their normal order and shape

#### Scenario: One DMI class

- **WHEN** the requested field is supplied by one WMI class
- **THEN** the other class is skipped

#### Scenario: Complete or partial inventory

- **WHEN** full output is requested and a component is absent or fails
- **THEN** usable sources and fields are preserved and unavailable values follow existing omission rules
