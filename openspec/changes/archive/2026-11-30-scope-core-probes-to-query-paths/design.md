## Context

A macOS name query launched three system inventory processes. A Linux hostname query also collected DHCP data for every interface. A rooted wildcard invoked unrelated resolvers.

## Decisions

Carry the requested paths to the descriptor scheduler. Resolve the macOS name through the platform identity and derive the short hostname with the full resolver’s hostname rules. Keep whole-root assembly when a caller can inspect siblings, source precedence depends on the shape, or a complete root is needed for cache writes. Treat a wildcard inside a known root conservatively within that root. Ambiguous root patterns retain the full schedule.

## Verification

- Cover literal, mixed, rooted wildcard, fallback, override, snapshot and cache behavior.
- Use query paths at the shared scheduler and reuse canonical scalar resolution.
- Compare output and timings on macOS and Linux, including the full discovery control.
