## Why

A mixed YAML mapping can become a Go-formatted string in YAML output, and HOCON can retype strings. Dotted lookup can also choose between equivalent non-string key spellings in map iteration order.

## What Changes

- Keep mixed mappings structured in machine output with consistent collision handling.
- Preserve HOCON strings that resemble other scalar types.
- Make ambiguous dotted lookups deterministic while preserving exact string keys.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `go-port-framework-parity` gains coverage for the affected behavior.

## Impact

Facts discovery or presentation and its regression tests.
