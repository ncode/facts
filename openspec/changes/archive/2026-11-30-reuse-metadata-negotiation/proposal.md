## Why

An unavailable EC2 endpoint consumed about 400 ms during full discovery on two virtualized operating systems. Failed token negotiation was repeated for metadata and user data.

## What Changes

Metadata retrieval will reuse a failed token negotiation within a discovery when fallback is possible, permit recovery when authentication is required, and retry negotiation in a fresh discovery.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` covers discovery-local metadata negotiation.

## Impact

Cloud fact latency on virtualized platforms and existing metadata HTTP fixtures.
