## Why

On BSD virtual machines without a metadata service, two independent EC2 reads each wait for a timeout. OpenBSD can also lose numeric uptime during its first minute, and an incorrect boot date on DragonFly can produce an uptime measured in decades.

## What Changes

- Read EC2 metadata and user data concurrently using one discovery-local token.
- Document the existing conditional AWS facts for OpenBSD, NetBSD, DragonFly and illumos.
- Prefer the native BSD kernel boot time or elapsed clock and retain the existing fallback probes.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` gains requirements for concurrent EC2 reads and native BSD uptime.

## Impact

The CLI and library retain the existing fact names and value types. Native BSD gates also check the seconds field of the uptime fact.
