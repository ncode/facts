## Why

Native tests assume Unix scripts, conventional TCP listeners and a larger fact inventory than the Plan 9 profile promises. A listener panic hides subsequent failures.

## What Changes

Check supported fields and explicit unavailable values against the platform contract. Exercise native script fixtures where possible and isolate listener limitations to HTTP fixtures. Keep existing checks elsewhere.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `go-port-ci-platform-gates` — Native Plan 9 test coverage.

## Impact

Test fixtures and assertions only. CLI and library behavior stay unchanged.
