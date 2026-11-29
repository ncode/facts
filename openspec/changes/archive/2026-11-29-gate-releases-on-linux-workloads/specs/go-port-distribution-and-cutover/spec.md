## ADDED Requirements

### Requirement: Release commits pass Linux workload checks

The release workflow SHALL require the Linux container and distribution workload checks to succeed for the exact commit used to build the release archives.

#### Scenario: Run the workload workflow for the release commit

- **WHEN** the release resolves its immutable commit
- **THEN** it MUST pass that commit to the Linux workload checks
- **AND** those jobs MUST check out that commit before executing validation

#### Scenario: Workload validation is unsuccessful

- **WHEN** the workload checks fail, are cancelled, or are skipped
- **THEN** the workflow MUST withhold release artifacts, checksums, and the package tap update
