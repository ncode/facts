## Why

An application may need exactly one eligible collector across several directories, or its own process runner. The current loader can start a command before it has seen the remaining candidates.

## What Changes

Add independent options for selecting eligible files and running selected executables. Retain the standard runner, engine-owned decoding and partial snapshots. This part of #37 works with or without the core opt-out.

## Capabilities

### New Capabilities

### Modified Capabilities

- `facts-library-api` gains selection by source identity and bounded custom execution.
- `go-port-framework-parity` exempts custom executors from filename TTL reuse.

## Impact

Affects library options, directory loading, command handling and cache use. Preserve existing CLI behavior and default library traversal.
