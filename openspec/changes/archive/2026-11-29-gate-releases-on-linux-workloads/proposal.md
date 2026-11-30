## Why

The release workflow verifies the tagged commit through native unit jobs, but the Linux container and distribution workloads described in the platform profile do not run on that release path.

## What Changes

- Make the existing Linux workload workflow callable for an exact commit.
- Require its success before building or publishing release artifacts, including the downstream package tap update.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `go-port-distribution-and-cutover` gains coverage for the affected behavior.

## Impact

GitHub Actions release and workload workflows and their contract tests.
