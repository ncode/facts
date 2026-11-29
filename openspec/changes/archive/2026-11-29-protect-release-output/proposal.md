# Protect release archives and cleanup

## Why

Concurrent builds writing the same output directory can both succeed with a checksum for an archive the other build replaced. Cleanup splits an output directory containing spaces into multiple removal operands.

## What Changes

Release packaging and cleanup will exclude concurrent writers in the same output directory before modifying release artifacts. Cleanup will interpret the supplied directory and version literally when matching versioned output.

## Capabilities

### Modified Capabilities

- `go-port-distribution-and-cutover` gains the requirement “Exclusive changes to a distribution directory”.

## Impact

Exercise contention during a real recipe using an isolated directory, verify retry and manifest integrity, and run cleanup with a neighboring sentinel.
