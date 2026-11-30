# Protect release archives and cleanup

## Context

Concurrent builds writing the same output directory can both succeed with a checksum for an archive the other build replaced. Cleanup splits an output directory containing spaces into multiple removal operands.

## Decisions

Acquire a portable directory lock with atomic mkdir before the first mutation. Hold it through checksum publication. Preserve the existing failed-build rule that invalidates the prior manifest. Handle normal errors and catchable termination with shell traps. An uncatchable interruption requires an operator to verify the writer has stopped before removing the empty lock. Quote directory and version components, leaving only the archive suffix wildcard active.

## Acceptance and compatibility checks

Exercise contention during a real recipe using an isolated directory, verify retry and manifest integrity, and run cleanup with a neighboring sentinel.
