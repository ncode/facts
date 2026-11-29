## ADDED Requirements

### Requirement: Distribution checksums cover selected archives

For each successful make dist invocation, SHA256SUMS SHALL contain exactly one valid checksum per archive produced for the selected targets. The manifest SHALL exclude pre-existing archives that are outside that selection.

#### Scenario: Build one archive type

- **WHEN** the operator selects only POSIX targets or only Windows targets
- **THEN** the invocation MUST succeed without requiring the other archive format

#### Scenario: Reuse the destination directory

- **WHEN** an archive from the same version already exists for a target outside the new selection
- **THEN** the new manifest MUST omit that archive and verify the archives produced by the invocation

#### Scenario: Packaging or hashing fails after a previous build

- **WHEN** a new build modifies an archive and then encounters an error before completing the manifest
- **THEN** the build MUST report failure and leave no checksum manifest that could describe a partial build
