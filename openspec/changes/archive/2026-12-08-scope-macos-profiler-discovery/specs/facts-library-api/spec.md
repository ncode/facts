## ADDED Requirements

### Requirement: Scope macOS System Profiler discovery to its consumers

On macOS the core planner SHALL collect System Profiler reports only for a selected profiler root, full or conservative discovery, or a requested fact that consumes the report.

#### Scenario: An OS name query

- **WHEN** a caller requests only `os.name`
- **THEN** the CLI and library MUST return the same OS name as full discovery without invoking the hardware, software or Ethernet System Profiler commands

#### Scenario: Profiler results remain available

- **WHEN** a full discovery, wildcard fallback, or a literal `system_profiler` root or descendant requires the profiler category
- **THEN** the planner MUST preserve its available values from all three reports

#### Scenario: Virtualization shares hardware data

- **WHEN** virtualization and OS name are requested together on macOS
- **THEN** hardware discovery MUST remain available without running the unrelated software or Ethernet reports
- **AND** requesting profiler facts in the same discovery MUST reuse the hardware report
