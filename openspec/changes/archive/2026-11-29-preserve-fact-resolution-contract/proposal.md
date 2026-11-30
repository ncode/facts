## Why

Source precedence, query selection, and operator disables can produce conflicting views of the same fact. The library also turns typed nil maps and slices into empty collections.

## What Changes

- Honor source precedence for a winning nested map whose path was assembled by a lower-priority child.
- Make exact mixed-case child keys queryable and preserve existing case-insensitive fact names.
- Apply group disables consistently across configuration, environment, and CLI input.
- Preserve typed nil collections and apply environment precedence to single-version queries.

## Capabilities

### New Capabilities

### Modified Capabilities

- `facts-library-api` covers structured precedence, query paths, and typed nil collections.
- `fact-disable-controls` covers case-insensitive group names and fact members.
- `go-port-framework-parity` covers environment inputs for the facterversion shortcut.

## Impact

Canonical collection, query and disable path handling, typed decoding, CLI shortcuts, and input compatibility documentation.
