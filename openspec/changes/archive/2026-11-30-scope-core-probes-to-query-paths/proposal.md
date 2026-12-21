## Why

A macOS name query launched three system inventory processes. A Linux hostname query also collected DHCP data for every interface. A rooted wildcard invoked unrelated resolvers.

## What Changes

The scheduler will avoid unrelated core categories for a wildcard inside a known root and avoid system inventory and interface probes for eligible literal OS name and hostname outputs. Full discovery, scoped snapshot contents and output selection will preserve their existing semantics.

## Capabilities

### Modified Capabilities

- `facts-library-api` covers path-aware probe selection.

## Impact

CLI query latency, scoped discovery, config disables, persistent cache and external source precedence.
