## Why

Rolling Arch Linux has no numeric release. The CLI correctly returns null for the requested release, but acceptance rejects it.

## What Changes

Check key presence before allowing null only for os.release on Linux reporting Archlinux. Keep empty string and missing key failures.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `go-port-ci-platform-gates` — Rolling Arch release queries.

## Impact

Test fixtures and assertions only. CLI and library behavior stay unchanged.
