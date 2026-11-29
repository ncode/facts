## ADDED Requirements

### Requirement: Linux kernel release is independent of command lookup

Linux kernel release and version facts SHALL be gathered through the Session host seam without requiring the uname executable.

#### Scenario: Host commands are unavailable

- **WHEN** Linux provides kernel identity but uname cannot be found through the trusted command path
- **THEN** full and scoped discovery MUST return the kernel release and the supported version components

### Requirement: Repeated capacity collection shares outstanding work

Capacity probes for the same mount and host SHALL share outstanding native work and SHALL continue to honor each caller’s cancellation and timeout budget. Completed work SHALL be eligible to run again on a later discovery.

#### Scenario: Repeated discovery while a mount is unavailable

- **WHEN** multiple discovery runs request the same stalled mount
- **THEN** at most one native capacity call for that mount MAY be outstanding
- **AND** other mounts MUST remain eligible to use the remaining capacity
- **AND** a later collection after that native call completes MUST be able to probe the mount again
