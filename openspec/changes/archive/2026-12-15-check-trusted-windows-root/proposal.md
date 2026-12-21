## Why

The trusted Windows directory can have different casing or live on a different drive. A fixed directory literal rejects valid environments.

## What Changes

Compare both managed root variables to the trusted system lookup. Retain the unrelated variable and untrusted input checks.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `go-port-ci-platform-gates` — Trusted Windows command environment.

## Impact

Test fixtures and assertions only. CLI and library behavior stay unchanged.
