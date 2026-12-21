## ADDED Requirements

### Requirement: Rolling Arch release queries

Native tests SHALL enforce the Arch Linux contract. Check key presence before allowing null only for os.release on Linux reporting Archlinux. Keep empty string and missing key failures.

#### Scenario: Native environment
- **WHEN** the rolling Arch query returns an explicit null release
- **THEN** accept the result while checking all other fields

#### Scenario: Coverage boundaries
- **WHEN** a required key is omitted or another Linux distribution returns a null release
- **THEN** fail acceptance
