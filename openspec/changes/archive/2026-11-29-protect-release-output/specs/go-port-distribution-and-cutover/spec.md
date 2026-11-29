## ADDED Requirements

### Requirement: Exclusive changes to a distribution directory

Release packaging and cleanup SHALL exclude concurrent writers in the same output directory before modifying release artifacts. Cleanup SHALL interpret the supplied directory and version literally when matching versioned output.

#### Scenario: An active publisher owns the directory

- **WHEN** a second distribution or cleanup starts in that directory
- **THEN** the contender exits unsuccessfully before changing staging, archives, or manifest and a subsequent invocation can succeed after the publisher exits

#### Scenario: Cleanup of a path containing spaces

- **WHEN** cleanup selects one version in a directory containing spaces
- **THEN** only that version's output, the release manifest and local CLI are removed and an adjacent directory with a common prefix survives
