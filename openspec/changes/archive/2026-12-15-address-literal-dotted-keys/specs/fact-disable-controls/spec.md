## ADDED Requirements

### Requirement: Literal dots in structured paths

Facts SHALL interpret a backslash-escaped dot in a query or disable path as a literal dot within one segment.

#### Scenario: Query a VLAN

- **WHEN** a strict query selects the MTU under the escaped eth0.100 segment
- **THEN** the scalar is returned even if the corresponding nested path also exists

#### Scenario: Disable a VLAN

- **WHEN** the escaped interface path is disabled
- **THEN** parent output omits that interface, siblings remain and strict lookup reports the disabled path missing

#### Scenario: Literal external root

- **WHEN** a flat external fact has a dotted name
- **THEN** the escaped spelling selects the literal root or a structured child and can disable the root
- **AND** ordinary unescaped query spelling remains supported
