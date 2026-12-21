## ADDED Requirements

### Requirement: Omit unavailable uname release data

Discovery SHALL omit `os.release` when its uname probe produces an empty result on DragonFly BSD, NetBSD, OpenBSD, or macOS.

#### Scenario: A release probe returns no version

- **WHEN** the release probe returns empty output
- **THEN** the discovered tree contains no `os.release` field
