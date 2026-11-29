# Select IPv4 facts from the primary interface

## Why

The first enumerated IPv4 address can belong to a different interface than the default route. The primary name and MAC can then disagree with the reported address, netmask, network and DHCP data.

## What Changes

Discovery will derive the primary IPv4 address and its address-specific details from the selected primary interface. Missing IPv4 data on that interface will stay absent. Platform-specific DHCP output will retain its documented shape.

## Capabilities

### Modified Capabilities

- `go-port-supported-platform-facts` gains the requirement “Primary IPv4 facts share one interface”.

## Impact

Test two disjoint subnets, duplicate addresses and an IPv6-only primary. Verify actual CLI networking values in an isolated Linux network namespace.
