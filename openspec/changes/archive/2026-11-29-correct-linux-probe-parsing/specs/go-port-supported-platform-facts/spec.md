## ADDED Requirements

### Requirement: Linux route and storage parsers preserve native fields

The Linux route fallback SHALL identify the device field of a default route. Mount collection SHALL retain ordinary mounts outside the proc and sys trees. Partition metadata SHALL preserve characters encoded by lsblk pair output.

#### Scenario: Default route without a gateway

- **WHEN** a default route names its device directly
- **THEN** the route fallback MUST return the named interface
- **AND** a trailing linkdown flag MUST make that route ineligible

#### Scenario: Normal mount with a shared prefix

- **WHEN** an ordinary filesystem is mounted at a path such as /system-data or /processing
- **THEN** it MUST remain in the mount inventory

#### Scenario: Escaped partition label

- **WHEN** lsblk encodes a character in a label or partition label as a hexadecimal escape
- **THEN** the partition fact MUST contain the decoded character
