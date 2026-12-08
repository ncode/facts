## ADDED Requirements

### Requirement: Independent EC2 reads
Facts SHALL permit concurrent EC2 metadata and user-data reads while sharing token negotiation within one discovery. Conditional EC2 facts SHALL be documented on FreeBSD, OpenBSD, NetBSD, DragonFly and illumos.

#### Scenario: Both reads need a refreshed token
- **WHEN** both reads receive an authentication challenge for the same stale token
- **THEN** both can use the refreshed token and retain their independently available values

### Requirement: Native BSD uptime
Facts SHALL prefer native kernel time for uptime on FreeBSD, OpenBSD, NetBSD and DragonFly and retain the existing fallback probes when the kernel read fails.

#### Scenario: Recently booted machine
- **WHEN** the kernel reports less than a minute of elapsed time
- **THEN** `system_uptime.seconds` SHALL report whole elapsed seconds, including zero

#### Scenario: DragonFly wall-clock boot date
- **WHEN** DragonFly reports a kernel uptime that implies a boot before the Unix epoch
- **THEN** uptime SHALL use the age of PID 1 when its start timestamp is valid, and report unknown uptime otherwise
