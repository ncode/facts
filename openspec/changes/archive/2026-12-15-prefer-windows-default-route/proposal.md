## Why

A host-only Ethernet adapter can sort ahead of routed Wi-Fi. Its address and MAC then appear as primary inventory.

## What Changes

Windows SHALL prefer an eligible interface with a default route, ranking routes in each family by combined route and interface metric.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` gains a requirement for routed windows primary interface.

## Impact

Skip unusable candidates. Keep the existing deterministic fallback when routing data is absent. No external network request is needed.
