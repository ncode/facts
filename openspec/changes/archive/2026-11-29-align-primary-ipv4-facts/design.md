# Select IPv4 facts from the primary interface

## Context

The first enumerated IPv4 address can belong to a different interface than the default route. The primary name and MAC can then disagree with the reported address, netmask, network and DHCP data.

## Decisions

Prefer configured routing information. Use the existing fallback to select an interface when routing information is unavailable. Once selected, bind IPv4 reads to that interface, including cases where two interfaces have the same address. Preserve existing IPv6 and Plan 9 behavior.

## Acceptance and compatibility checks

Test two disjoint subnets, duplicate addresses and an IPv6-only primary. Verify actual CLI networking values in an isolated Linux network namespace.
