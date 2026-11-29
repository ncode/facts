## Context

The release workflow verifies the tagged commit through native unit jobs, but the Linux container and distribution workloads described in the platform profile do not run on that release path.

## Goals

- Make the existing Linux workload workflow callable for an exact commit.
- Require its success before building or publishing release artifacts, including the downstream package tap update.

## Decisions

Reuse the workload jobs run on pushes and pull requests. Pass the resolved immutable commit into the callable workflow and use it in both workload checkouts. A release-only gate verifies the result of each workload job, including after a failure or skip. Artifact generation depends on this gate as well as native testing. Pushes and pull requests continue to run the cross-compile matrix. The release build compiles its own artifact targets.

## Verification

Use focused regressions for the reported cases and the repository's normal checks for the affected surfaces.
