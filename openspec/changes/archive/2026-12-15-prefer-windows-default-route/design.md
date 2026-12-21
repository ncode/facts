## Context

A host-only Ethernet adapter can sort ahead of routed Wi-Fi. Its address and MAC then appear as primary inventory.

## Goals / Non-Goals

Windows SHALL prefer an eligible interface with a default route, ranking routes in each family by combined route and interface metric. Keep existing fact names and output shapes.

## Decisions

Use native IP Helper route data and interface indices. Match the discovered adapter, prefer IPv4 then IPv6 and break equal costs deterministically. Keep interface expansion and address extraction in the existing pipeline.

## Risks / Trade-offs

Skip unusable candidates. Keep the existing deterministic fallback when routing data is absent. No external network request is needed.

## Verification

Cover host-only, competing metrics, family preference and fallback with fixtures. Compile the Windows path.
