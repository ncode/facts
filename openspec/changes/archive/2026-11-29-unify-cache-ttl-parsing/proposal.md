## Why

Discovery silently ignores unparseable cache TTLs, while the helper exercised by diagnostic tests uses a separate parser. Supported unit spellings also differ between the two parsers.

## What Changes

- Use a single parser for discovery TTLs and their diagnostics.
- Recognize supported units case-insensitively and preserve the runtime’s overflow checks and subsecond semantics.
- Verify diagnostics through a real engine and logger.

## Capabilities

### New Capabilities

### Modified Capabilities

- `facts-library-api` covers reporting cache TTL errors through the supplied logger.
- `go-port-framework-parity` covers consistent cache TTL unit parsing and invalid-input handling.

## Impact

Persistent-cache construction, TTL unit parsing and tests, and compatibility documentation.
